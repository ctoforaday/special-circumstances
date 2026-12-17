package record

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// laneAct is a lane's act on an inquiry in a row of TestALaneSettlesNoInquiryTheLanesDisagreeOn: the
// lane, the fate, and whether the live write admits it. A refused act names the other lane and its
// status (names) in its refusal.
type laneAct struct {
	lane   string
	status recordpb.InquiryStatus
	admit  bool
	names  []string
}

// A LANE'S SETTLED FATE IS REFUSED WHERE THE LANES DISAGREE: another lane's latest record on the
// inquiry is a different settled status, or a lane recorded `underway` after another lane's settled
// record. `underway` is never refused, and the refusal names the other lane and its status, never an
// event id. Every row is the live write path.
func TestALaneSettlesNoInquiryTheLanesDisagreeOn(t *testing.T) {
	const (
		proposed  = recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED
		underway  = recordpb.InquiryStatus_INQUIRY_STATUS_UNDERWAY
		confirmed = recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED
		refuted   = recordpb.InquiryStatus_INQUIRY_STATUS_REFUTED
		declined  = recordpb.InquiryStatus_INQUIRY_STATUS_DECLINED
		abandoned = recordpb.InquiryStatus_INQUIRY_STATUS_ABANDONED
	)
	l1, l2, l3 := "blue-lane-1", "blue-lane-2", "blue-lane-3"
	rows := []struct {
		name string
		acts []laneAct
	}{
		{"two lanes settle it alike", []laneAct{{l1, confirmed, true, nil}, {l2, confirmed, true, nil}}},
		{"a lane settles it otherwise", []laneAct{{l1, confirmed, true, nil}, {l2, refuted, false, []string{l1, `"confirmed"`}}}},
		{"a ran fate against one never run", []laneAct{{l1, abandoned, true, nil}, {l2, declined, false, []string{l1, `"abandoned"`}}}},
		{"one lane settles it again otherwise", []laneAct{{l1, confirmed, true, nil}, {l1, refuted, true, nil}}},
		{"a lane takes it up after another settled it", []laneAct{{l1, confirmed, true, nil}, {l2, underway, true, nil}}},
		{"no lane settles it once the lanes disagree", []laneAct{{l1, confirmed, true, nil}, {l2, underway, true, nil},
			{l1, confirmed, false, []string{l2, `"underway"`}}, {l3, confirmed, false, []string{l2, `"underway"`}}, {l3, underway, true, nil}}},
		{"a lane settles it after another took it up first", []laneAct{{l1, underway, true, nil}, {l2, confirmed, true, nil},
			{l1, refuted, false, []string{l2, `"confirmed"`}}, {l1, underway, true, nil}}},
		{"returned to proposed it disagrees with nothing", []laneAct{{l1, confirmed, true, nil}, {l2, proposed, true, nil}}},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			run := mustRun(t, newRunWithLanes(t, 3))
			frontier := Identity{Run: run, SeatID: frontierSeat}
			if _, err := Append(frontier, fate("Q1", proposed, true)); err != nil {
				t.Fatal(err)
			}
			for i, a := range r.acts {
				before := inquirySteps(t, run, "Q1")
				_, err := Append(Identity{Run: run, SeatID: a.lane}, fate("Q1", a.status, false))
				if a.admit {
					if err != nil {
						t.Fatalf("act %d: %s's %s was refused: %v", i, a.lane, recordpb.Word(a.status), err)
					}
					continue
				}
				if err == nil {
					t.Fatalf("act %d: %s's %s was admitted where the lanes disagree", i, a.lane, recordpb.Word(a.status))
				}
				if feov.CodeOf(err) != string(feov.Conflict) {
					t.Errorf("act %d: refusal code %q, want %q: %v", i, feov.CodeOf(err), feov.Conflict, err)
				}
				for _, n := range a.names {
					if !strings.Contains(err.Error(), n) {
						t.Errorf("act %d: the refusal does not name %s: %v", i, n, err)
					}
				}
				if !strings.Contains(err.Error(), "underway") || strings.Contains(err.Error(), "event") {
					t.Errorf("act %d: the refusal must name `underway` as the act open and no event id: %v", i, err)
				}
				if after := inquirySteps(t, run, "Q1"); after != before {
					t.Errorf("act %d: a refused fate moved the inquiry: %d steps -> %d", i, before, after)
				}
			}
		})
	}
}

