package fuzz

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE AREA ARMS, STAGED THROUGH THE BUILT BINARY. A retired lens is readied by a change in its own area
// and by the chair's re_ready bearing, until its delivery; the logic lens by any change; and the chair
// bears the rest, once. Every step is by construction: the sweep reaches each on its own runs' draws, and
// holds them with checkSpotCheckStamps, which this run's record passes and each planted fault fails.
const (
	areaLens     = "red-lens-dark-side"
	areaClaim    = "The surveyed claim holds across the whole sample."
	areaElse     = "The second paragraph says the sample is small."
	areaQuestion = "whether the sample supports the claim"
)

// areaRun is a run of two lenses, areaLens and the logic lens, over a report holding areaClaim, which a
// gap of areaLens's raised and closed is about, and areaElse, which no gap is about; an inquiry the logic
// lens checked; and both lenses retired at the report's head.
func areaRun(t *testing.T) (r *runner, gap, inquiry string) {
	t.Helper()
	bin := buildBinary(t)
	runDir := recordtest.TmpRun(t)
	run, err := record.NewRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	cast := []string{areaLens, record.InquiryOwner(), "red-chair", "blue-lane-1", "blue-synthesize", "blue-respond", "judge"}
	if _, err := record.Append(record.Identity{Run: run, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: []string{"blue-lane-1"}}); err != nil {
		t.Fatal(err)
	}
	recordtest.SettleQuestion(t, run.Dir()) // the question is not this fixture's subject
	r = newRunner(bin, runDir, newLockedRand(7))
	r.forceVerified = true // every sitting counts, and no draw ends one
	if err := r.stagePart(areaClaim + "\n\n" + areaElse + "\n"); err != nil {
		t.Fatal(err)
	}
	r.chairPlans(t)
	r.areaSits(t, areaLens)
	gap = gapIDOf(r.mustExec(t, "--json", "mint", "--seat-id", areaLens, "--quote", areaClaim, "--class", "false_universal",
		"--check-kind", "document", "--check", "acc", "--problem", "fuzz problem", "--fix", dirIgnore,
		"--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"))
	r.mustExec(t, "--json", "close", "--seat-id", areaLens, "--id", gap, "--as", "not_a_defect", "--verified-by", areaLens,
		"--verified-with", "read", "--verified-against", "the sentence", "--reason", "the sample is the whole population")
	r.areaSits(t, "blue-respond")
	inquiry = inquiryIDOf(r.mustExec(t, "inquiry", "propose", "--seat-id", "blue-respond", "--question", areaQuestion, "--hypothesis", "it does"))
	r.mustExec(t, "inquiry", "record", "--seat-id", "blue-respond", "--id", inquiry, "--as", "confirmed", "--reason", "the sample shows it")
	r.areaSits(t, record.InquiryOwner())
	r.mustExec(t, "inquiry", "check", "--seat-id", record.InquiryOwner(), "--id", inquiry, "--reason", "the fate answers the question")
	// EACH LENS RETIRES AS A LIVE ONE DOES: blue rewords areaElse, the plan readies both, and each reads
	// the change and records nothing, as many times running as retirement takes.
	was := areaElse
	for i := range retiresAfterSittings {
		now := areaElse
		if i%2 == 0 {
			now = "The second paragraph says the sample is little."
		}
		if i == retiresAfterSittings-1 {
			now = "The second paragraph says the sample is short."
		}
		r.areaEdits(t, was, now)
		was = now
		r.areaPlan(t)
		r.areaSits(t, areaLens)
		r.areaSits(t, record.InquiryOwner())
	}
	return r, gap, inquiry
}

// areaSits opens a sitting of seat's and reads every item of its delivery.
func (r *runner) areaSits(t *testing.T, seat string) {
	t.Helper()
	if !r.openSitting(seat) || r.actErr != "" {
		t.Fatalf("%s does not sit: %s", seat, r.actErr)
	}
}

// areaSitsUnserved opens a sitting of seat's that is handed no report text, as one whose delivery writer
// never ran: the register is written in this process, since the writer runs after every admitted call of
// the binary's.
func (r *runner) areaSitsUnserved(t *testing.T, seat string) {
	t.Helper()
	if _, _, err := record.RegisterSeat(record.Identity{Run: r.run(), SeatID: seat}, "", ""); err != nil {
		t.Fatalf("%s does not sit: %v", seat, err)
	}
}

