package fuzz

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE LENS-TURN ORACLE READS BLUE'S EVIDENCE ACTS ON A GAP, AND THE RAISER'S AMEND (actsOnGaps): a citation placed as its
// answer, a lens's reading of that citation, and a retire or a pure cut that reaches it — through the
// anchor the gap is about, or a reading the gap carries — naming no gap; and a cut that took the gap's
// own marker (F21). Without them the oracle fails every plan that engages a lens a reaching retire or
// cut readied.
func TestTheLensTurnOracleReadsEvidenceActs(t *testing.T) {
	const lens, blue = "red-lens-evidence", "blue-respond"
	mint := func(gap string, about recordpb.AboutKind, ref string) *recordpb.Mint {
		return &recordpb.Mint{GapId: proto.String(gap), AboutKind: about.Enum(), AboutRef: proto.String(ref)}
	}
	evs := []*record.Event{
		recordtest.At(t, lens, "", mint("G1", recordpb.AboutKind_ABOUT_KIND_SECTION, "Findings")),
		recordtest.At(t, lens, "", mint("G2", recordpb.AboutKind_ABOUT_KIND_ANCHOR, "K-1")),
		recordtest.At(t, lens, "", mint("G3", recordpb.AboutKind_ABOUT_KIND_SECTION, "Findings")),
		recordtest.At(t, blue, "", &recordpb.Cite{Label: proto.String("C-1"), Answers: proto.String("G1")}),
		recordtest.At(t, lens, "", &recordpb.Verify{Anchor: proto.String("C-1")}),
		recordtest.At(t, blue, "", &recordpb.Retire{Anchors: []string{"K-1"}}),
		recordtest.At(t, blue, "", &recordpb.Retire{Anchors: []string{"C-2"}}),
		recordtest.At(t, lens, "", mint("G8", recordpb.AboutKind_ABOUT_KIND_ANCHOR, "K-8")),
		recordtest.At(t, lens, "", mint("G9", recordpb.AboutKind_ABOUT_KIND_SECTION, "Findings")),
		recordtest.At(t, blue, "", &recordpb.BlueEdit{Old: proto.String("A cut sentence."), New: proto.String(""), RemovedAnchors: []string{"K-8", "G9"}}),
		recordtest.At(t, lens, "", &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("restated")}),
		recordtest.At(t, "red-lens-logic", "", mint("G4", recordpb.AboutKind_ABOUT_KIND_GAP, "G3")),
		recordtest.At(t, lens, "", &recordpb.Amend{GapId: proto.String("G3"), Answers: proto.String("G4"), Problem: proto.String("restated")}),
		recordtest.At(t, lens, "", &recordpb.Regrade{GapId: proto.String("G3"), Answers: proto.String("G4")}),
		recordtest.At(t, lens, "", &recordpb.Amend{GapId: proto.String("G3"), AcceptanceCheck: proto.String("restated")}),
		recordtest.At(t, "red-chair", "", &recordpb.Close{GapId: proto.String("G3")}),
		recordtest.At(t, "judge", "", &recordpb.Amend{GapId: proto.String("G3"), Answers: proto.String("G4"), Problem: proto.String("stated")}),
		recordtest.At(t, "judge", "", &recordpb.Regrade{GapId: proto.String("G3")}),
		recordtest.At(t, lens, "", &recordpb.Close{GapId: proto.String("G3")}),
		recordtest.At(t, "red-lens-voice", "", mint("G5", recordpb.AboutKind_ABOUT_KIND_GAP, "G1")),
		recordtest.At(t, "red-lens-logic", "", mint("G6", recordpb.AboutKind_ABOUT_KIND_GAP, "G1")),
		recordtest.At(t, lens, "", &recordpb.Amend{GapId: proto.String("G1"), Answers: proto.String("G5"), Problem: proto.String("restated")}),
	}
	acts, changes, _ := actsOnGaps(evs, map[string][]string{"C-2": {"G3"}})
	for _, w := range []struct {
		name, gap, seat string
		at              int
		change          bool // a change to what the gap is about, naming no gap: its lens's turn, no act
	}{
		{"a citation placed as its answer", "G1", blue, 3, false},
		{"a reading of that citation", "G1", lens, 4, false},
		{"a retire of the anchor it is about", "G2", blue, 5, true},
		{"a retire of the anchor of a reading it carries", "G3", blue, 6, true},
		{"a cut taking the anchor it is about", "G8", blue, 9, true},
		{"a cut taking its own marker", "G9", blue, 9, true},
		// THE RAISER'S AMEND IS ITS ACT ON THE GAP (§III.B3): seed 6's lens amended its gap, and the oracle,
		// reading the mint as the lens's last act, held a plan that awaited blue's answer to the amend.
		{"the raiser's amend", "G1", lens, 10, false},
		{"the minter's amend naming a gap about its gap", "G4", lens, 12, false},
		{"the minter's regrade naming a gap about its gap", "G4", lens, 13, false},
		// AN ACT ON A GAP NAMING NO GAP CHANGES WHAT EACH GAP ABOUT IT IS ABOUT (§III.B7): its minter's
		// amend, regrade or close, or the bench's application, entered under the minter — the raiser's turn.
		{"the minter's amend naming no gap, on a gap about its gap", "G4", lens, 14, true},
		{"the bench's application of a statement, on the gap", "G3", lens, 16, false},
		{"the bench's application of a statement, on the gap it answers", "G4", lens, 16, false},
		{"the bench's restore of the gap, on a gap about it", "G4", lens, 17, true},
		{"the bench's restore of the gap, its own act there", "G3", "judge", 17, false},
		{"the minter's close, on a gap about its gap", "G4", lens, 18, true},
		{"the minter's amend answering another gap about its gap", "G6", lens, 21, true},
		{"the minter's amend answering a gap about its gap, there", "G5", lens, 21, false},
	} {
		in, other := acts, changes
		if w.change {
			in, other = changes, acts
		}
		for _, a := range other[w.gap] {
			if a.at == w.at {
				t.Errorf("%s is read on %s in the wrong list: an act names its gap, a change names none", w.name, w.gap)
			}
		}
		if !slices.ContainsFunc(in[w.gap], func(a struct {
			seat string
			at   int
		}) bool {
			return a.seat == w.seat && a.at == w.at
		}) {
			t.Errorf("%s is not read as an act on %s: %+v", w.name, w.gap, acts[w.gap])
		}
	}
	// A CARRY OF THE GAP'S CLOSE BY THE CHAIR IS NO CHANGE TO IT: nothing reaches the gap about it.
	for _, a := range slices.Concat(acts["G4"], changes["G4"]) {
		if a.at == 15 {
			t.Errorf("the chair's carried close of G3 is read on G4: %+v", a)
		}
	}
}

