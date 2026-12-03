package record

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// workStatesOfFamilyT derives WorkGapState rows from a hand-built family fixture, reading
// exactly what the retired board-shaped path read — so the sitting/affordance tests keep their
// synthetic fixtures while the production path reads the record.
func workStatesOfFamilyT(f Family) []WorkGapState {
	var out []WorkGapState
	for _, g := range f.Gaps {
		if g == nil {
			continue
		}
		w := WorkGapState{
			ID: g.ID, Open: g.Open, ClosedByBench: g.ClosedByBench, Material: g.Material,
			Severity: gradeVal(g.Severity), Likelihood: gradeVal(g.Likelihood),
			Impact: gradeVal(g.Impact), Cx: gradeVal(g.ComplexityCost),
		}
		if g.Mint != nil {
			w.Class, w.Location, w.Problem = recordpb.Word(g.Mint.GetClass()), g.Mint.GetLocation(), g.Mint.GetProblem()
			if g.Mint.CheckKind != nil {
				w.CheckKind = recordpb.Word(g.Mint.GetCheckKind())
			}
			w.AwaitingEvidence = g.Open && g.AnswerKind() != "" && !evidenceNamesT(f.Events, g.ID)
			w.FoundBy, w.Supersedes = g.Mint.GetFoundBy(), g.Mint.GetSupersedes()
		}
		if !g.Open {
			w.Fate = g.ClosureReason()
		}
		out = append(out, w)
	}
	return out
}

// sittingOfRunT is the production sitting read, for tests that hold a real run.
func sittingOfRunT(t *testing.T, run Run, role, seatID string) SittingJSON {
	t.Helper()
	w, err := WorkOfSeat(run, role, seatID)
	if err != nil {
		t.Fatal(err)
	}
	return w.Sitting
}

// workGapStatesT is the work list's gap states, read off one snapshot as the work list reads them.
func workGapStatesT(t *testing.T, run Run) []WorkGapState {
	t.Helper()
	r, err := workView(run, "", "")
	if err != nil {
		t.Fatal(err)
	}
	gaps, err := workGapStatesOf(run, r)
	if err != nil {
		t.Fatal(err)
	}
	return gaps
}

// mustWorkJSONT is WorkJSONOfRun or a fatal.
func mustWorkJSONT(t *testing.T, run Run) WorkJSON {
	t.Helper()
	w, err := WorkJSONOfRun(run)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// evidenceNamesT is the board-side answer join for the synthetic fixtures: an evidence anchor placed
// as the gap's answer. The fixtures retire nothing and re-check nothing, so the demand's other arms
// never meet a gap here.
func evidenceNamesT(evs []*Event, gapID string) bool {
	if gapID == "" {
		return false
	}
	for _, e := range evs {
		if p, ok := recordpb.BodyAs[*recordpb.Computation](e); ok && p.GetAnswers() == gapID {
			return true
		}
		if p, ok := recordpb.BodyAs[*recordpb.Cite](e); ok && p.GetAnswers() == gapID {
			return true
		}
	}
	return false
}

// mustBoardJSONT is BoardJSONOfRun or a fatal.
func mustBoardJSONT(t *testing.T, run Run) BoardJSON {
	t.Helper()
	bj, err := BoardJSONOfRun(run)
	if err != nil {
		t.Fatal(err)
	}
	return bj
}
