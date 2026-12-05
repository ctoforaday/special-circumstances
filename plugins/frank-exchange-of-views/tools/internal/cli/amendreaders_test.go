package cli

import (
	"strings"
	"testing"
)

// T-B53: THE BOARD AND THE WORK LIST STATE THE CURRENT PRESCRIPTION, and none the mint's.
func TestTheBoardAndTheWorkListStateTheAmendedPrescription(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS, "--new", "Costs rose by the minted prescription")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := amendGap(t, runDir, lensSeat, gap, "--fix-new", acceptN, "--reason", "a narrower prescription"); err != nil {
		t.Fatalf("the amend: %v\n%s", err, out)
	}
	for name, args := range map[string][]string{
		"show board": {"show", "board", "--run", runDir, "--seat-id", lensSeat, "--json"},
		"show work":  {"show", "work", "--run", runDir, "--seat-id", blueSeat, "--json"},
	} {
		out, err := runAt(t, args...)
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if !strings.Contains(out, acceptN) || strings.Contains(out, "the minted prescription") {
			t.Errorf("%s does not state the amended prescription alone:\n%.3000s", name, out)
		}
	}
}

// T-B53: THE BUNCHED-ANCHORS REFUSAL NAMES A GAP BY ITS CURRENT PROBLEM.
func TestTheBunchedRunRefusalNamesTheAmendedProblem(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS+".", "--problem", "the minted problem words")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := amendGap(t, runDir, lensSeat, gap, "--problem", "the amended problem words", "--reason", "narrower"); err != nil {
		t.Fatalf("the amend: %v\n%s", err, out)
	}
	if _, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".",
		"--url", "https://costs/1", "--title", "Quarterly cost tables", "--reason", "table two gives the rise"); err != nil {
		t.Fatal(err)
	}
	report := readReport(t, runDir)
	i := strings.Index(report, acceptS)
	end := i + len(acceptS)
	for strings.HasPrefix(report[end:], "<!--") {
		end += strings.Index(report[end:], "-->") + len("-->")
	}
	run := report[i+len(acceptS) : end]
	err = acceptEdit(t, runDir, "E", gap, "--quote", acceptS+run+".", "--new", "Costs rose in the first quarter. The rise was sharp"+run+".")
	if err == nil || !strings.Contains(err.Error(), "the amended problem words") || strings.Contains(err.Error(), "the minted problem words") {
		t.Errorf("the refusal does not name the gap by its current problem alone: %v", err)
	}
}
