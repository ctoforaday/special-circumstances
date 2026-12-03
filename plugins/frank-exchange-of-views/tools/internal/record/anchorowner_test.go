package record

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// ONE LENS OWNS A COMPUTATION NOBODY JUDGED (anchorOwnerOf): the computation lens. Its work list is the
// only one offering the computation; the computation stays on the record for every lens, `not_judged`.
func TestAComputationIsOfferedToItsOwnerAlone(t *testing.T) {
	for _, c := range []struct {
		name  string
		cast  []string
		owner string
	}{
		{"computation cast", []string{compLens, evLens, outsideLens}, compLens},
	} {
		t.Run(c.name, func(t *testing.T) {
			seats := append(append([]string{}, c.cast...), "red-chair", "blue-respond", "judge")
			b := newStage(t).cast(seats...).ingest().register("red-chair").computation("K-1", "s1")
			for _, lens := range c.cast {
				b.register(lens)
			}
			run := b.seed()
			for _, lens := range c.cast {
				_, listed := itemNaming(sittingOfRunT(t, run, "lens", lens), "computation K-1 is on the record and nobody has judged")
				if want := lens == c.owner; listed != want {
					t.Errorf("%s's work list offers the unjudged computation = %v, want %v", lens, listed, want)
				}
			}
			// The computation is on the record for every lens: `show evidence` lists it, not judged.
			raw, err := EvidenceJSONBytes(run)
			if err != nil {
				t.Fatal(err)
			}
			var ev EvidenceJSON
			if err := json.Unmarshal(raw, &ev); err != nil || len(ev.Computations) != 1 || ev.Computations[0].Soundness != SoundnessNotJudged {
				t.Errorf("show evidence computations = %+v (%v), want K-1 listed not judged", ev.Computations, err)
			}
		})
	}
}

// ONE LENS OWNS A CITATION NOBODY VERIFIED (anchorOwnerOf, gblock 2026-10-25): the evidence lens. Its
// work list is the only one offering the citation, and the citation keeps it from retiring
// (lensOwesOf); `show evidence` lists it with no verification, for every lens.
func TestACitationIsOfferedToItsOwnerAlone(t *testing.T) {
	for _, c := range []struct {
		name  string
		cast  []string
		owner string
	}{
		{"evidence cast", []string{compLens, evLens, outsideLens}, evLens},
	} {
		t.Run(c.name, func(t *testing.T) {
			seats := append(append([]string{}, c.cast...), "red-chair", "blue-respond", "judge")
			b := newStage(t).cast(seats...).ingestCited().register("red-chair").cite("C-1")
			for _, lens := range c.cast {
				b.register(lens)
			}
			run := b.seed()
			fam, err := FamilyOf(run)
			if err != nil {
				t.Fatal(err)
			}
			ids := fam.At.IDs(fam.Events)
			debts := lensOwesOf(fam.Events, ids, fam.At, sittingAnswersT(t, run), nil, owedBlockersOf(fam.Events, ids, fam.At, sittingAnswersT(t, run), nil, nil, nil))
			for _, lens := range c.cast {
				_, listed := itemNaming(sittingOfRunT(t, run, "lens", lens), "citation C-1 is on the record and nobody has read its source")
				want := lens == c.owner
				if listed != want {
					t.Errorf("%s's work list offers the unverified citation = %v, want %v", lens, listed, want)
				}
				if owes := slices.Contains(debts[lens], "unchecked C-1"); owes != want {
					t.Errorf("%s owes the unverified citation = %v, want %v: %q", lens, owes, want, debts[lens])
				}
			}
			raw, err := EvidenceJSONBytes(run)
			if err != nil {
				t.Fatal(err)
			}
			var ev EvidenceJSON
			if err := json.Unmarshal(raw, &ev); err != nil || len(ev.Sources) != 1 || ev.Sources[0].Anchor != "C-1" || len(ev.Sources[0].Verified) != 0 {
				t.Errorf("show evidence sources = %+v (%v), want C-1 listed with no verification", ev.Sources, err)
			}
		})
	}
}

// ONE DEFINITION OF WHO OWES AN ANCHOR'S CHECK. For each anchor kind, the lens a never-checked
// anchor's work-list item goes to, the lens it keeps from retiring, and the owner of the blocker a
// reopened one raises are one seat.
func TestOneOwnerPerAnchorKind(t *testing.T) {
	for _, c := range []struct {
		name                       string
		cast                       []string
		citation, computationOwner string
	}{
		{"every lens", []string{compLens, evLens, outsideLens}, evLens, compLens},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := anchorOwnerOf(false); got != c.citation {
				t.Errorf("anchorOwnerOf(citation) = %q, want %q", got, c.citation)
			}
			if got := anchorOwnerOf(true); got != c.computationOwner {
				t.Errorf("anchorOwnerOf(computation) = %q, want %q", got, c.computationOwner)
			}
			seats := append(append([]string{}, c.cast...), "red-chair", "blue-respond", "judge")
			// C-1 and K-1 nobody checked; C-2 and K-2 checked by a lens that owns neither, then reopened.
			b := newStage(t).cast(seats...).ingestCited().register("red-chair")
			for _, lens := range c.cast {
				b.sit(2, lens)
			}
			b.cite("C-1").computation("K-1", "s1").cite("C-2").supports(outsideLens, "C-2").
				computation("K-2", "s2").reproduce(outsideLens, "K-2", "s2", recordpb.Rerun_RERUN_REPRODUCED, recordpb.Soundness_SOUNDNESS_SOUND).reopen("C-2", "K-2")
			run := b.seed()
			fam, err := FamilyOf(run)
			if err != nil {
				t.Fatal(err)
			}
			ids := fam.At.IDs(fam.Events)
			debts := lensOwesOf(fam.Events, ids, fam.At, sittingAnswersT(t, run), nil, owedBlockersOf(fam.Events, ids, fam.At, sittingAnswersT(t, run), nil, nil, nil))
			reopened := map[string]string{}
			for _, bl := range reopenedOf(t, run) {
				reopened[bl.Subject] = bl.Owner
			}
			for _, k := range []struct {
				owner, never, item, debt, again string
			}{
				{c.citation, "C-1", "citation C-1 is on the record and nobody has read its source", "unchecked C-1", "C-2"},
				{c.computationOwner, "K-1", "computation K-1 is on the record and nobody has judged", "unchecked K-1", "K-2"},
			} {
				if got := reopened[k.again]; got != k.owner {
					t.Errorf("reopened %s's blocker is owned by %q, want %q", k.again, got, k.owner)
				}
				for _, lens := range c.cast {
					want := lens == k.owner
					if _, listed := itemNaming(sittingOfRunT(t, run, "lens", lens), k.item); listed != want {
						t.Errorf("%s's work list offers %s = %v, want %v", lens, k.never, listed, want)
					}
					if owes := slices.Contains(debts[lens], k.debt); owes != want {
						t.Errorf("%s owes %s = %v, want %v: %q", lens, k.never, owes, want, debts[lens])
					}
				}
			}
		})
	}
}

// compLens is the computation lens: the owner of every unjudged computation.
const compLens = "red-lens-computation"
