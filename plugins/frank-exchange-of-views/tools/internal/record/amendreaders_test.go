package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// amendedTwice is a run holding G1, every wording field of it stated at the mint and restated by each of
// two amends: the field named f reads "f 0" at the mint, "f 1" and "f 2" at the amends.
func amendedTwice(t *testing.T) Run {
	t.Helper()
	m := rawMint("G1")
	m.Location = proto.String("The sentence")
	w := func(i int) [5]*string {
		var out [5]*string
		for k, f := range wordingNames {
			out[k] = proto.String(fmt.Sprintf("%s %d", f, i))
		}
		return out
	}
	at := w(0)
	m.Problem, m.RequiredFix, m.AcceptanceCheck, m.FixNew, m.FixBasis = at[0], at[1], at[2], at[3], at[4]
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens).add(evLens, m)
	for i := 1; i <= 2; i++ {
		at := w(i)
		b.add(evLens, &recordpb.Amend{GapId: proto.String("G1"), Problem: at[0], RequiredFix: at[1], AcceptanceCheck: at[2],
			FixNew: at[3], FixBasis: at[4], Basis: proto.String("restated")})
	}
	return b.seed()
}

var wordingNames = [5]string{"problem", "fix", "check", "new", "basis"}

// EVERY READER OF A GAP'S WORDING READS THE LATEST AMEND'S, field by field: the gap view, the fold's
// Current, the board's row, the work list's and show changes'. A reader of the mint's column, or of
// the first amend's, shows a seat a demand its raiser has replaced.
func TestEveryReaderOfAnAmendedGapReadsTheLatestWordingFieldByField(t *testing.T) {
	run := amendedTwice(t)
	check := func(reader string, got ...string) {
		t.Helper()
		for k, f := range wordingNames {
			if want := f + " 2"; got[k] != want {
				t.Errorf("%s reads %s %q, want %q", reader, f, got[k], want)
			}
		}
	}
	db, err := openRunForRead(run)
	if err != nil {
		t.Fatal(err)
	}
	var v [5]string
	var amended bool
	if err := db.QueryRow(`SELECT "current_problem", "current_required_fix", "current_acceptance_check", "current_fix_new", "current_fix_basis",
	    "amend_event" = (SELECT max("event_id") FROM "amend") FROM "gap"`).Scan(&v[0], &v[1], &v[2], &v[3], &v[4], &amended); err != nil {
		t.Fatal(err)
	}
	check("the gap view", v[:]...)
	if !amended {
		t.Error("the gap view's amend_event is not the latest amend")
	}
	fam, err := FamilyOf(run)
	if err != nil {
		t.Fatal(err)
	}
	c := fam.Gap("G1").Current()
	check("Gap.Current", c.GetProblem(), c.GetRequiredFix(), c.GetAcceptanceCheck(), c.GetFixNew(), c.GetFixBasis())
	board, err := BoardJSONOfRun(run)
	if err != nil {
		t.Fatal(err)
	}
	g := board.Open[0]
	check("the board's row", g.Problem, g.RequiredFix, g.AcceptanceGate, g.FixNew, g.FixBasis)
	w := workGapStatesT(t, run)[0]
	check("the work list's row", w.Problem, w.RequiredFix, w.AcceptanceCheck, w.FixNew, w.FixBasis)
	ch, err := ChangesOf(run, "G1")
	if err != nil {
		t.Fatal(err)
	}
	check("show changes", ch.Gap.Problem, ch.Gap.RequiredFix, ch.Gap.AcceptanceCheck, ch.Gap.FixNew, ch.Gap.FixBasis)
}

// THE COMPOSED ROW THE VOICE LENS IS HANDED IS THE ROW AS IT PRINTS: the latest amend's problem and fix.
func TestTheVoiceLensIsHandedTheAmendedCells(t *testing.T) {
	const problem, fix = "The restated row claims less. It names one sequence.", "Cite the one sequence. Name it."
	run := voiceBoard(t).add(evLens, composedMint("G1")).
		add(evLens, &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String(problem), RequiredFix: proto.String(fix), Basis: proto.String("narrower")}).seed()
	w, err := WorkOfSeat(run, "lens", composedSourceAuditor)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(w.Sitting.Open, func(i Item) bool { return i.Kind == ItemComposedSource && i.Subject.Kind == SubjectGap })
	if i < 0 {
		t.Fatalf("the voice lens is handed no composed source: %+v", w.Sitting.Open)
	}
	for _, want := range []string{anchor.Concise(problem), anchor.Concise(fix)} {
		if !strings.Contains(w.Sitting.Open[i].What, want) {
			t.Errorf("the voice lens's item is %q, want the amended cell %q", w.Sitting.Open[i].What, want)
		}
	}
}

