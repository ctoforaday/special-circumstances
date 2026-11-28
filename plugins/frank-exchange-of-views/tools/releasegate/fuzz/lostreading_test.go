package fuzz

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE DEBT WHOSE SENTENCE A SUB-BOUND EDIT TOOK OUT: the drawn edit swaps a 16-character phrasing
// of lane 2's sentence, under the lost-quote lookup's floor (F10), so a lens's found reading of that
// sentence is lost with no edit named — and the sentence the edit left is still the debt's: the
// item names it, and the lens clears the debt by reading a source against it, in the sitting after
// the edit and in the sitting the reading was made in (a fresh url against the reworded sentence is
// no retry).
func TestASubBoundEditLeavesTheDebtTheCurrentSentenceClears(t *testing.T) {
	const blue, lens = "blue-respond", "red-lens-voice"
	line := "The cost is rising over time across the whole sampled corpus."
	const left = "The cost is climbing sharply across the whole sampled corpus"
	stage := func(t *testing.T) (*runner, string) {
		r := stagedRunner(t)
		if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
			t.Fatalf("record the lanes' parts: %v", err)
		}
		r.sit("lens", lens)
		url := foundSourceURL(lens)
		if r.readFound(lens, url, line, "refutes") == 0 {
			t.Fatalf("the reading: %s", r.actErr)
		}
		r.sit("blue", blue)
		if _, ok := r.do("edit", blue).set("--quote", "rising over time").set("--new", "climbing sharply").
			set("--reason", "fuzz edit: sharper phrasing, answering no gap").admit(); !ok {
			t.Fatalf("blue's edit: %s", r.actErr)
		}
		b, stands := r.debtOf(lens, line)
		if !stands || b.Lost() != 0 || b.Reworded() != left || !strings.Contains(b.WorkItem(), "changed that sentence to \""+left+"\"") || strings.Contains(b.WorkItem(), "blue's edit at event") {
			t.Fatalf("after the sub-bound edit the debt stands %v, lost %d, reworded %q: want standing, no edit named, the item naming %q\n%s", stands, b.Lost(), b.Reworded(), left, b.WorkItem())
		}
		if r.heldOnce(line) {
			t.Fatal("the report still holds the reading's sentence once")
		}
		return r, url
	}
	for _, same := range []bool{false, true} {
		name := "the next sitting"
		if same {
			name = "the same sitting"
		}
		t.Run(name, func(t *testing.T) {
			r, url := stage(t)
			if !same {
				r.sit("lens", lens)
			}
			r.answerReadingDebt(lens)
			if r.actErr != "" || len(r.readingDebts()) != 0 || r.reading.debtsDischarged["reread"] != 1 || r.reading.lostQuoteReread != 1 {
				t.Fatalf("after the lens's answer: %d debts, reread %d, lost-quote reread %d (%s)", len(r.readingDebts()), r.reading.debtsDischarged["reread"], r.reading.lostQuoteReread, r.actErr)
			}
			if ref, err := record.EnvelopeRefusal(r.run(), lens, true); err != nil || ref != "" {
				t.Errorf("the envelope after the answer: %q (%v)", ref, err)
			}
			// THE SENTENCE THE EDIT LEFT, read against a fresh source: the lost url is read once.
			b, ok := r.board()
			if !ok {
				t.Fatal("the board did not read")
			}
			reads, against := 0, 0
			for _, e := range b.Events {
				v, isV := recordpb.BodyAs[*recordpb.Verify](e)
				if !isV || e.GetSeatId() != lens {
					continue
				}
				if v.GetUrl() == url {
					reads++
				}
				if strings.TrimSuffix(v.GetClaim(), ".") == left {
					against++
				}
			}
			if reads != 1 || against != 1 {
				t.Errorf("the lens's readings: %d of %s and %d against %q, want one and one", reads, url, against, left)
			}
		})
	}
}

