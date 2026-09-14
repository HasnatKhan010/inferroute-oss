// Command docscheck verifies that the documentation set is internally consistent.
//
// It checks the five kinds of drift that make a document untrustworthy and that a reader
// cannot reliably catch by hand (IR-004):
//
//  1. A relative link whose target file, directory, or heading anchor does not exist.
//  2. A task ID that appears twice, or that has a row in docs/TASKS.md and no entry in
//     docs/IMPLEMENTATION_PLAN.md — or the reverse.
//  3. A dependency naming a task ID that has no row in docs/TASKS.md.
//  4. A test ID referenced by a task that docs/testing/test-matrix.md does not define.
//  5. A repeated contract value that differs from docs/CONTRACTS.md, including ports,
//     environment and metric names, error codes, table names, and reliability defaults.
//
// External links are not fetched. The check must work offline, and a third party
// reorganizing their site is not a defect in this repository.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// The three documents whose IDs are cross-checked. They are named here rather than
// discovered because their roles are defined by the workflow, not by their location:
// TASKS.md is the only source of status, IMPLEMENTATION_PLAN.md the only source of scope.
const (
	tasksDoc  = "docs/TASKS.md"
	planDoc   = "docs/IMPLEMENTATION_PLAN.md"
	matrixDoc = "docs/testing/test-matrix.md"
)

// finding is one problem, reported the way a compiler reports one: file, line, and what is
// wrong. Line 0 means the finding is about the document as a whole.
type finding struct {
	doc  string
	line int
	msg  string
}

// counts is what the run examined, printed on success so that a passing check cannot be
// confused with a check that silently found nothing to look at.
type counts struct {
	docs      int
	links     int
	taskIDs   int
	testIDs   int
	contracts int
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "docscheck: %v\n", err)
		os.Exit(1)
	}
}

// run is everything main would otherwise do, so that the exit path is the only untested
// part of the program (CODING_STANDARDS §7, ADR-0008: cmd and tools are wiring only).
func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("docscheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root to check")

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	set, err := loadDocs(*root)
	if err != nil {
		return err
	}

	findings, seen := set.check()
	if err := report(stdout, findings, seen); err != nil {
		return err
	}
	if len(findings) > 0 {
		return fmt.Errorf("%d documentation problem(s)", len(findings))
	}
	return nil
}

// check runs every check and returns the findings in a stable order, because a checker
// whose output reorders between runs is unusable in a diff or a CI log.
func (s *docSet) check() ([]finding, counts) {
	seen := counts{docs: len(s.docs)}

	findings, links := s.checkLinks()
	seen.links = links

	taskFindings, taskIDs := s.checkTaskIDs()
	seen.taskIDs = taskIDs
	findings = append(findings, taskFindings...)

	testFindings, testIDs := s.checkTestIDs()
	seen.testIDs = testIDs
	findings = append(findings, testFindings...)

	contractFindings, contracts := s.checkContracts()
	seen.contracts = contracts
	findings = append(findings, contractFindings...)

	slices.SortStableFunc(findings, func(a, b finding) int {
		if a.doc != b.doc {
			return strings.Compare(a.doc, b.doc)
		}
		if a.line != b.line {
			return a.line - b.line
		}
		return strings.Compare(a.msg, b.msg)
	})
	return findings, seen
}

// report writes the findings and one summary line. It builds the whole report first and
// writes once, so a partially written report cannot be mistaken for a complete one.
func report(stdout io.Writer, findings []finding, seen counts) error {
	lines := make([]string, 0, len(findings)+1)
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("%s:%d: %s", f.doc, f.line, f.msg))
	}

	outcome := "no problems"
	if len(findings) > 0 {
		outcome = fmt.Sprintf("%d problem(s)", len(findings))
	}
	lines = append(lines, fmt.Sprintf("docscheck: %d documents, %d relative links, %d task IDs, %d test ID references, %d contract references — %s",
		seen.docs, seen.links, seen.taskIDs, seen.testIDs, seen.contracts, outcome))

	if _, err := io.WriteString(stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
