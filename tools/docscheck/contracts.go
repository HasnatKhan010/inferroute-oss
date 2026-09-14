package main

import (
	"fmt"
	"regexp"
	"strings"
)

const contractsDoc = "docs/CONTRACTS.md"

var (
	contractDeclaration = regexp.MustCompile(`<!--\s*contract\s+([a-z0-9_.-]+)=([^\s>]+)\s*-->`)
	contractReference   = regexp.MustCompile(`<!--\s*contract-ref\s+([a-z0-9_.-]+)=([^\s>]+)\s*-->`)
)

type contractValue struct {
	value string
	doc   string
	line  int
}

// checkContracts compares explicitly repeated contract values with the catalogue in
// docs/CONTRACTS.md. References carry their expected value beside the visible prose so a
// one-sided edit fails whether it changes the prose, the marker, or both.
func (s *docSet) checkContracts() ([]finding, int) {
	catalogue, missing := s.requiredDoc(contractsDoc)
	if len(missing) > 0 {
		return missing, 0
	}

	definitions, findings := parseContractDefinitions(catalogue)
	references := make(map[string]int, len(definitions))
	checked := 0

	for _, d := range s.docs {
		if d.path == contractsDoc {
			continue
		}
		for i, line := range d.lines {
			if d.inCode[i] {
				continue
			}
			for _, match := range contractReference.FindAllStringSubmatch(line, -1) {
				checked++
				key, got := match[1], match[2]
				want, ok := definitions[key]
				if !ok {
					findings = append(findings, finding{
						d.path, i + 1,
						fmt.Sprintf("contract reference %s has no definition in %s", key, contractsDoc),
					})
					continue
				}
				references[key]++
				if got != want.value {
					findings = append(findings, contractMismatch(d.path, i+1, key, got, want))
					continue
				}
				visible, _, _ := strings.Cut(line, "<!--")
				if !containsContractValue(visible, want.value) {
					findings = append(findings, finding{
						d.path, i + 1,
						fmt.Sprintf("visible text does not contain contract %s value %q defined at %s:%d",
							key, want.value, want.doc, want.line),
					})
				}
			}
		}
	}

	for key, definition := range definitions {
		if references[key] == 0 {
			findings = append(findings, finding{
				definition.doc, definition.line,
				fmt.Sprintf("contract %s has no references", key),
			})
		}
	}
	return findings, checked
}

func parseContractDefinitions(d *doc) (map[string]contractValue, []finding) {
	definitions := make(map[string]contractValue)
	var findings []finding
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		for _, match := range contractDeclaration.FindAllStringSubmatch(line, -1) {
			key, value := match[1], match[2]
			if previous, exists := definitions[key]; exists {
				findings = append(findings, finding{
					d.path, i + 1,
					fmt.Sprintf("contract %s already defined at %s:%d", key, previous.doc, previous.line),
				})
				continue
			}
			visible, _, _ := strings.Cut(line, "<!--")
			if !containsContractValue(visible, value) {
				findings = append(findings, finding{
					d.path, i + 1,
					fmt.Sprintf("contract %s value %q is absent from its catalogue row", key, value),
				})
			}
			definitions[key] = contractValue{value: value, doc: d.path, line: i + 1}
		}
	}
	if len(definitions) == 0 {
		findings = append(findings, finding{d.path, 0, "contract catalogue defines no values"})
	}
	return definitions, findings
}

func contractMismatch(doc string, line int, key, got string, want contractValue) finding {
	return finding{doc, line, fmt.Sprintf("contract %s is %q at %s:%d but this document says %q",
		key, want.value, want.doc, want.line, got)}
}

func containsContractValue(text, value string) bool {
	return strings.Contains(text, value)
}
