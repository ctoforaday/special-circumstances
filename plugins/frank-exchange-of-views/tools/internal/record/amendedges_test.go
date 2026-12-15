package record

import (
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE AMEND'S EDGES IN THE EXCHANGE (§III.B3): each wording field restated alone moves the gap; the
// raiser's amend opens no round, as the bench's does; a regrade of the bench's is no party's movement,
// on the gap it grades or on the one it answers; and an answer given before the bench's amend, or the
// raiser's, answers the demand it replaced.
func TestTheAmendsEdgesInTheExchange(t *testing.T) {
	exchange := func(t *testing.T, b *stage) *GapExchanges {
		t.Helper()
		x, err := Exchanges(b.register("red-chair").seed(), DefaultParams)
		if err != nil {
			t.Fatal(err)
		}
		return x["G1"]
	}
	blueStill := func(t *testing.T) *stage {
		st := mintedOn(t).dispatch(2, "blue-respond", "G1")
		agent := fmt.Sprintf("blue-still-%d", st.n)
		return st.registerAs("blue-respond", agent).edit("G1", "same", "same").stop(agent)
	}
	for name, a := range map[string]*recordpb.Amend{
		"problem": {Problem: proto.String("restated")}, "required fix": {RequiredFix: proto.String("restated")},
		"acceptance check": {AcceptanceCheck: proto.String("restated")}, "prescription": {FixNew: proto.String("restated")},
	} {
		t.Run("the "+name+" alone moves the gap", func(t *testing.T) {
			a.GapId, a.Basis = proto.String("G1"), proto.String("narrower")
			b := blueStill(t).register("red-chair").dispatch(2, evLens, "G1").registerAs(evLens, "lens-amends")
			b.served(evLens, b.head()).add(evLens, a).stop("lens-amends")
			if g := exchange(t, b); g == nil || g.Exchanges != 1 || g.Stalled != 0 {
				t.Errorf("an amend of the %s alone is not read as movement: %+v", name, g)
			}
		})
	}
	t.Run("the raiser's amend opens no round", func(t *testing.T) {
		before := exchange(t, blueStill(t))
		after := exchange(t, blueStill(t).registerAs(evLens, "lens-mid").add(evLens, &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("restated"), Basis: proto.String("b")}))
		if after.pending.start != before.pending.start || !after.pending.acted {
			t.Errorf("the open round starts at %d (acted %v) after the raiser's amend, want %d, blue's act still in it", after.pending.start, after.pending.acted, before.pending.start)
		}
	})
	t.Run("the bench's regrade moves nothing", func(t *testing.T) {
		st := mintedOn(t).dispatch(2, "blue-respond", "G1").registerAs("blue-respond", "blue-spans")
		st.register("judge").add("judge", &recordpb.Regrade{GapId: proto.String("G1"), Likelihood: recordpb.Grade_GRADE_CERTAIN.Enum(), Basis: proto.String("ruled")}).stop("blue-spans")
		if g := exchange(t, st); g == nil || g.Exchanges != 1 || g.Stalled != 1 {
			t.Errorf("blue's null sitting spanning the bench's regrade is read as moving G1: %+v", g)
		}
	})
	for _, seat := range []string{evLens, "judge"} {
		t.Run("an answer before "+seat+"'s amend", func(t *testing.T) {
			b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
				register("red-chair").sit(2, evLens).sit(2, evLens).mint(evLens, "G1", "low").register("red-chair").
				blueSitsOn("G1", true).register(seat).
				add(seat, &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("restated"), Basis: proto.String("narrower")})
			evs, win := mustEvents(t, b.seed())
			if a, ok := blueAnswersOf(evs, win, map[string]bool{"G1": true}, motionsAt(evs, win.IDs(evs), win))["G1"]; ok && a.answered() {
				t.Errorf("an answer given before %s's amend reads as an answer to the amended demand", seat)
			}
		})
	}
}

// THE AUTHOR'S ACCEPT TAKES WHAT THE RAISER STATED AND NOTHING ELSE, by the author alone (§III.B7): where
// the raiser stated grades alone an amend takes nothing, where it stated a wording alone a regrade takes
// nothing, and no other seat's amend or regrade takes either.
func TestTheAuthorsAcceptTakesOnlyWhatWasStated(t *testing.T) {
	amend := func() *recordpb.Amend {
		return &recordpb.Amend{GapId: proto.String("G1"), Answers: proto.String("G2"), Accepted: proto.Bool(true), Basis: proto.String("r"), Problem: proto.String("restated")}
	}
	regrade := func() *recordpb.Regrade {
		return &recordpb.Regrade{GapId: proto.String("G1"), Answers: proto.String("G2"), Accepted: proto.Bool(true), Basis: proto.String("r"), Likelihood: recordpb.Grade_GRADE_LOW.Enum()}
	}
	for _, c := range []struct {
		name  string
		st    *recordpb.Closing
		seat  string
		typ   recordpb.EventType
		body  proto.Message
		lands bool
	}{
		{"the author's amend of a wording", &recordpb.Closing{Problem: proto.String("restated")}, evLens, recordpb.EventType_EVENT_TYPE_AMEND, amend(), true},
		{"the author's amend where grades alone are stated", &recordpb.Closing{Likelihood: recordpb.Grade_GRADE_LOW.Enum()}, evLens, recordpb.EventType_EVENT_TYPE_AMEND, amend(), false},
		{"the author's regrade of grades", &recordpb.Closing{Likelihood: recordpb.Grade_GRADE_LOW.Enum()}, evLens, recordpb.EventType_EVENT_TYPE_REGRADE, regrade(), true},
		{"the author's regrade where a wording alone is stated", &recordpb.Closing{Problem: proto.String("restated")}, evLens, recordpb.EventType_EVENT_TYPE_REGRADE, regrade(), false},
	} {
		c.st.GapId, c.st.Text = proto.String("G2"), proto.String("the case")
		run := authorStage(t).add(outsideLens, c.st).register(evLens).seed()
		if err := validateRun(run, c.seat, c.typ, c.body); (err == nil) != c.lands {
			t.Errorf("%s: %v, want landing %v", c.name, err, c.lands)
		}
	}
}