// areaPlan is the chair's next sitting and the plan it is printed: the parties it readies, and the areas
// it lists stale.
func (r *runner) areaPlan(t *testing.T) (parties, stale []string, permitted bool) {
	t.Helper()
	r.areaSits(t, "red-chair")
	return r.areaAsks(t)
}

func (r *runner) areaAsks(t *testing.T) (parties, stale []string, permitted bool) {
	t.Helper()
	r.planThisSitting = r.dispatchNext("red-chair")
	ps, _ := r.planThisSitting["parties"].([]any)
	for _, p := range ps {
		m, _ := p.(map[string]any)
		seat, _ := m["seat_id"].(string)
		parties = append(parties, seat)
	}
	slices.Sort(parties)
	permitted, _ = r.planThisSitting["pass_permitted"].(bool)
	return parties, r.staleAreas(), permitted
}

// areaOwes holds the plan's line for seat, barren past its limit, to the debt the sweep's tally names: a
// reworded debt reads "unnamed" there.
func (r *runner) areaOwes(t *testing.T, seat, kind string) {
	t.Helper()
	whys, _ := r.planThisSitting["why"].([]any)
	for _, w := range whys {
		line, _ := w.(string)
		if g := keptByDebt.FindStringSubmatch(line); strings.HasPrefix(line, seat+": ") && g != nil && maps.Equal(owedKinds(g[2]), map[string]bool{kind: true}) {
			return
		}
	}
	t.Errorf("no line of the plan keeps %s from retiring by %q alone: %v", seat, kind, whys)
}

// areaHead is the report's head, and areaDelivered the head of the report text seat's latest delivery was
// cut at.
func (r *runner) areaHead(t *testing.T) (head int64) {
	t.Helper()
	b, ok := r.board()
	if !ok {
		t.Fatal("the run does not read")
	}
	for _, e := range b.Events {
		if recordsql.IsHeadMove(e.GetType()) {
			head = b.At.Of(e).ID
		}
	}
	return head
}

func (r *runner) areaDelivered(t *testing.T, seat string) (head int64) {
	t.Helper()
	b, ok := r.board()
	if !ok {
		t.Fatal("the run does not read")
	}
	for _, e := range b.Events {
		if read := e.GetReportRead(); read != nil && e.GetSeatId() == seat {
			head = read.GetHead()
		}
	}
	return head
}

func (r *runner) areaEdits(t *testing.T, old, new string) {
	t.Helper()
	r.areaSits(t, "blue-respond")
	r.mustExec(t, "edit", "--seat-id", "blue-respond", "--quote", old, "--new", new, "--reason", "fuzz: blue rewords")
}