// THE ONE-GAP REFUSAL OVER A GAP THAT CLOSED UNDER THE DRIVE: the refusal names a sibling's open gap
// of the class on the sentence, and the board and the debt are read after it; a close landing between
// — the minter's own, in its parallel sitting, or the bench's — leaves the debt standing by the
// record's rule (a gap minted before the reading's sitting discharges only while open), which the
// drive notes rather than fails. The gap still open and the debt standing is the failure, naming
// where the record places the gap.
func TestAOneGapRefusalOverAGapClosedUnderTheDriveIsNoted(t *testing.T) {
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	const a, b = "red-lens-architecture", "red-lens-logic"
	s := foundSourceSentences[0]
	r.sit("lens", b)
	if r.readFound(b, foundSourceURL(b), s, "refutes") == 0 {
		t.Fatalf("b's reading: %s", r.actErr)
	}
	g := r.mintOnReading(b, classContradicts, quoteArgs(s), 0, "quote").gap
	if g == "" || r.actErr != "" {
		t.Fatalf("b's mint: %q (%s)", g, r.actErr)
	}
	r.sit("lens", a)
	if r.readFound(a, foundSourceURL(a), s, "refutes") == 0 {
		t.Fatalf("a's reading: %s", r.actErr)
	}
	if _, stands := r.debtOf(a, s); stands {
		t.Fatal("a's debt stands over b's open gap on the sentence")
	}
	args := append(readingMintArgs(a, classContradicts), quoteArgs(s)...)
	out, err := r.exec(args...)
	if err == nil || !strings.Contains(out, oneGapWords) || !strings.Contains(out, g) {
		t.Fatalf("a's mint over b's gap: %v %s", err, firstLine(out))
	}
	// THE OPEN GAP: the debt is discharged, and the refusal is read as the other seat's gap.
	r.oneGapOnReading(a, classContradicts, out, args, "quote")
	if r.actErr != "" || r.reading.debtsDischarged["other_seat_gap"] != 1 {
		t.Fatalf("over the open gap: discharged %d (%s)", r.reading.debtsDischarged["other_seat_gap"], r.actErr)
	}
	// THE GAP CLOSED BETWEEN THE REFUSAL AND THE READ: a's debt stands, and the drive notes it.
	r.closeGap(b, g, false)
	if r.actErr != "" {
		t.Fatalf("b's close of %s: %s", g, r.actErr)
	}
	if _, stands := r.debtOf(a, s); !stands {
		t.Fatal("a's debt does not stand once b's gap, minted before a's sitting, is closed")
	}
	r.oneGapOnReading(a, classContradicts, out, args, "quote")
	if r.actErr != "" || r.reading.debtsDischarged["other_seat_gap"] != 1 {
		t.Fatalf("over the closed gap: discharged %d (%s)", r.reading.debtsDischarged["other_seat_gap"], r.actErr)
	}
}

// BLUE CITES A DEBT'S SENTENCE WHERE THE REPORT HOLDS IT, AND LEAVES ONE IT DOES NOT TO THE LENS. A found
// source read `absent` for an uncited sentence is a debt blue ends by citing the sentence
// (remedyReadingDebts). The debt keeps the words the reading read: once a sub-bound edit rewords the
// sentence the debt names no edit (lost stays 0), its words are no longer on the page, and a cite
// quoting them is refused for a quote the report does not hold. The record says which debt that is
// (Blocker.Unlocated), and that debt is the lens's, cleared by its reading of the sentence the edit
// left (rereadLost).
func TestBlueCitesADebtsSentenceOnlyWhereTheReportHoldsIt(t *testing.T) {
	const blue, lens = "blue-respond", "red-lens-voice"
	line := "The cost is rising over time across the whole sampled corpus."
	stage := func(t *testing.T) *runner {
		r := stagedRunner(t)
		if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
			t.Fatalf("record the lanes' parts: %v", err)
		}
		r.sit("lens", lens)
		if r.readFound(lens, foundSourceURL(lens), line, "absent") == 0 {
			t.Fatalf("the reading: %s", r.actErr)
		}
		if b, stands := r.debtOf(lens, line); !stands || obligedClassOf(b) != classUnsourced || b.Unlocated() {
			t.Fatalf("after the reading the debt stands %v, obliging %q, unlocated %v: want a located debt an unsourced_claim gap or blue's cite ends", stands, obligedClassOf(b), b.Unlocated())
		}
		r.sit("blue", blue)
		// Every coin lands heads: blue takes the remedy of each debt it may.
		r.rng = &lockedRand{r: rand.New(steadySource(0))}
		return r
	}
	t.Run("a sentence the report holds is cited", func(t *testing.T) {
		r := stage(t)
		r.remedyReadingDebts(blue)
		if r.actErr != "" || len(r.readingDebts()) != 0 || r.reading.debtsDischarged["cite"] != 1 {
			t.Fatalf("after blue's remedy: %d debt(s), %d ended by a cite (%s)", len(r.readingDebts()), r.reading.debtsDischarged["cite"], r.actErr)
		}
	})
	t.Run("a sentence a sub-bound edit reworded is left to the lens", func(t *testing.T) {
		r := stage(t)
		if _, ok := r.do("edit", blue).set("--quote", "rising over time").set("--new", "climbing sharply").
			set("--reason", "fuzz edit: sharper phrasing, answering no gap").admit(); !ok {
			t.Fatalf("blue's edit: %s", r.actErr)
		}
		if b, stands := r.debtOf(lens, line); !stands || b.Lost() != 0 || !b.Unlocated() {
			t.Fatalf("after the sub-bound edit the debt stands %v, lost %d, unlocated %v: want standing, no edit named, its sentence off the page", stands, b.Lost(), b.Unlocated())
		}
		r.remedyReadingDebts(blue)
		if r.actErr != "" {
			t.Errorf("blue's remedy of a debt whose sentence the report no longer holds: %s", r.actErr)
		}
		if _, stands := r.debtOf(lens, line); !stands || r.reading.debtsDischarged["cite"] != 0 {
			t.Errorf("the debt stands %v with %d ended by a cite, want it standing for the lens's re-read", stands, r.reading.debtsDischarged["cite"])
		}
		// THE LENS CLEARS IT, by its reading of the sentence the edit left.
		r.sit("lens", lens)
		r.answerReadingDebt(lens)
		if r.actErr != "" || len(r.readingDebts()) != 0 {
			t.Errorf("after the lens's answer: %d debt(s) (%s)", len(r.readingDebts()), r.actErr)
		}
	})
}
