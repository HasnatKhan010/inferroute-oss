package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// doc is one Markdown file, kept as its original lines so that a finding can name a line
// number, plus a parallel record of which lines sit inside a fenced code block. The fence
// map matters: a shell example containing brackets is not a link, and a heading inside a
// fence is not an anchor.
type doc struct {
	path    string // repository-relative, always slash-separated
	lines   []string
	inCode  []bool
	anchors map[string]bool
}

// docSet is every Markdown file in the repository, indexed by path so that a link can be
// resolved to the document it points at without touching the filesystem twice.
type docSet struct {
	root  string
	docs  []*doc
	index map[string]*doc
}

// loadDocs reads every Markdown file under root in lexical order.
//
// Discovery and reading are two passes on purpose. A read inside the WalkDir callback acts
// on a path the walk resolved earlier, so what it opens is not necessarily what was walked
// (gosec's G122); collecting the paths first also keeps the walk to a single job.
func loadDocs(root string) (*docSet, error) {
	paths, err := findDocs(root)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no markdown files under %s", root)
	}

	set := &docSet{root: root, index: make(map[string]*doc, len(paths))}
	for _, rel := range paths {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		d := newDoc(rel, string(content))
		set.docs = append(set.docs, d)
		set.index[d.path] = d
	}
	return set, nil
}

// findDocs returns the repository-relative, slash-separated path of every Markdown file
// under root. Only regular files qualify, so a symlink named *.md is not followed out of
// the tree.
func findDocs(root string) ([]string, error) {
	var paths []string

	walk := func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if p != root && skipDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return fmt.Errorf("relative path of %s: %w", p, err)
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	}

	if err := filepath.WalkDir(root, walk); err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	return paths, nil
}

// skipDir excludes directories whose Markdown is not part of the documentation set:
// version control internals, dependency trees, build output, and testdata — a fixture is
// deliberately inconsistent, which is the entire point of it.
func skipDir(name string) bool {
	switch name {
	case ".git", ".next", "bin", "node_modules", "testdata", "vendor":
		return true
	default:
		return false
	}
}

// newDoc splits content into lines and records the fenced regions and heading anchors.
// CRLF is normalized because a checkout with autocrlf would otherwise leave a stray CR at
// the end of every anchor.
func newDoc(relPath, content string) *doc {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	inCode := make([]bool, len(lines))
	fence := ""
	for i, line := range lines {
		marker := fenceMarker(strings.TrimSpace(line))
		switch {
		case fence == "" && marker != "":
			fence = marker
			inCode[i] = true
		case fence != "":
			inCode[i] = true
			if marker == fence {
				fence = ""
			}
		}
	}

	d := &doc{path: relPath, lines: lines, inCode: inCode}
	d.anchors = d.headingAnchors()
	return d
}

// fenceMarker returns the fence characters when a line opens or closes a fenced code
// block, and "" when it does not. A fence is closed only by the same character, so the
// marker is returned rather than a bool: a ``` line does not close a ~~~ block.
func fenceMarker(trimmed string) string {
	switch {
	case strings.HasPrefix(trimmed, "```"):
		return "```"
	case strings.HasPrefix(trimmed, "~~~"):
		return "~~~"
	default:
		return ""
	}
}

// headingAnchors returns the set of anchors a reader can link to in this document.
func (d *doc) headingAnchors() map[string]bool {
	heading := regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

	anchors := make(map[string]bool)
	occurrences := make(map[string]int)
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		m := heading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		slug := slugify(m[2])
		if slug == "" {
			continue
		}
		// GitHub disambiguates repeated headings by suffixing the second with -1, the
		// third with -2. The documentation already links to such an anchor, so the
		// numbering is part of the contract rather than a detail.
		n := occurrences[slug]
		occurrences[slug] = n + 1
		if n > 0 {
			slug = fmt.Sprintf("%s-%d", slug, n)
		}
		anchors[slug] = true
	}
	return anchors
}

// slugify reproduces GitHub's heading-anchor algorithm: take the rendered text, lowercase
// it, drop every character that is not a letter, digit, hyphen, or underscore, and turn
// spaces into hyphens. Punctuation is *removed rather than replaced*, which is why a
// heading "3. A / B" becomes "3-a--b" with two hyphens — the documentation links to
// anchors of exactly that shape, so getting this wrong invents failures.
func slugify(heading string) string {
	text := strings.ToLower(renderedText(heading))

	out := make([]rune, 0, len(text))
	for _, r := range text {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '-':
			out = append(out, r)
		case r == ' ':
			out = append(out, '-')
		}
	}
	return string(out)
}

// renderedText approximates what a Markdown renderer shows for a heading: link text
// without its target, and no HTML tags. Emphasis and backticks need no handling because
// slugify drops them as punctuation anyway.
func renderedText(heading string) string {
	link := regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	tag := regexp.MustCompile(`<[^>]*>`)
	return tag.ReplaceAllString(link.ReplaceAllString(heading, "$1"), "")
}

// maskInlineCode replaces the contents of `code spans` with spaces, preserving length so
// that positions still line up. A link inside a code span is an example of a link, not a
// link — the documentation contains plenty of both.
func maskInlineCode(line string) string {
	runes := []rune(line)
	masked := make([]rune, len(runes))
	inSpan := false
	for i, r := range runes {
		switch {
		case r == '`':
			inSpan = !inSpan
			masked[i] = ' '
		case inSpan:
			masked[i] = ' '
		default:
			masked[i] = r
		}
	}
	return string(masked)
}

// tableCells splits a Markdown table row into trimmed cells, and returns nil for a line
// that is not a table row.
func tableCells(line string) []string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "|") {
		return nil
	}
	parts := strings.Split(strings.Trim(trimmed, "|"), "|")
	cells := make([]string, 0, len(parts))
	for _, part := range parts {
		cells = append(cells, strings.TrimSpace(part))
	}
	return cells
}
