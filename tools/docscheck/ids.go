package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The markers the plan uses to introduce the two fields this checker reads. They are bold
// runs rather than headings, and they are not always at the start of a line, which is why
// the segment extraction below is textual rather than line-based.
const (
	dependenciesMarker = "**Dependencies.**"
	testsMarker        = "**Tests.**"
)

// The columns of the docs/TASKS.md status table. Position is part of the document format,
// so the assumption is named once here.
const (
	colID = iota
	colPhase
	colTask
	colStatus
	colDependencies
	colVerification
	columns
)

// segment is a stretch of prose that followed a marker, with the document and line the
// marker was on so that a finding can point at something a reader can open.
type segment struct {
	doc  string
	line int
	text string
}

// requiredDoc returns the named document, or a finding saying it is missing. A check whose
// input is absent has to fail loudly: skipping it would turn a deleted document into a
// passing run.
func (s *docSet) requiredDoc(relPath string) (*doc, []finding) {
	d, ok := s.index[relPath]
	if !ok {
		return nil, []finding{{relPath, 0, "required document is missing"}}
	}
	return d, nil
}

// checkTaskIDs cross-checks the task IDs in docs/TASKS.md against the entries in
// docs/IMPLEMENTATION_PLAN.md in both directions, and checks that every dependency names a
// task that exists. The count returned is the number of task IDs in TASKS.md.
func (s *docSet) checkTaskIDs() ([]finding, int) {
	tasks, missing := s.requiredDoc(tasksDoc)
	plan, planMissing := s.requiredDoc(planDoc)
	missing = append(missing, planMissing...)
	if len(missing) > 0 {
		return missing, 0
	}

	taskIDs, findings := tableTaskIDs(tasks)
	planIDs, planFindings := planTaskIDs(plan)
	findings = append(findings, planFindings...)

	for id, line := range taskIDs {
		if _, ok := planIDs[id]; !ok {
			findings = append(findings, finding{
				tasks.path, line,
				fmt.Sprintf("%s has a row here and no entry in %s", id, planDoc),
			})
		}
	}
	for id, line := range planIDs {
		if _, ok := taskIDs[id]; !ok {
			findings = append(findings, finding{
				plan.path, line,
				fmt.Sprintf("%s has an entry here and no row in %s", id, tasksDoc),
			})
		}
	}

	// A dependency naming a task that does not exist is the same defect as a broken link:
	// it looks like a constraint and it enforces nothing.
	reference := regexp.MustCompile(`\bIR-\d{3}\b`)
	for _, dep := range taskDependencies(tasks, plan) {
		for _, id := range reference.FindAllString(dep.text, -1) {
			if _, ok := taskIDs[id]; !ok {
				findings = append(findings, finding{
					dep.doc, dep.line,
					fmt.Sprintf("dependency on %s, which has no row in %s", id, tasksDoc),
				})
			}
		}
	}
	return findings, len(taskIDs)
}

// tableTaskIDs returns the task ID in the first column of every table row, mapped to its
// line, plus a finding for any ID that appears in that position twice. Two rows for one
// task are two statuses for one task, and which one a reader believes is arbitrary.
func tableTaskIDs(d *doc) (map[string]int, []finding) {
	cellID := regexp.MustCompile(`^\*{0,2}(IR-\d{3})\*{0,2}$`)

	ids := make(map[string]int)
	var findings []finding
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		cells := tableCells(line)
		if len(cells) == 0 {
			continue
		}
		m := cellID.FindStringSubmatch(cells[colID])
		if m == nil {
			continue
		}
		if first, duplicate := ids[m[1]]; duplicate {
			findings = append(findings, finding{
				d.path, i + 1,
				fmt.Sprintf("%s already has a row at line %d", m[1], first),
			})
			continue
		}
		ids[m[1]] = i + 1
	}
	return ids, findings
}

// planTaskIDs returns every task the plan describes. A task is described either by a
// `### IR-###` heading or by a row in the coarse Phase 11-15 table: both forms are valid by
// decision D-03, and rejecting the table form would push whoever saw the failure into
// inventing granular entries the project has deliberately not written yet. A reserved range
// such as IR-121-129 names no single task and is not an entry.
func planTaskIDs(d *doc) (map[string]int, []finding) {
	headingID := regexp.MustCompile(`^#{2,3}\s+(IR-\d{3})\b`)

	ids, findings := tableTaskIDs(d)
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		m := headingID.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if first, duplicate := ids[m[1]]; duplicate {
			findings = append(findings, finding{
				d.path, i + 1,
				fmt.Sprintf("%s already has an entry at line %d", m[1], first),
			})
			continue
		}
		ids[m[1]] = i + 1
	}
	return ids, findings
}

