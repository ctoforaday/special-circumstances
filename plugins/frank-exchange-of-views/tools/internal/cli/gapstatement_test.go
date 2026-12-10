package cli

import (
	"slices"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// gapOnGapDocketed is a gap G minted by lensSeat, otherLens's gap G2 about it, and G2 docketed at
// impasse: G2's raiser is otherLens, its author lensSeat.
func gapOnGapDocketed(t *testing.T) (runDir, g, g2, d string) {
	t.Helper()
	runDir = seatRun(t)
	g = mintGap(t, runDir, "under", "spec_underspecification")
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	d = docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	return runDir, g, g2, d
}

// closingOn is seat's closing on gap with extra flags.
func closingOn(t *testing.T, runDir, seat, gap string, extra ...string) (string, error) {
	t.Helper()
	return runAt(t, append([]string{"closing", "--run", runDir, "--seat-id", seat, "--id", gap, "--reason", "the case"}, extra...)...)
}

// T-B44 (the statements): ON A GAP ABOUT A GAP THE RAISER STATES THAT GAP'S WORDING, GRADES OR BOTH,
// AND THE AUTHOR — A LENS — ITS WORD. The raiser's closing on G2 states G's wording, its grades, both,
// or --no-text, exactly one of a statement and --no-text; a pair or a retire is refused (no report text
// is its subject). The author's closing states its word with --as and no statement. A wording or
// grades on a gap about a sentence is refused.
func TestTheRaiserStatesTheGapsWordingOrGrades(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"a wording", []string{"--problem", "the gap states the check it means"}},
		{"grades", []string{"--severity", "low", "--likelihood", "low"}},
		{"both", []string{"--acceptance-check", "the check names an observable outcome", "--impact", "low"}},
		{"no statement", []string{"--no-text"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir, _, g2, _ := gapOnGapDocketed(t)
			if out, err := closingOn(t, runDir, otherLens, g2, c.args...); err != nil {
				t.Fatalf("the raiser's closing stating %s: %v\n%s", c.name, err, out)
			}
		})
	}
	runDir, g, g2, _ := gapOnGapDocketed(t)
	for _, c := range []struct {
		name, seat string
		args       []string
		want       string
	}{
		{"a pair", otherLens, []string{"--quote", "x", "--new", "y"}, "state report text"},
		{"nothing", otherLens, nil, "exactly one of"},
		{"a statement and --no-text", otherLens, []string{"--problem", "p", "--no-text"}, "exactly one of"},
		{"the author's statement", lensSeat, []string{"--problem", "p"}, "the author's closing states its word"},
	} {
		closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
		out, err := closingOn(t, runDir, c.seat, g2, c.args...)
		heldRefusal(t, c.name, out, err, c.want)
		if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); got != closings {
			t.Errorf("%s: closings on the record %d, want %d", c.name, got, closings)
		}
	}
	if out, err := closingOn(t, runDir, lensSeat, g2, "--as", "not_a_defect"); err != nil {
		t.Errorf("the author lens's closing word: %v\n%s", err, out)
	}
	// A WORDING ON A GAP ABOUT A SENTENCE states nothing a ruling there applies.
	other := mintGap(t, runDir, "other", "unsourced_claim")
	docketNow(t, runDir, other, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	out, err := closingOn(t, runDir, lensSeat, other, "--problem", "p")
	heldRefusal(t, "a wording on a gap about a section", out, err, "a wording or grades state what a gap about a gap should make of that gap")
	_ = g
}

