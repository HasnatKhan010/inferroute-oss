package main

import (
	"strings"
	"testing"
)

func TestDocSet_CheckContracts_ConsistentTree(t *testing.T) {
	t.Parallel()

	findings, checked := loadTree(t, baseTree()).checkContracts()
	if len(findings) != 0 {
		t.Fatalf("findings on consistent contracts:\n%s", messages(findings))
	}
	if checked != 6 {
		t.Errorf("checked %d contract references, want 6", checked)
	}
}

func TestDocSet_CheckContracts_ConflictsNameAndValueKinds(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		old  string
		bad  string
	}{
		{"port", "public_listener_port=8080", "public_listener_port=8081"},
		{"environment_name", "http_address_env=INFERROUTE_HTTP_ADDR", "http_address_env=INFERROUTE_PUBLIC_ADDR"},
		{"metric_name", "request_metric=inferroute_http_requests_total", "request_metric=inferroute_requests_total"},
		{"error_code", "invalid_json_code=invalid_json", "invalid_json_code=malformed_json"},
		{"table_name", "requests_table=requests", "requests_table=request"},
		{"reliability_default", "max_attempts_default=3", "max_attempts_default=4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree := baseTree()
			tree["README.md"] = strings.Replace(tree["README.md"], tc.old, tc.bad, 1)

			findings, _ := loadTree(t, tree).checkContracts()
			if len(findings) != 1 {
				t.Fatalf("want 1 finding, got %d:\n%s", len(findings), messages(findings))
			}
			if !strings.Contains(findings[0].msg, contractsDoc+":") || findings[0].doc != "README.md" {
				t.Errorf("diagnostic does not name conflicting and authoritative locations: %+v", findings[0])
			}
		})
	}
}

func TestDocSet_CheckContracts_VisibleValueChangedWithoutMarker_Fails(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] = strings.Replace(tree["README.md"], "Public port 8080", "Public port 8081", 1)

	findings, _ := loadTree(t, tree).checkContracts()
	if len(findings) != 1 || !strings.Contains(findings[0].msg, "visible text does not contain") {
		t.Fatalf("visible conflict was not reported: %s", messages(findings))
	}
}

func TestDocSet_CheckContracts_PlannedFeaturePasses(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree[contractsDoc] += "| planned_cache_metric | Metric name | inferroute_cache_hits_total | Phase 9 | <!-- contract planned_cache_metric=inferroute_cache_hits_total --> |\n"
	tree[planDoc] += "\nPlanned metric inferroute_cache_hits_total. <!-- contract-ref planned_cache_metric=inferroute_cache_hits_total -->\n"

	findings, _ := loadTree(t, tree).checkContracts()
	if len(findings) != 0 {
		t.Fatalf("planned contract produced findings:\n%s", messages(findings))
	}
}

func TestDocSet_CheckContracts_UnknownAndUnreferenced_Fail(t *testing.T) {
	t.Parallel()

	tree := baseTree()
	tree["README.md"] = strings.Replace(tree["README.md"],
		"Public port 8080. <!-- contract-ref public_listener_port=8080 -->",
		"Public port 8080. <!-- contract-ref unknown_port=8080 -->", 1)

	findings, _ := loadTree(t, tree).checkContracts()
	got := messages(findings)
	if !strings.Contains(got, "has no definition") || !strings.Contains(got, "has no references") {
		t.Fatalf("missing catalogue/reference findings:\n%s", got)
	}
}
