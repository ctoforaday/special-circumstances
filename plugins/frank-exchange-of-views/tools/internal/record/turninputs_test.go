package record

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// EACH INPUT OF THE LENS'S TURN IS READ BY ITS OWN CONJUNCT (§III.B3): an edit that changed nothing, a
// coverage repeated, and a fate or a part another role wrote change no gap's subject; a remand readies
// the raiser only after the subject's close; the lens's closed sitting is its turn taken, and neither its
// open one nor its author's is. A retire answers the gap it names, an unnamed cut none.
func TestTheLensTurnsInputsConjuncts(t *testing.T) {
	const lens, lens2, blue = evLens, "red-lens-logic", "blue-respond"
	var evs []*Event
	var ids []int64
	at := func(seat string, body proto.Message) int64 {
		evs = append(evs, recordtest.At(t, seat, "", body))
		ids = append(ids, int64(len(evs)))
		return ids[len(ids)-1]
	}
	mint := func(seat, gap string, about recordpb.AboutKind, ref string) {
		at(seat, &recordpb.Mint{GapId: proto.String(gap), AboutKind: about.Enum(), AboutRef: proto.String(ref)})
	}
	part := func(seat, reason string) int64 {
		return at(seat, &recordpb.QuestionPart{PartId: proto.String("P1"), SupersedesCoverage: proto.String("1"), Coverage: recordpb.PartCoverage_PART_COVERAGE_COVERED.Enum(), Reason: proto.String(reason)})
	}
	fate := func(seat, reason string) int64 {
		return at(seat, &recordpb.Inquiry{InquiryId: proto.String("I1"), SupersedesStatus: proto.String("1"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED.Enum(), Reason: proto.String(reason)})
	}
	at(blue, &recordpb.Inquiry{InquiryId: proto.String("I1"), Question: proto.String("q"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()})
	at(blue, &recordpb.QuestionPart{PartId: proto.String("P1"), Text: proto.String("a part")})
	mint(lens, "G1", recordpb.AboutKind_ABOUT_KIND_SECTION, "Findings")
	mint(lens, "G2", recordpb.AboutKind_ABOUT_KIND_INQUIRY, "I1")
	mint(lens, "G7", recordpb.AboutKind_ABOUT_KIND_QUESTION, "P1")
	mint(lens2, "G6", recordpb.AboutKind_ABOUT_KIND_GAP, "G1")

	still := at(blue, &recordpb.BlueEdit{Old: proto.String("a"), New: proto.String("a"), Reopened: []string{"G1"}})
	first, again := part(blue, "c"), part(blue, "c")
	lensPart := part(lens, "another reason")
	fated, lensFate := fate(blue, "r"), fate(lens, "r2")
	cut := at(blue, &recordpb.BlueEdit{Old: proto.String("a"), New: proto.String(""), RemovedAnchors: []string{"G1"}})
	retired := at(blue, &recordpb.Retire{Claim: proto.String("c"), Anchors: []string{"C-1"}, Reason: proto.String("r"), Answers: proto.String("G1")})
	closed := at(lens, &recordpb.Close{GapId: proto.String("G1"), ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()})

	win := WindowIndex{latest: map[string]int64{}, of: map[*Event]recordsql.Window{}}
	for i, e := range evs {
		win.of[e] = recordsql.Window{ID: ids[i]}
	}
	acts := gapActsOf(evs, ids)
	turns := lensTurnActsOf(evs, ids, win, acts,
		map[string][]partySitting{"G2": {{red: true, start: 1001}, {red: true, open: true, start: 1002}, {start: 1003}}},
		map[string]string{"G2": lens}, map[string][]remandRow{"G6": {{eventID: closed - 1}, {eventID: closed + 50}}})
	has := func(as []gapAct, at int64) bool {
		return slices.ContainsFunc(as, func(a gapAct) bool { return a.at == at })
	}
	for _, c := range []struct {
		name string
		as   []gapAct
		at   int64
		want bool
	}{
		{"an edit that changed nothing is G1's turn", turns["G1"], still, false},
		{"a coverage is G7's turn", turns["G7"], first, true},
		{"a coverage repeated is G7's turn", turns["G7"], again, false},
		{"a part another role recorded is G7's turn", turns["G7"], lensPart, false},
		{"a fate is G2's turn", turns["G2"], fated, true},
		{"a fate another role recorded is G2's turn", turns["G2"], lensFate, false},
		{"an unnamed cut is G1's turn", turns["G1"], cut, true},
		{"an unnamed cut answers G1", acts["G1"], cut, false},
		{"a retire naming G1 answers it", acts["G1"], retired, true},
		{"the subject's close is G6's turn", turns["G6"], closed, true},
		{"a remand before the subject's close is G6's turn", turns["G6"], closed - 1, false},
		{"a remand after the subject's close is G6's turn", turns["G6"], closed + 50, true},
		{"the lens's closed sitting is a turn taken", turns["G2"], 1001, true},
		{"the lens's open sitting is a turn taken", turns["G2"], 1002, false},
		{"the author's sitting is the lens's turn taken", turns["G2"], 1003, false},
	} {
		if got := has(c.as, c.at); got != c.want {
			t.Errorf("%s: %v, want %v (%+v)", c.name, got, c.want, c.as)
		}
	}
	if authorActed([]gapAct{{seat: lens, at: 5}}, blue, 0, 9) || !authorActed([]gapAct{{seat: blue, at: 5}}, blue, 0, 9) {
		t.Error("an act is read as the author's by any seat's but the author's own")
	}
}

// A CHANGE THAT NAMES NO GAP IS NO ANSWER TO ONE (F-FATE): blue's fate, coverage or reaching cut on what a
// gap is about, naming none, leaves the gap unanswered and moves no exchange on it.
func TestAChangeNamingNoGapAnswersNone(t *testing.T) {
	unanswered := func(t *testing.T, b *stage, gap string) {
		t.Helper()
		evs, win := mustEvents(t, b.seed())
		a := blueAnswersOf(evs, win, map[string]bool{gap: true}, motionsAt(evs, win.IDs(evs), win))[gap]
		if a.answered() || a.at != 0 {
			t.Errorf("an unnamed change reads as the answer to %s: %+v", gap, a)
		}
	}
	about := func(gap string, kind recordpb.AboutKind, ref string) *recordpb.Mint {
		m := rawMint(gap)
		m.AboutKind, m.AboutRef = kind.Enum(), proto.String(ref)
		return m
	}
	base := func() *stage {
		return newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register("red-chair").
			registerAs("blue-respond", "blue-0").
			add("blue-respond", &recordpb.Inquiry{InquiryId: proto.String("I1"), Question: proto.String("q"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()}).
			add("blue-respond", &recordpb.QuestionPart{PartId: proto.String("P1"), Text: proto.String("a part")}).stop("blue-0").
			registerAs(evLens, "lens-0").add(evLens, about("G2", recordpb.AboutKind_ABOUT_KIND_INQUIRY, "I1")).
			add(evLens, about("G7", recordpb.AboutKind_ABOUT_KIND_QUESTION, "P1")).stop("lens-0").
			register("red-chair").dispatch(2, "blue-respond", "G-other").registerAs("blue-respond", "blue-1")
	}
	fate := &recordpb.Inquiry{InquiryId: proto.String("I1"), SupersedesStatus: proto.String("1"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED.Enum(), Reason: proto.String("r")}
	unanswered(t, base().add("blue-respond", fate).stop("blue-1"), "G2")
	unanswered(t, base().add("blue-respond", &recordpb.QuestionPart{PartId: proto.String("P1"), SupersedesCoverage: proto.String("1"),
		Coverage: recordpb.PartCoverage_PART_COVERAGE_COVERED.Enum(), Reason: proto.String("c")}).stop("blue-1"), "G7")

	x, err := Exchanges(base().add("blue-respond", fate).stop("blue-1").register("red-chair").seed(), DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	if g := x["G2"]; g == nil || g.pending.moved {
		t.Errorf("an unnamed fate moved G2: %+v", g)
	}

	reached := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingestCited().
		register("red-chair").dispatch(2, evLens).registerAs(evLens, "lens-mints").served(evLens, 2)
	reached = reached.computation("K-x", "s1").mintAbout(evLens, "G1", recordpb.CheckKind_CHECK_KIND_COMPUTATION, "K-x").
		stop("lens-mints").register("red-chair").blueCutsIn("G-other", "K-x")
	evs, win := mustEvents(t, reached.seed())
	a := blueAnswersOf(evs, win, map[string]bool{"G1": true}, motionsAt(evs, win.IDs(evs), win))["G1"]
	if a.metAt == 0 || a.at != 0 {
		t.Errorf("a reaching cut naming no gap: met at %d, answered at %d; want met and unanswered", a.metAt, a.at)
	}
	ids := win.IDs(evs)
	cutAt := a.metAt
	turn := func(answers string) bool {
		for _, e := range evs {
			if be, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok && win.Of(e).ID == cutAt {
				was := be.Answers
				defer func() { be.Answers = was }()
				if answers != "" {
					be.Answers = proto.String(answers)
				}
			}
		}
		turns := lensTurnActsOf(evs, ids, win, nil, nil, nil, nil)["G1"]
		return slices.ContainsFunc(turns, func(x gapAct) bool { return x.at == cutAt })
	}
	if !turn("") || turn("G1") {
		t.Error("a reaching cut is G1's lens's turn where it names no gap, and no turn where it names G1, which it answers")
	}
}
