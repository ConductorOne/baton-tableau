package tableaumock

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const behaviorFile = "BEHAVIOR.md"

var (
	behaviorIDPattern = regexp.MustCompile(`^B-[A-Z]+-\d{3}$`)
	fixturePattern    = regexp.MustCompile("`(testdata/[^`]+)`")
	testNamePattern   = regexp.MustCompile("`(Test[A-Za-z0-9_]+)`")
	testFuncPattern   = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)
	validStatuses     = map[string]bool{
		"verified-live":      true,
		"documented":         true,
		"assumed":            true,
		"connector-expected": true,
	}
)

type behaviorRow struct {
	id       string
	status   string
	evidence string
	test     string
}

func tableCells(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	cells := strings.Split(trimmed, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func parseBehaviorFile(t *testing.T) ([]behaviorRow, map[string]string) {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("."), behaviorFile)
	require.NoError(t, err)
	var rows []behaviorRow
	routes := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := tableCells(line)
		switch {
		case behaviorIDPattern.MatchString(cells[0]):
			require.Len(t, cells, 5, line)
			rows = append(rows, behaviorRow{id: cells[0], status: cells[2], evidence: cells[3], test: cells[4]})
		case strings.HasPrefix(cells[0], "`") && len(cells) == 2:
			routes[strings.Trim(cells[0], "`")] = cells[1]
		}
	}
	return rows, routes
}

func packageTestNames(t *testing.T) map[string]bool {
	t.Helper()
	fsys := os.DirFS(".")
	entries, err := fs.ReadDir(fsys, ".")
	require.NoError(t, err)
	names := map[string]bool{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := fs.ReadFile(fsys, entry.Name())
		require.NoError(t, err)
		for _, match := range testFuncPattern.FindAllStringSubmatch(string(data), -1) {
			names[match[1]] = true
		}
	}
	return names
}

func TestBehaviorLedgerRows(t *testing.T) {
	t.Parallel()
	rows, _ := parseBehaviorFile(t)
	require.NotEmpty(t, rows)
	fsys := os.DirFS(".")
	tests := packageTestNames(t)
	seen := map[string]bool{}
	for _, row := range rows {
		require.False(t, seen[row.id], "duplicate id %s", row.id)
		seen[row.id] = true
		require.True(t, validStatuses[row.status], "%s has status %q", row.id, row.status)

		fixtures := fixturePattern.FindAllStringSubmatch(row.evidence, -1)
		if row.status == "verified-live" {
			require.NotEmpty(t, row.evidence, row.id)
			require.NotEmpty(t, fixtures, "%s is verified-live without a fixture", row.id)
		}
		for _, match := range fixtures {
			_, err := fs.Stat(fsys, match[1])
			require.NoError(t, err, "%s cites a missing fixture", row.id)
		}

		if row.test == "-" {
			continue
		}
		names := testNamePattern.FindAllStringSubmatch(row.test, -1)
		require.NotEmpty(t, names, "%s has no test name", row.id)
		for _, match := range names {
			require.True(t, tests[match[1]], "%s cites unknown test %s", row.id, match[1])
		}
	}
}

func TestBehaviorLedgerCoversRoutes(t *testing.T) {
	t.Parallel()
	rows, documented := parseBehaviorFile(t)
	ids := map[string]bool{}
	for _, row := range rows {
		ids[row.id] = true
	}
	for _, route := range defaultRoutes() {
		key := route.Method + " " + route.Pattern
		cited, ok := documented[key]
		require.True(t, ok, "route %s is missing from %s", key, behaviorFile)
		for _, id := range strings.Split(cited, ",") {
			require.True(t, ids[strings.TrimSpace(id)], "route %s cites unknown row %s", key, id)
		}
	}
}
