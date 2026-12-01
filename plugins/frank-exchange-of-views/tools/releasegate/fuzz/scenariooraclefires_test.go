package fuzz

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE SCENARIO ORACLE FIRES ON EACH DEFECT PLANTED FOR IT, and each clause that excuses a gap is the only
// thing that excuses one. Per arm: a row whose record holds the defect and fires, and per exemption a row
// that differs from it by that exemption's fact alone and does not. An exemption forced true silences the
// arm's firing row; one forced false fires on its own row; an arm that cannot fire fails its firing row.
func TestTheScenarioOracleFiresOnEachPlantedDefect(t *testing.T) {
	const g, anchorID, blue, lens = "G-00000001", "C-00000001", "blue-respond", "red-lens-evidence"
	at := func(seat string, body proto.Message) *record.Event { return recordtest.At(t, seat, "", body) }
	edit := func(seat, answers string) *record.Event {
		return at(seat, &recordpb.BlueEdit{Answers: proto.String(answers), Old: proto.String("a"), New: proto.String("b")})
	}
	fate := func(answers string) *record.Event {
		return at(blue, &recordpb.Inquiry{InquiryId: proto.String("Q-00000001"), Answers: proto.String(answers)})
	}
	split := func(answers string) *record.Event {
		return at(blue, &recordpb.QuestionPart{PartId: proto.String("S-00000001"), Answers: proto.String(answers)})
	}
	compute := func(answers string) *record.Event {
		return at(blue, &recordpb.Computation{ComputationId: proto.String("K-00000001"), Answers: proto.String(answers)})
	}
	retire := func(a string) *record.Event {
		return at(blue, &recordpb.Retire{Anchors: []string{a}})
	}
	cut := func(a string) *record.Event {
		return at(blue, &recordpb.BlueEdit{Old: proto.String("a"), New: proto.String(""), RemovedAnchors: []string{a}})
	}
	proposed := func(gap string) *record.Event {
		return at(blue, &recordpb.Motion{MotionId: proto.String("M-1"), Act: &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: proto.String(gap)}}})
	}
	taken := at(lens, &recordpb.Close{GapId: proto.String(g), Accepts: proto.String("M-1")})

	const apply, compArm, graded, done = "has no blue_edit answering it", "has no computation answering it", "has no dispute event", "is still OPEN after red sat"
	type row struct {
		name, fix string
		evs       []*record.Event
		// set puts the gap, and what the drive noted of it, in the state the row plants.
		set   func(r *runner, gap *record.Gap)
		fires string // what the fault says, "" for none
	}
	closedByRed := func(_ *runner, gap *record.Gap) {
		gap.Open, gap.HasClosed, gap.Closure = false, true, &recordpb.Close{GapId: proto.String(g)}
	}
	evaluated := func(r *runner, _ *record.Gap) { r.evaluated.add(g) }
	both := func(fs ...func(*runner, *record.Gap)) func(*runner, *record.Gap) {
		return func(r *runner, gap *record.Gap) {
			for _, f := range fs {
				f(r, gap)
			}
		}
	}
	aboutAnchor := func(_ *runner, gap *record.Gap) {
		gap.Mint.AboutKind, gap.Mint.AboutRef = recordpb.AboutKind_ABOUT_KIND_ANCHOR.Enum(), proto.String(anchorID)
	}
	rows := []row{
		{"IGNORE: blue answered it", dirIgnore, []*record.Event{edit(blue, g)}, nil, "was answered by a blue_edit of blue-respond"},
		{"IGNORE: the bench's ruling applied the raiser's text", dirIgnore, []*record.Event{edit("judge", g)}, nil, ""},
		{"IGNORE: blue answered another gap", dirIgnore, []*record.Event{edit(blue, "G-00000002")}, nil, ""},

		{"DISPUTE: no proposal", dirDisputeWon, nil, nil, graded},
		{"DISPUTE LOST: no proposal", dirDisputeLost, nil, nil, graded},
		{"DISPUTE: no proposal, its filing refused for no reason the record owes", dirDisputeWon, nil,
			func(r *runner, _ *record.Gap) { r.disputeRefusals = map[string]string{g: "malformed"} }, "this is what it said:\n  malformed"},
		{"DISPUTE: a proposal of another gap's", dirDisputeWon, []*record.Event{proposed("G-00000002")}, nil, graded},
		{"DISPUTE: proposed", dirDisputeWon, []*record.Event{proposed(g)}, nil, ""},
		{"DISPUTE: held by the exchange gate", dirDisputeWon, nil,
			func(r *runner, _ *record.Gap) {
				r.disputeRefusals = map[string]string{g: "a proposal on a gap is admitted once it has had one exchange"}
			}, ""},

		{"COMPUTE: no computation", dirCompute, nil, nil, compArm},
		{"COMPUTE DRIFTS: no computation", dirComputeDrifts, nil, nil, compArm},
		{"COMPUTE: a computation answering another gap", dirCompute, []*record.Event{compute("G-00000002")}, nil, compArm},
		{"COMPUTE: a computation answering none", dirCompute, []*record.Event{compute("")}, nil, compArm},
		{"COMPUTE: computed, open", dirCompute, []*record.Event{compute(g)}, evaluated, ""},
		{"COMPUTE: closed by red unreproduced", dirCompute, []*record.Event{compute(g)}, both(evaluated, closedByRed), "was CLOSED without its computation reproducing"},
		{"COMPUTE: closed by red, reproduced", dirCompute, []*record.Event{compute(g)},
			both(evaluated, closedByRed, func(r *runner, _ *record.Gap) { r.reproduced.add(g) }), ""},
		{"COMPUTE: closed by red with red never sat on it", dirCompute, []*record.Event{compute(g)}, closedByRed, ""},
		{"COMPUTE: closed by the bench alone", dirCompute, []*record.Event{compute(g)},
			both(evaluated, func(_ *runner, gap *record.Gap) { gap.Open, gap.HasClosed, gap.ClosedByBench = false, true, true }), ""},
		{"COMPUTE: closed by red, then ruled closed by the bench", dirCompute, []*record.Event{compute(g)},
			both(evaluated, closedByRed, func(_ *runner, gap *record.Gap) { gap.ClosedByBench = true }), "was CLOSED without its computation reproducing"},

		{"APPLY: nothing answers it", dirApply, nil, nil, apply},
		{"APPLY: nothing answers it, and why", dirApply, nil, func(r *runner, _ *record.Gap) { r.unanswered = map[string]string{g: "no such span"} }, "(blue's last attempt: no such span)"},
		{"APPLY: an edit answering another gap", dirApply, []*record.Event{edit(blue, "G-00000002")}, nil, apply},
		{"APPLY: an edit answering none", dirApply, []*record.Event{edit(blue, "")}, nil, apply},
		{"APPLY: edited", dirApply, []*record.Event{edit(blue, g)}, nil, ""},
		{"APPLY: a fate naming it", dirApply, []*record.Event{fate(g)}, nil, ""},
		{"APPLY: a fate naming another", dirApply, []*record.Event{fate("G-00000002")}, nil, apply},
		{"APPLY: a question part naming it", dirApply, []*record.Event{split(g)}, nil, ""},
		{"APPLY: its marker retired", dirApply, []*record.Event{retire(g)}, nil, ""},
		{"APPLY: its marker cut with its sentence", dirApply, []*record.Event{cut(g)}, nil, ""},
		{"APPLY: the anchor it is about retired", dirApply, []*record.Event{retire(anchorID)}, aboutAnchor, ""},
		{"APPLY: the anchor it is about cut with its sentence", dirApply, []*record.Event{cut(anchorID)}, aboutAnchor, ""},
		{"APPLY: about an anchor that stands", dirApply, []*record.Event{retire("C-00000002")}, aboutAnchor, apply},
		{"APPLY: an anchor retired that it names and is not about", dirApply, []*record.Event{retire(anchorID)},
			func(_ *runner, gap *record.Gap) {
				gap.Mint.AboutKind, gap.Mint.AboutRef = recordpb.AboutKind_ABOUT_KIND_SECTION.Enum(), proto.String(anchorID)
			}, apply},
		{"APPLY: the bench closed it", dirApply, nil, func(_ *runner, gap *record.Gap) { gap.Open, gap.HasClosed, gap.ClosedByBench = false, true, true }, ""},
		{"APPLY: red closed it, no bench", dirApply, nil, closedByRed, apply},
		{"APPLY: marked the bench's close, never closed", dirApply, nil, func(_ *runner, gap *record.Gap) { gap.ClosedByBench = true }, apply},
		{"APPLY: the freeze held blue's edit", dirApply, nil, func(r *runner, _ *record.Gap) { r.unanswered = map[string]string{g: "the span holds until its ruling"} }, ""},
		{"APPLY: its raiser took blue's proposed close", dirApply, []*record.Event{taken}, closedByRed, ""},
		{"APPLY: a close taking a proposal, and it stands open", dirApply, []*record.Event{taken}, nil, apply},

		{"the terminal fate: an APPLY gap red sat on, open", dirApply, nil,
			both(evaluated, func(r *runner, _ *record.Gap) { r.unanswered = map[string]string{g: "the span holds until its ruling"} }), done},
		{"the terminal fate: a COUNTER gap red sat on, open", dirCounter, nil, evaluated, done},
		{"the terminal fate: red never sat on it", dirCounter, nil, nil, ""},
		{"the terminal fate: closed", dirCounter, nil, both(evaluated, closedByRed), ""},
		{"the terminal fate: the record held it open when red last sat to close it", dirCounter, nil,
			both(evaluated, func(r *runner, _ *record.Gap) { r.heldOpen.add(g) }), ""},
		{"the terminal fate: a scenario no close ends", dirIgnore, nil, evaluated, ""},

		{"a gap no responder was shown", dirApply, nil, func(r *runner, _ *record.Gap) { r.presented.remove(g) }, ""},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			r := newRunner("", recordtest.TmpRun(t), newLockedRand(1))
			r.presented.add(g)
			gap := &record.Gap{ID: g, Open: true, Mint: &recordpb.Mint{GapId: proto.String(g), RequiredFix: proto.String(c.fix)}}
			if c.set != nil {
				c.set(r, gap)
			}
			board := record.Family{Events: c.evs, Gaps: []*record.Gap{gap}}
			got := r.scenarioFault(board, scenarioFactsOf(board.Events), gap)
			if (c.fires == "") != (got == "") || !strings.Contains(got, c.fires) {
				t.Errorf("the oracle says %q, want %q", got, c.fires)
			}
		})
	}
	// A GAP THE RECORD HOLDS NO MINT OF is judged by no scenario.
	r := newRunner("", recordtest.TmpRun(t), newLockedRand(1))
	r.presented.add(g)
	for _, gap := range []*record.Gap{nil, {ID: g, Open: true}} {
		if got := r.scenarioFault(record.Family{}, scenarioFactsOf(nil), gap); got != "" {
			t.Errorf("a gap with no mint is judged: %q", got)
		}
	}
}
