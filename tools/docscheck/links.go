package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// checkLinks resolves every relative Markdown link in the set and returns the ones that do
// not resolve, along with the number checked. Inline links are the only form used in this
// repository; a reference-style link would simply not be seen, which is why the count is
// reported and worth watching if it ever drops.
func (s *docSet) checkLinks() ([]finding, int) {
	link := regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)

	var findings []finding
	checked := 0
	for _, d := range s.docs {
		for i, raw := range d.lines {
			if d.inCode[i] {
				continue
			}
			for _, m := range link.FindAllStringSubmatch(maskInlineCode(raw), -1) {
				target := linkTarget(m[1])
				if target == "" || isExternal(target) {
					continue
				}
				checked++
				if f, bad := s.resolveLink(d, i+1, target); bad {
					findings = append(findings, f)
				}
			}
		}
	}
	return findings, checked
}

// linkTarget strips a link title — the optional `"…"` after the destination — and
// surrounding whitespace.
func linkTarget(destination string) string {
	target := strings.TrimSpace(destination)
	if i := strings.IndexAny(target, " \t"); i >= 0 {
		target = target[:i]
	}
	return strings.TrimSpace(target)
}

// isExternal reports whether a link leaves the repository. Such links are not fetched: see
// the package comment.
func isExternal(target string) bool {
	return strings.Contains(target, "://") ||
		strings.HasPrefix(target, "mailto:") ||
		strings.HasPrefix(target, "tel:") ||
		strings.HasPrefix(target, "//")
}

// resolveLink checks one relative link: that the path exists, and that the fragment names a
// heading the target document actually has.
func (s *docSet) resolveLink(from *doc, line int, target string) (finding, bool) {
	relPath, fragment, _ := strings.Cut(target, "#")

	if relPath == "" {
		if fragment != "" && !from.anchors[fragment] {
			return finding{from.path, line, fmt.Sprintf("link to a heading this document does not have: #%s", fragment)}, true
		}
		return finding{}, false
	}

	resolved := path.Join(path.Dir(from.path), relPath)
	if _, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(resolved))); err != nil {
		return finding{from.path, line, fmt.Sprintf("link target does not exist: %s", target)}, true
	}

	if fragment == "" {
		return finding{}, false
	}
	// A fragment can only be verified against a document that was loaded. A link into a
	// skipped directory resolves as a path and stops there, deliberately: inventing an
	// anchor failure for a file we chose not to read would be worse than checking less.
	dst, loaded := s.index[resolved]
	if !loaded {
		return finding{}, false
	}
	if !dst.anchors[fragment] {
		return finding{from.path, line, fmt.Sprintf("link to a heading %s does not have: #%s", resolved, fragment)}, true
	}
	return finding{}, false
}
