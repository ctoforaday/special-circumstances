package fuzz

import (
	"slices"
	"testing"
)

// THE MINTER ANSWERS A GAP ON ITS GAP IN THE STALE DRIVE, FROM ITS OWN SITTING (§III.B0's gap row): its
// amend of G restates G's wording and names G2, and its regrade of G names G2; both land, and the raiser's
// regrade of G2 is still refused stale and recorded again. The sweep passes amend's --answers, --problem
// and --required-fix and regrade's --answers here and nowhere else.
func TestTheStaleDriveAnswersTheGapOnTheGap(t *testing.T) {
	for _, c := range []struct {
		name             string
		sits, serves     bool
		drawn            string // what the minter's own draw recorded of G earlier in its sitting
		amends, regrades int
	}{
		{"the minter serves both", true, true, "", 1, 1},
		// SEED 19'S ORDER: the minter's drawn act of the verb asked for stands in its sitting, so the
		// record refuses the second as it refuses any, and the run meets no refusal it expected admitted.
		{"its drawn regrade stands", true, true, "regrade", 1, 0},
		{"its drawn amend stands", true, true, "amend", 0, 0},
		{"a minter that returns without serving", true, false, "", 0, 0},
		{"a minter not sitting", false, false, "", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := stagedSynthesizedRunner(t)
			minter, raiser := "red-lens-logic", "red-lens-voice"
			r.dispatchSits("lens", minter)
			g, why := r.lifecycleMint(minter, "document", "A § fuzz sentence to anchor findings.", "", "medium")
			if g == "" {
				t.Fatal(why)
			}
			switch c.drawn {
			case "amend":
				r.admitFresh(g, "amend", "--seat-id", minter, "--id", g, "--acceptance-check", "fuzz: drawn", "--reason", "fuzz: drawn")
			case "regrade":
				r.admitFresh(g, "regrade", "--seat-id", minter, "--id", g, "--impact", "low", "--reason", "fuzz: drawn")
			}
			if !c.sits {
				r.dispatchReturns(minter, false)
			}
			r.dispatchSits("lens", raiser)
			driven := make(chan struct{})
			go func() { defer close(driven); r.staleOnASubject(raiser) }()
			asked := func() bool {
				r.mu.Lock()
				defer r.mu.Unlock()
				return slices.ContainsFunc(r.subjectActs, func(a *subjectAct) bool { return a.minter == minter })
			}
			for returned := false; ; {
				select {
				case <-driven:
				default:
					if c.sits && asked() {
						if c.serves {
							r.serveSubjectActs(minter)
						} else if !returned {
							r.dispatchReturns(minter, false)
							returned = true
						}
					}
					continue
				}
				break
			}
			if r.actErr != "" || r.staleOnSubject != (c.amends > 0) {
				t.Fatalf("the stale drive: stale %v, %s", r.staleOnSubject, r.actErr)
			}
			b, ok := r.board()
			if !ok {
				t.Fatal("the board")
			}
			var amends, regrades, mints int
			for _, e := range b.Events {
				if a := e.GetAmend(); a.GetGapId() == g && a.GetAnswers() != "" && a.GetProblem() != "" && a.GetRequiredFix() != "" {
					amends++
				}
				if rg := e.GetRegrade(); rg.GetGapId() == g && rg.GetAnswers() != "" {
					regrades++
				}
				if m := e.GetMint(); m.GetAboutRef() == g {
					mints++
				}
			}
			if amends != c.amends || regrades != c.regrades || (mints > 0) != c.sits {
				t.Errorf("the minter's answers on the gap on %s: %d amend(s) and %d regrade(s) naming it, want %d and %d; %d gap(s) on it", g, amends, regrades, c.amends, c.regrades, mints)
			}
			if len(r.subjectActs) != 0 {
				t.Errorf("%d act(s) asked of a minter are left unserved", len(r.subjectActs))
			}
		})
	}
}

// TWO LENSES ASKING EACH OTHER WAIT ON NEITHER: each serves what is asked of it while it waits.
func TestTwoLensesAskingEachOtherAreBothServed(t *testing.T) {
	r := stagedSynthesizedRunner(t)
	seats := []string{"red-lens-logic", "red-lens-voice"}
	gaps := map[string]string{}
	for i, s := range seats {
		r.dispatchSits("lens", s)
		g, why := r.lifecycleMint(s, "document", foundSourceSentences[i], "", "medium")
		if g == "" {
			t.Fatal(why)
		}
		gaps[s] = g
	}
	on := map[string]string{}
	for i, s := range seats {
		other := seats[1-i]
		on[s] = gapIDOf(r.mustExec(t, "--json", "--seat-id", s, "mint", "--about-kind", "gap", "--about", gaps[other], "--class", "spec_underspecification",
			"--check-kind", "document", "--check", "acc", "--problem", "the gap's check cannot fail", "--fix", "state one",
			"--severity", "low", "--impact", "low", "--likelihood", "low", "--reason", "fuzz reason"))
	}
	landed := make([]bool, 2)
	done := make(chan int, 2)
	for i, s := range seats {
		go func() {
			landed[i] = r.askSubjectAct(s, &subjectAct{minter: seats[1-i], verb: "amend", g: gaps[seats[1-i]], g2: on[s]})
			done <- i
		}()
	}
	// The one that returns first goes on serving, as a sitting does until its end.
	first := <-done
	for open := true; open; {
		select {
		case <-done:
			open = false
		default:
			r.serveSubjectActs(seats[first])
		}
	}
	if !landed[0] || !landed[1] || r.actErr != "" {
		t.Errorf("the two asked acts landed %v (%s)", landed, r.actErr)
	}
}
