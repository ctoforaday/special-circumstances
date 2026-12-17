package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// closedSubject is a run whose gap g2, otherLens's gap about lensSeat's gap g, the bench remanded at
// impasse, with g closed: by its minter or the bench, before the remand or after it.
type closedSubject struct {
	t                *testing.T
	runDir           string
	g, g2            string
	closeArgs        []string // the flags a close of a gap with no evidence demand carries
	refusedProposals int
	satSince         bool // the author has sat for a dispatch after the remand, to close its gap
	unclosed         bool // each sitting of the raiser's is left for its own next opening to end
}

// sit dispatches seat engaged on gap and opens its sitting, before the plan drives the run.
func (c *closedSubject) sit(seat, gap string) {
	c.t.Helper()
	if _, err := record.Append(record.Identity{Run: runtest.Open(c.t, c.runDir), SeatID: "red-chair"},
		&recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String(seat), GapIds: []string{gap}}); err != nil {
		c.t.Fatal(err)
	}
	asSeat(c.t, c.runDir, seat, "register")
}

// newClosedSubject builds the run up to the remand and the close, in their order. audited has the raiser
// sit on a close that came before the remand; unexchanged remands a gap below material that has had no
// exchange.
func newClosedSubject(t *testing.T, by string, before, audited, unexchanged bool) *closedSubject {
	t.Helper()
	c := &closedSubject{t: t, runDir: acceptRun(t), closeArgs: []string{"--verified-by", lensSeat, "--verified-with", "a read of the record",
		"--verified-against", "the gap as it stands", "--reason", "the subject stands closed"}}
	var err error
	if c.g, err = mintQuote(t, c.runDir, "G", acceptS+"."); err != nil {
		t.Fatal(err)
	}
	seedCastWith(t, c.runDir, lensSeat, otherLens)
	writeTerms(t, c.runDir, 6, 0)
	asSeat(t, c.runDir, otherLens, "register")
	if unexchanged {
		// NOT MATERIAL AND UNEXCHANGED: a remand outranks materiality, and a ruling on the chair's position
		// remands the gaps it names whatever exchange they have had.
		out, err := run(t, "mint", "--run", c.runDir, "--seat-id", otherLens, "--key", "on", "--about-kind", "gap", "--about", c.g,
			"--class", "spec_underspecification", "--problem", "the gap's check cannot fail", "--fix", "state a check that can fail",
			"--check-kind", "document", "--check", "the check names an observable outcome",
			"--severity", "low", "--likelihood", "low", "--impact", "low", "--complexity", "low")
		if err != nil {
			t.Fatalf("the mint: %v\n%s", err, out)
		}
		c.g2 = gapID(out)
	} else if c.g2, err = mintOnGap(t, c.runDir, otherLens, "on", c.g); err != nil {
		t.Fatal(err)
	}
	c.g, c.g2 = handleText(t, c.runDir, c.g), handleText(t, c.runDir, c.g2)
	c.satSince = by == "minter" && !before
	if !unexchanged {
		for range 6 { // the author leaves the gap unanswered to impasse
			c.sit(lensSeat, c.g2)
		}
	}
	closeSubject := func() {
		if by == "" {
			return // the subject stays open
		}
		if by == "minter" {
			c.sit(lensSeat, c.g)
			asSeat(t, c.runDir, lensSeat, append([]string{"close", "--id", c.g, "--as", "not_a_defect"}, c.closeArgs...)...)
			return
		}
		d := docketNow(t, c.runDir, c.g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		conveneBench(t, c.runDir, c.g)
		if out, err := answerDocketing(t, c.runDir, d, "for-author", "--final"); err != nil {
			t.Fatalf("the bench's close of %s: %v\n%s", c.g, err, out)
		}
	}
	if before {
		closeSubject()
	}
	if heard := before && audited; heard {
		// THE RAISER HAS SAT ON THE CLOSE BEFORE THE REMAND, and kept the gap: the remand is its turn again.
		c.sit(otherLens, c.g2)
		asSeat(t, c.runDir, otherLens, "regrade", "--id", c.g2, "--reason", "the check still cannot fail")
		asSeat(t, c.runDir, otherLens, "register")
	}
	d := docketNow(t, c.runDir, c.g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	// BOTH CLOSINGS ARE IN, as the dispatch orders: the raiser's is its act on g2 after the close, and
	// is no audit of the remand.
	closings := []func(){func() {
		asSeat(t, c.runDir, otherLens, "register")
		asSeat(t, c.runDir, otherLens, "closing", "--id", c.g2, "--no-text", "--reason", "the gap's check still cannot fail")
	}, func() {
		asSeat(t, c.runDir, lensSeat, "register")
		asSeat(t, c.runDir, lensSeat, "closing", "--id", c.g2, "--reason", "the check stands as it is")
	}}
	if audited {
		slices.Reverse(closings) // the raiser's last act on g2 comes after every act of its author's
	}
	for _, file := range closings {
		file()
	}
	conveneBench(t, c.runDir, c.g2)
	if out, err := answerDocketing(t, c.runDir, d, "remand", "--direction", "look again"); err != nil {
		t.Fatalf("the remand: %v\n%s", err, out)
	}
	if !before {
		closeSubject()
	}
	return c
}

// epoch is one epoch under the dispatch's own plan: the chair asks it, and each party of it sits, acts
// where acts holds its act, and ends its sitting; the chair's act comes before any of them. It returns the seats the plan engages on g2.
func (c *closedSubject) epoch(acts map[string]func()) (on []string, plan record.Plan) {
	c.t.Helper()
	asSeat(c.t, c.runDir, "red-chair", "register")
	plan = planOf(c.t, asSeat(c.t, c.runDir, "red-chair", "dispatch", "next", "--json"))
	for _, p := range plan.Parties {
		if slices.Contains(p.GapIDs, c.g2) {
			on = append(on, p.SeatID)
		}
	}
	if act := acts["red-chair"]; act != nil {
		act()
	}
	for _, p := range plan.Parties {
		register := []string{"register"}
		if p.SeatID == "judge" {
			register = append(register, "--occasion", "docket")
		}
		asSeat(c.t, c.runDir, p.SeatID, register...)
		if act := acts[p.SeatID]; act != nil {
			act()
		}
		if p.SeatID != "judge" && !(c.unclosed && p.SeatID == otherLens) {
			asSeat(c.t, c.runDir, p.SeatID, "register") // its next opening ends the sitting
		}
	}
	return on, plan
}

// items is every item of seat's list about g2 of the remand, or the re-audit.
func (c *closedSubject) items(seat string) []record.Item {
	c.t.Helper()
	w, err := record.WorkOfSeat(runtest.Open(c.t, c.runDir), "lens", seat)
	if err != nil {
		c.t.Fatal(err)
	}
	var out []record.Item
	for _, it := range w.Sitting.Open {
		if strings.Contains(it.What, c.g2) && (it.Kind == record.ItemKind(record.BlockerRemandOwed) || it.Kind == record.ItemReaudit) {
			out = append(out, it)
		}
	}
	return out
}

// chairRow is the chair's row for g2's remand, "" for none.
func (c *closedSubject) chairRow() string {
	c.t.Helper()
	w, err := record.WorkOfSeat(runtest.Open(c.t, c.runDir), "chair", "red-chair")
	if err != nil {
		c.t.Fatal(err)
	}
	for _, it := range w.Sitting.Open {
		if it.Kind == record.ItemKind(record.BlockerRemandOwed) && strings.Contains(it.What, c.g2) {
			return it.What
		}
	}
	return ""
}

func (c *closedSubject) open() bool {
	c.t.Helper()
	b, err := record.BoardJSONOfRun(runtest.Open(c.t, c.runDir))
	if err != nil {
		c.t.Fatal(err)
	}
	return slices.ContainsFunc(b.Open, func(g record.GapJSON) bool { return g.ID == c.g2 })
}

// remanded is the board's `remanded` for g2.
func (c *closedSubject) remanded() bool {
	c.t.Helper()
	b, err := record.BoardJSONOfRun(runtest.Open(c.t, c.runDir))
	if err != nil {
		c.t.Fatal(err)
	}
	i := slices.IndexFunc(b.Open, func(g record.GapJSON) bool { return g.ID == c.g2 })
	return i >= 0 && b.Open[i].Remanded
}

// eachOrder runs f on the run of each order the close and the remand come in.
func eachOrder(t *testing.T, f func(t *testing.T, c *closedSubject)) {
	t.Helper()
	inEachOrder(t, false, f)
}

func inEachOrder(t *testing.T, unexchanged bool, f func(t *testing.T, c *closedSubject)) {
	t.Helper()
	for _, o := range []struct {
		by              string
		before, audited bool
	}{{"minter", true, false}, {"minter", true, true}, {"minter", false, false}, {"bench", true, false}, {"bench", true, true}, {"bench", false, false}} {
		name := o.by + " after the remand"
		if o.before {
			name = o.by + " before the remand"
		}
		if o.audited {
			name += ", its raiser sat between"
		}
		t.Run(name, func(t *testing.T) { f(t, newClosedSubject(t, o.by, o.before, o.audited, unexchanged)) })
	}
}

// THE CLOSE OF THE GAP A REMANDED GAP IS ABOUT IS ITS RAISER'S TURN, AND HOLDS NEITHER PARTY (lead call
// 2026-11-29, §III.B0). In each order the plan readies the raiser, whose close ends the gap; the
// author's item names no act the record refuses and blocks nothing, and the record refuses the author's
// amend and regrade of the closed gap as its answer, which is why.
func TestAClosedSubjectIsTheRaisersTurn(t *testing.T) {
	eachOrder(t, func(t *testing.T, c *closedSubject) {
		// THE AUTHOR'S SITTING THE REMAND LANDED IN, its closing filed: it takes no proposal, and its item names none
		// until it sits for a dispatch after the remand, as it does to close its gap then.
		if it := c.items(lensSeat); len(it) != 1 || strings.Contains(it[0].What, namesProposal) != c.satSince {
			t.Errorf("before its next dispatch the author's item on %s names a proposal: %+v", c.g2, it)
		}
		on, plan := c.epoch(map[string]func(){
			"red-chair": func() {
				if row := c.chairRow(); !strings.Contains(row, c.g+", is closed — the dispatch readies its raiser to close it or keep it") {
					t.Errorf("the chair's row on %s does not say its raiser is readied: %q", c.g2, row)
				}
				items := c.items(lensSeat)
				if len(items) != 1 || items[0].Blocks || strings.Contains(items[0].What, "until you record") {
					t.Errorf("the author's items on %s: %+v, want one, blocking nothing", c.g2, items)
				}
				c.authorIsNamedNoRefusedAct(false)
				for _, act := range [][]string{{"amend", "--id", c.g, "--answers", c.g2, "--problem", "restated"}, {"regrade", "--id", c.g, "--answers", c.g2, "--severity", "low"}} {
					if _, err := runAt(t, append(act, "--run", c.runDir, "--seat-id", lensSeat, "--reason", "an answer")...); err == nil {
						t.Errorf("the author's %s of closed %s as its answer to %s was admitted", act[0], c.g, c.g2)
					}
				}
				items = c.items(otherLens)
				if len(items) != 2 || items[0].Blocks || items[1].Blocks {
					t.Errorf("the raiser's items on %s: %+v, want the remand's and the re-audit's, neither blocking", c.g2, items)
				}
				for _, it := range items {
					if !strings.Contains(it.What, c.g+", is closed") || !strings.Contains(it.What, "then close it, or keep it") || strings.Contains(it.What, "edit changed") {
						t.Errorf("the raiser's item does not say %s is closed and the turn is its own: %q", c.g, it.What)
					}
				}
			},
			otherLens: func() {
				asSeat(t, c.runDir, otherLens, append([]string{"close", "--id", c.g2, "--as", "moot"}, c.closeArgs...)...)
			},
		})
		if !slices.Contains(on, otherLens) {
			t.Fatalf("the plan engages %v on %s, want its raiser %s: why %q", on, c.g2, otherLens, plan.Why)
		}
		if !slices.ContainsFunc(plan.Why, func(w string) bool {
			return strings.Contains(w, c.g2) && strings.Contains(w, "the gap it is about is closed") && strings.Contains(w, "its raiser is ready, to close it or keep it")
		}) {
			t.Errorf("the plan does not say the raiser is ready because %s is closed: %q", c.g, plan.Why)
		}
		early, err := record.EarlyLensDispatches(runtest.Open(t, c.runDir))
		if err != nil || slices.ContainsFunc(early, func(e record.EarlyLensDispatch) bool { return e.GapID == c.g2 }) {
			t.Errorf("the raiser's dispatch on %s reads as one before its turn: %+v (%v)", c.g2, early, err)
		}
		if c.open() {
			t.Errorf("%s stands open after its raiser closed it", c.g2)
		}
		if on, plan := c.epoch(nil); len(on) != 0 {
			t.Errorf("the plan engages %v on %s, closed: why %q", on, c.g2, plan.Why)
		}
	})
}

// A RAISER THAT KEEPS THE GAP LEAVES IT NO DEAD END: the plan then readies the author, whose proposal of a
// close takes the remand's item off both lists and hands the raiser its window; unaccepted, it is
// docketed, and the bench's ruling for the author closes the gap.
func TestAClosedSubjectsGapItsRaiserKeepsReachesTheBench(t *testing.T) {
	eachOrder(t, func(t *testing.T, c *closedSubject) {
		keep := func() {
			asSeat(t, c.runDir, otherLens, "regrade", "--id", c.g2, "--reason", "the check still cannot fail")
		}
		if on, plan := c.epoch(map[string]func(){otherLens: keep}); !slices.Contains(on, otherLens) {
			t.Fatalf("the plan engages %v on %s, want its raiser: why %q", on, c.g2, plan.Why)
		}
		on, plan := c.epoch(map[string]func(){"red-chair": func() {
			if row := c.chairRow(); !strings.Contains(row, "its raiser has had its turn on that, and the dispatch readies its author") {
				t.Errorf("the chair's row on %s does not say what is left: %q", c.g2, row)
			}
		}, lensSeat: func() {
			if !c.remanded() {
				t.Errorf("%s, remanded with nothing pending, does not read remanded", c.g2)
			}
			c.authorIsNamedNoRefusedAct(true)
			if it := c.items(lensSeat); len(it) != 1 || !strings.Contains(it[0].What, namesProposal) {
				t.Errorf("after its raiser's audit of %s the author's item names no proposal: %+v", c.g2, it)
			}
			asSeat(t, c.runDir, lensSeat, append([]string{"motion", "docket", "file", "close", "--id", c.g2, "--as", "moot"}, c.closeArgs...)...)
			if it := c.items(lensSeat); len(it) != 0 {
				t.Errorf("the author's list still holds %+v under its standing proposal", it)
			}
			if c.remanded() {
				t.Errorf("%s reads remanded with a proposal standing on it", c.g2)
			}
			asSeat(t, c.runDir, lensSeat, "closing", "--id", c.g2, "--reason", "its subject is closed")
		}})
		if !slices.ContainsFunc(plan.Why, func(w string) bool {
			return strings.Contains(w, c.g2) && strings.Contains(w, "its raiser has had its turn on that: its author is ready")
		}) {
			t.Errorf("the plan does not say why the author of %s is ready: %q", c.g2, plan.Why)
		}
		if !slices.Equal(on, []string{lensSeat}) {
			t.Fatalf("after its raiser kept %s the plan engages %v, want its author alone: why %q", c.g2, on, plan.Why)
		}
		// THE RAISER'S WINDOW, unaccepted: its closing states nothing, since the gap it would state is closed.
		_, plan = c.epoch(map[string]func(){otherLens: func() {
			asSeat(t, c.runDir, otherLens, "closing", "--id", c.g2, "--no-text", "--reason", "the check still cannot fail")
		}})
		if !slices.ContainsFunc(plan.Parties, func(p record.Party) bool { return p.SeatID == otherLens }) {
			t.Fatalf("the plan gives the raiser no window on the proposal: %+v, why %q", plan.Parties, plan.Why)
		}
		on, plan = c.epoch(map[string]func(){"judge": func() {
			d := lastDocketing(t, c.runDir, c.g2)
			if out, err := answerDocketing(t, c.runDir, d.GetDocketingId(), "for-author", "--final"); err != nil {
				t.Errorf("the bench's ruling for the author: %v\n%s", err, out)
			}
		}})
		if !slices.Equal(on, []string{"judge"}) || c.open() {
			t.Fatalf("the window's end engages %v on %s (open %t), want the bench, which closes it: why %q", on, c.g2, c.open(), plan.Why)
		}
	})
}

// NEITHER PARTY ACTING, SOME SEAT IS READIED ON THE GAP AT EVERY EPOCH, and the run ends at its limit.
func TestAClosedSubjectsGapNobodyActsOnStallsNoEpoch(t *testing.T) {
	eachOrder(t, func(t *testing.T, c *closedSubject) { c.runsToItsLimit(nil) })
}

// A RAISER THAT KEEPS THE GAP IN A SITTING THE RECORD CANNOT CLOSE leaves the gap's exchanges NOT MEASURED,
// and the record refuses the author's proposal: its item names none, some seat is readied on the gap at
// every epoch, and the run ends at its limit. On a run whose raiser never sits on the gap at all, no
// exchange is counted and the item names none either.
func TestAClosedSubjectsAuthorIsNamedNoProposalTheRecordRefuses(t *testing.T) {
	for _, keeps := range []bool{true, false} {
		t.Run(fmt.Sprintf("raiser keeps %t", keeps), func(t *testing.T) {
			inEachOrder(t, true, func(t *testing.T, c *closedSubject) {
				c.unclosed = true
				acts := map[string]func(){"red-chair": func() { c.authorIsNamedNoRefusedAct(false) }, lensSeat: func() { c.authorIsNamedNoRefusedAct(true) }}
				if keeps {
					acts[otherLens] = func() {
						asSeat(t, c.runDir, otherLens, "regrade", "--id", c.g2, "--reason", "the check still cannot fail")
					}
				}
				c.runsToItsLimit(acts)
				if c.refusedProposals == 0 && c.exchanges() == 0 {
					t.Errorf("no proposal of the author's on %s was refused, so this measures nothing", c.g2)
				}
			})
		})
	}
}

// namesProposal is the author's item naming a proposal as its act.
const namesProposal = "a proposal to close it or regrade it"

// authorIsNamedNoRefusedAct holds the author's item to the record: it names a proposal in no state the
// record refuses one in, and in the author's own sitting it names one wherever the record takes it.
func (c *closedSubject) authorIsNamedNoRefusedAct(sitting bool) {
	c.t.Helper()
	items := c.items(lensSeat)
	if len(items) != 1 {
		c.t.Errorf("the author's items on %s: %+v, want one", c.g2, items)
		return
	}
	x := c.exchanges()
	if named := strings.Contains(items[0].What, namesProposal); named && x == 0 || !named && x >= 1 && sitting {
		c.t.Errorf("%s stands at %d exchange(s) and the author's item names a proposal: %t: %q", c.g2, x, named, items[0].What)
	}
	if x >= 1 {
		return // the admitted arm files it (TestAClosedSubjectsGapItsRaiserKeepsReachesTheBench)
	}
	for _, act := range [][]string{append([]string{"close", "--as", "moot"}, c.closeArgs...), {"regrade", "--severity", "medium", "--reason", "graded too low"}} {
		if !sitting {
			break // the author's earlier sitting, whose closing is filed, refuses it first
		}
		_, err := runAt(c.t, append(append([]string{"motion", "docket", "file"}, act...), "--id", c.g2, "--run", c.runDir, "--seat-id", lensSeat)...)
		if err == nil || !strings.Contains(err.Error(), "admitted once it has had one exchange") {
			c.t.Errorf("the author's proposal (%s) on %s with no counted exchange: %v, want refused for that", act[0], c.g2, err)
		}
	}
	if sitting {
		c.refusedProposals++
	}
}

// exchanges is the count of g2's exchanges the record gives its readers.
func (c *closedSubject) exchanges() int {
	c.t.Helper()
	run := runtest.Open(c.t, c.runDir)
	p, err := record.RunParams(run)
	if err != nil {
		c.t.Fatal(err)
	}
	xs, err := record.Exchanges(run, p)
	if err != nil {
		c.t.Fatal(err)
	}
	if x := xs[c.g2]; x != nil {
		return x.Exchanges
	}
	return 0
}

// runsToItsLimit runs epochs until the plan reports the epoch limit, some seat readied on g2 at each.
func (c *closedSubject) runsToItsLimit(acts map[string]func()) {
	t := c.t
	t.Helper()
	for i := range 20 {
		on, plan := c.epoch(acts)
		if plan.EpochLimitReached {
			return
		}
		if plan.Epoch == 0 {
			t.Fatal("the plan states no epoch")
		}
		if len(on) == 0 {
			t.Fatalf("epoch %d engages nobody on %s, open and remanded: parties %+v, why %q", plan.Epoch, c.g2, plan.Parties, plan.Why)
		}
		if i == 4 {
			writeTerms(t, c.runDir, 6, plan.Epoch+2)
		}
	}
	t.Fatal("the run never reached its epoch limit")
}

// WHILE THE SUBJECT STANDS OPEN the raiser's re-audit item names the gap it is about, never an edit of a
// sentence: an amend that names no gap is its turn.
func TestARaisersTurnOnAnAmendedSubjectNamesTheSubject(t *testing.T) {
	runDir := acceptRun(t)
	g, err := mintQuote(t, runDir, "G", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	seedCastWith(t, runDir, lensSeat, otherLens)
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on", g)
	if err != nil {
		t.Fatal(err)
	}
	c := &closedSubject{t: t, runDir: runDir, g: handleText(t, runDir, g), g2: handleText(t, runDir, g2)}
	asSeat(t, runDir, lensSeat, "register")
	asSeat(t, runDir, lensSeat, "amend", "--id", c.g, "--problem", "the quarter's costs are overstated", "--reason", "narrower than stated")
	items := c.items(otherLens)
	if len(items) != 1 || !strings.Contains(items[0].What, "the gap it is about, "+c.g+", was amended or regraded") || strings.Contains(items[0].What, "edit changed") {
		t.Errorf("the raiser's items on %s after an amend of %s naming nothing: %+v", c.g2, c.g, items)
	}
}

// THE PLAN AND THE CHAIR'S ROW NAME THE GAP'S OWN AUTHOR: the remand of a gap about another lens's open
// gap readies that lens, and no line of it says blue.
func TestARemandOnAGapOnAGapNamesTheLensThatAuthorsIt(t *testing.T) {
	c := newClosedSubject(t, "", false, false, false)
	if row := c.chairRow(); !strings.Contains(row, "the dispatch readies "+lensSeat+" for one more exchange") || strings.Contains(row, "blue") {
		t.Errorf("the chair's row for %s = %q, want its author %s readied and blue unnamed", c.g2, row, lensSeat)
	}
	on, plan := c.epoch(nil)
	if !slices.Equal(on, []string{lensSeat}) {
		t.Errorf("the plan engages %v on %s, want its author alone", on, c.g2)
	}
	want := lensSeat + " is ready for the one more exchange the remand grants"
	for _, why := range plan.Why {
		if strings.HasPrefix(why, c.g2+":") && strings.Contains(why, want) && !strings.Contains(why, "blue") {
			return
		}
	}
	t.Errorf("the plan's why = %q, want %s's line to say %q", plan.Why, c.g2, want)
}
