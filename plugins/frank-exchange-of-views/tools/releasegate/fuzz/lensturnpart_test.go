package fuzz

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE LENS-TURN ORACLE AGREES WITH THE PLAN ON A GAP ABOUT THE QUESTION, over the record the binary writes:
// after blue's `question cover` or `question split`, naming the gap or naming none, the next plan engages
// the gap's raiser exactly where the question changed or the act names the gap, and the oracle passes that
// plan. A plan engaging the raiser after a coverage restated word for word, naming none, fails it.
func TestTheLensTurnOracleAgreesWithThePlanOnAQuestionGap(t *testing.T) {
	const lens, blue, first = "red-lens-logic", "blue-respond", "fuzz: what in the report answers the part"
	for _, c := range []struct {
		name          string
		whole, split  bool
		as, reason    string // the coverage blue records, where it does not split
		answers, turn bool
	}{
		{"a part, covered naming the gap", false, false, "not_obtained", "fuzz: nothing answers it", true, true},
		{"a part, the same coverage naming the gap", false, false, "covered", first, true, true},
		{"a part, another coverage naming none", false, false, "not_obtained", first, false, true},
		{"a part, the same coverage for another reason, naming none", false, false, "covered", "fuzz: another reason", false, true},
		{"a part, the same coverage naming none", false, false, "covered", first, false, false},
		{"a part, another split out naming none", false, true, "", "", false, false},
		{"the question, a part split out naming the gap", true, true, "", "", true, true},
		{"the question, a part split out naming none", true, true, "", "", false, true},
		{"the question, its part covered again naming none", true, false, "not_obtained", first, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := stagedRunner(t)
			r.forceVerified = true // a forced run leaves no drawn sitting open
			if err := r.stagePart(lanePartText("blue-lane-1")); err != nil {
				t.Fatalf("record the lane's part: %v", err)
			}
			plan := func() map[string]any {
				r.dispatchSits("chair", "red-chair")
				p := r.dispatchNext("red-chair")
				r.dispatchReturns("red-chair", false)
				return p
			}
			cover := func(id, as, reason, answers string) {
				d := r.do("question cover", blue).set("--id", id).set("--as", as).set("--reason", reason)
				if answers != "" {
					d = d.set("--answers", answers)
				}
				d.admit()
			}
			plan()
			r.dispatchSits("blue", blue)
			r.do("question split", blue).set("--text", "whether the trend holds").admit()
			part := r.someQuestionPart()
			cover(part, "covered", first, "")
			r.dispatchReturns(blue, false)
			plan()
			r.dispatchSits("lens", lens)
			r.auditRead(lens)
			args := []string{"--json", "--seat-id", lens, "mint", "--class", coverageMisstatedClass, "--about-kind", "question"}
			if !c.whole {
				args = append(args, "--about", part)
			}
			gap := gapIDOf(r.mustExec(t, append(args, "--check-kind", "document", "--check", "acc", "--problem", "the part is answered nowhere",
				"--fix", "Answer it.", "--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason")...))
			r.dispatchReturns(lens, false)
			before := plan()
			if engages(before, lens, gap) || !engages(before, blue, gap) {
				t.Fatalf("before blue's act the plan engages %s %t, %s %t", lens, engages(before, lens, gap), blue, engages(before, blue, gap))
			}
			r.tallyLensTurns(before)
			r.dispatchSits("blue", blue)
			answers := ""
			if c.answers {
				answers = gap
			}
			if c.split {
				d := r.do("question split", blue).set("--text", "whether the trend outlasts the sample")
				if answers != "" {
					d = d.set("--answers", answers)
				}
				d.admit()
			} else {
				cover(part, c.as, c.reason, answers)
			}
			r.dispatchReturns(blue, false)
			after := plan()
			if got := engages(after, lens, gap); got != c.turn {
				t.Errorf("the plan engages %s on %s: %t, want %t", lens, gap, got, c.turn)
			}
			r.tallyLensTurns(after)
			if r.actErr != "" {
				t.Fatalf("the oracle refuses the plan: %s", r.actErr)
			}
			if !c.turn {
				r.tallyLensTurns(map[string]any{"parties": []any{map[string]any{"seat_id": lens, "gap_ids": []any{gap}}}})
				if r.actErr == "" {
					t.Errorf("a plan engaging %s on %s, whose turn has not come, passes the oracle", lens, gap)
				}
			}
		})
	}
}

// engages is whether plan engages seat on gap.
func engages(plan map[string]any, seat, gap string) bool {
	parties, _ := plan["parties"].([]any)
	return slices.ContainsFunc(parties, func(p any) bool {
		m, _ := p.(map[string]any)
		ids, _ := m["gap_ids"].([]any)
		return m["seat_id"] == seat && slices.Contains(ids, any(gap))
	})
}

