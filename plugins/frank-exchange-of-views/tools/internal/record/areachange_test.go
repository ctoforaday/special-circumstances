package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

const (
	bearsNone = recordpb.ChangeBearing_CHANGE_BEARING_NONE
	reReady   = recordpb.ChangeBearing_CHANGE_BEARING_RE_READY
)

// reported is a lane's part with a sentence an edit can be made to, and made to again.
func (b *stage) reported() *stage {
	return b.add("harness", &recordpb.ReportPart{Text: proto.String("# report\n\nThe claim stands.")})
}

// areaBoard is the area rules' base: two cast lenses, the report at head 2, the chair seated.
func areaBoard(t *testing.T) *stage {
	return newStage(t).cast(evLens, wholeReportArea, "red-chair", "blue-respond", "judge").reported().register("red-chair")
}

// retires is lens's three barren sittings at pin, the last two owing nothing: it is retired at pin.
func (b *stage) retires(pin int64, lens string) *stage {
	return b.sit(pin, lens).sit(pin, lens).sit(pin, lens)
}

// touching is an edit that changed the sentence of each of reopened and cut the markers removed.
func (b *stage) touching(reopened, removed []string) *stage {
	return b.add("blue-respond", &recordpb.BlueEdit{Old: proto.String("The claim"), New: proto.String("The claim, amended"), OldParagraphs: proto.String("a paragraph"),
		NewParagraphs: proto.String("b paragraph"), EditKey: proto.String(fmt.Sprintf("E%d", b.n+1)),
		Reopened: reopened, RemovedAnchors: removed})
}

func readies(p Plan, seat string) bool {
	_, ok := partyOf(p, seat)
	return ok
}

func staleSeats(p Plan) []string {
	var out []string
	for _, a := range p.StaleAreas {
		out = append(out, a.SeatID)
	}
	return out
}

// minted is a lens that raised G1, closed it, and retired at the report's head 2.
func minted(t *testing.T) *stage {
	return areaBoard(t).sit(2, evLens).add(evLens, freshHigh("G1")).closeGap(evLens, "G1").retires(2, evLens)
}

// A RETIRED LENS IS READIED AGAIN BY A CHANGE IN ITS OWN AREA, and by no other: an edit that changed
// the sentence of a gap it minted, or cut the gap's marker, whether the gap is open or closed. An edit
// elsewhere leaves it retired and its area stale.
func TestAChangeInItsOwnAreaReadiesARetiredLens(t *testing.T) {
	for _, c := range []struct {
		name  string
		board func() *stage
		owes  bool
	}{
		{"a closed gap's sentence changed", func() *stage { return minted(t).touching([]string{"G1"}, nil) }, true},
		{"a closed gap's marker cut", func() *stage { return minted(t).touching(nil, []string{"G1"}) }, true},
		{"an open gap's sentence changed", func() *stage {
			return areaBoard(t).sit(2, evLens).add(evLens, cmMint("G1", recordpb.ClassMaterial_CLASS_MATERIAL_NEVER, "low")).retires(2, evLens).touching([]string{"G1"}, nil)
		}, true},
		{"another lens's gap's sentence changed", func() *stage {
			return areaBoard(t).sit(2, wholeReportArea).add(wholeReportArea, freshHigh("G1")).closeGap(wholeReportArea, "G1").retires(2, evLens).touching([]string{"G1"}, nil)
		}, false},
		{"an edit that touched no gap", func() *stage { return minted(t).touching(nil, nil) }, false},
		{"a change its pin is already past", func() *stage {
			b := areaBoard(t).sit(2, evLens).add(evLens, freshHigh("G1")).closeGap(evLens, "G1").touching([]string{"G1"}, nil)
			return b.retires(b.head(), evLens)
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := c.board()
			head := b.head()
			run := b.seed()
			f := foldOf(t, run, evLens)
			if f.barren < retiresAfter {
				t.Fatalf("fixture: the lens is %d sittings barren, so it is not retired and this measures nothing", f.barren)
			}
			plan, err := PlanDispatch(run)
			if err != nil {
				t.Fatal(err)
			}
			owed := slices.ContainsFunc(f.owes, func(o string) bool { return strings.Contains(o, changesInItsArea) })
			behind := f.pin < head
			if owed != c.owes || f.ready != c.owes || readies(plan, evLens) != c.owes || slices.Contains(staleSeats(plan), evLens) != (behind && !c.owes) {
				t.Errorf("owes a change in its area %v, ready %v, dispatched %v, stale areas %v; want owed, ready and dispatched %v, and stale only where it is retired behind the head:\n%s",
					owed, f.ready, readies(plan, evLens), staleSeats(plan), c.owes, whyOf(plan))
			}
		})
	}
}

