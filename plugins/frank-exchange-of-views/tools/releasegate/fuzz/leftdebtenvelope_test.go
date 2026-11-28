package fuzz

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// A LEFT DEBT'S REFUSAL AND THE ITEMS IT IS OVER ARE ONE RECORD'S: a seat sitting alongside can move a
// lens's list between the record's refusal of its envelope and the read of what that refusal is over
// (refusedOverLeftDebt) — any seat's unsourced_claim on the sentence ends every lens's `absent` debt
// on it, and blue's cite while the citation owner sits is that sitting's to check. Each test lands
// that act between the two reads, where a sweep's concurrent seats land it at will.

// stageLeftDebt is a runner whose lens sits owing one reading debt it leaves standing: its found
// source read `absent` on an uncited sentence, which it returns. blue-respond sits beside it.
func stageLeftDebt(t *testing.T, lens string) (*runner, string) {
	t.Helper()
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	r.sit("blue", "blue-respond")
	r.sit("lens", lens)
	s := foundSourceSentences[0]
	if r.readFound(lens, foundSourceURL(lens), s, "absent") == 0 {
		t.Fatalf("the lens's reading: %s", r.actErr)
	}
	r.leaveDebt(lens)
	refusal, err := record.EnvelopeRefusal(r.run(), lens, true)
	if _, stands := r.debtOf(lens, s); !stands || err != nil || !strings.Contains(refusal, "1 blocking item(s)") || !strings.Contains(refusal, "reading of ") {
		t.Fatalf("the lens's `absent` reading leaves no debt that alone refuses its envelope (%v): %q", err, refusal)
	}
	return r, s
}

// landOnce is a betweenRefusalAndItsItems that lands act the first time it is called, and nothing after.
func landOnce(r *runner, act func()) {
	r.betweenRefusalAndItsItems = func(string) {
		r.betweenRefusalAndItsItems = nil
		act()
	}
}

func TestALeftDebtASiblingEndsUnderTheEnvelopesCheckIsNoItemLeftStanding(t *testing.T) {
	const lens, sibling = "red-lens-dark-side", "red-lens-computation"
	r, s := stageLeftDebt(t, lens)
	r.sit("lens", sibling)
	landOnce(r, func() { r.mintUnsourcedOnDebt(sibling, s) })
	admitted := r.envelopeEnds(lens)
	if r.actErr != "" {
		t.Fatalf("the sibling's unsourced_claim on the sentence landed under the envelope's check, and the drive failed: %s", r.actErr)
	}
	if _, stands := r.debtOf(lens, s); stands {
		t.Fatal("the sibling's unsourced_claim quoting the sentence left the lens's debt on it standing")
	}
	if !admitted || r.reading.envelopesRefusedOnDebt != 0 {
		t.Errorf("with its debt ended the lens's envelope reads admitted %v, refused on a left debt %d — want the record's last answer, which admits it", admitted, r.reading.envelopesRefusedOnDebt)
	}
}

func TestAnItemLandingUnderALeftDebtsEnvelopeCheckIsAnsweredAndTheDebtLeft(t *testing.T) {
	r, s := stageLeftDebt(t, citationOwner)
	landOnce(r, func() { r.citeAs(t, "blue-respond", "The cost is rising over time", "/under-the-check") })
	admitted := r.envelopeEnds(citationOwner)
	if r.actErr != "" {
		t.Fatalf("blue's cite landed under the envelope's check, and the drive failed: %s", r.actErr)
	}
	if n := len(r.unchecked()); n != 0 {
		t.Errorf("%d citation(s) stand unchecked after the owner's envelope: a list holding one beside the debt was read as the debt alone", n)
	}
	if _, stands := r.debtOf(citationOwner, s); !stands || admitted || r.reading.envelopesRefusedOnDebt != 1 || r.debtLeftBy(citationOwner) {
		t.Errorf("after the owner checked the citation: debt stands %v, admitted %v, refused on a left debt %d, mark unspent %v — want the debt left, the envelope refused over it once, the mark spent",
			stands, admitted, r.reading.envelopesRefusedOnDebt, r.debtLeftBy(citationOwner))
	}
}

// THE ANSWER RETURNED IS THE LAST ONE ASKED, whichever way the list moved under the read of its items:
// the envelope's four passes answer a moved list only while one is left, so the last check's answer
// is the record's own.
func TestARefusalWhoseItemsMovedUnderTheirReadIsAskedAgain(t *testing.T) {
	t.Run("the debt ended", func(t *testing.T) {
		const lens, sibling = "red-lens-dark-side", "red-lens-computation"
		r, s := stageLeftDebt(t, lens)
		r.sit("lens", sibling)
		landOnce(r, func() { r.mintUnsourcedOnDebt(sibling, s) })
		refusal, left, err := r.refusedOverLeftDebt(lens)
		if err != nil || r.actErr != "" || refusal != "" || left {
			t.Fatalf("with its debt ended under the read, the lens's envelope reads left %v, refused %q (%v, %s) — want the record's last answer, which admits it", left, refusal, err, r.actErr)
		}
	})
	t.Run("an item landed", func(t *testing.T) {
		r, _ := stageLeftDebt(t, citationOwner)
		var label string
		landOnce(r, func() { label = r.citeAs(t, "blue-respond", "The cost is rising over time", "/beside-the-debt") })
		refusal, left, err := r.refusedOverLeftDebt(citationOwner)
		if err != nil || r.actErr != "" || left || !r.debtLeftBy(citationOwner) {
			t.Fatalf("with citation %s unchecked beside the debt, the envelope reads refused over the left debt alone %v, the mark unspent %v (%v, %s)", label, left, r.debtLeftBy(citationOwner), err, r.actErr)
		}
		if !strings.Contains(refusal, "2 blocking item(s)") || !strings.Contains(refusal, "reading of ") || !strings.Contains(refusal, label) {
			t.Fatalf("the refusal returned is not the one over the debt and citation %s both: %q", label, refusal)
		}
	})
}