// taskDependencies returns every declared dependency: the Dependencies column of the status
// table, and the Dependencies field of each plan entry.
func taskDependencies(tasks, plan *doc) []segment {
	segments := tableColumn(tasks, colDependencies)
	return append(segments, segmentsAfter(plan, dependenciesMarker)...)
}

// tableColumn returns one column of every task row in a status table.
func tableColumn(d *doc, column int) []segment {
	cellID := regexp.MustCompile(`^\*{0,2}IR-\d{3}\*{0,2}$`)

	var segments []segment
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		cells := tableCells(line)
		if len(cells) < columns || !cellID.MatchString(cells[colID]) {
			continue
		}
		segments = append(segments, segment{d.path, i + 1, cells[column]})
	}
	return segments
}

// segmentsAfter returns the text following each occurrence of marker, up to the next bold
// run or the end of the paragraph. Plan fields are bold runs inside a paragraph and wrap
// across lines, so a line-based read would silently miss half of a field - and a missed
// reference is a check that passes for the wrong reason.
func segmentsAfter(d *doc, marker string) []segment {
	var segments []segment
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		start := strings.Index(line, marker)
		if start < 0 {
			continue
		}
		var parts []string
		rest := line[start+len(marker):]
		for j := i + 1; ; j++ {
			if end := strings.Index(rest, "**"); end >= 0 {
				parts = append(parts, rest[:end])
				break
			}
			parts = append(parts, rest)
			if j >= len(d.lines) || d.inCode[j] {
				break
			}
			next := d.lines[j]
			if strings.TrimSpace(next) == "" || strings.HasPrefix(next, "#") {
				break
			}
			rest = next
		}
		segments = append(segments, segment{d.path, i + 1, strings.Join(parts, " ")})
	}
	return segments
}

// checkTestIDs checks that every test ID a task references exists in the test matrix. It
// reads the plan's Tests fields and the Verification column of the status table, which are
// the two places a task claims that a test covers it.
func (s *docSet) checkTestIDs() ([]finding, int) {
	matrix, missing := s.requiredDoc(matrixDoc)
	tasks, tasksMissing := s.requiredDoc(tasksDoc)
	plan, planMissing := s.requiredDoc(planDoc)
	missing = append(missing, tasksMissing...)
	missing = append(missing, planMissing...)
	if len(missing) > 0 {
		return missing, 0
	}

	defined, prefixes := matrixTestIDs(matrix)
	if len(defined) == 0 {
		return []finding{{matrix.path, 0, "no test IDs found: the matrix table format has changed"}}, 0
	}

	references := segmentsAfter(plan, testsMarker)
	references = append(references, tableColumn(tasks, colVerification)...)

	pattern := regexp.MustCompile(`\b([A-Z]{1,2})-(\d{2})(?:[–-](?:([A-Z]{1,2})-)?(\d{2}))?\b`)
	var findings []finding
	checked := 0
	for _, ref := range references {
		for _, m := range pattern.FindAllStringSubmatch(ref.text, -1) {
			// Only a prefix the matrix itself defines is a test ID. Other documents use
			// the same shape for other things - LS-15 is a load scenario, D-03 a
			// decision - and reporting those as missing tests would make the checker
			// something people learn to ignore.
			if !prefixes[m[1]] {
				continue
			}
			first, err := strconv.Atoi(m[2])
			if err != nil {
				return append(findings, finding{ref.doc, ref.line, "invalid test ID: " + m[0]}), checked
			}
			last := first
			if m[4] != "" {
				last, err = strconv.Atoi(m[4])
				if err != nil || (m[3] != "" && m[3] != m[1]) || last < first {
					findings = append(findings, finding{ref.doc, ref.line, "invalid test ID range: " + m[0]})
					continue
				}
			}
			for number := first; number <= last; number++ {
				id := fmt.Sprintf("%s-%02d", m[1], number)
				checked++
				if !defined[id] {
					findings = append(findings, finding{
						ref.doc, ref.line,
						fmt.Sprintf("test %s is referenced here and has no row in %s", id, matrixDoc),
					})
				}
			}
		}
	}
	return findings, checked
}

// matrixTestIDs returns the IDs the test matrix defines and the set of prefixes it uses.
func matrixTestIDs(d *doc) (defined, prefixes map[string]bool) {
	cellID := regexp.MustCompile(`^([A-Z]{1,2})-\d{2}$`)

	defined = make(map[string]bool)
	prefixes = make(map[string]bool)
	for i, line := range d.lines {
		if d.inCode[i] {
			continue
		}
		cells := tableCells(line)
		if len(cells) == 0 {
			continue
		}
		m := cellID.FindStringSubmatch(cells[colID])
		if m == nil {
			continue
		}
		defined[m[0]] = true
		prefixes[m[1]] = true
	}
	return defined, prefixes
}
