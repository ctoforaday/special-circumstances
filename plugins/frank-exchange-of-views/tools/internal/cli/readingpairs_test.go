package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/fetchcache"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// readOf is seat's reading of C1 of kind: an outcome on the work, or not_the_work — a copy that is
// not the work, read under the outcome an admitted reading of the work could also carry.
func (b readingBoard) readOf(seat, kind string) int64 {
	b.t.Helper()
	as, copyIs := kind, fetchcache.CompletenessFull
	switch kind {
	case "backs":
		as = "supports"
	case "not_the_work":
		as, copyIs = "refutes", fetchcache.CompletenessNotTheWork
	}
	b.cacheAs(rdU1, copyIs)
	return b.read(seat, b.c1, as).Event
}

// citedDebts is every reading debt standing on C1.
func (b readingBoard) citedDebts() []record.Blocker {
	b.t.Helper()
	bs, err := record.PassBlockers(runtest.Open(b.t, b.runDir))
	if err != nil {
		b.t.Fatal(err)
	}
	return slices.DeleteFunc(bs, func(x record.Blocker) bool { return x.Kind != record.BlockerReadingDebt || x.Subject != b.c1 })
}

// EVERY PAIR OF READINGS A SEAT MAKES OF ONE CITATION, one per sitting (gap-is-the-one-holder.md,
// "Standing"): claim_contradicts_source stands on the reading that stands by the ledger's rule, which
// only a later reading of the work replaces; citation_figure_misattribution on that one read `absent`,
// or on the seat's latest check where that is of a copy that is not the work. For each pair the debt,
// the failed check, both mints and the reading behind each are held, so the seat is never owed a mint
// the record refuses and never refused one it owes. A pair with no row fails.
func TestASeatIsOwedTheMintItsTwoReadingsAdmit(t *testing.T) {
	const c32, c25 = "claim_contradicts_source", "citation_figure_misattribution"
	// Each field names the reading of the pair: 1 the first, 2 the later, 0 neither.
	type row struct {
		owed            string // the class of the debt standing, "" for none
		on              int    // the reading the debt stands on
		behind32        int    // the reading claim_contradicts_source stands on, 0 where its mint is refused
		behind25        int    // the same for citation_figure_misattribution
		failed          int    // the reading the unread failed check stands on
		stands, refused string // for a refused mint: the reading named as standing beside the latest, and the latest's words
	}
	backed := "which reads nothing, and the one that stands"
	rows := map[[2]string]row{
		{"refutes", "refutes"}:           {owed: c32, on: 2, behind32: 2, refused: "is `refutes`"},
		{"refutes", "absent"}:            {owed: c25, on: 2, behind25: 2, refused: "is `absent`"},
		{"refutes", "backs"}:             {refused: "is `supports`"},
		{"refutes", "not_the_work"}:      {owed: c32, on: 1, behind32: 1, behind25: 2},
		{"refutes", "unreachable"}:       {owed: c32, on: 1, behind32: 1, refused: "is `unreachable`", stands: "is `refutes`"},
		{"absent", "refutes"}:            {owed: c32, on: 2, behind32: 2, refused: "is `refutes`"},
		{"absent", "absent"}:             {owed: c25, on: 2, behind25: 2, refused: "is `absent`"},
		{"absent", "backs"}:              {refused: "is `supports`"},
		{"absent", "not_the_work"}:       {owed: c25, on: 1, behind25: 1, refused: "is `refutes` of a copy that is not the work", stands: "is `absent`"},
		{"absent", "unreachable"}:        {owed: c25, on: 1, behind25: 1, refused: "is `unreachable`", stands: "is `absent`"},
		{"backs", "refutes"}:             {owed: c32, on: 2, behind32: 2, refused: "is `refutes`"},
		{"backs", "absent"}:              {owed: c25, on: 2, behind25: 2, refused: "is `absent`"},
		{"backs", "backs"}:               {refused: "is `supports`"},
		{"backs", "not_the_work"}:        {behind25: 2, refused: "is `refutes` of a copy that is not the work", stands: "is `supports`"},
		{"backs", "unreachable"}:         {refused: "is `unreachable`", stands: "is `supports`"},
		{"not_the_work", "refutes"}:      {owed: c32, on: 2, behind32: 2, refused: "is `refutes`"},
		{"not_the_work", "absent"}:       {owed: c25, on: 2, behind25: 2, refused: "is `absent`"},
		{"not_the_work", "backs"}:        {refused: "is `supports`"},
		{"not_the_work", "not_the_work"}: {behind25: 2, failed: 1, refused: "is `refutes` of a copy that is not the work"},
		{"not_the_work", "unreachable"}:  {failed: 1, refused: "is `unreachable`"},
		{"unreachable", "refutes"}:       {owed: c32, on: 2, behind32: 2, refused: "is `refutes`"},
		{"unreachable", "absent"}:        {owed: c25, on: 2, behind25: 2, refused: "is `absent`"},
		{"unreachable", "backs"}:         {refused: "is `supports`"},
		{"unreachable", "not_the_work"}:  {behind25: 2, failed: 1, refused: "is `refutes` of a copy that is not the work"},
		{"unreachable", "unreachable"}:   {failed: 1, refused: "is `unreachable`"},
	}
	kinds := []string{"refutes", "absent", "backs", "not_the_work", "unreachable"}
	for _, first := range kinds {
		for _, later := range kinds {
			want, ok := rows[[2]string{first, later}]
			if !ok {
				t.Errorf("the pair (%s, %s) has no row", first, later)
				continue
			}
			t.Run(first+" then "+later, func(t *testing.T) {
				for class, behind := range map[string]int{c32: want.behind32, c25: want.behind25} {
					b := readingRun(t)
					at := [3]int64{0, b.readOf(lensL, first)}
					held := failedOf(t, b.runDir, b.c1)
					b.sit(lensL)
					at[2] = b.readOf(lensL, later)

					debts := b.citedDebts()
					switch {
					case want.owed == "" && len(debts) != 0:
						t.Errorf("a debt stands and none is owed: %s", debts[0].WorkItem())
					case want.owed != "" && (len(debts) != 1 || debts[0].Owner != lensL || debts[0].Since() != at[want.on] || !strings.Contains(debts[0].WorkItem(), want.owed)):
						t.Errorf("the debts are %+v, want one of %s's, of %s, on the reading at event %d", debts, lensL, want.owed, at[want.on])
					}
					failed := failedOf(t, b.runDir, b.c1)
					switch {
					case want.failed == 0 && len(failed) != 0:
						t.Errorf("a failed check stands and none is owed: %+v", failed)
					case want.failed != 0 && (len(failed) != 1 || failed[0].Owner != lensL || failed[0].Since() != at[want.failed] || failed[0].AnsweredBy() != ""):
						t.Errorf("the failed checks are %+v, want %s's unread check at event %d, carried by no gap", failed, lensL, at[want.failed])
					}
					// A LATER UNREACHABLE HOLDS WHATEVER FAILED-CHECK DUTY STOOD BEFORE IT.
					if later == "unreachable" && (len(held) != len(failed) || len(held) == 1 && held[0].Since() != failed[0].Since()) {
						t.Errorf("the failed check was %+v before the unreachable reading and is %+v after it", held, failed)
					}

					gap, out, err := b.mintSource(lensL, class, about(b.c1)...)
					if behind == 0 {
						needles := []string{standingRefusal, fmt.Sprintf("your latest, event %d, %s", at[2], want.refused)}
						if want.stands != "" {
							needles = append(needles, fmt.Sprintf("%s, event %d, %s", backed, at[1], want.stands))
						}
						mustRefuse(t, err, out, needles...)
						if want.stands == "" && strings.Contains(err.Error(), backed) {
							t.Errorf("the refusal names a reading that stands beside the latest, and none does: %v", err)
						}
						if class == want.owed {
							t.Errorf("%s is owed a mint of %s the record refuses", lensL, class)
						}
						continue
					}
					if err != nil {
						t.Fatalf("the %s mint was refused: %v\n%s", class, err, out)
					}
					if got := readingBehind(t, b.runDir, gap); got != at[behind] {
						t.Errorf("the reading behind the %s gap is event %d, want %d", class, got, at[behind])
					}
					if class == want.owed && len(b.citedDebts()) != 0 {
						t.Errorf("the debt stands after the %s mint it obliges", class)
					}
					if want.failed != 0 {
						if f := failedOf(t, b.runDir, b.c1); len(f) != 1 || f[0].AnsweredBy() != gap {
							t.Errorf("the failed checks after the mint are %+v, want the one carried by %s", f, gap)
						}
					}
				}
			})
		}
	}
	if len(rows) != len(kinds)*len(kinds) {
		t.Errorf("%d rows for %d pairs", len(rows), len(kinds)*len(kinds))
	}
}

