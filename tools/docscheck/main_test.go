package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tick is a backtick. A Go raw string literal cannot contain one, and the fixtures need
// inline code spans, so the character is spelled out where it is needed.
const tick = "`"

// rootFlag is the checker's only flag. The tests always pass a fixture root rather than
// letting it default to the working directory, which would be the real repository.
const rootFlag = "-root"

// baseTree is a miniature repository that passes every check. Each test starts from it and
// breaks exactly one thing, so what a test asserts about is visible in the test itself
// rather than buried in a fixture file.
func baseTree() map[string]string {
	return map[string]string{
		"README.md": `# Fixture

Read the [tasks](docs/TASKS.md) and the [plan](docs/IMPLEMENTATION_PLAN.md#phase-0), and
browse [the test directory](docs/testing/). External links are not fetched:
[Go](https://go.dev).

## Section one

Back to [section one](#section-one).

~~~text
Not a [link](nowhere.md): this is inside a fence.
~~~

Inline ` + tick + `[link](nowhere.md)` + tick + ` is not a link either.

Public port 8080. <!-- contract-ref public_listener_port=8080 -->
HTTP environment INFERROUTE_HTTP_ADDR. <!-- contract-ref http_address_env=INFERROUTE_HTTP_ADDR -->
Request metric inferroute_http_requests_total. <!-- contract-ref request_metric=inferroute_http_requests_total -->
Invalid JSON uses invalid_json. <!-- contract-ref invalid_json_code=invalid_json -->
Request rows use requests. <!-- contract-ref requests_table=requests -->
Maximum attempts default to 3. <!-- contract-ref max_attempts_default=3 -->
`,
		contractsDoc: `# Contract values

| Key | Kind | Value | Status | Declaration |
|-----|------|-------|--------|-------------|
| public_listener_port | Port | 8080 | Implemented | <!-- contract public_listener_port=8080 --> |
| http_address_env | Environment name | INFERROUTE_HTTP_ADDR | Implemented | <!-- contract http_address_env=INFERROUTE_HTTP_ADDR --> |
| request_metric | Metric name | inferroute_http_requests_total | Planned | <!-- contract request_metric=inferroute_http_requests_total --> |
| invalid_json_code | Error code | invalid_json | Implemented | <!-- contract invalid_json_code=invalid_json --> |
| requests_table | Table name | requests | Planned | <!-- contract requests_table=requests --> |
| max_attempts_default | Reliability default | 3 | Planned | <!-- contract max_attempts_default=3 --> |
`,
		"docs/TASKS.md": `# Tasks

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-001 | 0 | First task | DONE | — | A-01 passes |
| IR-002 | 1 | Second task | PLANNED | IR-001 | — |
`,
		"docs/IMPLEMENTATION_PLAN.md": `# Plan

## Phase 0

### IR-001 — First task
**Description.** The first task.
**Dependencies.** None.
**Tests.** A-01.
**Acceptance.** It works.

## Phase 1

### IR-002 — Second task
**Description.** The second task.
**Dependencies.** IR-001. **Tests.** A-02, and a reference that wraps onto
the next line: A-01.
**Acceptance.** It works.
`,
		"docs/testing/test-matrix.md": `# Test matrix

| ID | Behavior | Level | Phase | Expected |
|----|----------|-------|-------|----------|
| A-01 | The first behavior | unit | 0 | It holds |
| A-02 | The second behavior | unit | 1 | It holds |
`,
	}
}

// writeTree materializes a fixture and returns its root.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("create directory for %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	return root
}

// loadTree materializes a fixture and loads it, which exercises the walker as well.
func loadTree(t *testing.T, files map[string]string) *docSet {
	t.Helper()

	set, err := loadDocs(writeTree(t, files))
	if err != nil {
		t.Fatalf("loadDocs: %v", err)
	}
	return set
}

// messages joins findings the way the report does, for substring assertions.
func messages(findings []finding) string {
	lines := make([]string, 0, len(findings))
	for _, f := range findings {
		lines = append(lines, f.doc+": "+f.msg)
	}
	return strings.Join(lines, "\n")
}

func TestRun_CleanTree_Succeeds(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := run([]string{rootFlag, writeTree(t, baseTree())}, &stdout, &stderr); err != nil {
		t.Fatalf("run on a consistent tree: %v\n%s", err, stdout.String())
	}
	if !strings.Contains(stdout.String(), "no problems") {
		t.Errorf("summary does not report success: %q", stdout.String())
	}
}

// TestRun_BrokenLink_Fails is IR-004's acceptance criterion: a deliberately introduced
// broken link fails the check.
func TestRun_BrokenLink_Fails(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] = strings.Replace(tree["README.md"], "docs/TASKS.md", "docs/TASKSS.md", 1)

	var stdout, stderr bytes.Buffer
	if err := run([]string{rootFlag, writeTree(t, tree)}, &stdout, &stderr); err == nil {
		t.Fatalf("run succeeded on a broken link\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "link target does not exist: docs/TASKSS.md") {
		t.Errorf("report does not name the broken link: %q", stdout.String())
	}
}

// TestRun_DuplicateTaskID_Fails is the other half of that criterion: a duplicate ID fails.
func TestRun_DuplicateTaskID_Fails(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/TASKS.md"] += "| IR-001 | 0 | First task, again | PLANNED | — | — |\n"

	var stdout, stderr bytes.Buffer
	if err := run([]string{rootFlag, writeTree(t, tree)}, &stdout, &stderr); err == nil {
		t.Fatalf("run succeeded with a duplicate task ID\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "IR-001 already has a row at line 5") {
		t.Errorf("report does not name the duplicate: %q", stdout.String())
	}
}

func TestRun_UnexpectedArgument_Fails(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := run([]string{"docs"}, &stdout, &stderr); err == nil {
		t.Fatal("run accepted a positional argument")
	}
}

func TestSlugify_GitHubAnchorRules(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		heading string
		want    string
	}{
		{"plain_words", "Principles", "principles"},
		{"numbered_section", "1. Principles", "1-principles"},
		// Punctuation is removed rather than replaced, so the space either side of a
		// dropped character survives as two hyphens. The documentation links to anchors
		// of exactly this shape.
		{"dropped_punctuation_leaves_two_hyphens", "3. NoProviderAvailable / AllProvidersUnhealthy", "3-noprovideravailable--allprovidersunhealthy"},
		{"em_dash_and_symbols", "11. CostSpike — spend > 3× baseline", "11-costspike--spend--3-baseline"},
		{"inline_code", tick + "make docs-check" + tick, "make-docs-check"},
		{"link_keeps_only_its_text", "See [TASKS.md](TASKS.md) first", "see-tasksmd-first"},
		{"underscores_survive", "Under_scores kept", "under_scores-kept"},
		{"bold_is_dropped", "**Prohibited**", "prohibited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := slugify(tc.heading); got != tc.want {
				t.Errorf("slugify(%q) = %q, want %q", tc.heading, got, tc.want)
			}
		})
	}
}

func TestDoc_HeadingAnchors_RepeatedHeadingsAndFences(t *testing.T) {
	t.Parallel()

	d := newDoc("x.md", "## Same\n\n## Same\n\n## Same\n\n~~~md\n## Fenced\n~~~\n")
	for _, want := range []string{"same", "same-1", "same-2"} {
		if !d.anchors[want] {
			t.Errorf("anchor %q missing from %v", want, d.anchors)
		}
	}
	if d.anchors["fenced"] {
		t.Error("a heading inside a code fence became an anchor")
	}
}
