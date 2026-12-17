package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B53: A GAP'S WORDING AT AN EVENT IS THE VERSION IN FORCE THERE. G1 is minted and amended twice; at
// each event its wording is the latest amend's at or before it, else the mint's, and Current is the
// last. An amend names one field, and the others carry from the version before it. The fields an amend
// cannot state — class, check kind — are the mint's at every event.
func TestTheWordingAtAnEventIsTheVersionInForce(t *testing.T) {
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register("red-chair").
		bracket(evLens, "lens-a").mint(evLens, "G1", "high")
	mintAt := b.at()
	first := b.add(evLens, &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("restated once"), Basis: proto.String("b")}).at()
	b = b.add("blue-respond", &recordpb.Register{})
	between := b.at()
	second := b.add(evLens, &recordpb.Amend{GapId: proto.String("G1"), AcceptanceCheck: proto.String("a second check"), Basis: proto.String("b")}).at()
	all, err := FamilyOf(b.seed())
	if err != nil {
		t.Fatal(err)
	}
	g := all.Gap("G1")
	mint := g.Mint
	if g.WordingAt(mintAt-1).GetProblem() != mint.GetProblem() || g.Current().GetAcceptanceCheck() != "a second check" {
		t.Errorf("before the amends the problem is %q, now the check is %q", g.WordingAt(mintAt-1).GetProblem(), g.Current().GetAcceptanceCheck())
	}
	for _, c := range []struct {
		name           string
		at             int64
		problem, check string
	}{
		{"the mint", mintAt, mint.GetProblem(), mint.GetAcceptanceCheck()},
		{"the event before the first amend", first - 1, mint.GetProblem(), mint.GetAcceptanceCheck()},
		{"the first amend", first, "restated once", mint.GetAcceptanceCheck()},
		{"an event between the amends", between, "restated once", mint.GetAcceptanceCheck()},
		{"the second amend", second, "restated once", "a second check"},
		{"an event after it", second + 5, "restated once", "a second check"},
	} {
		w := g.WordingAt(c.at)
		if w.GetProblem() != c.problem || w.GetAcceptanceCheck() != c.check {
			t.Errorf("at %s the wording is %q / %q, want %q / %q", c.name, w.GetProblem(), w.GetAcceptanceCheck(), c.problem, c.check)
		}
		if w.GetClass() != mint.GetClass() || w.GetCheckKind() != mint.GetCheckKind() {
			t.Errorf("at %s an amend moved the gap's class or check kind", c.name)
		}
	}
	if g.Mint.GetProblem() == "restated once" || g.Mint.GetAcceptanceCheck() == "a second check" {
		t.Errorf("an amend changed the mint itself: %v", g.Mint)
	}
}

// T-B53: A VERBATIM EDIT APPLIED THE PRESCRIPTION IN FORCE AT THE EDIT, not the mint's and not a later
// amend's; and a gap whose only verified prescription is an amend's is an offer blue was made.
func TestAVerbatimEditIsReadAgainstTheVersionItApplied(t *testing.T) {
	mint := &recordpb.Mint{GapId: proto.String("G1"), FixNew: proto.String("the minted text"), Problem: proto.String("p")}
	amend := func(fix string) *recordpb.Amend {
		return &recordpb.Amend{GapId: proto.String("G1"), FixNew: proto.String(fix), ResultFixNew: proto.String(fix), ResultFixBasis: proto.String("verified")}
	}
	edit := &recordpb.BlueEdit{Answers: proto.String("G1"), AppliedVerbatim: proto.Bool(true), Old: proto.String("a"), New: proto.String("b")}
	ev := func(seat string, body proto.Message) *Event {
		e := &Event{SeatId: proto.String(seat)}
		if _, err := recordpb.SetBody(e, body); err != nil {
			t.Fatal(err)
		}
		return e
	}
	gaps := map[string]*Gap{"G1": {ID: "G1", Mint: mint}}
	for _, c := range []struct {
		name string
		evs  []*Event
		want string
	}{
		{"before any amend", []*Event{ev("blue-respond", edit), ev(evLens, amend("later"))}, "the minted text"},
		{"after one", []*Event{ev(evLens, amend("amended")), ev("blue-respond", edit)}, "amended"},
		{"between two", []*Event{ev(evLens, amend("amended")), ev("blue-respond", edit), ev(evLens, amend("later"))}, "amended"},
	} {
		if got := appliedVerbatim(c.evs, gaps)["G1"]; got != c.want {
			t.Errorf("%s: the edit applied %q, want %q", c.name, got, c.want)
		}
	}
	proposed := &Gap{ID: "G1", Mint: &recordpb.Mint{GapId: proto.String("G1"), FixBasis: proto.String("proposed")}, Amends: []*recordpb.Amend{amend("amended")}}
	if offered, applied, _ := DeclineStatsOf([]*Event{ev(evLens, amend("amended")), ev("blue-respond", edit)}, map[string]*Gap{"G1": proposed}); offered != 1 || applied != 1 {
		t.Errorf("an amend's verified prescription, applied: offered %d applied %d, want 1 and 1", offered, applied)
	}
	if offered, _, _ := DeclineStatsOf(nil, map[string]*Gap{"G1": {ID: "G1", Mint: proposed.Mint}}); offered != 0 {
		t.Errorf("a gap no version of which is verified counts as offered")
	}
}
