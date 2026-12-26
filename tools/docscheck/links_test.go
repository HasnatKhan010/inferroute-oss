package main

import (
	"strings"
	"testing"
)

func TestDocSet_CheckLinks_ConsistentTree(t *testing.T) {
	t.Parallel()

	set := loadTree(t, baseTree())
	findings, checked := set.checkLinks()
	if len(findings) != 0 {
		t.Fatalf("findings on a consistent tree:\n%s", messages(findings))
	}
	// The fixture contains four relative links, one external link, one link inside a
	// fence, and one inside an inline code span. A checker that silently stopped seeing
	// links would otherwise pass every test in this file.
	if checked != 4 {
		t.Errorf("checked %d relative links, want 4", checked)
	}
}

func TestDocSet_CheckLinks_MissingTarget(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] += "\nA [missing document](docs/GONE.md).\n"

	findings, _ := loadTree(t, tree).checkLinks()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "link target does not exist: docs/GONE.md") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckLinks_MissingAnchorInAnotherDocument(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] = strings.Replace(tree["README.md"],
		"docs/IMPLEMENTATION_PLAN.md#phase-0", "docs/IMPLEMENTATION_PLAN.md#phase-9", 1)

	findings, _ := loadTree(t, tree).checkLinks()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "docs/IMPLEMENTATION_PLAN.md does not have: #phase-9") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckLinks_MissingAnchorInSameDocument(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] = strings.Replace(tree["README.md"], "(#section-one)", "(#section-two)", 1)

	findings, _ := loadTree(t, tree).checkLinks()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "this document does not have: #section-two") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestMaskInlineCode_KeepsPositionsAndBlanksSpans(t *testing.T) {
	t.Parallel()

	line := "a " + tick + "[x](y)" + tick + " b"
	masked := maskInlineCode(line)
	if len([]rune(masked)) != len([]rune(line)) {
		t.Errorf("masking changed the length: %q -> %q", line, masked)
	}
	if strings.Contains(masked, "[x](y)") {
		t.Errorf("code span survived masking: %q", masked)
	}
	if !strings.HasPrefix(masked, "a ") || !strings.HasSuffix(masked, " b") {
		t.Errorf("masking altered prose: %q", masked)
	}
}