// THE ORACLE READS A QUESTION PART OFF THE STREAM AS THE FOLD DOES (record.fateActsOf): per arm, its act or
// its change, in the right list, and nothing where the question did not move or the seat is not blue.
func TestTheLensTurnOracleReadsQuestionParts(t *testing.T) {
	const lens, blue = "red-lens-logic", "blue-respond"
	mint := func(gap, part string) *record.Event {
		return recordtest.At(t, lens, "", &recordpb.Mint{GapId: proto.String(gap), AboutKind: recordpb.AboutKind_ABOUT_KIND_QUESTION.Enum(), AboutRef: proto.String(part)})
	}
	part := func(seat, id, supersedes string, as recordpb.PartCoverage, reason, answers string) *record.Event {
		return recordtest.At(t, seat, "", &recordpb.QuestionPart{PartId: proto.String(id), SupersedesCoverage: proto.String(supersedes),
			Coverage: as.Enum(), Reason: proto.String(reason), Answers: proto.String(answers)})
	}
	const covered, missing = recordpb.PartCoverage_PART_COVERAGE_COVERED, recordpb.PartCoverage_PART_COVERAGE_NOT_OBTAINED
	evs := []*record.Event{
		mint("G1", "S1"), mint("G2", "S1"), mint("G3", ""), mint("G4", "S2"),
		part(blue, "S1", "open", covered, "a", ""),                               // 4 its first coverage
		part(blue, "S1", "covered", covered, "a", ""),                            // 5 restated
		part(blue, "S1", "covered", covered, "b", ""),                            // 6 another reason
		part(blue, "S1", "covered", missing, "b", "G1"),                          // 7 another word, naming G1
		part(blue, "S1", "not_obtained", missing, "b", "G1"),                     // 8 restated, naming G1
		part("frontier", "S3", "", missing, "", ""),                              // 9 split, naming none
		part(blue, "S4", "", missing, "", "G3"),                                  // 10 split, naming G3
		part("red-lens-logic", "S2", "open", covered, "a", ""),                   // 11 no seat of blue's
		part(blue, "S2", "covered", covered, "a", ""),                            // 12 blue's first coverage of it
		recordtest.At(t, lens, "", &recordpb.Amend{GapId: proto.String("G1")}),   // 13
		recordtest.At(t, lens, "", &recordpb.Regrade{GapId: proto.String("G1")}), // 14
	}
	acts, changes, _ := actsOnGaps(evs, nil)
	type at struct {
		seat string
		at   int
	}
	for gap, want := range map[string][2][]at{
		"G1": {{{blue, 7}, {blue, 8}, {lens, 13}, {lens, 14}}, {{blue, 4}, {blue, 6}}},
		"G2": {nil, {{blue, 4}, {blue, 6}, {blue, 7}}},
		"G3": {{{blue, 10}}, {{"frontier", 9}}},
		"G4": {nil, {{blue, 12}}},
	} {
		for k, list := range []gapActs{acts, changes} {
			var got []at
			for _, a := range list[gap] {
				got = append(got, at{a.seat, a.at})
			}
			if !slices.Equal(got, want[k]) {
				t.Errorf("%s's %s read %v, want %v", gap, []string{"acts", "changes"}[k], got, want[k])
			}
		}
	}
}

// A LENS'S OWN AMEND AND REGRADE AFTER BLUE'S ANSWER ARE NOT BLUE'S ANSWER (§III.B3: the turn is the
// author's): seed 29's gap, about the question, its raiser's amend and regrade on it and blue's `question
// cover --answers`, in every order of the three. The plan engages the raiser exactly where blue's act is the
// last of them, and the oracle fails one that engages it anywhere else.
func TestALensThatMovedItsQuestionGapLastIsNotEngagedOnIt(t *testing.T) {
	const lens, blue = "red-lens-logic", "blue-respond"
	for _, order := range [][]string{
		{"amend", "regrade", "cover"}, {"amend", "cover", "regrade"}, {"cover", "amend", "regrade"},
		{"amend", "regrade"}, {"cover", "amend"}, {"cover", "regrade"}, {"cover", "amend", "cover"},
	} {
		t.Run(strings.Join(order, " "), func(t *testing.T) {
			r := stagedRunner(t)
			r.forceVerified = true // a forced run leaves no drawn sitting open
			if err := r.stagePart(lanePartText("blue-lane-1")); err != nil {
				t.Fatalf("record the lane's part: %v", err)
			}
			plan := func() map[string]any {
				r.dispatchSits("chair", "red-chair")
				p := r.dispatchNext("red-chair")
				r.dispatchReturns("red-chair", false)
				return p
			}
			plan()
			r.dispatchSits("blue", blue)
			r.do("question split", blue).set("--text", "whether the trend holds").admit()
			part := r.someQuestionPart()
			r.do("question cover", blue).set("--id", part).set("--as", "covered").set("--reason", "fuzz: what answers it").admit()
			plan()
			r.dispatchSits("lens", lens)
			r.auditRead(lens)
			gap := gapIDOf(r.mustExec(t, "--json", "--seat-id", lens, "mint", "--class", coverageMisstatedClass, "--about-kind", "question", "--about", part,
				"--check-kind", "document", "--check", "acc", "--problem", "the part is answered nowhere", "--fix", "Answer it.",
				"--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"))
			plan()
			for i, act := range order {
				switch act {
				case "cover":
					r.dispatchSits("blue", blue)
					r.do("question cover", blue).set("--id", part).set("--as", "not_obtained").
						set("--reason", fmt.Sprintf("fuzz: blue's answer %d", i)).set("--answers", gap).admit()
				case "amend":
					r.dispatchSits("lens", lens)
					r.admitFresh(gap, "amend", "--seat-id", lens, "--id", gap, "--acceptance-check", fmt.Sprintf("the check, restated %d", i), "--reason", "fuzz: restated")
				case "regrade":
					r.dispatchSits("lens", lens)
					r.admitFresh(gap, "regrade", "--seat-id", lens, "--id", gap, "--impact", "certain", "--reason", "fuzz: regraded")
				}
			}
			after := plan()
			want := order[len(order)-1] == "cover"
			if got := engages(after, lens, gap); got != want {
				t.Errorf("the plan engages %s on %s: %t, want %t", lens, gap, got, want)
			}
			r.tallyLensTurns(after)
			if r.actErr != "" {
				t.Fatalf("the drive, or the oracle over the plan: %s", r.actErr)
			}
			if !want {
				r.tallyLensTurns(map[string]any{"parties": []any{map[string]any{"seat_id": lens, "gap_ids": []any{gap}}}})
				if r.actErr == "" {
					t.Errorf("a plan engaging %s on %s, whose turn has not come, passes the oracle", lens, gap)
				}
			}
		})
	}
}