// THE LOGIC LENS'S AREA IS THE WHOLE REPORT: every head move after its pin readies it, retired or not,
// so its area is never stale.
func TestEveryHeadMoveReadiesARetiredLogicLens(t *testing.T) {
	for name, move := range map[string]func(*stage) *stage{
		"an edit that touched no anchor": func(b *stage) *stage { return b.touching(nil, nil) },
		"a lane's part":                  func(b *stage) *stage { return b.ingest() },
	} {
		t.Run(name, func(t *testing.T) {
			run := move(areaBoard(t).retires(2, wholeReportArea)).seed()
			f := foldOf(t, run, wholeReportArea)
			plan := planT(t, run)
			if f.barren != retiresAfter || !f.ready || !readies(plan, wholeReportArea) || slices.Contains(staleSeats(plan), wholeReportArea) {
				t.Errorf("%+v, stale areas %v; want it readied by the head move and never stale", f, staleSeats(plan))
			}
		})
	}
}

func planT(t *testing.T, run Run) Plan {
	t.Helper()
	p, err := PlanDispatch(run)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// THE DEBT ENDS WITH A DELIVERY AND WITH NOTHING LESS: a sitting handed no report text, however it
// ends, leaves the change owed and the lens ready at the unmoved head; a delivery in a sitting it did
// not sit through moves no pin and leaves it too; a complete delivery at a head at or after the change
// clears it, and the lens — barren past its limit — is retired at once.
func TestAChangeInItsAreaIsOwedUntilItIsDelivered(t *testing.T) {
	for name, board := range map[string]func() *stage{
		"its own gap's sentence": func() *stage { return minted(t).touching([]string{"G1"}, nil) },
		"borne re_ready by the chair": func() *stage {
			b := minted(t).touching(nil, nil)
			return b.register("red-chair").served("red-chair", b.head()).
				add("red-chair", &recordpb.SpotCheck{Areas: []string{evLens}, Pins: []int64{2}, Changes: []int64{b.head()}, Bearings: []recordpb.ChangeBearing{reReady}, Reason: proto.String("r")})
		},
	} {
		t.Run(name, func(t *testing.T) {
			base := func() (*stage, int64) { b := board(); return b, b.head() }
			owed := func(b *stage) lensFold { return foldOf(t, b.seed(), evLens) }
			b, _ := base()
			if f := owed(b); !f.ready || len(f.owes) == 0 {
				t.Fatalf("fixture: the lens does not owe the change: %+v", f)
			}
			b, head := base()
			if f := owed(b.sitUnserved(head, evLens).sitUnserved(head, evLens)); !f.ready || len(f.owes) == 0 {
				t.Errorf("two sittings with no delivery cleared the debt: %+v", f)
			}
			b, head = base()
			b.dispatch(head, evLens).registerAs(evLens, "never-closed").served(evLens, head).register("red-chair").dispatch(head, evLens).registerAs(evLens, "later")
			if f := owed(b); !f.ready || len(f.owes) == 0 {
				t.Errorf("a delivery in a sitting the lens did not sit through cleared the debt: %+v", f)
			}
			b, head = base()
			if f := owed(b.sit(head, evLens)); f.ready || len(f.owes) != 0 || !f.retired() {
				t.Errorf("a complete delivery at the change's head did not clear the debt: %+v", f)
			}
		})
	}
}

// LOGIC'S STANDING INQUIRY CHECKS STAND THROUGH A HEAD MOVE: the move readies the lens and delivers it
// the change; only a fate recorded again, or a gap about the inquiry, puts the check in question.
func TestAHeadMoveReadiesLogicAndUnseatsNoInquiryCheck(t *testing.T) {
	b := areaBoard(t).
		add("blue-respond", &recordpb.Inquiry{InquiryId: proto.String("I-1"), Question: proto.String("q"), Hypothesis: proto.String("h"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()}).
		add("blue-respond", &recordpb.Inquiry{InquiryId: proto.String("I-1"), SupersedesStatus: proto.String("proposed"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED.Enum(), Reason: proto.String("r")}).
		sit(2, wholeReportArea).add(wholeReportArea, &recordpb.InquiryCheck{InquiryId: proto.String("I-1"), Reason: proto.String("it stands")}).
		retires(2, wholeReportArea).touching(nil, nil)
	run := b.seed()
	if f := foldOf(t, run, wholeReportArea); !f.ready {
		t.Fatalf("the head move does not ready logic: %+v", f)
	}
	for _, bl := range mustBlockers(t, run) {
		if bl.Kind == BlockerUncheckedInquiry {
			t.Errorf("the head move put the standing check of %s in question", bl.Subject)
		}
	}
}

// staleBoard is the evidence lens retired at 2 with two changes behind its pin that fall in no area of
// its own, and the logic lens delivered the head: only the evidence area is stale. The chair's sitting
// is open.
func staleBoard(t *testing.T) (*stage, []int64) {
	b := areaBoard(t).retires(2, evLens).readFully(2, wholeReportArea).touching(nil, nil)
	first := b.head()
	b.touching(nil, nil)
	second := b.head()
	return b.sit(second, wholeReportArea).register("red-chair"), []int64{first, second}
}

func spotCheck(area string, bearings ...recordpb.ChangeBearing) *recordpb.SpotCheck {
	b := &recordpb.SpotCheck{Bearings: bearings, Reason: proto.String("judged against the area's duties")}
	if area != "" {
		b.Areas = []string{area}
	}
	return b
}

func appendChair(run Run, body proto.Message) error {
	_, err := Append(Identity{Run: run, SeatID: chairSeat}, body)
	return err
}

// ONE BEARING FOR EACH CHANGE THE SITTING DELIVERED, FOR ONE STALE AREA. Each refusal is typed, says
// the one thing to do, and writes nothing.
func TestASpotCheckBearsEachDeliveredChangeOfOneStaleArea(t *testing.T) {
	for _, c := range []struct {
		name string
		body *recordpb.SpotCheck
		want string // "" where it is admitted
	}{
		{"one bearing for each change", spotCheck(evLens, bearsNone, reReady), ""},
		{"too few", spotCheck(evLens, bearsNone), "your delivery held 2 change(s) behind " + evLens + "'s pin and --bearing gives 1"},
		{"too many", spotCheck(evLens, bearsNone, bearsNone, reReady), "--bearing gives 3"},
		{"none given", spotCheck(evLens), "--bearing gives 0"},
		{"two areas", &recordpb.SpotCheck{Areas: []string{evLens, wholeReportArea}, Bearings: []recordpb.ChangeBearing{bearsNone, bearsNone}, Reason: proto.String("r")}, "--areas names 2 areas"},
		{"bearings on no area", spotCheck("", bearsNone), "names no area"},
		{"an area that is not stale", spotCheck(wholeReportArea), wholeReportArea + "'s area is not stale"},
		{"naming no area and no bearing", spotCheck(""), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, changes := staleBoard(t)
			run := b.seed()
			deliver(t, run, chairSeat)
			err := appendChair(run, c.body)
			if c.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if len(c.body.GetAreas()) > 0 && !slices.Equal(c.body.GetChanges(), changes) {
					t.Errorf("stamped %v, want the delivered changes %v", c.body.GetChanges(), changes)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want a refusal saying %q", err, c.want)
			}
			if n := spotChecksOn(t, run); n != 0 {
				t.Errorf("a refused spot-check left %d on the record", n)
			}
		})
	}
	t.Run("a sitting the chair's delivery never completed in", func(t *testing.T) {
		b, _ := staleBoard(t)
		if err := appendChair(b.seed(), spotCheck(evLens, bearsNone, bearsNone)); err == nil || !strings.Contains(err.Error(), "this sitting holds no complete delivery") {
			t.Fatalf("got %v, want the delivered-text refusal", err)
		}
	})
}

func spotChecksOn(t *testing.T, run Run) int {
	t.Helper()
	evs, _, err := EventsOf(run, recordpb.EventType_EVENT_TYPE_SPOT_CHECK)
	if err != nil {
		t.Fatal(err)
	}
	return len(evs)
}

// A none BEARING CLEARS THE AREA AT ONCE, AND A re_ready READIES THE LENS UNTIL ITS DELIVERY: the PASS
// stands after the first, and after the second waits for the lens, whose next delivery carries every
// change after its pin, the borne one included.
func TestABearingClearsTheAreaOrReadiesItsLens(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		b, _ := staleBoard(t)
		run := b.seed()
		if err := appendChair(run, passGate); err == nil || !strings.Contains(err.Error(), "the report changed behind 1 retired lens(es)") {
			t.Fatalf("the PASS over an unborne change: %v, want it refused", err)
		}
		deliver(t, run, chairSeat)
		if err := appendChair(run, spotCheck(evLens, bearsNone, bearsNone)); err != nil {
			t.Fatal(err)
		}
		if err := appendChair(run, passGate); err != nil {
			t.Errorf("the PASS after every change was borne none: %v", err)
		}
	})
	t.Run("re_ready", func(t *testing.T) {
		b, changes := staleBoard(t)
		run := b.seed()
		deliver(t, run, chairSeat)
		if err := appendChair(run, spotCheck(evLens, reReady, bearsNone)); err != nil {
			t.Fatal(err)
		}
		f := foldOf(t, run, evLens)
		if !f.ready || !slices.Equal(f.owes, []string{"1 " + changesBorneReReady}) {
			t.Fatalf("a re_ready bearing does not ready the lens: %+v", f)
		}
		if plan := planT(t, run); !readies(plan, evLens) || len(plan.StaleAreas) != 0 || plan.PassPermitted {
			t.Errorf("the plan after a re_ready: parties %+v, stale %v, PASS permitted %v", plan.Parties, plan.StaleAreas, plan.PassPermitted)
		}
		if err := appendChair(run, passGate); err == nil || !strings.Contains(err.Error(), "1 cast lens(es) are ready") {
			t.Errorf("the PASS over a lens the chair readied: %v", err)
		}
		// The lens sits; its delivery carries both changes, and the PASS stands at the chair's next sitting.
		for _, body := range []struct {
			seat string
			body proto.Message
		}{{chairSeat, &recordpb.Dispatch{Pin: proto.Int64(changes[1]), SeatId: proto.String(evLens)}}, {evLens, &recordpb.Register{}}} {
			if _, err := Append(Identity{Run: run, SeatID: body.seat}, body.body); err != nil {
				t.Fatal(err)
			}
		}
		cut, err := CutDelivery(run, evLens, nil, func(string, string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range cut.Pieces {
			n += len(under(p, "A CHANGE TO THE REPORT"))
		}
		if n != 2 {
			t.Errorf("the readied lens's delivery holds %d change(s), want the 2 after its pin: %+v", n, cut.Pieces)
		}
		deliver(t, run, evLens)
		if _, err := Append(Identity{Run: run, SeatID: chairSeat}, &recordpb.Register{}); err != nil {
			t.Fatal(err)
		}
		if f := foldOf(t, run, evLens); f.ready || len(f.owes) != 0 {
			t.Errorf("the lens's delivery did not clear the chair's re_ready: %+v", f)
		}
		if err := appendChair(run, passGate); err != nil {
			t.Errorf("the PASS once the readied lens has had its delivery: %v", err)
		}
	})
}

// A BORNE CHANGE IS NEVER SERVED AGAIN, whatever later spot-checks name the area: the next delivery
// carries the changes after the last one borne, and the numbering, the stamp and the bearings count
// those alone.
func TestABorneChangeIsNeverServedAgain(t *testing.T) {
	b, _ := staleBoard(t)
	run := b.seed()
	deliver(t, run, chairSeat)
	if err := appendChair(run, spotCheck(evLens, bearsNone, bearsNone)); err != nil {
		t.Fatal(err)
	}
	if err := appendChair(run, spotCheck(evLens, bearsNone, bearsNone)); err == nil || !strings.Contains(err.Error(), "is not stale") {
		t.Errorf("a second spot-check of a borne area: %v, want it refused", err)
	}
	for sitting := 2; sitting <= 3; sitting++ {
		move := b.more()
		b.n = move.n
		move.touching(nil, nil).seed()
		for _, body := range []proto.Message{&recordpb.Register{}} {
			if err := appendChair(run, body); err != nil {
				t.Fatal(err)
			}
		}
		w, err := WorkOfSeat(run, "chair", chairSeat)
		if err != nil {
			t.Fatal(err)
		}
		cut, err := CutDelivery(run, chairSeat, ReportTextSubjects(w), func(string, string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		if len(cut.Pieces) != 1 || cut.Pieces[0].Label != "CHANGE 1 OF 1 BEHIND "+evLens+"'S PIN" {
			t.Fatalf("sitting %d: the delivery is %+v, want the one change not yet borne", sitting, cut.Pieces)
		}
		deliver(t, run, chairSeat)
		sc := spotCheck(evLens, bearsNone)
		if err := appendChair(run, sc); err != nil {
			t.Fatal(err)
		}
		if len(sc.GetChanges()) != 1 {
			t.Errorf("sitting %d: stamped %v, want the one change", sitting, sc.GetChanges())
		}
	}
}

// A CHANGE AFTER THE DELIVERY'S HEAD IS NEITHER BORNE NOR LOST: the spot-check stamps what was
// delivered, and the area stays stale for the rest.
func TestAChangeAfterTheDeliverysHeadStaysTheAreas(t *testing.T) {
	b, changes := staleBoard(t)
	run := b.seed()
	deliver(t, run, chairSeat)
	move := b.more().touching(nil, nil)
	move.seed()
	sc := spotCheck(evLens, bearsNone, bearsNone)
	if err := appendChair(run, sc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sc.GetChanges(), changes) {
		t.Errorf("stamped %v, want the delivered %v", sc.GetChanges(), changes)
	}
	if got := areaChangesT(t, run, evLens); len(got) != 1 || got[0] <= changes[1] {
		t.Errorf("after the spot-check the area holds %v, want the one change recorded after the delivery", got)
	}
	if plan := planT(t, run); !slices.Contains(staleSeats(plan), evLens) {
		t.Errorf("the area is not stale while it holds a change the chair was never delivered: %+v", plan.StaleAreas)
	}
	// Nothing the chair was handed is left to bear, so the area has no second spot-check this sitting,
	// with a bearing or without one.
	for _, sc := range []*recordpb.SpotCheck{spotCheck(evLens, bearsNone), spotCheck(evLens)} {
		if err := appendChair(run, sc); err == nil || !strings.Contains(err.Error(), "held no change of "+evLens+"'s area") {
			t.Errorf("a second spot-check of the area giving %d bearing(s): %v", len(sc.GetBearings()), err)
		}
	}
}

func areaChangesT(t *testing.T, run Run, seat string) (out []int64) {
	t.Helper()
	if err := readSnapshot(run, func(q recordsql.Querier) error {
		rows, err := q.Query(`SELECT "change" FROM "area_change" WHERE "seat_id" = ? ORDER BY "change"`, seat)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c int64
			if err := rows.Scan(&c); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// A MOVE OF ANCHORS ALONE IS DELIVERED TO THE CHAIR AND BORNE LIKE ANY OTHER CHANGE: the delivery, the
// stamp and the bearings are one list, so none can hold a change another leaves out.
func TestAChangeOfAnchorsAloneIsDeliveredAndBorne(t *testing.T) {
	b := areaBoard(t).retires(2, evLens).readFully(2, wholeReportArea).
		add("blue-respond", &recordpb.BlueEdit{Old: proto.String("The claim"), New: proto.String("The claim"), OldParagraphs: proto.String("a <!--fn:C-1--> b"),
			NewParagraphs: proto.String("a b<!--fn:C-1-->"), EditKey: proto.String("E1")})
	run := b.sit(b.head(), wholeReportArea).register("red-chair").seed()
	w, err := WorkOfSeat(run, "chair", chairSeat)
	if err != nil {
		t.Fatal(err)
	}
	cut, err := CutDelivery(run, chairSeat, ReportTextSubjects(w), func(string, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(cut.Pieces) != 1 {
		t.Fatalf("the delivery is %+v, want the one change", cut.Pieces)
	}
	deliver(t, run, chairSeat)
	if err := appendChair(run, spotCheck(evLens, bearsNone)); err != nil {
		t.Fatal(err)
	}
	if plan := planT(t, run); len(plan.StaleAreas) != 0 {
		t.Errorf("the area is still stale once its one change is borne: %+v", plan.StaleAreas)
	}
}

// EVERY STALE AREA HAS ITS OWN SPOT-CHECK IN ONE SITTING, and the sitting keeps its one that names
// none: with two areas stale, the PASS stands in the sitting that bore both.
func TestASittingSpotChecksEachStaleArea(t *testing.T) {
	const dark = "red-lens-dark-side"
	b := newStage(t).cast(evLens, dark, "red-chair", "blue-respond", "judge").reported().register("red-chair").
		retires(2, evLens).retires(2, dark).touching(nil, nil).register("red-chair")
	run := b.seed()
	deliver(t, run, chairSeat)
	// The one naming no area sits between the two that name one: it neither blocks an area's nor is
	// blocked by one.
	for _, sc := range []*recordpb.SpotCheck{spotCheck(evLens, bearsNone), spotCheck(""), spotCheck(dark, bearsNone)} {
		if err := appendChair(run, sc); err != nil {
			t.Fatalf("the spot-check naming %v: %v", sc.GetAreas(), err)
		}
	}
	if err := appendChair(run, spotCheck("")); err == nil || !strings.Contains(err.Error(), "once-per-sitting") {
		t.Errorf("a second spot-check naming no area: %v, want it refused as once per sitting", err)
	}
	if err := appendChair(run, passGate); err != nil {
		t.Errorf("the PASS in the sitting that bore both areas: %v", err)
	}
}

// THE REPLAY WRITES AN ARCHIVED SPOT-CHECK AS IT WAS DONE: several areas, no bearings.
func TestTheReplayWritesASpotCheckOfSeveralAreasWithNoBearing(t *testing.T) {
	b, changes := staleBoard(t)
	run := b.seed()
	deliver(t, run, chairSeat)
	body := &recordpb.SpotCheck{Areas: []string{evLens, wholeReportArea}, Reason: proto.String("r")}
	if _, err := replayed(t, Identity{Run: run, SeatID: chairSeat}, body); err != nil {
		t.Fatalf("an archived spot-check of two areas must replay: %v", err)
	}
	if !slices.Equal(body.GetChanges(), changes) || len(body.GetBearings()) != 0 {
		t.Errorf("stamped %v with bearings %v, want %v and none", body.GetChanges(), body.GetBearings(), changes)
	}
}

// A re_ready BEARING ENDS THE PLAN BEFORE IT: the workflow ends the debate on a plan with no party, so
// the chair's envelope is refused until it has asked the record who sits again, and the plan it then
// carries sends for the lens.
func TestAReReadyBearingEndsTheStandingPlan(t *testing.T) {
	b, _ := staleBoard(t)
	run := b.seed()
	id := Identity{Run: run, SeatID: chairSeat}
	if plan, _, err := DispatchNext(id); err != nil || !plan.PassPermitted || len(plan.Parties) != 0 {
		t.Fatalf("fixture: the plan does not permit the PASS: %+v %v", plan, err)
	}
	deliver(t, run, chairSeat)
	if err := appendChair(run, spotCheck(evLens, bearsNone, reReady)); err != nil {
		t.Fatal(err)
	}
	if _, refusal, err := ChairEnvelope(run, []byte(`{}`)); err != nil || !strings.Contains(refusal, "Ask the record who sits") {
		t.Fatalf("the envelope after a re_ready carries the plan before it: refusal %q, %v", refusal, err)
	}
	owed := strings.Join(blockingItems(sittingOfRunT(t, run, "chair", chairSeat)), "\n")
	if !strings.Contains(owed, "ask the record who sits again") || strings.Contains(owed, "withhold it with a position") {
		t.Errorf("the chair's work list does not send it to ask again:\n%s", owed)
	}
	plan, _, err := DispatchNext(id)
	if err != nil || !readies(plan, evLens) {
		t.Fatalf("asked again, the plan does not ready the lens: %+v %v", plan, err)
	}
	filled, refusal, err := ChairEnvelope(run, []byte(`{}`))
	if err != nil || refusal != "" || !strings.Contains(string(filled), evLens) {
		t.Errorf("the envelope after asking again: %s, refusal %q, %v", filled, refusal, err)
	}
}

// A RUN STILL REACHES ITS PASS. After blue's last edit every lens's readiness is spent by one delivery
// and no act of a lens or the chair moves the head: the edit readies logic and the lens whose gap it
// touched, each sits once, the chair bears the one area left, and the PASS stands.
func TestAfterBluesLastEditEachLensSitsOnceAndThePassStands(t *testing.T) {
	const dark = "red-lens-dark-side"
	b := newStage(t).cast(evLens, dark, wholeReportArea, "red-chair", "blue-respond", "judge").reported().register("red-chair").
		sit(2, evLens).add(evLens, freshHigh("G1")).closeGap(evLens, "G1").retires(2, evLens).
		retires(2, dark).retires(2, wholeReportArea).touching([]string{"G1"}, nil)
	last := b.head()
	ready := func(p Plan) (out []string) {
		for _, party := range p.Parties {
			out = append(out, party.SeatID)
		}
		slices.Sort(out)
		return out
	}
	run := fresh(b)
	first := planT(t, run)
	if got := ready(first); !slices.Equal(got, []string{evLens, wholeReportArea}) || !slices.Equal(staleSeats(first), []string{dark}) {
		t.Fatalf("the last edit readies %v and leaves %v stale, want logic and the gap's lens readied and the third area stale", got, staleSeats(first))
	}
	b.sit(last, evLens).sit(last, wholeReportArea).register("red-chair")
	run = fresh(b)
	next := planT(t, run)
	if len(next.Parties) != 0 || !next.PassPermitted || next.Head != last {
		t.Fatalf("after each readied lens sat once: parties %+v, PASS permitted %v, head %d (want %d)", next.Parties, next.PassPermitted, next.Head, last)
	}
	deliver(t, run, chairSeat)
	if err := appendChair(run, spotCheck(dark, bearsNone)); err != nil {
		t.Fatal(err)
	}
	if err := appendChair(run, passGate); err != nil {
		t.Errorf("the PASS: %v", err)
	}
}

// A CHANGE THAT TOUCHED THE LENS'S OWN GAP NAMES IT, with where it was recorded.
func TestALensesChangeItemNamesItsOwnGap(t *testing.T) {
	b := minted(t).touching([]string{"G1"}, nil)
	run := b.dispatch(b.head(), evLens).register(evLens).seed()
	cut, err := CutDelivery(run, evLens, nil, func(string, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(cut.Pieces) == 0 || !strings.HasPrefix(cut.Pieces[0].Text, "It changed or cut the sentence of your closed gap G1") {
		t.Errorf("the change item does not name the gap it touched: %+v", cut.Pieces)
	}
}
