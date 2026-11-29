package record

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// EVERY ACT ON A GAP IS READ, AND NOTHING ELSE IS (plans/findings-fold.md §III.B3, T-B45). Each row
// of acts is one act a party records on a gap, naming the gap in its own field; gapActsOf must place
// it on that gap. Each row of turns changes what a gap is about without naming it: the raiser's turn
// (lensTurnActsOf), entered under the subject's author, and NO act on the gap — no answer, no exchange
// spent. A row deleted from either fold fails here. The non-acts at the end name no gap, or a gap's
// id only as prose, and a proposal is neither an act nor a turn.
func TestEveryActOnAGapIsRead(t *testing.T) {
	const lens, blue = evLens, "blue-respond"
	const lens2 = "red-lens-logic"
	mint := func(gap string, about recordpb.AboutKind, ref string) *recordpb.Mint {
		return &recordpb.Mint{GapId: proto.String(gap), AboutKind: about.Enum(), AboutRef: proto.String(ref)}
	}
	proposal := func(q string) *recordpb.Inquiry {
		return &recordpb.Inquiry{InquiryId: proto.String(q), Question: proto.String("q"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()}
	}
	fate := func(q string, s recordpb.InquiryStatus, reason, answers string) *recordpb.Inquiry {
		f := &recordpb.Inquiry{InquiryId: proto.String(q), SupersedesStatus: proto.String("1"), Status: s.Enum(), Reason: proto.String(reason)}
		if answers != "" {
			f.Answers = proto.String(answers)
		}
		return f
	}
	part := func(id string, cov recordpb.PartCoverage, reason, answers string) *recordpb.QuestionPart {
		p := &recordpb.QuestionPart{PartId: proto.String(id), SupersedesCoverage: proto.String("1"), Coverage: cov.Enum(), Reason: proto.String(reason)}
		if answers != "" {
			p.Answers = proto.String(answers)
		}
		return p
	}
	split := func(id, answers string) *recordpb.QuestionPart {
		p := &recordpb.QuestionPart{PartId: proto.String(id), Text: proto.String("a part")}
		if answers != "" {
			p.Answers = proto.String(answers)
		}
		return p
	}
	base := []struct {
		seat string
		body proto.Message
	}{
		{blue, proposal("I1")},
		{blue, proposal("I2")},
		{blue, split("P1", "")},
		{lens, mint("G1", recordpb.AboutKind_ABOUT_KIND_SECTION, "Findings")},
		{lens, mint("G2", recordpb.AboutKind_ABOUT_KIND_INQUIRY, "I1")},
		// Sections the tool composes from fates, named as a seat might type them: the key folds case
		// and space, as it does for every reader of a heading.
		{lens, mint("G4", recordpb.AboutKind_ABOUT_KIND_SECTION, "research  Areas")},
		{lens, mint("G5", recordpb.AboutKind_ABOUT_KIND_SECTION, "Future research directions")},
		{lens, mint("G7", recordpb.AboutKind_ABOUT_KIND_QUESTION, "P1")},
		{lens, mint("G8", recordpb.AboutKind_ABOUT_KIND_QUESTION, "")},
		// A gap about G1, raised by another lens: G1's minter is its author.
		{lens2, mint("G6", recordpb.AboutKind_ABOUT_KIND_GAP, "G1")},
	}
	type row struct {
		name, seat, gap string
		body            proto.Message
	}
	acts := []row{
		{"a regrade", lens, "G1", &recordpb.Regrade{GapId: proto.String("G1"), Basis: proto.String("b")}},
		{"a close", lens, "G1", &recordpb.Close{GapId: proto.String("G1"), ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
		{"a closing", blue, "G1", &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("t")}},
		{"an edit answering it", blue, "G1", &recordpb.BlueEdit{Answers: proto.String("G1"), Old: proto.String("a"), New: proto.String("a")}},
		{"a computation answering it", blue, "G1", &recordpb.Computation{Argv: []string{"python3", "script.py"}, Basis: recordpb.Basis_BASIS_REPRODUCIBLE.Enum(), ComputationId: proto.String("P1"), Answers: proto.String("G1")}},
		{"a judgement of a computation answering it", lens, "G1", &recordpb.Reproduce{ComputationId: proto.String("P1")}},
		{"a citation placed as its answer", blue, "G1", &recordpb.Cite{Label: proto.String("C-1"), Answers: proto.String("G1")}},
		{"a reading of a citation answering it", lens, "G1", &recordpb.Verify{Anchor: proto.String("C-1")}},
		{"a fate naming the gap about its inquiry", blue, "G2", fate("I1", recordpb.InquiryStatus_INQUIRY_STATUS_UNDERWAY, "r", "G2")},
		{"a fate naming the gap about a section it prints", blue, "G4", fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED, "x", "G4")},
		{"a fate repeated, naming the gap", blue, "G4", fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED, "x", "G4")},
		{"a coverage naming the gap about its part", blue, "G7", part("P1", recordpb.PartCoverage_PART_COVERAGE_COVERED, "c", "G7")},
		{"a split naming the gap about the question", blue, "G8", split("P2", "G8")},
		// THE MINTER'S REGRADE NAMING A GAP ABOUT ITS GAP is its act on its gap and its answer on the
		// other (Regrade.answers).
		{"a regrade of the gap it is about, naming it", lens, "G6", &recordpb.Regrade{GapId: proto.String("G1"), Answers: proto.String("G6"), Basis: proto.String("b")}},
		{"an amend of the gap it is about, naming it", lens, "G6", &recordpb.Amend{GapId: proto.String("G1"), Answers: proto.String("G6"), Problem: proto.String("p2"), Basis: proto.String("b")}},
		{"the bench's amend of the gap it is about, naming it", "bench", "G6", &recordpb.Amend{GapId: proto.String("G1"), Answers: proto.String("G6"), Problem: proto.String("p6"), Basis: proto.String("b")}},
		{"an amend of its own gap", lens, "G1", &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("p3"), Basis: proto.String("b")}},
	}
	turns := []row{
		{"a fate changed on the inquiry it is anchored on", blue, "G2", fate("I1", recordpb.InquiryStatus_INQUIRY_STATUS_REFUTED, "r2", "")},
		{"a fate changed that the section it is anchored on prints", blue, "G4", fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED, "x, narrowed", "")},
		{"a fate moving its inquiry out of the section it is anchored on", blue, "G4", fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_DEFERRED, "d", "")},
		{"a reason changed that the section it is anchored on prints", blue, "G5", fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_DEFERRED, "d, narrowed", "")},
		{"a coverage changed on its part", blue, "G7", part("P1", recordpb.PartCoverage_PART_COVERAGE_EXCLUDED, "e", "")},
		{"a part split out of the question", blue, "G8", split("P3", "")},
		// THE BENCH'S APPLICATION IS A CHANGE OF THE SUBJECT: the raiser's turn on every other gap on
		// it, entered under the subject's author. It names G9, the gap its ruling applies.
		{"the bench's edit changing the gap's sentence", "bench", "G1", &recordpb.BlueEdit{Answers: proto.String("G9"), Old: proto.String("a"), New: proto.String("b"), Reopened: []string{"G1"}}},
		// A CHANGE TO THE GAP IT IS ABOUT THAT NAMES IT NOT is its raiser's turn, entered under its
		// author — that gap's minter — whoever wrote it: an amend, a regrade, and the bench's application.
		{"an amend of the gap it is about, naming nothing", lens, "G6", &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("p4"), Basis: proto.String("b")}},
		{"a regrade of the gap it is about, naming nothing", lens, "G6", &recordpb.Regrade{GapId: proto.String("G1"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("b")}},
		{"the bench's amend of the gap it is about, naming another", "bench", "G6", &recordpb.Amend{GapId: proto.String("G1"), Answers: proto.String("G9"), Problem: proto.String("p5"), Basis: proto.String("b")}},
	}
	var evs []*Event
	var ids []int64
	at := func(seat string, body proto.Message) int64 {
		evs = append(evs, recordtest.At(t, seat, "", body))
		ids = append(ids, int64(len(evs)))
		return ids[len(ids)-1]
	}
	for _, b := range base {
		at(b.seat, b.body)
	}
	actAt := make([]int64, len(acts))
	for i, r := range acts {
		actAt[i] = at(r.seat, r.body)
	}
	turnAt := make([]int64, len(turns))
	for i, r := range turns {
		turnAt[i] = at(r.seat, r.body)
	}
	unrelated := []int64{
		at(lens, &recordpb.Log{Text: proto.String("G1 is wrong")}),
		at(blue, &recordpb.BlueEdit{Old: proto.String("G1"), New: proto.String("b")}),
		at(lens, &recordpb.Reproduce{ComputationId: proto.String("K-unknown")}),
		// A READING MOVES NO TURN ON A GAP: only its citation's answer does.
		at(blue, &recordpb.Cite{Label: proto.String("C-2")}),
		at(lens, &recordpb.Verify{Anchor: proto.String("C-2")}),
		// A fate repeating its inquiry's previous record word for word, naming nothing.
		at(blue, fate("I2", recordpb.InquiryStatus_INQUIRY_STATUS_DEFERRED, "d, narrowed", "")),
		// A PROPOSAL IS NO ACT AND NO TURN: the raiser answers it in its window.
		at(blue, &recordpb.Motion{MotionId: proto.String("M1"), Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}}}),
		at(blue, &recordpb.Motion{MotionId: proto.String("M2"), Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
			Act: &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: proto.String("G1"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("b")}}}),
	}
	// No retire is here, so no whole index is needed: a reaching retire is read off the record's rows
	// (TestAReachingRetireIsTheLensTurnOnTheGap).
	got := gapActsOf(evs, ids)
	turned := lensTurnActsOf(evs, ids, WindowIndex{}, got, nil, nil, nil)
	has := func(as []gapAct, at int64, seat string) bool {
		return slices.ContainsFunc(as, func(a gapAct) bool { return a.at == at && a.seat == seat })
	}
	for i, r := range acts {
		if !has(got[r.gap], actAt[i], r.seat) {
			t.Errorf("%s by %s is not read as an act on %s: %+v", r.name, r.seat, r.gap, got[r.gap])
		}
	}
	if !has(got["G1"], actAt[slices.IndexFunc(acts, func(r row) bool { return r.name == "a regrade of the gap it is about, naming it" })], lens) {
		t.Errorf("the minter's regrade naming G6 is not read as its act on its own gap G1: %+v", got["G1"])
	}
	// THE ACT THAT NAMES A GAP ANSWERS IT AND IS NO TURN ON IT: the bench's amend naming G6 is no turn
	// of G6's raiser's entered under G6's author.
	for i, r := range acts {
		if r.seat == "bench" && has(turned[r.gap], actAt[i], lens) {
			t.Errorf("%s is read as %s's raiser's turn as well as its answer: %+v", r.name, r.gap, turned[r.gap])
		}
	}
	// A FATE THAT MOVES ITS INQUIRY CHANGES BOTH SECTIONS: the one it leaves and the one it enters.
	for i, r := range turns {
		if r.name == "a fate moving its inquiry out of the section it is anchored on" && !has(turned["G5"], turnAt[i], blue) {
			t.Errorf("a fate moving I2 into Future research directions is not read as G5's raiser's turn: %+v", turned["G5"])
		}
	}
	// THE CLOSE OF THE GAP IT IS ABOUT is its raiser's turn, entered under its author, and the minter's act
	// on its own gap (acts).
	if at := actAt[slices.IndexFunc(acts, func(r row) bool { return r.name == "a close" })]; !has(turned["G6"], at, lens) || has(got["G6"], at, lens) {
		t.Errorf("the close of G1, which G6 is about, is not read as G6's raiser's turn and no answer: turns %+v, acts %+v", turned["G6"], got["G6"])
	}
	for i, r := range turns {
		author := blue
		if r.gap == "G6" {
			author = lens // G6 is about G1, whose minter is its author
		}
		if !has(turned[r.gap], turnAt[i], author) {
			t.Errorf("%s by %s is not read as %s's raiser's turn under its author %s: %+v", r.name, r.seat, r.gap, author, turned[r.gap])
		}
		for g, as := range got {
			// the act on G1 itself is G1's: an amend, a regrade or a close of the gap G6 is about
			if g != "G9" && g != actedOnGap(r.body) && slices.ContainsFunc(as, func(a gapAct) bool { return a.at == turnAt[i] }) {
				t.Errorf("%s names no gap and is read as an act on %s — a change to the subject is the raiser's turn, never the author's answer", r.name, g)
			}
		}
	}
	// A FATE IS NO ACT ON A GAP ABOUT TEXT IT DOES NOT CHANGE: G1 is about a section blue writes.
	for _, as := range [][]gapAct{got["G1"], turned["G1"]} {
		for _, a := range as {
			if _, fate := recordpb.BodyAs[*recordpb.Inquiry](evs[a.at-1]); fate {
				t.Errorf("a fate (event %d) is read as an act or a turn on G1, about a section no fate prints", a.at)
			}
		}
	}
	for _, m := range []map[string][]gapAct{got, turned} {
		for g, as := range m {
			for _, a := range as {
				if slices.Contains(unrelated, a.at) {
					t.Errorf("event %d is neither an act nor a change of a subject and is read on %s", a.at, g)
				}
			}
		}
	}
	if len(got["G3"]) != 0 {
		t.Errorf("a gap's own mint is read as an act on it: %+v", got["G3"])
	}
}