// THE ORACLE READS THE CLOSE OF THE GAP A GAP IS ABOUT, by its minter or by the bench, and a remand after it,
// each as its author's change and neither as a floor; a remand before it stays the floor.
func TestTheLensTurnOracleReadsAClosedSubject(t *testing.T) {
	const author, raiser = "red-lens-evidence", "red-lens-logic"
	mint := func(seat, gap, on string) *record.Event {
		m := &recordpb.Mint{GapId: proto.String(gap)}
		if on != "" {
			m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), proto.String(on)
		}
		return recordtest.At(t, seat, "", m)
	}
	ruled := func(docketing string, d recordpb.Disposition) *record.Event {
		return recordtest.At(t, "judge", "", &recordpb.MotionRule{Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: proto.String(docketing), Disposition: d.Enum()}}})
	}
	docketed := func(id, gap string) *record.Event {
		return recordtest.At(t, "red-chair", "", &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(gap)})
	}
	upheld := func(p recordpb.PositionRuling, gaps ...string) *record.Event {
		return recordtest.At(t, "judge", "", &recordpb.MotionRule{MotionId: proto.String("M-9"), Ruling: &recordpb.MotionRule_Position{Position: &recordpb.PositionHearing{Ruling: p.Enum(), GapIds: gaps}}})
	}
	evs := []*record.Event{
		mint(author, "G1", ""), mint(raiser, "G2", "G1"), mint(author, "G3", ""), mint(raiser, "G4", "G3"),
		docketed("D-1", "G2"), ruled("D-1", recordpb.Disposition_DISPOSITION_REMANDED), // 5
		recordtest.At(t, author, "", &recordpb.Close{GapId: proto.String("G1")}), // 6
		docketed("D-2", "G3"), ruled("D-2", recordpb.Disposition_DISPOSITION_NOT_A_DEFECT), // 8
		upheld(recordpb.PositionRuling_POSITION_RULING_UPHELD, "G2"), // 9
		docketed("D-3", "G4"), ruled("D-3", recordpb.Disposition_DISPOSITION_REMANDED), // 11
		upheld(recordpb.PositionRuling_POSITION_RULING_OVERRULED, "G4"),          // 12
		recordtest.At(t, author, "", &recordpb.Close{GapId: proto.String("G1")}), // 13, no first close
	}
	acts, remanded := gapActs{}, remandRulings(evs)
	readClosedSubjects(evs, acts, remanded)
	for gap, want := range map[string][]int{"G1": nil, "G2": {6, 9}, "G3": nil, "G4": {8, 11}} {
		var got []int
		for _, a := range acts[gap] {
			got = append(got, a.at)
			if a.seat != author {
				t.Errorf("%s's turn at %d is %s's change, want its author's", gap, a.at, a.seat)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s's raiser is given its turn at %v, want %v", gap, got, want)
		}
	}
	if remanded["G2"] != 5 || remanded["G4"] != 0 {
		t.Errorf("the floors are %v, want G2's remand before the close (5) and none for G4", remanded)
	}
}