// A RAISER WHOSE TURN HAS COME IS OWED ITS ENGAGEMENT ONLY ON A GAP NOTHING HOLDS: over a plan that engages
// nobody, the oracle faults a material open gap blue has answered, and passes the same gap below material,
// under its author's proposal, closed and then reworded, and locked by a docketed gap about it.
func TestAPlanThatLeavesARaisersTurnUnreadiedIsADefect(t *testing.T) {
	const blue = "blue-respond"
	nobody := map[string]any{"parties": []any{}}
	answers := func(r *runner, gap, old, text string) {
		r.dispatchSits("blue", blue)
		d := r.do("edit", blue).set("--quote", old).set("--new", text).set("--reason", "fuzz: blue's edit")
		if gap != "" {
			d = d.set("--answers", gap)
		}
		d.admit()
	}
	closes := func(r *runner, lens, gap string) {
		r.admitFresh(gap, "close", "--seat-id", lens, "--id", gap, "--as", "not_a_defect", "--reason", "fuzz: closed",
			"--verified-by", lens, "--verified-with", "fuzz", "--verified-against", "rec")
	}
	for _, c := range []struct {
		name  string
		set   func(t *testing.T, r *runner, lens, gap string)
		fault bool
	}{
		{"answered", func(t *testing.T, r *runner, lens, gap string) {
			answers(r, gap, "fuzz sentence", "fuzz statement")
		}, true},
		{"not answered", func(t *testing.T, r *runner, lens, gap string) {}, false},
		{"below material", func(t *testing.T, r *runner, lens, gap string) {
			r.dispatchSits("lens", lens)
			low := gapIDOf(r.mustExec(t, "--json", "--seat-id", lens, "mint", "--quote", "A § fuzz sentence to anchor findings.",
				"--class", "spec_underspecification", "--check-kind", "document", "--check", "acc", "--problem", "fuzz problem two", "--fix", dirIgnore,
				"--severity", "low", "--impact", "low", "--likelihood", "low", "--reason", "fuzz reason"))
			r.noteMint(lens, low)
			closes(r, lens, gap)
			answers(r, low, "fuzz sentence", "fuzz statement")
		}, false},
		{"under its author's proposal", func(t *testing.T, r *runner, lens, gap string) {
			answers(r, gap, "fuzz sentence", "fuzz statement")
			r.admitFresh(gap, proposeCloseArgs(blue, gap, "not_a_defect", "fuzz: proposed")...)
			if len(r.standingProposals(gap)) != 1 {
				t.Fatalf("no proposal stands on %s", gap)
			}
		}, false},
		{"closed, then reworded", func(t *testing.T, r *runner, lens, gap string) {
			r.dispatchSits("lens", lens)
			closes(r, lens, gap)
			answers(r, "", "fuzz sentence", "fuzz statement")
		}, false},
		{"locked by a docketed gap about it", func(t *testing.T, r *runner, lens, gap string) {
			docketedGapOnGap(t, r, lens, gap)
			answers(r, gap, "fuzz sentence", "fuzz statement")
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, lens, gap := proposalRun(t, dirIgnore)
			c.set(t, r, lens, gap)
			if r.actErr != "" {
				t.Fatalf("the drive: %s", r.actErr)
			}
			r.tallyLensTurns(nobody)
			if got := strings.Contains(r.actErr, "engages nobody to re-audit "); got != c.fault {
				t.Errorf("a plan engaging nobody on %s is faulted %t, want %t: %q", gap, got, c.fault, r.actErr)
			}
		})
	}
}