func TestTheAreaArmsDriveEveryRoadOfAReportChange(t *testing.T) {
	r, gap, inquiry := areaRun(t)
	logic := record.InquiryOwner()
	both := []string{areaLens, logic}
	slices.Sort(both)
	planIs := func(when string, want, wantStale []string, wantPermitted bool) {
		t.Helper()
		parties, stale, permitted := r.areaPlan(t)
		if r.actErr != "" {
			t.Fatalf("%s: %s", when, r.actErr)
		}
		if !slices.Equal(parties, want) || !slices.Equal(stale, wantStale) || permitted != wantPermitted {
			t.Fatalf("%s: the plan readies %v, lists %v stale and permits the PASS %v; want %v, %v and %v\nwhy: %v",
				when, parties, stale, permitted, want, wantStale, wantPermitted, r.planThisSitting["why"])
		}
	}
	planIs("both lenses retired at the head", nil, nil, true)

	// AN EDIT THAT TOUCHED NO GAP: logic is readied though retired, and the other lens's area is stale.
	r.areaEdits(t, "the sample is short", "the sample is modest")
	planIs("an edit outside the lens's area", []string{logic}, []string{areaLens}, false)
	r.areaSitsUnserved(t, logic)
	planIs("logic's sitting with no delivery", []string{logic}, []string{areaLens}, false)
	moved := r.areaHead(t)
	r.areaSits(t, logic)
	if read := r.areaDelivered(t, logic); read != moved {
		t.Errorf("logic's delivery was cut at %d, and the move it was readied for is %d", read, moved)
	}
	js, ok := r.inquiryJudgements()
	if i := slices.IndexFunc(js, func(j record.InquiryJudgement) bool { return j.ID == inquiry }); !ok || i < 0 || js[i].State() != record.InquirySound {
		t.Errorf("the head move put logic's check of %s in question: %+v", inquiry, js)
	}

	// THE CHAIR BEARS THE CHANGE. The sitting is opened and handed nothing first: a spot-check there stands
	// on nothing. Its next call is handed the change.
	spot := func(area, bearings string) []string {
		return []string{"spot-check", "--seat-id", "red-chair", "--areas", area, "--bearing", bearings, "--reason", "fuzz: judged against the area's duties"}
	}
	r.areaSitsUnserved(t, "red-chair")
	r.refuseUndelivered(spot(areaLens, "none")...)
	if r.actErr != "" {
		t.Fatal(r.actErr)
	}
	if parties, stale, permitted := r.areaAsks(t); len(parties) != 0 || !slices.Equal(stale, []string{areaLens}) || !permitted {
		t.Fatalf("once logic has sat: parties %v, stale %v, permitted %v", parties, stale, permitted)
	}
	r.readDelivery("red-chair", "")
	if out, err := r.exec("--json", "verdict", "--seat-id", "red-chair"); err == nil || !strings.Contains(out, "no spot-check has borne") {
		t.Errorf("a PASS over a change with no bearing: %v\n%s", err, out)
	}
	r.refuse(feov.Validation, spot(areaLens, "none,none")...)
	r.refuse(feov.Validation, spot(areaLens+","+logic, "none")...)
	r.refuse(feov.Conflict, spot(logic, "none")...)
	r.mustExec(t, spot(areaLens, "none")...)
	r.refuse(feov.Conflict, spot(areaLens, "none")...) // a borne change is nobody's to bear again
	if parties, stale, permitted := r.areaAsks(t); len(parties) != 0 || len(stale) != 0 || !permitted {
		t.Errorf("a none bearing left parties %v, stale %v, permitted %v", parties, stale, permitted)
	}

	// AN EDIT OF THE CLOSED GAP'S SENTENCE readies its lens, and only a delivery ends that.
	r.areaEdits(t, "holds across the whole sample", "holds across most of the sample")
	planIs("an edit of the sentence of "+gap, both, nil, false)
	r.areaSitsUnserved(t, areaLens)
	planIs("the lens's sitting with no delivery", both, nil, false)
	r.areaOwes(t, areaLens, owedAreaChange)
	r.areaOwes(t, logic, owedAreaChange)
	r.areaSits(t, areaLens)
	r.areaSits(t, logic)
	planIs("each lens has had its delivery", nil, nil, true)

	// THE NEXT CHANGE OUTSIDE THE AREA IS DELIVERED ALONE, AND re_ready SENDS FOR THE LENS.
	r.areaEdits(t, "the sample is modest", "the sample is modest in size")
	r.areaSits(t, logic)
	planIs("a second edit outside the area", nil, []string{areaLens}, true)
	if n, ok := r.deliveredBehind("red-chair", areaLens); !ok || n != 1 {
		t.Errorf("the chair was delivered %d change(s), want the one not borne", n)
	}
	r.mustExec(t, spot(areaLens, "re_ready")...)
	if parties, stale, permitted := r.areaAsks(t); !slices.Equal(parties, []string{areaLens}) || len(stale) != 0 || permitted {
		t.Errorf("a re_ready bearing: parties %v, stale %v, permitted %v", parties, stale, permitted)
	}
	r.areaOwes(t, areaLens, owedReReady)
	r.areaSits(t, areaLens)
	planIs("the readied lens has had its delivery", nil, nil, true)

	// A CHANGE RECORDED AFTER THE CHAIR'S DELIVERY WAS CUT is not borne with the ones it was handed: it
	// takes no bearing, is on no stamp, and is the next sitting's. The area is still stale in this one, with
	// nothing left to bear.
	r.areaEdits(t, "modest in size", "modest in its size")
	r.areaSits(t, logic)
	planIs("a third edit outside the area", nil, []string{areaLens}, true)
	r.areaEdits(t, "modest in its size", "modest in all its size")
	r.refuse(feov.Validation, spot(areaLens, "none,none")...)
	r.mustExec(t, spot(areaLens, "none")...)
	r.refuse(feov.Conflict, spot(areaLens, "none")...)
	planIs("the edit after the cut", []string{logic}, []string{areaLens}, false)
	r.areaSits(t, logic)
	planIs("logic has had it", nil, []string{areaLens}, true)
	if n, ok := r.deliveredBehind("red-chair", areaLens); !ok || n != 1 {
		t.Errorf("the chair's next sitting was delivered %d change(s), want the one recorded after the cut", n)
	}
	r.mustExec(t, spot(areaLens, "none")...)
	r.mustExec(t, "--json", "verdict", "--seat-id", "red-chair")
	if r.actErr != "" {
		t.Fatal(r.actErr)
	}

	fam, ok := r.board()
	if !ok {
		t.Fatal("the run does not read")
	}
	got, msg := checkSpotCheckStamps(fam)
	if want := (spotCheckStamps{named: 4, stamped: 4, withChanges: 4, reReady: 1, answered: 1}); got != want || msg != "" {
		t.Fatalf("the oracle reads %+v, %q; want %+v and no fault", got, msg, want)
	}
	theOracleReportsEachPlantedFault(t, fam, gap)
}

