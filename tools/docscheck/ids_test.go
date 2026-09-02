package main

import (
	"strings"
	"testing"
)

func TestDocSet_CheckTaskIDs_ConsistentTree(t *testing.T) {
	t.Parallel()

	set := loadTree(t, baseTree())
	findings, checked := set.checkTaskIDs()
	if len(findings) != 0 {
		t.Fatalf("findings on a consistent tree:\n%s", messages(findings))
	}
	if checked != 2 {
		t.Errorf("checked %d task IDs, want 2", checked)
	}
}

func TestDocSet_CheckTaskIDs_RowWithoutPlanEntry(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/TASKS.md"] += "| IR-003 | 0 | Third | PLANNED | IR-002 | observed |\n"

	findings, _ := loadTree(t, tree).checkTaskIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "IR-003 has a row here and no entry in docs/IMPLEMENTATION_PLAN.md") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckTaskIDs_PlanEntryWithoutRow(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] += "\n### IR-004 — Fourth\n\n**Dependencies.** IR-002.\n"

	findings, _ := loadTree(t, tree).checkTaskIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "IR-004 has an entry here and no row in docs/TASKS.md") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckTaskIDs_DuplicatePlanEntry(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] += "\n### IR-002 — Second, again\n\n**Dependencies.** IR-001.\n"

	findings, _ := loadTree(t, tree).checkTaskIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "IR-002 already has an entry at line") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckTaskIDs_DanglingDependency(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] = strings.Replace(tree["docs/IMPLEMENTATION_PLAN.md"],
		"**Dependencies.** IR-001.", "**Dependencies.** IR-001, IR-099.", 1)

	findings, _ := loadTree(t, tree).checkTaskIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "dependency on IR-099, which has no row in docs/TASKS.md") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

// D-03 leaves Phases 11-15 coarse: those tasks are table rows in the plan rather than
// headings, and the reserved ranges between them name no task at all. Both shapes are
// real content in docs/IMPLEMENTATION_PLAN.md, so both are fixtures here.
func TestDocSet_CheckTaskIDs_CoarsePlanRowsAndReservedRanges(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/TASKS.md"] += "| IR-120 | 11 | Dashboard | PLANNED | IR-002 | observed |\n"
	tree["docs/IMPLEMENTATION_PLAN.md"] += "\n## Phase 11\n\n| ID | Task | Dependencies |\n" +
		"|----|------|--------------|\n| **IR-120** | Dashboard | IR-002 |\n" +
		"| IR-121–129 | *Reserved for dashboard follow-ups.* | — |\n"

	findings, checked := loadTree(t, tree).checkTaskIDs()
	if len(findings) != 0 {
		t.Fatalf("findings on a consistent coarse phase:\n%s", messages(findings))
	}
	if checked != 3 {
		t.Errorf("checked %d task IDs, want 3 (the reserved range is not a task)", checked)
	}
}

func TestDocSet_CheckTestIDs_ConsistentTree(t *testing.T) {
	t.Parallel()

	set := loadTree(t, baseTree())
	findings, checked := set.checkTestIDs()
	if len(findings) != 0 {
		t.Fatalf("findings on a consistent tree:\n%s", messages(findings))
	}
	// Three references in the plan (one of them on a wrapped continuation line) and one in
	// the TASKS.md Verification column.
	if checked != 4 {
		t.Errorf("checked %d test ID references, want 4", checked)
	}
}