// T-B44 (the ruling): FOR THE RAISER, THE BENCH APPLIES THE STATEMENT AS ITS AMEND AND REGRADE OF THE
// GAP. A for-raiser ruling on D(G2) writes the bench's amend of G from the wording stated and its
// regrade from the grades stated, each answering G2, in the ruling's transaction; G keeps its id and
// its minter, open, and G2 closes repaired. A ruling that sides with a raiser who stated nothing is
// refused.
func TestForTheRaiserTheBenchAmendsAndRegradesTheGap(t *testing.T) {
	runDir, g, g2, d := gapOnGapDocketed(t)
	if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "the gap states the check it means", "--severity", "low"); err != nil {
		t.Fatalf("the raiser's statement: %v\n%s", err, out)
	}
	if out, err := closingOn(t, runDir, lensSeat, g2, "--as", "not_a_defect"); err != nil {
		t.Fatalf("the author's word: %v\n%s", err, out)
	}
	conveneBench(t, runDir, g2)
	if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
		t.Fatalf("--for-raiser: %v\n%s", err, out)
	}
	if r := lastRuling(t, runDir); r.GetSidedWith() != recordpb.SidedWith_SIDED_WITH_RAISER || r.GetDisposition() != recordpb.Disposition_DISPOSITION_REPAIRED {
		t.Errorf("the ruling sides %v with %v, want the raiser and repaired", r.GetSidedWith(), r.GetDisposition())
	}
	amends, regrades := benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND), benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
	if len(amends) != 1 || len(regrades) != 1 {
		t.Fatalf("the bench wrote %d amend(s) and %d regrade(s), want one of each", len(amends), len(regrades))
	}
	a := lastBody(t, runDir, &recordpb.Amend{})
	if a.GetGapId() != g || a.GetAnswers() != g2 || a.GetResultProblem() != "the gap states the check it means" {
		t.Errorf("the bench's amend = %v, want G %s's problem restated, answering %s", a, g, g2)
	}
	rg := lastBody(t, runDir, &recordpb.Regrade{})
	if rg.GetGapId() != g || rg.GetAnswers() != g2 || rg.GetSeverity() != recordpb.Grade_GRADE_LOW {
		t.Errorf("the bench's regrade = %v, want G %s's severity low, answering %s", rg, g, g2)
	}
	under := openGap(t, runDir, g)
	if under.Problem != "the gap states the check it means" || under.Severity != "low" || under.MintedBy != lensSeat {
		t.Errorf("G %s reads problem %q severity %v minter %q, want the stated problem and grade, and its minter", g, under.Problem, under.Severity, under.MintedBy)
	}
	for _, o := range boardOf(t, runDir).Open {
		if o.ID == g2 {
			t.Errorf("G2 %s is still open after the ruling for its raiser", g2)
		}
	}

	runDir, _, g2, d = gapOnGapDocketed(t)
	if out, err := closingOn(t, runDir, otherLens, g2, "--no-text"); err != nil {
		t.Fatalf("the raiser's --no-text: %v\n%s", err, out)
	}
	conveneBench(t, runDir, g2)
	out, err := answerDocketing(t, runDir, d, "for-raiser", "--final")
	heldRefusal(t, "for the raiser who stated nothing", out, err, "states nothing")
}

// T-B44/T-B49 (the author's accept): THE AUTHOR CONCEDES D(G2) BY TAKING ITS RAISER'S STATEMENT. While
// D(G2) stands, A's own amend of G is refused (G is locked); A's `amend --accept G2` — or `regrade
// --accept G2`, the same offer — writes the stated wording and grades on G, each answering G2 and
// accepted, and ends D(G2) with no ruling; G2 stays open for its raiser.
func TestTheAuthorTakesTheStatementOnAGapAboutItsGap(t *testing.T) {
	for _, verb := range []string{"amend", "regrade"} {
		t.Run(verb, func(t *testing.T) {
			runDir, g, g2, _ := gapOnGapDocketed(t)
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "the gap states the check it means", "--likelihood", "low"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			out, err := amendGap(t, runDir, lensSeat, g, "--problem", "my own restatement", "--reason", "r")
			heldRefusal(t, "the author's own amend while D(G2) stands", out, err, "is locked", g2)
			out, err = runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--severity", "high", "--reason", "r")
			heldRefusal(t, "the author's own regrade while D(G2) stands", out, err, "is locked", g2)
			out, err = runAt(t, "close", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--as", "not_a_defect",
				"--verified-by", lensSeat, "--verified-with", "a re-read", "--verified-against", "the report", "--reason", "r")
			heldRefusal(t, "the author's own close while D(G2) stands", out, err, "is locked", g2)
			if out, err := runAt(t, verb, "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "the raiser is right"); err != nil {
				t.Fatalf("%s --accept %s: %v\n%s", verb, g2, err, out)
			}
			a, rg := lastBody(t, runDir, &recordpb.Amend{}), lastBody(t, runDir, &recordpb.Regrade{})
			if a.GetGapId() != g || a.GetAnswers() != g2 || !a.GetAccepted() || a.GetResultProblem() != "the gap states the check it means" {
				t.Errorf("the accept's amend = %v, want the stated problem on %s, answering %s, accepted", a, g, g2)
			}
			if rg.GetGapId() != g || rg.GetAnswers() != g2 || !rg.GetAccepted() || rg.GetLikelihood() != recordpb.Grade_GRADE_LOW || rg.Severity != nil {
				t.Errorf("the accept's regrade = %v, want likelihood low alone on %s, answering %s, accepted", rg, g, g2)
			}
			if _, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g2); err != nil || docketing != "" {
				t.Errorf("D(G2) after the author's concession: %q (%v), want none standing", docketing, err)
			}
			if !slices.ContainsFunc(boardOf(t, runDir).Open, func(o record.GapJSON) bool { return o.ID == g2 }) {
				t.Errorf("G2 %s closed on the author's concession; it stays open for its raiser", g2)
			}
		})
	}
}

