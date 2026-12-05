package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// AN AMEND THAT CHANGES A PRINTED CELL READIES THE VOICE LENS AGAIN (gblock 2026-11-10: the record that
// put the text there readies it, once per cause). The risk matrix prints the first sentence of a
// gap's problem and of its fix, so the amend that changes either is that record; an amend of the
// acceptance check alone prints nothing new and readies nothing. Driven through the real verbs: the
// voice lens sits through the mint and owes nothing, the minting lens amends, and the chair's plan
// and the voice lens's work list say what it owes.
func TestAnAmendOfAPrintedCellReadiesTheVoiceLensAgain(t *testing.T) {
	const (
		minted  = "Volume is stated with no source behind it. The year's figure is missing."
		fix     = "Cite the source of the volume figure. Name the year."
		problem = "Volume is stated as recovered with no measure of it. The quarter is unnamed."
		fix2    = "Give the measure the recovery is stated in. Name the quarter."
	)
	b := readingRunCast(t, rdReport, rdCited, rdBacked)
	// plan is the chair's next plan, asked in a fresh chair sitting: the dispatch a lens's next sitting
	// opens under.
	plan := func() record.Plan {
		t.Helper()
		asSeat(t, b.runDir, "red-chair", "register")
		return planOf(t, asSeat(t, b.runDir, "red-chair", "dispatch", "next", "--json"))
	}
	// sitVoice is one sitting of the voice lens under the chair's dispatch.
	sitVoice := func() {
		t.Helper()
		plan()
		b.sit(lensK)
	}
	voiceIn := func(p record.Plan) bool {
		return slices.ContainsFunc(p.Parties, func(p record.Party) bool { return p.SeatID == lensK })
	}
	// The voice lens sits until nothing readies it: its first whole read and its full re-read.
	for i := 0; voiceIn(plan()); i++ {
		if i == 4 {
			t.Fatalf("the voice lens is still ready after four sittings: %q", plan().Why)
		}
		b.sit(lensK)
	}
	gap := ""
	owedName := ""
	// voiceWhy is the chair's plan's line readying the voice lens for this gap's printed cells, or "".
	voiceWhy := func() string {
		t.Helper()
		plan := plan()
		for _, w := range plan.Why {
			if strings.HasPrefix(w, lensK+": ") && strings.Contains(w, owedName) {
				if !voiceIn(plan) {
					t.Errorf("the plan says why the voice lens is ready and does not engage it: %q", w)
				}
				return w
			}
		}
		return ""
	}
	// voiceItem is the voice lens's work-list item about the gap in its open sitting, or "".
	voiceItem := func() string {
		t.Helper()
		w, err := record.WorkOfSeat(runtest.Open(t, b.runDir), "lens", lensK)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range w.Sitting.Open {
			if it.Kind == record.ItemComposedSource && it.Subject.ID == gap {
				return it.What
			}
		}
		return ""
	}
	amend := func(args ...string) {
		t.Helper()
		b.sit(lensL) // one amend per gap per sitting
		if out, err := amendGap(t, b.runDir, lensL, gap, append(args, "--reason", "the defect is narrower than first stated")...); err != nil {
			t.Fatalf("the minter's amend %v: %v\n%s", args, err, out)
		}
	}

	var err error
	if gap, err = mintQuote(t, b.runDir, "G", rdFree1, "--problem", minted, "--fix", fix); err != nil {
		t.Fatalf("the evidence lens's mint: %v", err)
	}
	owedName = "the printed problem and fix of gap " + gap
	// The mint readies the voice lens; two sittings opened after it end the debt and the item.
	if w := voiceWhy(); w == "" {
		t.Fatalf("another lens's mint does not ready the voice lens for %s", gap)
	}
	sitVoice()
	sitVoice()
	if w := voiceWhy(); w != "" {
		t.Fatalf("the voice lens sat through two sittings opened after the mint and still owes it: %q", w)
	}
	if it := voiceItem(); it != "" {
		t.Fatalf("the voice lens's list still hands it the mint it sat through: %q", it)
	}

	// THE AMEND OF THE PROBLEM IS THE CAUSE: the lens owes the source again, in the amended wording.
	amend("--problem", problem)
	if w := voiceWhy(); w == "" {
		t.Fatal("an amend that changes the printed problem does not ready the voice lens again")
	}
	sitVoice()
	it := voiceItem()
	if it == "" {
		t.Fatal("the voice lens readied by the amend is not handed the gap's source")
	}
	if !strings.Contains(it, anchor.Concise(problem)) || strings.Contains(it, anchor.Concise(minted)) {
		t.Errorf("the item does not quote the amended problem the matrix prints, %q: %q", anchor.Concise(problem), it)
	}
	sitVoice()
	if w := voiceWhy(); w != "" {
		t.Fatalf("the voice lens sat through a sitting opened after the amend and still owes it: %q", w)
	}

	// AN AMEND OF THE CHECK ALONE PRINTS NOTHING NEW, and readies nothing.
	amend("--acceptance-check", "the volume figure carries a cited source")
	if w := voiceWhy(); w != "" {
		t.Errorf("an amend of the acceptance check alone readies the voice lens: %q", w)
	}
	if it := voiceItem(); it != "" {
		t.Errorf("an amend of the acceptance check alone hands the voice lens the gap's source: %q", it)
	}

	// NOR DOES ONE PAST THE PRINTED SENTENCE: the matrix prints the problem's first sentence alone.
	amend("--problem", "Volume is stated as recovered with no measure of it. The second quarter is unnamed.")
	if anchor.Concise(problem) != "Volume is stated as recovered with no measure of it." {
		t.Fatalf("the printed sentence is %q, so this arm does not leave it unchanged", anchor.Concise(problem))
	}
	if w := voiceWhy(); w != "" {
		t.Errorf("an amend past the printed sentence readies the voice lens: %q", w)
	}

	// THE FIX IS A PRINTED CELL TOO.
	amend("--required-fix", fix2)
	if w := voiceWhy(); w == "" {
		t.Fatal("an amend that changes the printed fix does not ready the voice lens again")
	}
	sitVoice()
	if it := voiceItem(); !strings.Contains(it, anchor.Concise(fix2)) {
		t.Errorf("the item does not quote the amended fix the matrix prints, %q: %q", anchor.Concise(fix2), it)
	}
}