func TestDocSet_CheckTestIDs_UndefinedID(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] = strings.Replace(tree["docs/IMPLEMENTATION_PLAN.md"],
		"**Tests.** A-01.", "**Tests.** A-01, A-42.", 1)

	findings, _ := loadTree(t, tree).checkTestIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "test A-42 is referenced here and has no row in docs/testing/test-matrix.md") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckTestIDs_MissingInsideRange(t *testing.T) {
	t.Parallel()

	for _, reference := range []string{"A-01–A-03", "A-01–03", "A-01-A-03"} {
		t.Run(reference, func(t *testing.T) {
			t.Parallel()
			tree := baseTree()
			tree[matrixDoc] = strings.ReplaceAll(tree[matrixDoc], "A-02", "A-03")
			tree[planDoc] = strings.ReplaceAll(tree[planDoc], "A-02", "A-03")
			tree[planDoc] = strings.Replace(tree[planDoc], "**Tests.** A-01.", "**Tests.** "+reference+".", 1)
			findings, _ := loadTree(t, tree).checkTestIDs()
			if len(findings) != 1 || !strings.Contains(findings[0].msg, "test A-02 is referenced here") {
				t.Fatalf("missing range member was not reported: %s", messages(findings))
			}
		})
	}
}

func TestDocSet_CheckTestIDs_InvalidRange(t *testing.T) {
	t.Parallel()
	for _, reference := range []string{"A-02–A-01", "A-01–B-02"} {
		t.Run(reference, func(t *testing.T) {
			t.Parallel()
			tree := baseTree()
			tree[planDoc] = strings.Replace(tree[planDoc], "**Tests.** A-01.", "**Tests.** "+reference+".", 1)
			findings, _ := loadTree(t, tree).checkTestIDs()
			if len(findings) != 1 || !strings.Contains(findings[0].msg, "invalid test ID range") {
				t.Fatalf("invalid range was not reported: %s", messages(findings))
			}
		})
	}
}

// The reference on the continuation line is the one that a line-at-a-time reader would
// miss, so it is broken deliberately: a checker that stopped at the end of the marker's
// own line would report nothing here and pass.
func TestDocSet_CheckTestIDs_WrappedReferenceIsRead(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] = strings.Replace(tree["docs/IMPLEMENTATION_PLAN.md"],
		"the next line: A-01.", "the next line: A-43.", 1)

	findings, _ := loadTree(t, tree).checkTestIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if !strings.Contains(findings[0].msg, "test A-43 is referenced here") {
		t.Errorf("unexpected message: %q", findings[0].msg)
	}
}

func TestDocSet_CheckTestIDs_UndefinedIDInVerificationColumn(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/TASKS.md"] = strings.Replace(tree["docs/TASKS.md"], "A-01 passes", "A-44 passes", 1)

	findings, _ := loadTree(t, tree).checkTestIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if findings[0].doc != "docs/TASKS.md" {
		t.Errorf("finding attributed to %s, want docs/TASKS.md", findings[0].doc)
	}
}

// Other documents use the same ID shape for things that are not tests: LS-15 is a load
// scenario and D-03 is a decision. Only the prefixes the matrix itself defines are
// treated as test IDs, or the checker would demand matrix rows for both.
func TestDocSet_CheckTestIDs_IgnoresOtherIDShapes(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["docs/IMPLEMENTATION_PLAN.md"] = strings.Replace(tree["docs/IMPLEMENTATION_PLAN.md"],
		"**Tests.** A-01.", "**Tests.** A-01, and the load scenario LS-15 under D-03.", 1)

	findings, checked := loadTree(t, tree).checkTestIDs()
	if len(findings) != 0 {
		t.Fatalf("findings for non-test ID shapes:\n%s", messages(findings))
	}
	if checked != 4 {
		t.Errorf("checked %d references, want 4 (LS-15 and D-03 are not test IDs)", checked)
	}
}

func TestDocSet_RequiredDoc_MissingDocumentIsReported(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	delete(tree, "docs/testing/test-matrix.md")

	findings, checked := loadTree(t, tree).checkTestIDs()
	if len(findings) != 1 {
		t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
	}
	if findings[0].line != 0 {
		t.Errorf("missing-document finding points at line %d, want 0", findings[0].line)
	}
	if checked != 0 {
		t.Errorf("checked %d references without the matrix, want 0", checked)
	}
}