// theOracleReportsEachPlantedFault plants each fault checkSpotCheckStamps answers for in the run's own
// events: one it did not report would be a rule the sweep holds with nothing.
func theOracleReportsEachPlantedFault(t *testing.T, fam record.Family, gap string) {
	t.Helper()
	spots := 0
	for _, e := range fam.Events {
		if sc := e.GetSpotCheck(); sc != nil {
			spots++
		}
	}
	for _, c := range []struct {
		name, want string
		plant      func(e *record.Event, nth int)
	}{
		{"a change left off the stamp", "stamping changes", func(e *record.Event, _ int) {
			if sc := e.GetSpotCheck(); sc != nil {
				sc.Changes = nil
			}
		}},
		{"a borne change borne again", "stamping changes", func(e *record.Event, nth int) {
			if sc := e.GetSpotCheck(); sc != nil && nth == 2 {
				sc.Changes = append([]int64{1}, sc.Changes...)
			}
		}},
		{"a bearing short", "bearing(s) for", func(e *record.Event, _ int) {
			if sc := e.GetSpotCheck(); sc != nil {
				sc.Bearings = nil
			}
		}},
		{"two areas", "naming 2 area(s)", func(e *record.Event, _ int) {
			if sc := e.GetSpotCheck(); sc != nil {
				sc.Areas = append(sc.Areas, record.InquiryOwner())
			}
		}},
		{"a stale area whose lens owes the change", "owes change", func(e *record.Event, _ int) {
			if b := e.GetBlueEdit(); b != nil {
				b.Reopened = append(b.Reopened, gap)
			}
		}},
		{"a re_ready the next plan does not answer", "neither readies that lens", func(e *record.Event, nth int) {
			if sc := e.GetSpotCheck(); sc != nil && nth == 1 {
				sc.Bearings = []recordpb.ChangeBearing{recordpb.ChangeBearing_CHANGE_BEARING_RE_READY}
			}
		}},
		{"logic listed stale", "is the whole report", func(e *record.Event, _ int) {
			if p := e.GetPlan(); p != nil {
				p.Printed = proto.String(strings.Replace(p.GetPrinted(), `"seat_id":"`+areaLens+`","pin"`, `"seat_id":"`+record.InquiryOwner()+`","pin"`, 1))
			}
		}},
	} {
		var planted []*record.Event
		nth := 0
		at := map[*record.Event]*record.Event{}
		for _, e := range fam.Events {
			copied := proto.Clone(e).(*record.Event)
			if copied.GetSpotCheck() != nil {
				nth++
			}
			c.plant(copied, nth)
			at[copied] = e
			planted = append(planted, copied)
		}
		if _, msg := checkSpotCheckStampsAt(planted, func(e *record.Event) int64 { return fam.At.Of(at[e]).ID }); !strings.Contains(msg, c.want) {
			t.Errorf("%s: the oracle says %q, want it to say %q", c.name, msg, c.want)
		}
	}
	if spots < 2 {
		t.Errorf("the run holds %d spot-check(s), and the plants above count on the first two", spots)
	}
}