// THE LOCK'S RESIDUE (§III.B5): while two gaps on G are docketed A takes neither raiser's statement,
// each refused naming the other's docketing; either raiser's close of its own gap still lands and ends
// its docketing, and so does the bench's ruling, and the remaining statement is then A's to take.
func TestTwoDocketedGapsOnOneGapEachLockTheOthersTake(t *testing.T) {
	const third = "red-lens-dark-side"
	for _, c := range []struct {
		name string
		end  func(t *testing.T, runDir, g2, d2 string)
	}{
		{"the raiser's close", func(t *testing.T, runDir, g2, d2 string) {
			if out, err := runAt(t, "close", "--run", runDir, "--seat-id", otherLens, "--id", g2, "--as", "not_a_defect",
				"--verified-by", otherLens, "--verified-with", "a re-read", "--verified-against", "the gap", "--reason", "r"); err != nil {
				t.Fatalf("the raiser's close of its docketed gap: %v\n%s", err, out)
			}
		}},
		{"the bench's ruling", func(t *testing.T, runDir, g2, d2 string) {
			conveneBench(t, runDir, g2)
			if out, err := answerDocketing(t, runDir, d2, "for-author", "--final"); err != nil {
				t.Fatalf("--for-author: %v\n%s", err, out)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			asSeat(t, runDir, third, "register")
			out, err := run(t, "mint", "--run", runDir, "--seat-id", third, "--key", "on-gap-2", "--about-kind", "gap", "--about", g,
				"--class", "unsourced_claim", "--problem", "the gap's problem names no source", "--fix", "name one",
				"--check-kind", "document", "--check", "the problem names a source",
				"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low")
			if err != nil {
				t.Fatalf("the second gap on %s: %v\n%s", g, err, out)
			}
			g3 := gapID(out)
			d3 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			for _, s := range []struct{ seat, gap, problem string }{{otherLens, g2, "the second gap's wording"}, {third, g3, "the third gap's wording"}} {
				if out, err := closingOn(t, runDir, s.seat, s.gap, "--problem", s.problem); err != nil {
					t.Fatalf("%s's statement: %v\n%s", s.seat, err, out)
				}
			}
			for _, x := range []struct{ take, names string }{{g2, d3}, {g3, d2}} {
				for _, verb := range []string{"amend", "regrade"} {
					out, err := runAt(t, verb, "--run", runDir, "--seat-id", lensSeat, "--accept", x.take, "--reason", "r")
					heldRefusal(t, verb+" --accept "+x.take+" while the other is docketed", out, err, "is locked", x.names)
				}
			}
			c.end(t, runDir, g2, d2)
			if _, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g2); err != nil || docketing != "" {
				t.Errorf("D(G2) still stands: %q (%v)", docketing, err)
			}
			if out, err := runAt(t, "amend", "--run", runDir, "--seat-id", lensSeat, "--accept", g3, "--reason", "the raiser is right"); err != nil {
				t.Fatalf("the take of the remaining statement: %v\n%s", err, out)
			}
		})
	}
}