// inquirySteps is how many records of its fate the inquiry holds.
func inquirySteps(t *testing.T, run Run, id string) int {
	t.Helper()
	db, err := openRunForRead(run)
	if err != nil {
		t.Fatal(err)
	}
	evs, win, err := eventsAt(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range InquiriesOf(evs, win) {
		if a.ID == id {
			return len(a.Steps)
		}
	}
	t.Fatalf("no inquiry %s", id)
	return 0
}

// THE LANES DISAGREE is read off the inquiry's steps — each record's seat and status — and nothing
// else: a seat that is not a lane disagrees with no lane.
func TestLanesDisagree(t *testing.T) {
	step := func(seat, status string) InquiryStep { return InquiryStep{SeatID: seat, Status: status} }
	rows := []struct {
		name  string
		steps []InquiryStep
		want  bool
	}{
		{"one lane", []InquiryStep{step("frontier", "proposed"), step("blue-lane-1", "confirmed")}, false},
		{"alike", []InquiryStep{step("blue-lane-1", "confirmed"), step("blue-lane-2", "confirmed")}, false},
		{"different settled", []InquiryStep{step("blue-lane-1", "confirmed"), step("blue-lane-2", "refuted")}, true},
		{"underway after settled", []InquiryStep{step("blue-lane-1", "refuted"), step("blue-lane-2", "underway")}, true},
		{"underway before settled", []InquiryStep{step("blue-lane-2", "underway"), step("blue-lane-1", "refuted")}, false},
		{"one lane changes its mind", []InquiryStep{step("blue-lane-1", "refuted"), step("blue-lane-1", "underway")}, false},
		{"a seat that is no lane", []InquiryStep{step("blue-lane-1", "refuted"), step("blue-synthesize", "confirmed"), step("blue-respond", "underway")}, false},
	}
	for _, r := range rows {
		if got := (&Inquiry{Steps: r.steps}).LanesDisagree(); got != r.want {
			t.Errorf("%s: LanesDisagree = %v, want %v", r.name, got, r.want)
		}
	}
}

// THE SYNTHESIZER SETTLES EACH INQUIRY THE LANES LEFT OPEN: each open inquiry whose fate was last
// recorded before its sitting is a blocking item on its list, of the open-inquiry kind, naming each
// lane's status where the lanes disagree; a fate it records this sitting clears it, and its envelope
// is refused while one stands.
func TestTheSynthesizerOwesEachInquiryTheLanesLeftOpen(t *testing.T) {
	const synth = synthesizerSeat
	board := func() *stage {
		return newStage(t).add("harness", castBody([]string{frontierSeat, synth, "blue-respond", "red-chair", inquiryOwner, "judge"}, []string{"blue-lane-1", "blue-lane-2"})).
			add(frontierSeat, fate("Q1", recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED, true)).
			add(frontierSeat, fate("Q2", recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED, true)).
			add(frontierSeat, fate("Q3", recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED, true)).
			add("blue-lane-1", fate("Q1", recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED, false)).
			add("blue-lane-2", fate("Q1", recordpb.InquiryStatus_INQUIRY_STATUS_UNDERWAY, false)).
			add("blue-lane-2", fate("Q2", recordpb.InquiryStatus_INQUIRY_STATUS_REFUTED, false)).
			ingest()
	}
	owed := func(t *testing.T, run Run) []Item {
		t.Helper()
		w, err := WorkOfSeat(run, "blue", synth)
		if err != nil {
			t.Fatal(err)
		}
		var out []Item
		for _, it := range w.Sitting.Open {
			if it.Subject != nil && it.Subject.Kind == SubjectInquiry {
				out = append(out, it)
			}
		}
		return out
	}
	run := board().register(synth).seed()
	// Q1 the lanes disagree on, Q3 no lane took up: each is owed, once, and offered as nothing else.
	items := owed(t, run)
	if len(items) != 2 || items[0].Subject.ID != "Q1" || items[1].Subject.ID != "Q3" {
		t.Fatalf("the synthesizer's inquiry items = %+v, want one each on Q1 and Q3, the inquiries the lanes left open", items)
	}
	for _, it := range items {
		if !it.Blocks || it.Kind != ItemKind(BlockerOpenInquiry) {
			t.Errorf("the synthesizer's item on %s = %+v, want a blocking open_inquiry item and nothing beside it", it.Subject.ID, it)
		}
	}
	if strings.Contains(items[1].What, "the lanes disagree") {
		t.Errorf("an inquiry no lane took up is said to be one the lanes disagree on: %s", items[1].What)
	}
	for _, n := range []string{"the lanes disagree", `blue-lane-1 "confirmed"`, `blue-lane-2 "underway"`} {
		if !strings.Contains(items[0].What, n) {
			t.Errorf("the synthesizer's item does not name %s: %s", n, items[0].What)
		}
	}
	if !slices.ContainsFunc(QueueOf(mustWork(t, run, synth)), func(e QueueEntry) bool { return e.Kind == ItemKind(BlockerOpenInquiry) }) {
		t.Error("the synthesizer's item is not on its delivery queue")
	}
	if refusal, err := EnvelopeRefusal(run, synth, true); err != nil || !strings.Contains(refusal, "inquiry Q1") {
		t.Errorf("the synthesizer's envelope with Q1 open: %q, %v — want it refused naming Q1", refusal, err)
	}
	settled := board().register(synth).add(synth, fate("Q1", recordpb.InquiryStatus_INQUIRY_STATUS_REFUTED, false)).
		add(synth, fate("Q3", recordpb.InquiryStatus_INQUIRY_STATUS_DECLINED, false)).seed()
	if items := owed(t, settled); len(items) != 0 {
		t.Errorf("a fate the synthesizer recorded this sitting did not clear its item: %+v", items)
	}
}

// mustWork is the seat's work list.
func mustWork(t *testing.T, run Run, seat string) WorkJSON {
	t.Helper()
	w, err := WorkOfSeat(run, "blue", seat)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
