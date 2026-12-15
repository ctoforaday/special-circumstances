package record

import (
	"fmt"
	"math"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE EXCHANGE RESTARTS AT THE AMEND THAT ENDED A DOCKETING (§III.B4): the terms are counted from the
// rounds begun after it, with no first exchange owed, and an amend before a remand ruling restarts
// nothing the ruling does not. Every reader of the terms reads it: the impasse, the remands counted, the
// audit that comes first, and the audit spent.
func TestTheTermsCountFromTheAmendThatEndedADocketing(t *testing.T) {
	p := Params{K: 2, KMax: 9}
	still := func(from int64) exchangeRound {
		return exchangeRound{start: from, end: from + 9, acted: true, audited: true}
	}
	rounds := []exchangeRound{still(10), still(20), still(40)}
	for _, c := range []struct {
		name           string
		rounds         []exchangeRound
		remands, ended []int64
		upto           int64
		want           bool
	}{
		{"no amend", rounds, nil, nil, math.MaxInt64, true},
		{"an amend after two of three stalled rounds", rounds, nil, []int64{35}, math.MaxInt64, false},
		{"two stalled rounds after the amend", append(rounds[:3:3], still(50)), nil, []int64{35}, math.MaxInt64, true},
		{"an amend not yet written", rounds, nil, []int64{60}, 60, true},
		{"a remand with no exchange yet", rounds, []int64{50}, nil, math.MaxInt64, true},
		{"an amend after the remand owes no first exchange", rounds, []int64{50}, []int64{60}, math.MaxInt64, false},
		{"an amend before the remand", rounds, []int64{50}, []int64{45}, math.MaxInt64, true},
	} {
		if got := impasseOf(c.rounds, c.remands, c.ended, p, c.upto); got != c.want {
			t.Errorf("%s: impasse %t, want %t", c.name, got, c.want)
		}
	}
	if got := countedRemands(rounds, []int64{55}, []int64{35}, p); len(got) != 0 {
		t.Errorf("a remand one round after the amend counts as one at impasse: %v", got)
	}
	// One round had since the amend: the pending one would be the second, and the last was not spent.
	x := &GapExchanges{rounds: rounds, pending: still(50), lensTurn: true, amended: []int64{25}}
	if !lensGoesFirst(x, p) {
		t.Error("the audit that would bring the gap to its limits after the amend does not come first")
	}
	x.amended = []int64{45}
	if lensGoesFirst(x, p) {
		t.Error("an audit that leaves the gap short of its limits after the amend comes first")
	}
	x = &GapExchanges{rounds: rounds, amended: []int64{35}}
	if auditSpent(x, p) {
		t.Error("the only audit since the amend reads as one past the limit")
	}
	if x.amended = nil; !auditSpent(x, p) {
		t.Error("with no amend, the third audit reads as none past the limit")
	}
}

// ONLY AN AMEND OF A GAP THAT ENDED A DOCKETING STANDING ON IT RESTARTS ITS EXCHANGE: an amend with none
// standing, one under grade movement, a docketing a close ended, and the docketing of the gap an accepting
// amend answers are none.
func TestAnAmendEndPlaceIsADocketingsOnItsGap(t *testing.T) {
	const a, b = "red-lens-evidence", "red-lens-logic"
	ev := func(seat string, m proto.Message) *Event {
		e := &Event{SeatId: proto.String(seat)}
		if _, err := recordpb.SetBody(e, m); err != nil {
			t.Fatal(err)
		}
		return e
	}
	mint := func(g, about string) proto.Message {
		m := &recordpb.Mint{GapId: proto.String(g)}
		if about != "" {
			m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), proto.String(about)
		}
		return m
	}
	docket := func(id, g string, c recordpb.DocketingCause) proto.Message {
		return &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(g), Cause: c.Enum()}
	}
	amend := func(g string) *recordpb.Amend {
		return &recordpb.Amend{GapId: proto.String(g), Problem: proto.String("p")}
	}
	take := amend("G1")
	take.Answers, take.Accepted = proto.String("G2"), proto.Bool(true)
	const impasse, movement = recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT
	evs := []*Event{
		ev(a, mint("G1", "")), ev(b, mint("G2", "G1")), ev(a, mint("G3", "")), ev(a, mint("G4", "")), // 1-4
		ev(a, amend("G1")),                           // 5: nothing stands
		ev("red-chair", docket("D2", "G2", impasse)), // 6
		ev("red-chair", docket("D1", "G1", impasse)), // 7
		ev(a, take), // 8: ends D1 and D2
		ev("red-chair", docket("D3", "G3", movement)), ev(a, amend("G3")), // 9, 10: ends none
		ev("red-chair", docket("D4", "G4", impasse)),      // 11
		ev(a, &recordpb.Close{GapId: proto.String("G4")}), // 12: ended by a close
	}
	ids := make([]int64, len(evs))
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if got := fmt.Sprint(amendEndPlaces(evs, ids)); got != fmt.Sprint(map[string][]int64{"G1": {8}}) {
		t.Errorf("the amends that ended a docketing: %s, want G1's at 8 alone", got)
	}
}