// T-B54 (from the CLI): THE BENCH'S APPLICATION ON G2, ABOUT G, ENDS WHAT STANDS ON G, AND SO DOES AN
// AMEND OF G. With D(G2) first and D(G), or a proposal on G, behind it, the bench's --for-raiser on
// D(G2) ends what stands on G unruled in the gap state and the Go folds alike, whatever acts it writes
// (picked 2026-12-09): an amend of the wording G lacks, a regrade of the grades it lacks, or none
// where G carries the whole statement. A's accept of G2's statement ends it likewise in every shape,
// whatever it writes — an amend, a regrade where G2 states grades alone, or both (picked 2026-12-09,
// one end rule for both parties).
func TestAnAmendOfAGapEndsItsDocketing(t *testing.T) {
	statements := []struct {
		name string
		args []string
	}{
		{"wording new", []string{"--problem", "restated"}},
		{"grades new", []string{"--severity", "low"}},
		{"wording carried, grades new", []string{"--problem", "the defect", "--severity", "low"}},
		{"wording carried alone", []string{"--problem", "the defect"}},
		{"the whole carried", []string{"--problem", "the defect", "--severity", "medium"}},
	}
	for _, standing := range []string{"D(G)", "a proposal on G"} {
		for _, actor := range []string{"the bench's --for-raiser", "A's accept"} {
			for _, s := range statements {
				const ends = true
				t.Run(standing+"/"+actor+"/"+s.name, func(t *testing.T) {
					runDir, g, g2, d2 := gapOnGapDocketed(t)
					var dg, m string
					if standing == "D(G)" {
						dg = docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
					} else {
						exchangeOn(t, runDir, g)
						m = proposeClose(t, runDir, blueSeat, g, "not_a_defect", "the section stands")
					}
					if out, err := closingOn(t, runDir, otherLens, g2, s.args...); err != nil {
						t.Fatalf("the raiser's statement: %v\n%s", err, out)
					}
					if actor == "A's accept" {
						asSeat(t, runDir, lensSeat, "register")
						if out, err := runAt(t, "amend", "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "r"); err != nil {
							t.Fatalf("amend --accept: %v\n%s", err, out)
						}
					} else {
						conveneBench(t, runDir, g2)
						if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
							t.Fatalf("--for-raiser: %v\n%s", err, out)
						}
					}
					want := func(id string) string {
						if ends {
							return ""
						}
						return id
					}
					proposal, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g)
					if err != nil {
						t.Fatal(err)
					}
					if docketing != want(dg) || proposal != want(m) {
						t.Errorf("the gap state stands docketing %q, proposal %q; want %q, %q", docketing, proposal, want(dg), want(m))
					}
					ms, ds, _ := partyRecord(t, runDir)
					if dg != "" && ds[dg].Standing() == ends {
						t.Errorf("the docketings fold reads %s standing %v, want %v", dg, ds[dg].Standing(), !ends)
					}
					if m != "" && ms[m].Standing() == ends {
						t.Errorf("the motions fold reads %s standing %v, want %v", m, ms[m].Standing(), !ends)
					}
				})
			}
		}
	}
}

// THE AUTHOR'S ACCEPT ENDS NO GRADE-MOVEMENT DOCKETING ON ITS GAP, AND ITS OTHER REGRADES OF THE GAP
// DO NOT LAND WHILE ANYTHING STANDS THERE. With D(G) at grade movement, A's accept of G2's grades lands
// and D(G) stands. A's regrade of G that takes no statement — naming no gap, or answering G2 without
// --accept — is refused while D(G) stands, while D(G2) locks G, and while a proposal stands on G: no
// such regrade lands after what stands on G is written, so none is there for the end rule to read.
func TestTheAuthorsAcceptEndsNoGradeMovementDocketingAndItsOtherRegradesAreRefused(t *testing.T) {
	t.Run("D(G) at grade movement stands at A's accept", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		if out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--severity", "high", "--reason", "the move"); err != nil {
			t.Fatalf("the raiser's move: %v\n%s", err, out)
		}
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		asSeat(t, runDir, otherLens, "register")
		g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
		if err != nil {
			t.Fatal(err)
		}
		docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
			t.Fatalf("the raiser's statement: %v\n%s", err, out)
		}
		asSeat(t, runDir, lensSeat, "register")
		if out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "r"); err != nil {
			t.Fatalf("regrade --accept: %v\n%s", err, out)
		}
		if rg := lastBody(t, runDir, &recordpb.Regrade{}); rg.GetGapId() != g || rg.GetAnswers() != g2 || !rg.GetAccepted() {
			t.Fatalf("the accept wrote %v, want a regrade of %s answering %s, accepted", rg, g, g2)
		}
		if _, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g); err != nil || docketing != dg {
			t.Errorf("the gap state stands docketing %q (%v), want %s", docketing, err, dg)
		}
		if _, ds, _ := partyRecord(t, runDir); !ds[dg].Standing() {
			t.Errorf("the docketings fold reads %s ended", dg)
		}
	})
	for _, standing := range []string{"D(G)", "D(G2)", "a proposal on G"} {
		for _, answers := range []bool{false, true} {
			t.Run(standing+map[bool]string{false: "/naming no gap", true: "/answering G2"}[answers], func(t *testing.T) {
				runDir := seatRun(t)
				g := mintGap(t, runDir, "under", "spec_underspecification")
				asSeat(t, runDir, otherLens, "register")
				g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
				if err != nil {
					t.Fatal(err)
				}
				want := ""
				switch standing {
				case "D(G)":
					want = "is docketed (" + docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "") + ")"
				case "D(G2)":
					want = "is docketed (" + docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "") + ")"
				default:
					exchangeOn(t, runDir, g)
					want = "proposal " + proposeClose(t, runDir, blueSeat, g, "not_a_defect", "the section stands") + " stands"
					asSeat(t, runDir, lensSeat, "register")
				}
				args := []string{"regrade", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--severity", "low", "--reason", "r"}
				if answers {
					args = append(args, "--answers", g2)
				}
				regrades := countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
				out, err := runAt(t, args...)
				heldRefusal(t, "A's regrade of G taking no statement", out, err, want)
				if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE); got != regrades {
					t.Errorf("regrades on the record %d, want %d", got, regrades)
				}
			})
		}
	}
}