// A SUBJECT CLOSES ONCE: the place a gap's subject gap closed is its first close's, by its minter or the
// bench, and a carry of the close moves it nowhere. A ruling that closes nothing is no close, and a gap
// about anything but a gap has no entry.
func TestASubjectClosesAtItsFirstClose(t *testing.T) {
	lens, lens2 := "red-lens-evidence", "red-lens-logic"
	mint := func(id, on string) *recordpb.Mint {
		m := &recordpb.Mint{GapId: proto.String(id)}
		if on != "" {
			m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), proto.String(on)
		}
		return m
	}
	ruling := func(id string, d recordpb.Disposition) *recordpb.MotionRule {
		return &recordpb.MotionRule{Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: proto.String(id), Disposition: d.Enum()}}}
	}
	docketing := func(id, gap string) *recordpb.Docketing {
		return &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(gap)}
	}
	closed := func(gap string) *recordpb.Close {
		return &recordpb.Close{GapId: proto.String(gap), ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}
	}
	evs := []*Event{
		recordtest.At(t, lens, "", mint("G1", "")), recordtest.At(t, lens, "", mint("G2", "")), recordtest.At(t, lens, "", mint("G3", "")),
		recordtest.At(t, lens2, "", mint("G11", "G1")), recordtest.At(t, lens2, "", mint("G12", "G2")), recordtest.At(t, lens2, "", mint("G13", "G3")),
		recordtest.At(t, "red-chair", "", docketing("D1", "G2")), recordtest.At(t, "red-chair", "", docketing("D2", "G3")),
		recordtest.At(t, "judge", "", ruling("D2", recordpb.Disposition_DISPOSITION_REMANDED)), // 9
		recordtest.At(t, lens, "", closed("G1")),                                               // 10
		recordtest.At(t, "judge", "", ruling("D1", recordpb.Disposition_DISPOSITION_MOOT)),     // 11
		recordtest.At(t, "red-chair", "", closed("G1")),                                        // 12, a carry
		recordtest.At(t, "red-chair", "", closed("G2")),                                        // 13, a carry
	}
	ids := make([]int64, len(evs))
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if got, want := subjectClosesOf(evs, ids), map[string]int64{"G11": 10, "G12": 11}; !maps.Equal(got, want) {
		t.Errorf("the closes of the gaps' subjects = %v, want %v", got, want)
	}
}

// THE AUTHOR OF A REMANDED GAP WHOSE SUBJECT IS CLOSED IS NAMED A PROPOSAL where the record takes one, and
// in no other state: each condition alone withholds it.
func TestAProposalOnAClosedSubjectsGapIsNamedOnlyWhereItIsAdmitted(t *testing.T) {
	const named = "The act left to you is a proposal"
	for _, c := range []struct {
		name       string
		g          WorkGapState
		dispatched int64
		want       bool
	}{
		{"admitted", WorkGapState{exchanged: true, remandRuled: 5}, 6, true},
		{"no counted exchange", WorkGapState{remandRuled: 5}, 6, false},
		{"a ruling's tombstone", WorkGapState{exchanged: true, remandRuled: 5, rulingTombstone: &RulingTombstone{}}, 6, false},
		{"dispatched before the remand", WorkGapState{exchanged: true, remandRuled: 5}, 4, false},
	} {
		if got := proposalOnClosed(c.g, c.dispatched); strings.Contains(got, named) != c.want {
			t.Errorf("%s: %q, want a proposal named: %t", c.name, got, c.want)
		}
	}
}
