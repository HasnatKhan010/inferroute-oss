// Command covercheck enforces the statement coverage floors in TESTING_STRATEGY (IR-021).
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

type coverage struct {
	statements int64
	covered    int64
}

func main() {
	if err := check(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "covercheck: %v\n", err)
		os.Exit(1)
	}
}

func check(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	if !scanner.Scan() || (scanner.Text() != "mode: atomic" && scanner.Text() != "mode: count" && scanner.Text() != "mode: set") {
		return fmt.Errorf("missing or invalid coverage mode")
	}
	packages := make(map[string]coverage)
	var total coverage
	for line := 2; scanner.Scan(); line++ {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 3 || !strings.Contains(fields[0], ":") {
			return fmt.Errorf("line %d: malformed coverage block", line)
		}
		statements, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || statements < 0 {
			return fmt.Errorf("line %d: invalid statement count", line)
		}
		hits, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || hits < 0 {
			return fmt.Errorf("line %d: invalid execution count", line)
		}
		pkg := path.Dir(fields[0][:strings.LastIndex(fields[0], ":")])
		c := packages[pkg]
		c.statements += statements
		total.statements += statements
		if hits > 0 {
			c.covered += statements
			total.covered += statements
		}
		packages[pkg] = c
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read profile: %w", err)
	}
	if total.statements == 0 {
		return fmt.Errorf("profile contains no statements")
	}
	var names []string
	for name := range packages {
		names = append(names, name)
	}
	slices.Sort(names)
	var failures []string
	for _, name := range names {
		if criticalPackage(name) {
			c := packages[name]
			if c.covered*100 < c.statements*90 {
				failures = append(failures, name+" is below 90%")
			}
		}
	}
	if total.covered*100 < total.statements*80 {
		failures = append(failures, "overall coverage is below 80%")
	}
	if _, err := fmt.Fprintf(out, "coverage: %d/%d statements (%.2f%%)\n", total.covered, total.statements, 100*float64(total.covered)/float64(total.statements)); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	if len(failures) > 0 {
		return fmt.Errorf("%s", strings.Join(failures, "; "))
	}
	return nil
}

func criticalPackage(name string) bool {
	for _, pkg := range []string{"router", "reliability", "provider", "auth", "usage"} {
		prefix := "inferroute/internal/" + pkg
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			return true
		}
	}
	return false
}