// A BENCH REGRADE OUTSIDE THE APPLICATION ENDS NOTHING: with D(G) standing, the bench's --restore at
// grade movement on G2, about G, writes its regrade of G2 and ends nothing on G, nor does its ruling
// for the author on D(G2). D(G) docketed after an application stands. (A restore on G's own
// grade-movement docketing beside a proposal on G is no shape a writer reaches: the docketing is
// refused while the proposal's window stands.)
func TestABenchRegradeOutsideTheApplicationEndsNothing(t *testing.T) {
	stands := func(t *testing.T, runDir, g, dg, m string) {
		t.Helper()
		proposal, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g)
		if err != nil {
			t.Fatal(err)
		}
		if docketing != dg || proposal != m {
			t.Errorf("the gap state stands docketing %q, proposal %q; want %q, %q", docketing, proposal, dg, m)
		}
		ms, ds, _ := partyRecord(t, runDir)
		if dg != "" && !ds[dg].Standing() {
			t.Errorf("the docketings fold reads %s ended", dg)
		}
		if m != "" && !ms[m].Standing() {
			t.Errorf("the motions fold reads %s ended", m)
		}
	}
	t.Run("a restore at grade movement on G2", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		asSeat(t, runDir, otherLens, "register")
		g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", otherLens, "--id", g2, "--severity", "high", "--reason", "the move"); err != nil {
			t.Fatalf("the raiser's move: %v\n%s", err, out)
		}
		d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "restore"); err != nil {
			t.Fatalf("--restore: %v\n%s", err, out)
		}
		if rs := benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE); len(rs) != 1 {
			t.Fatalf("the bench wrote %d regrades, want the restore", len(rs))
		}
		stands(t, runDir, g, dg, "")
	})
	t.Run("a ruling for the author on D(G2)", func(t *testing.T) {
		runDir, g, g2, d2 := gapOnGapDocketed(t)
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
			t.Fatalf("the raiser's statement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "for-author", "--final"); err != nil {
			t.Fatalf("--for-author: %v\n%s", err, out)
		}
		stands(t, runDir, g, dg, "")
	})
	t.Run("D(G) docketed after the application", func(t *testing.T) {
		runDir, g, g2, d2 := gapOnGapDocketed(t)
		if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
			t.Fatalf("the raiser's statement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser: %v\n%s", err, out)
		}
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		stands(t, runDir, g, dg, "")
	})
}

// AT GRADE MOVEMENT ON A GAP ABOUT A GAP, --restore WRITES THE DOCKETED GAP'S OWN GRADE BACK: the bench's
// regrade of G2 itself is the restoring regrade, as on any gap, and only its regrade of G is the raiser's
// statement applied (requireBenchAnswerApplied). Pinned by the sweep's gapOnGapSeed, whose raiser moved
// its gap's severity and whose bench's restore was refused as applying no grade.
func TestARestoreAtGradeMovementOnAGapAboutAGapLands(t *testing.T) {
	runDir := seatRun(t)
	g := mintGap(t, runDir, "under", "spec_underspecification")
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", otherLens, "--id", g2, "--severity", "high", "--reason", "the move"); err != nil {
		t.Fatalf("the raiser's move: %v\n%s", err, out)
	}
	d := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
	conveneBench(t, runDir, g2)
	if out, err := answerDocketing(t, runDir, d, "restore"); err != nil {
		t.Fatalf("--restore on a gap about a gap: %v\n%s", err, out)
	}
	rs := benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
	if len(rs) != 1 {
		t.Fatalf("the bench wrote %d regrades, want the restore", len(rs))
	}
	if r, _ := recordpb.BodyAs[*recordpb.Regrade](rs[0]); r.GetGapId() != g2 || r.GetSeverity() != recordpb.Grade_GRADE_MEDIUM {
		t.Errorf("the restore = %v, want %s's severity back to medium", r, g2)
	}
}