// A STATEMENT ALREADY CARRIED IS READ OFF THE GAP'S CURRENT WORDING, each field on its own: a statement
// of the amended field is carried, one of the mint's superseded field is not.
func TestAStatementIsCarriedByTheCurrentWordingFieldByField(t *testing.T) {
	db, err := openRunForRead(amendedTwice(t))
	if err != nil {
		t.Fatal(err)
	}
	for k, of := range []func(*string) *recordpb.Closing{
		func(s *string) *recordpb.Closing { return &recordpb.Closing{Problem: s} },
		func(s *string) *recordpb.Closing { return &recordpb.Closing{RequiredFix: s} },
		func(s *string) *recordpb.Closing { return &recordpb.Closing{AcceptanceCheck: s} },
	} {
		for i, want := range []bool{false, false, true} {
			got, _, err := gapCarriesPartsAt(db, "G1", of(proto.String(fmt.Sprintf("%s %d", wordingNames[k], i))), 0)
			if err != nil || got != want {
				t.Errorf("a statement of %q reads carried %v (%v), want %v", fmt.Sprintf("%s %d", wordingNames[k], i), got, err, want)
			}
		}
	}
}

// THE OFFER BLUE TOOK IS THE ONE IN FORCE WHEN IT TOOK IT, and an offer made on any version of a gap is
// one offer: a mint that prescribes nothing, amended to a verified prescription, offers; the edit
// applying it reads that amend's text, and a later amend moves neither.
func TestTheAppliedOfferIsTheVersionInForceAtItsEdit(t *testing.T) {
	run := func() Run {
		m := rawMint("G1")
		m.Location = proto.String("The sentence")
		b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens).add(evLens, m)
		b.add(evLens, &recordpb.Amend{GapId: proto.String("G1"), FixNew: proto.String("the first offer"), FixBasis: proto.String("verified"), Basis: proto.String("b")})
		b.add("blue-respond", &recordpb.BlueEdit{EditKey: proto.String("E"), Answers: proto.String("G1"), Old: proto.String("a"), New: proto.String("b"), AppliedVerbatim: proto.Bool(true)})
		taken := rawMint("G2")
		taken.Location, taken.FixNew, taken.FixBasis = proto.String("Another"), proto.String("the mint's offer"), proto.String("proposed")
		b.add(evLens, taken)
		b.add("blue-respond", &recordpb.BlueEdit{EditKey: proto.String("F"), Answers: proto.String("G2"), Old: proto.String("a"), New: proto.String("b"), AppliedVerbatim: proto.Bool(true)})
		b.add(evLens, &recordpb.Amend{GapId: proto.String("G2"), FixNew: proto.String("a later offer"), FixBasis: proto.String("proposed"), Basis: proto.String("b")})
		b.add(evLens, &recordpb.Amend{GapId: proto.String("G1"), FixNew: proto.String("the second offer"), FixBasis: proto.String("proposed"), Basis: proto.String("b")})
		return b.seed()
	}()
	fam, err := FamilyOf(run)
	if err != nil {
		t.Fatal(err)
	}
	if got := appliedVerbatim(fam.Events, GapsByID(fam.Gaps))["G1"]; got != "the first offer" {
		t.Errorf("the offer applied reads %q, want the one in force at the edit", got)
	}
	if got := appliedVerbatim(fam.Events, GapsByID(fam.Gaps))["G2"]; got != "the mint's offer" {
		t.Errorf("the offer applied before any amend reads %q, want the mint's", got)
	}
	if offered, applied, _ := DeclineStatsOf(fam.Events, GapsByID(fam.Gaps)); offered != 1 || applied != 1 {
		t.Errorf("offered %d, applied %d, want the amend's one offer, taken", offered, applied)
	}
}