// A FAILED CHECK IS OWED A GAP OF ANY CLASS NO READING DEFINES, whichever reading that read nothing is
// the latest, and with that gap open a second such reading is refused: the gap carries it.
func TestAnUnreadPairOwesItsGapAndRepeatsNothing(t *testing.T) {
	kinds := []string{"not_the_work", "unreachable"}
	for _, first := range kinds {
		for _, later := range kinds {
			t.Run(first+" then "+later, func(t *testing.T) {
				b := readingRun(t)
				b.readOf(lensL, first)
				b.sit(lensL)
				b.readOf(lensL, later)
				g, out, err := b.mintSource(lensL, "spec_underspecification", about(b.c1)...)
				if err != nil {
					t.Fatalf("the gap the unread check owes was refused: %v\n%s", err, out)
				}
				if f := failedOf(t, b.runDir, b.c1); len(f) != 1 || f[0].AnsweredBy() != g {
					t.Errorf("the failed checks = %+v, want one carried by %s", f, g)
				}
				b.sit(lensL)
				_, err = b.verify(lensL, citeReading(b.c1, map[string]string{"not_the_work": "refutes", "unreachable": "unreachable"}[later])...)
				mustRefuse(t, err, "", "read nothing of its source", g)
			})
		}
	}
}

// A READING THAT READS NOTHING UNSEATS NOTHING THE SEAT HOLDS AND REVIVES NOTHING AN EDIT UNSEATED.
func TestAnUnreadReadingReplacesNoReadingAndRevivesNone(t *testing.T) {
	const class = "claim_contradicts_source"
	t.Run("the gap keeps the reading behind it, and its demand stays unmet", func(t *testing.T) {
		b := readingRun(t)
		at := b.readOf(lensL, "refutes")
		g, out, err := b.mintSource(lensL, class, about(b.c1)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		b.sit(lensL)
		b.readOf(lensL, "unreachable")
		if got := readingBehind(t, b.runDir, g); got != at {
			t.Errorf("the reading behind %s is event %d, want the refuting one at %d", g, got, at)
		}
		wantDemandRefusal(t, lensClose(t, b.runDir, lensL, g, "repaired"), g, "source")
		b.sit(lensL)
		b.readOf(lensL, "backs")
		b.sit(lensL)
		b.readOf(lensL, "unreachable")
		if got := readingBehind(t, b.runDir, g); got != 0 {
			t.Errorf("the reading behind %s is event %d after the backing one, want none", g, got)
		}
		if err := lensClose(t, b.runDir, lensL, g, "repaired"); err != nil {
			t.Errorf("the demand a backing reading met is unmet after an unreachable one: %v", err)
		}
	})
	t.Run("blue's edit unseats it, and the unreachable reading after the edit revives nothing", func(t *testing.T) {
		b := readingRun(t)
		b.readOf(lensL, "refutes")
		b.rewordCited(rdCited, "Costs rose gently in the first quarter.")
		b.sit(lensL)
		at := b.readOf(lensL, "unreachable")
		if d := b.citedDebts(); len(d) != 0 {
			t.Errorf("a debt stands on a reading of the sentence before the edit: %s", d[0].WorkItem())
		}
		if f := failedOf(t, b.runDir, b.c1); len(f) != 1 || f[0].Since() != at {
			t.Errorf("the failed checks = %+v, want the unread one at event %d", f, at)
		}
		_, out, err := b.mintSource(lensL, class, about(b.c1)...)
		mustRefuse(t, err, out, standingRefusal, fmt.Sprintf("(your latest, event %d, is `unreachable`)", at))
	})
	t.Run("a copy that is not the work, read before the edit, admits nothing after it", func(t *testing.T) {
		b := readingRun(t)
		b.readOf(lensL, "not_the_work")
		b.rewordCited(rdCited, "Costs rose gently in the first quarter.")
		_, out, err := b.mintSource(lensL, "citation_figure_misattribution", about(b.c1)...)
		mustRefuse(t, err, out, standingRefusal, "is of a sentence blue has since edited")
	})
	t.Run("a check in the sitting the edit landed in leaves the earlier sitting's unseated", func(t *testing.T) {
		b := readingRun(t)
		b.readOf(lensL, "refutes")
		b.sit(lensL)
		b.rewordCited(rdCited, "Costs rose gently in the first quarter.")
		b.readOf(lensL, "unreachable")
		_, out, err := b.mintSource(lensL, class, about(b.c1)...)
		mustRefuse(t, err, out, standingRefusal, "is of a sentence blue has since edited")
	})
	t.Run("another seat's reading replaces neither", func(t *testing.T) {
		b := readingRun(t)
		at := b.readOf(lensL, "refutes")
		b.readOf(lensM, "backs")
		g, out, err := b.mintSource(lensL, class, about(b.c1)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := readingBehind(t, b.runDir, g); got != at {
			t.Errorf("the reading behind %s is event %d, want %d", g, got, at)
		}
	})
	t.Run("another seat's reading stands for neither class", func(t *testing.T) {
		for kind, class := range map[string]string{"refutes": class, "not_the_work": "citation_figure_misattribution"} {
			b := readingRun(t)
			b.readOf(lensM, "backs")
			at := b.readOf(lensL, kind)
			b.readOf(lensN, "unreachable")
			g, out, err := b.mintSource(lensL, class, about(b.c1)...)
			if err != nil {
				t.Fatalf("%s's %s reading, between two others': %v\n%s", lensL, kind, err, out)
			}
			if got := readingBehind(t, b.runDir, g); got != at {
				t.Errorf("the reading behind %s is event %d, want %d", g, got, at)
			}
		}
	})
	t.Run("the latest of two checks the edit unseated is the one named", func(t *testing.T) {
		b := readingRun(t)
		b.readOf(lensL, "refutes")
		b.sit(lensL)
		at := b.readOf(lensL, "backs")
		b.rewordCited(rdCited, "Costs rose gently in the first quarter.")
		_, out, err := b.mintSource(lensL, class, about(b.c1)...)
		mustRefuse(t, err, out, fmt.Sprintf("(your latest, event %d, is of a sentence blue has since edited)", at))
	})
	t.Run("a gap about a retired citation stands on no reading, of either kind", func(t *testing.T) {
		for kind, class := range map[string]string{"refutes": class, "not_the_work": "citation_figure_misattribution"} {
			b := readingRun(t)
			b.readOf(lensL, kind)
			g, out, err := b.mintSource(lensL, class, about(b.c1)...)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			retireAnchor(t, b.runDir, b.c1)
			if got := readingBehind(t, b.runDir, g); got != 0 {
				t.Errorf("the reading behind %s, about a retired citation, is event %d", g, got)
			}
		}
	})
	t.Run("the docket names it", func(t *testing.T) {
		b := readingRun(t)
		at := b.readOf(lensL, "refutes")
		g, out, err := b.mintSource(lensL, class, about(b.c1)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		b.sit(lensL)
		b.readOf(lensL, "unreachable")
		run := runtest.Open(t, b.runDir)
		fam, err := record.FamilyOf(run)
		if err != nil {
			t.Fatal(err)
		}
		behind, err := record.ReadingsBehindOf(run, fam)
		if err != nil || behind[g].Event != at || behind[g].Verify.GetOutcome() != recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES {
			t.Errorf("the docket's reading behind %s = %+v (%v), want event %d", g, behind[g], err, at)
		}
	})
}
