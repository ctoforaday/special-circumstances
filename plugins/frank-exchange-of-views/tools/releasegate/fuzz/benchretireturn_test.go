package fuzz

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE BENCH'S RETIRE FOR THE RAISER IS THE TURN OF EVERY OTHER LENS ON THE ANCHOR (plans/findings-fold.md
// §III.B0, "Who writes --for-raiser's application"; T-B45): two lenses mint gaps about blue's citation,
// the first is docketed at impasse with a closing that retires the citation, and the bench sides with
// the raiser, which writes the retire under the bench's seat. That retire is no party's act and a
// change of the second gap's subject, so the next plan engages the second lens on its gap, the
// lens-turn oracle passes that plan, and what the plan says of the retire names the seat that wrote it.
// Seed 21 at c8b5a32e2 failed the oracle on this shape: it entered the retire under the judge, whose
// role is no author's, and found no turn.
func TestTheBenchsRetireForTheRaiserIsTheTurnOfEveryOtherLensOnTheAnchor(t *testing.T) {
	r, stageRun, lens := placeRun(t)
	other := fuzzLensSeats[1]
	r.blueSits()
	r.mustExec(t, "--seat-id", "blue-respond", "cite", "--quote", placeOwnSentence, "--url", sourceURL("/blue-shared"), "--title", sourceTitle,
		"--source-span", sourceBody("/blue-shared"), "--reason", "fuzz: the citation both gaps are about")
	r.blueReturns()
	r.chairPlans(t)
	cite := r.someCitation()
	about := []string{"--about-kind", "anchor", "--about", cite}
	mint := func(seat, class, kind, check string) string {
		r.dispatchSits("lens", seat)
		r.mustExec(t, "--json", "--seat-id", seat, "show", "report")
		g := mintOn(t, r, seat, about, class, kind, check)
		r.noteMint(seat, g)
		return g
	}
	ruled := mint(lens, "unsourced_claim", "source", "a source states the claim")
	r.dispatchReturns(lens, false)
	gap := mint(other, "false_universal", "document", "acc")
	r.dispatchReturns(other, false)

	// THE ORACLE STILL FIRES where nothing changed the subject since the second lens's mint.
	alone := map[string]any{"parties": []any{map[string]any{"seat_id": other, "gap_ids": []any{gap}}}}
	r.tallyLensTurns(alone)
	if !strings.Contains(r.actErr, "lens-turn oracle: the plan engages "+other+" on "+gap) {
		t.Fatalf("a plan engaging %s on %s before any change to its subject passes the oracle: %q", other, gap, r.actErr)
	}
	r.actErr = ""

	docketAtImpasse(t, stageRun, ruled)
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", ruled, "--reason", "red's case", "--retire")
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.blueSits()
	r.mustExec(t, "--json", "--seat-id", "blue-respond", "closing", "--id", ruled, "--reason", "blue's case")
	r.blueReturns()
	r.chairPlans(t)
	r.dispatchOpens("judge")
	r.openUnderAgent = true
	r.sit("bench", "judge")
	r.openUnderAgent = false
	d := r.standingDocketings(ruled)
	if len(d) != 1 {
		t.Fatalf("docketings standing on %s = %d, want one", ruled, len(d))
	}
	r.mustExec(t, "--json", "motion", "docket", "rule", "--seat-id", "judge", "--id", d[0].ID, "--for-raiser", "--final",
		"--principle", "correctness", "--tension", "cost", "--review-flag", "none: forced",
		"--settled", settledByFuzzBench, "--reason", "fuzz: the raiser's retire")
	r.dispatchReturns("judge", true)
	b, ok := r.board()
	if !ok {
		t.Fatal("the record could not be read after the ruling")
	}
	retire, seat := -1, ""
	for i, e := range b.Events {
		if _, ok := recordpb.BodyAs[*recordpb.Retire](e); ok {
			retire, seat = i, e.GetSeatId()
		}
	}
	if retire < 0 || seat != "judge" {
		t.Fatalf("the ruling for the raiser wrote no retire under the bench's seat: event %d by %q", retire, seat)
	}
	if r.openOnRecord(ruled) {
		t.Fatalf("%s stands open after the ruling applied its raiser's retire", ruled)
	}

	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.dispatchReturns("red-chair", false)
	if !engages(plan, other, gap) {
		t.Fatalf("the plan after the bench's retire of %s does not engage %s on %s, which is about it: %v", cite, other, gap, plan["parties"])
	}
	r.tallyLensTurns(plan)
	if r.actErr != "" {
		t.Errorf("the oracle refuses the plan engaging %s on %s after the bench's retire: %s", other, gap, r.actErr)
	}
	w, err := record.WorkOfSeat(r.run(), "lens", other)
	if err != nil {
		t.Fatal(err)
	}
	said := fmt.Sprintf("%+v", w)
	if want := "the bench retired " + cite; !strings.Contains(said, want) {
		t.Errorf("%s's work list does not name the bench's act as %q: %s", other, want, said)
	}
	if want := "naming gap " + ruled + " — a change to what the gap is about"; !strings.Contains(said, want) {
		t.Errorf("%s's work list does not name the gap the bench's retire answered, %q: %s", other, want, said)
	}
	if strings.Contains(said, "blue retired "+cite) || strings.Contains(said, "blue's retire of "+cite) || strings.Contains(said, "judge retired") {
		t.Errorf("%s's work list names the bench's retire of %s as blue's or by the bench's seat id: %s", other, cite, said)
	}
	// SHOW CHANGES AND SHOW EVIDENCE NAME THE SEAT THAT RECORDED THE RETIRE: the bench's, never blue's.
	changes := r.mustExec(t, "--seat-id", other, "show", "changes", "--id", ruled)
	for _, want := range []string{"## Changes the bench recorded against it (1)", "**The bench's reason**: "} {
		if !strings.Contains(changes, want) {
			t.Errorf("show changes --id %s does not say %q:\n%s", ruled, want, changes)
		}
	}
	if strings.Contains(changes, "Changes blue recorded") || strings.Contains(changes, "Blue's reason") {
		t.Errorf("show changes --id %s names the bench's retire as blue's:\n%s", ruled, changes)
	}
	var at struct {
		Retired *record.EvidenceRetiredJSON `json:"retired"`
	}
	if err := json.Unmarshal([]byte(r.mustExec(t, "--json", "--seat-id", other, "show", "evidence", "--anchor", cite)), &at); err != nil || at.Retired == nil || at.Retired.Seat != "judge" {
		t.Errorf("show evidence --anchor %s's retired = %+v (%v), want the bench's seat", cite, at.Retired, err)
	}
}

// THE ORACLE ENTERS EVERY CHANGE A REMOVAL REACHES UNDER THE REACHED GAP'S AUTHOR (actsOnGaps' reaches,
// as record.lensTurnActsOf does), whoever wrote it: the bench's retire answering G0 reaches G1, about
// the same anchor, and the bench's cut of a sentence takes G2's own marker; each is blue-respond's
// change on the reached gap, the act on G0 stays the bench's, and G0 gets no change of its own.
func TestTheLensTurnOracleEntersABenchRemovalUnderTheReachedGapsAuthor(t *testing.T) {
	const lens, blue = "red-lens-computation", "blue-respond"
	mint := func(gap string, about ...string) *record.Event {
		m := &recordpb.Mint{GapId: proto.String(gap)}
		if len(about) > 0 {
			m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_ANCHOR.Enum(), proto.String(about[0])
		}
		return recordtest.At(t, lens, "", m)
	}
	evs := []*record.Event{
		mint("G0", "K-x"), mint("G1", "K-x"), mint("G2"),
		recordtest.At(t, "judge", "", &recordpb.Retire{Anchors: []string{"K-x"}, Answers: proto.String("G0")}),                            // 3
		recordtest.At(t, "judge", "", &recordpb.BlueEdit{Old: proto.String("s."), New: proto.String(""), RemovedAnchors: []string{"G2"}}), // 4
	}
	acts, changes, _ := actsOnGaps(evs, nil)
	type at struct {
		seat string
		at   int
	}
	for gap, want := range map[string][2][]at{
		"G0": {{{"judge", 3}}, nil},
		"G1": {nil, {{blue, 3}}},
		"G2": {nil, {{blue, 4}}},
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
