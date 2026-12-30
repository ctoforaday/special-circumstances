package fuzz

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/blue"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A GAP HAS TWO PARTIES (§III.B9): its raiser, the lens that minted it, and its subject's author,
// blue-respond for every report subject. Only the author proposes an act on the gap; the raiser answers
// the proposal by taking it (`regrade --accept M`, `close --accept M`) or leaves it, and a proposal left
// untaken is docketed for the bench, whose answer for the author applies it and whose answer for the
// raiser applies the raiser's text. Under a docketing either party concedes: the raiser by closing its
// gap or by taking the proposal the docketing holds, the author by accepting the raiser's statement
// (`edit --accept G`, `retire --accept G`). The sweep gates each act (motion:blue:<act>,
// accept:proposal:<act>, concession:<party>:<act>) but the retire, whose statement only a closing on an
// anchor gap makes: `retire --accept` is held by the flag gate, which retireAcceptRefused feeds.

// authorProposalTurn rotates the author's act across the sweep's runs in one process — close, regrade
// — so both are driven whichever runs reach the drive.
var authorProposalTurn atomic.Int64

// authorProposalActs is the acts the author's proposal rotates through.
var authorProposalActs = []string{"close", "regrade"}

// forcedAuthorProposalActs is authorProposalSeed's rotation: a regrade first.
var forcedAuthorProposalActs = []string{"regrade", "close"}

// proposeAsAuthor is blue, the gaps' author, proposing an act on a lens's open gap in its own sitting,
// never in a run forced to a verdict: on a coin where a gap qualifies, and on authorProposalSeed's run
// at every sitting one does. The gap has had its counted exchange, holds no proposal or docketing, no
// ruling's tombstone, no closing of blue's this sitting, and is not a dispute scenario's (whose one
// proposal is blue's regrade). The coin is drawn only once a gap qualifies, so a run with none draws as
// it did. A proposal the record admits once its read point is fresh is admitFresh's.
//
// THE FORCED RUN OPENS ON A REGRADE, and the bench sides with the raiser against it (benchRules): the
// raiser's side of a regrade states the grades as they stand, so it is always stated, and
// `--for-raiser` lands. A close reaches that side only where the lens's closing states text.
func (r *runner) proposeAsAuthor(seatID string) {
	if r.forcedVerdict() {
		return
	}
	gaps := r.authorProposalGaps(seatID)
	if len(gaps) == 0 || (!r.forceAuthorProposal && !r.coin(20)) {
		return
	}
	act := authorProposalActs[int((authorProposalTurn.Add(1)-1)%int64(len(authorProposalActs)))]
	if r.forceAuthorProposal {
		r.mu.Lock()
		n := r.authorProposalsFiled
		r.authorProposalsFiled++
		r.mu.Unlock()
		act = forcedAuthorProposalActs[n%len(forcedAuthorProposalActs)]
	}
	r.authorProposal(seatID, act, gaps[r.rng.Intn(len(gaps))])
}

// authorProposalGaps is the gaps blue may propose on (proposeAsAuthor).
func (r *runner) authorProposalGaps(seatID string) []string {
	r.mu.Lock()
	final := finalEpoch(r.planEpoch, r.planLimit)
	r.mu.Unlock()
	// A PROPOSAL FILED AT THE FINAL EPOCH IS NOT HEARD IN TIME, and the record refuses it.
	if final {
		return nil
	}
	ruled, ok := r.tombstoned()
	if !ok {
		return nil
	}
	var gaps []string
	for _, id := range r.openGaps() {
		r.mu.Lock()
		minter := r.minter[id]
		r.mu.Unlock()
		d := r.scenarioOf(id)
		if minter == "" || seatclass.RoleOfSeat(minter) != "lens" || ruled[id] || d == dirDisputeWon || d == dirDisputeLost || d == dirParty ||
			r.closedThisSitting(seatID, id) || r.beforeTheBench(id) || !r.exchanged(id) {
			continue
		}
		gaps = append(gaps, id)
	}
	return gaps
}

// authorProposal is blue's proposal of act on gap id; it reports the gap, "" where the act has nothing
// to propose.
func (r *runner) authorProposal(seatID, act, id string) string {
	reason := "fuzz: " + seatID + ", the author of " + id + "'s subject, proposes its act"
	switch act {
	case "close":
		r.admitFresh(id, proposeCloseArgs(seatID, id, "not_a_defect", reason)...)
	case "regrade":
		held := r.benchGrades(id)
		free := slices.DeleteFunc(slices.Clone(disputeDims), func(d string) bool { _, locked := held[d]; return locked })
		if len(free) == 0 {
			return ""
		}
		dim := pick(r.rng, free)
		r.admitFresh(id, "motion", "docket", "file", "regrade", "--seat-id", seatID, "--id", id,
			"--"+dim, r.gradeOtherThan(r.currentGrade(id, dim)), "--reason", reason)
	}
	return id
}

// concessionTurn and authorAcceptTurn rotate the raiser's concession and the author's across the sweep's
// runs in one process: one docketing in three that a drive may concede it concedes, and the rest stay the
// bench's, so the bench's answers keep their cells. EACH PARTY HAS ITS OWN: the author reaches a docketing
// it may take far less often than the raiser reaches one it may close, so on one rotation between them the
// raiser's draws took the turns, and a sweep whose author met none of its own turns drove no `edit --accept`
// on a docketed gap. The first the author reaches in a process is its turn.
var concessionTurn, authorAcceptTurn atomic.Int64

// docketsAreTheBenchs reports whether this run leaves every proposal and docketing to the bench, so no
// party takes or concedes one: a run forced to a verdict, whose bound a concession would move, and
// authorProposalSeed's and benchOrdersSeed's runs, whose arms are the bench's answers.
func (r *runner) docketsAreTheBenchs() bool {
	return r.forcedVerdict() || r.forceAuthorProposal || r.forceBenchOrders
}

// rotationAt sets a party's rotation for one test and returns it to its start after: the sweep runs in the
// process the tests ran in, and its runs draw few gaps a rotation may take — a rotation a test left past
// its start refused the one or two a quarter of the sweep reaches, and the sweep took none.
func rotationAt(t *testing.T, turn *atomic.Int64, n int64) {
	t.Helper()
	turn.Store(n)
	t.Cleanup(func() { turn.Store(0) })
}

func TestATestsRotationIsNotTheSweeps(t *testing.T) {
	for _, turn := range []*atomic.Int64{&concessionTurn, &authorAcceptTurn, &raiserTakesTurn} {
		t.Run("sets it", func(t *testing.T) {
			if rotationAt(t, turn, 1); turn.Load() != 1 {
				t.Errorf("the rotation is %d, want 1", turn.Load())
			}
			turn.Add(1)
		})
		if got := turn.Load(); got != 0 {
			t.Errorf("the rotation a test left is %d, want its start", got)
		}
	}
}

// concedes reports whether a party's drive concedes a docketing on gapID now, on the party's rotation: never where the dockets
// are the bench's (docketsAreTheBenchs); never on a dispute scenario's gap, whose proposal is the
// bench's to rule, or a computation scenario's, which closes only behind a reproduction (the COMPUTE
// oracle); and on the rotation's turn.
func (r *runner) concedes(gapID string, turn *atomic.Int64) bool {
	if r.docketsAreTheBenchs() {
		return false
	}
	switch r.scenarioOf(gapID) {
	case dirDisputeWon, dirDisputeLost, dirCompute, dirComputeDrifts, dirParty:
		return false
	}
	return (turn.Add(1)-1)%3 == 0
}

// raiserTakesTurn rotates the raiser's answer to the proposals it meets across the sweep's runs in one
// process: it takes two in five, and leaves the rest to be docketed and ruled.
var raiserTakesTurn atomic.Int64

// takeProposals is the raiser seatID taking, by its own act, each proposal standing on a gap of its own
// on the rotation's turn (raiserTakesTurn): `regrade --accept M` or `close --accept M`, whichever the
// proposal proposes, the tool supplying its grades or its word and verification. Under a docketing the
// take is the raiser's concession, ending the docketing and the proposal with no ruling. Never where the
// dockets are the bench's (docketsAreTheBenchs); never on a
// dispute scenario's gap, whose proposal is the bench's to rule, or a computation scenario's, which
// closes only behind a reproduction; and a close only where nothing the close guard reads refuses it —
// a live-answer demand nothing meets, a failed check standing on the gap.
func (r *runner) takeProposals(seatID string) {
	if r.docketsAreTheBenchs() {
		return
	}
	b, ok := r.board()
	if !ok {
		r.noteActErr("the record could not be read for the proposals standing on " + seatID + "'s gaps")
		return
	}
	for _, m := range record.MotionsOf(b.Events, b.At) {
		if m == nil || m.Subject != "docket" || !m.Standing() || (m.Act != "close" && m.Act != "regrade") ||
			r.minterOf(m.GapID) != seatID || !r.openOnRecord(m.GapID) {
			continue
		}
		switch r.scenarioOf(m.GapID) {
		case dirDisputeWon, dirDisputeLost, dirCompute, dirComputeDrifts, dirParty:
			continue
		}
		if m.Act == "close" {
			if d, ok := r.demandOf(m.GapID); !ok || d.Unmet() {
				continue
			}
			if _, standing := r.standingFailedCheckOf(m.GapID); standing {
				continue
			}
		}
		if (raiserTakesTurn.Add(1)-1)%5 >= 2 {
			continue
		}
		docketed := r.standingDocketings(m.GapID)
		if _, ok := r.admitFresh(m.GapID, m.Act, "--seat-id", seatID, "--accept", m.ID,
			"--reason", "fuzz: "+seatID+" takes "+m.ID+", its author's proposal on "+m.GapID); !ok {
			continue
		}
		r.countGate("accept:proposal:" + m.Act)
		if len(docketed) > 0 {
			r.countGate("accept:proposal:concession")
			r.endedUnruled(docketed, seatID+"'s take of "+m.ID)
		}
	}
}

// endedUnruled holds a concession to ending each docketing it was filed under with no ruling: none
// stands after it, and none reads ruled.
func (r *runner) endedUnruled(ds []*record.Docketing, act string) {
	ended := map[string]bool{}
	for _, d := range ds {
		ended[d.ID] = true
	}
	for _, d := range r.docketings() {
		if !ended[d.ID] {
			continue
		}
		switch {
		case d.Standing():
			r.noteActErr(act + ", a concession, left docketing " + d.ID + " standing")
		case d.Ruled():
			r.noteActErr(act + ", a concession, reads docketing " + d.ID + " ruled")
		}
	}
}

// concedeByAccept is the author's concession in its sitting: blue takes the raiser's statement on a gap
// docketed at impasse or holding blue's proposal, ending the docketing and the proposal with no ruling,
// on the concession rotation (concedes). A pair is taken by `edit --accept G` where it is the mint's
// verified prescription with its span still in the report — the pair the apply drive sends — no
// closing of the raiser's withdrew or replaced it, and the accept's planner still applies it to the
// report as it stands (statement_no_longer_plans counts each it does not); a retire the raiser's
// closing states is taken by `retire --accept G` while its anchor is still in the report. Never on an
// IGNORE scenario's gap, whose oracle holds blue to no act answering it. One per sitting.
func (r *runner) concedeByAccept(seatID string) {
	r.retireAcceptRefused(seatID)
	if r.docketsAreTheBenchs() {
		return
	}
	for _, d := range r.standingDocketings("") {
		switch d.Cause {
		case recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL:
		default:
			continue
		}
		if !r.openOnRecord(d.GapID) || r.scenarioOf(d.GapID) == dirIgnore || r.playsParty(d.GapID) {
			continue
		}
		cur, err := record.RenderRun(r.run())
		if err != nil {
			r.noteActErr("the report could not be rendered for blue's accept of " + d.GapID + ": " + err.Error())
			return
		}
		st, found, err := record.StatementOf(r.run(), d.GapID)
		if err != nil {
			r.noteActErr("the raiser's statement on " + d.GapID + " could not be read: " + err.Error())
			return
		}
		if !found || st.Withdrawn {
			continue
		}
		verb, key, fn := "edit", "concession:author:edit", ""
		if st.Retire {
			if st.AboutRef == "" || !strings.Contains(cur, st.AboutRef) {
				continue
			}
			// A RETIRE STATEMENT AND A COMPUTATION APPLYING ITS CITATION NEVER STAND TOGETHER: the closing
			// stating it is refused while one applies (L6), and a `compute --cites` after it is refused by
			// the freeze while it stands. One here is the record admitting what both refuse.
			if live := computationsCiting(r.run(), st.AboutRef); len(live) > 0 {
				r.noteActErr(fmt.Sprintf("the raiser's retire of %s stands on %s while computation %v applies it: the freeze admitted a compute --cites over a standing retire statement", st.AboutRef, d.GapID, live))
				return
			}
			verb, key = "retire", "concession:author:retire"
		} else {
			gid, fo, pairNew := r.proposalFor(d.GapID, cur)
			// THE STATEMENT IS STILL THE MINT'S PAIR, compared as text: the board's pair carries the
			// gap's marker, the statement does not.
			if gid == "" || !strings.Contains(cur, fo) || plainText(st.FixNew) != plainText(pairNew) {
				continue
			}
			// AND THE REPORT STILL TAKES IT, MARKERS AND ALL. A prescription holds each marker its minter
			// typed into it — the run on its span, as `show report` prints it — and one of those leaves
			// the sentence under it: a closed gap's, by blue's retire, which the freeze holds only for a
			// closing's road. The statement is the prescription, and no road, wherever the raiser's
			// closing states no text of its own: under a regrade's docketing it states grades. The
			// comparison above reads past markers, so the accept's own planner is asked, as the mint, the
			// closing and the freeze ask it: what it refuses the accept refuses, and the docketing is the
			// bench's. Asked before the rotation, whose turn an accept the record refuses would spend.
			if _, err := blue.PlanAccept(cur, d.GapID, st.Location, st.FixNew); err != nil {
				r.countGate("statement_no_longer_plans")
				continue
			}
			fn = pairNew
		}
		// A GAP THAT IS NOT THE ROTATION'S TO TAKE, a dispute's or a computation's, hides none after it.
		if !r.concedes(d.GapID, &authorAcceptTurn) {
			continue
		}
		if _, ok := r.do(verb, seatID).set("--accept", d.GapID).
			set("--reason", "fuzz: blue takes the raiser's statement on "+d.GapID+", conceding its docketing").admit(); !ok {
			return
		}
		r.countGate(key)
		if fn != "" {
			r.noteVerbatimGap(d.GapID, fn)
		}
		r.endedUnruled([]*record.Docketing{d}, "blue's accept of "+d.GapID)
		return
	}
}

// AUTHORPROPOSALSEED'S RUN REACHES THE BENCH ON THE AUTHOR'S REGRADE, pinned deterministically: filed on
// a lens's gap after its counted exchange, it is docketed once the raiser's sitting leaves it untaken,
// and the bench sides with the raiser — the gap's lens.
func TestTheAuthorsRegradeIsLeftToTheBenchWhichSidesWithTheRaiser(t *testing.T) {
	r, lens, gapID := proposalRun(t, dirIgnore)
	r.forceAuthorProposal = true

	r.dispatchSits("blue", "blue-respond")
	if got := r.authorProposalGaps("blue-respond"); !slices.Contains(got, gapID) {
		t.Fatalf("blue may propose on %v, want %s among them", got, gapID)
	}
	r.proposeAsAuthor("blue-respond")
	if r.actErr != "" {
		t.Fatalf("blue's regrade on %s: %s", gapID, r.actErr)
	}
	r.dispatchReturns("blue-respond", false)
	if ms := r.standingProposals(gapID); len(ms) != 1 {
		t.Fatalf("proposals standing on %s after blue's filing = %v, want one", gapID, ms)
	}
	// THE FORCED RUN'S RAISER TAKES NOTHING: the proposal is the bench's.
	rotationAt(t, &raiserTakesTurn, 0)
	r.dispatchSits("lens", lens)
	r.takeProposals(lens)
	r.dispatchReturns(lens, false)
	if got := r.docketTally()["accept:proposal:regrade"]; got != 0 {
		t.Fatalf("the raiser took the forced run's proposal: accept:proposal:regrade = %d", got)
	}

	r.partiesClose(t, lens)
	r.dispatchSits("bench", "judge", "docket")
	r.benchDisposes("judge", gapID, "repaired", "--reason", "fuzz: the grades as they stand hold")
	if r.actErr != "" {
		t.Fatalf("the bench's ruling: %s", r.actErr)
	}
	tally := r.docketTally()
	if tally["answer:proposal:raiser"] != 1 || tally["motion:blue:regrade"] != 1 {
		t.Errorf("answer:proposal:raiser = %d, motion:blue:regrade = %d, want the author's one regrade and the bench's one answer for the raiser; tally %v",
			tally["answer:proposal:raiser"], tally["motion:blue:regrade"], tally)
	}
	r.dispatchReturns("judge", r.envelopeEnds("judge"))
}

// THE RAISER TAKES THE AUTHOR'S PROPOSAL BY ITS OWN ACT, in its sitting: the take answers the proposal
// accepted and lands the act it proposes; under the proposal's docketing it is the raiser's concession,
// ending the docketing with no ruling. The rotation (raiserTakesTurn) is set to a taking turn first.
func TestTheRaiserTakesTheAuthorsProposal(t *testing.T) {
	for _, c := range []struct {
		name     string
		act      string
		docketed bool
	}{
		{"a regrade, undocketed", "regrade", false},
		{"a close, under its docketing", "close", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, lens, gapID := proposalRun(t, dirIgnore)
			r.dispatchSits("blue", "blue-respond")
			if r.authorProposal("blue-respond", c.act, gapID) != gapID || r.actErr != "" {
				t.Fatalf("blue's %s on %s: %s", c.act, gapID, r.actErr)
			}
			r.dispatchReturns("blue-respond", false)
			motions := r.standingProposals(gapID)
			if len(motions) != 1 {
				t.Fatalf("proposals standing on %s = %v, want one", gapID, motions)
			}
			if c.docketed {
				// LEFT UNTAKEN through the raiser's sitting, the proposal is docketed at the next plan.
				r.dispatchSits("lens", lens)
				r.dispatchReturns(lens, false)
				r.chairPlans(t)
				if len(r.standingDocketings(gapID)) != 1 {
					t.Fatalf("no docketing stands on %s after its raiser's sitting left %s untaken", gapID, motions[0])
				}
				r.partiesFileClosings(t, lens)
			}
			rotationAt(t, &raiserTakesTurn, 0)
			r.dispatchSits("lens", lens)
			r.docketedOffTheList("lens", lens)
			r.takeProposals(lens)
			r.sittingOwesNothing(t, lens)
			if r.actErr != "" {
				t.Fatalf("the raiser's take: %s", r.actErr)
			}
			tally := r.docketTally()
			if tally["accept:proposal:"+c.act] != 1 {
				t.Errorf("accept:proposal:%s = %d, want 1; tally %v", c.act, tally["accept:proposal:"+c.act], tally)
			}
			if want := map[bool]int{true: 1}[c.docketed]; tally["accept:proposal:concession"] != want {
				t.Errorf("accept:proposal:concession = %d, want %d", tally["accept:proposal:concession"], want)
			}
			if left := r.standingOn(gapID); len(left) > 0 {
				t.Errorf("%v still stands on %s after the raiser took %s", left, gapID, motions[0])
			}
			b, ok := r.board()
			if !ok {
				t.Fatal("the board could not be read")
			}
			for _, m := range record.MotionsOf(b.Events, b.At) {
				if m.ID == motions[0] && m.Ruling != record.AcceptedWord {
					t.Errorf("%s reads answered %q, want %q", m.ID, m.Ruling, record.AcceptedWord)
				}
			}
			// THE MOTIONS PAGE A SEAT READS says the same.
			out := r.mustExec(t, seat.GroupOf("motions"), "motions", "--seat-id", "judge")
			var page struct {
				Motions []struct {
					ID     string `json:"id"`
					Ruled  bool   `json:"ruled"`
					Ruling string `json:"ruling"`
				} `json:"motions"`
			}
			if err := json.Unmarshal([]byte(out), &page); err != nil {
				t.Fatalf("the motions page: %v", err)
			}
			for _, m := range page.Motions {
				if m.ID == motions[0] && (!m.Ruled || m.Ruling != record.AcceptedWord) {
					t.Errorf("the motions page reads %s ruled %v %q, want ruled %q", m.ID, m.Ruled, m.Ruling, record.AcceptedWord)
				}
			}
			if open := r.openOnRecord(gapID); open != (c.act == "regrade") {
				t.Errorf("%s open = %v after the raiser took a %s", gapID, open, c.act)
			}
		})
	}
}

// proposalRun is a record holding one document-check gap a lens minted with scenario fix, and the
// mint's flags in prescribe, past its counted exchange: the runner, the lens, and the gap.
func proposalRun(t *testing.T, fix string, prescribe ...string) (*runner, string, string) {
	t.Helper()
	bin := buildBinary(t)
	runDir := recordtest.TmpRun(t)
	stageRun, err := record.NewRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	cast, lanes := record.CastFor(1)
	if _, err := record.Append(record.Identity{Run: stageRun, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: lanes}); err != nil {
		t.Fatal(err)
	}
	r := newRunner(bin, runDir, newLockedRand(7))
	const sentence = "A § fuzz sentence to anchor findings."
	if err := r.stagePart(sentence + "\n"); err != nil {
		t.Fatalf("record the lane's part: %v", err)
	}
	r.chairPlans(t)
	lens := fuzzLensSeats[0]
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	r.mustExec(t, append([]string{"--json", "--seat-id", lens, "mint", "--quote", sentence,
		"--class", "false_universal", "--check-kind", "document", "--check", "acc", "--problem", "fuzz problem",
		"--fix", fix, "--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"}, prescribe...)...)
	r.dispatchReturns(lens, false)
	open := r.openGaps()
	if len(open) != 1 {
		t.Fatalf("the board holds %v open after one mint, want one gap", open)
	}
	gapID := open[0]
	r.noteMint(lens, gapID)
	r.exchangeOn(t)
	return r, lens, gapID
}

// closedByParty reports whether gapID closed by a party's answer rather than a ruling or a repair: a
// close on evs that takes a proposal on it (Close.accepts), or its raiser's close where a concession
// ended a docketing on it unruled.
func (r *runner) closedByParty(evs []*record.Event, gapID string) bool {
	byRaiser := false
	for _, e := range evs {
		if c, ok := recordpb.BodyAs[*recordpb.Close](e); ok && c.GetGapId() == gapID {
			if c.GetAccepts() != "" {
				return true
			}
			byRaiser = byRaiser || e.GetSeatId() == r.minterOf(gapID)
		}
	}
	if !byRaiser {
		return false
	}
	for _, d := range r.docketings() {
		if d.GapID == gapID && !d.Standing() && !d.Ruled() {
			return true
		}
	}
	return false
}

// docketProposal is blue's proposal of act on gapID, left untaken through its raiser's sitting and
// docketed at the next plan; it reports the docketing.
func (r *runner) docketProposal(t *testing.T, lens, act, gapID string) *record.Docketing {
	t.Helper()
	r.dispatchSits("blue", "blue-respond")
	if r.authorProposal("blue-respond", act, gapID) != gapID || r.actErr != "" {
		t.Fatalf("blue's %s on %s: %s", act, gapID, r.actErr)
	}
	r.dispatchReturns("blue-respond", false)
	r.dispatchSits("lens", lens)
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	ds := r.standingDocketings(gapID)
	if len(ds) != 1 {
		t.Fatalf("docketings standing on %s after its raiser left blue's %s untaken = %d, want one", gapID, act, len(ds))
	}
	return ds[0]
}

// closedOnRecordByParty is closedByParty over the record as it stands.
func (r *runner) closedOnRecordByParty(t *testing.T, gapID string) bool {
	t.Helper()
	b, ok := r.board()
	if !ok {
		t.Fatal("the board could not be read")
	}
	return r.closedByParty(b.Events, gapID)
}

// A RAISER'S CLOSE IS A PARTY'S ANSWER ONLY WHERE IT ENDED A DOCKETING UNRULED: one of a gap nothing
// docketed is red's close of work nobody showed, and one after the bench ruled the docketing is too.
func TestARaisersCloseWithNoDocketingToEndIsNoPartysAnswer(t *testing.T) {
	plainClose := func(t *testing.T, r *runner, lens, gapID string) {
		t.Helper()
		r.dispatchSits("lens", lens)
		r.admitFresh(gapID, "close", "--seat-id", lens, "--id", gapID, "--as", "repaired", "--reason", "fuzz: the raiser's close",
			"--verified-by", lens, "--verified-with", "fuzz", "--verified-against", "rec")
		if r.actErr != "" || r.openOnRecord(gapID) {
			t.Fatalf("the raiser's close of %s: %s", gapID, r.actErr)
		}
		if r.closedOnRecordByParty(t, gapID) {
			t.Errorf("%s, closed by its raiser with no docketing to end, reads as closed by a party", gapID)
		}
	}
	t.Run("nothing docketed", func(t *testing.T) {
		r, lens, gapID := proposalRun(t, dirApply)
		plainClose(t, r, lens, gapID)
	})
	t.Run("the docketing ruled", func(t *testing.T) {
		r, lens, gapID := proposalRun(t, dirApply)
		r.docketProposal(t, lens, "regrade", gapID)
		r.partiesFileClosings(t, lens)
		r.chairPlans(t)
		r.dispatchSits("bench", "judge", "docket")
		r.benchDisposes("judge", gapID, "repaired", "--reason", "fuzz: the grades as they stand hold")
		r.dispatchReturns("judge", false)
		if r.actErr != "" || !r.openOnRecord(gapID) {
			t.Fatalf("the bench's ruling on %s's regrade: %s", gapID, r.actErr)
		}
		plainClose(t, r, lens, gapID)
	})
}

// THE RAISER'S CLOSE OF ITS GAP UNDER THE AUTHOR'S PROPOSAL: refused naming the proposal while it stands
// undocketed, and once it is docketed admitted as the raiser's concession, ending the docketing and the
// proposal with no ruling.
func TestTheRaisersCloseIsRefusedUnderAProposalAndConcedesItsDocketing(t *testing.T) {
	r, lens, gapID := proposalRun(t, dirIgnore)
	r.dispatchSits("blue", "blue-respond")
	if r.authorProposal("blue-respond", "regrade", gapID) != gapID || r.actErr != "" {
		t.Fatalf("blue's regrade on %s: %s", gapID, r.actErr)
	}
	r.dispatchReturns("blue-respond", false)
	r.dispatchSits("lens", lens)
	r.docketedOffTheList("lens", lens)
	r.closeBeforeTheBench(lens, gapID)
	r.dispatchReturns(lens, false)
	if r.actErr != "" || r.docketedClosesRefused != 1 {
		t.Fatalf("the raiser's close under the undocketed proposal: %d refused (want 1); %s", r.docketedClosesRefused, r.actErr)
	}
	r.chairPlans(t)
	if len(r.standingDocketings(gapID)) != 1 {
		t.Fatalf("no docketing stands on %s once its raiser left the proposal untaken", gapID)
	}
	if r.closedOnRecordByParty(t, gapID) {
		t.Errorf("%s, docketed and open, reads as closed by a party", gapID)
	}
	r.partiesFileClosings(t, lens)
	rotationAt(t, &concessionTurn, 0)
	r.dispatchSits("lens", lens)
	r.docketedOffTheList("lens", lens)
	r.closeBeforeTheBench(lens, gapID)
	r.sittingOwesNothing(t, lens)
	if r.actErr != "" {
		t.Fatalf("the raiser's concession: %s", r.actErr)
	}
	if got := r.docketTally()["concession:raiser:close"]; got != 1 {
		t.Errorf("concession:raiser:close = %d, want 1", got)
	}
	if !r.closedOnRecordByParty(t, gapID) {
		t.Errorf("%s, closed by its raiser's concession, does not read as closed by a party", gapID)
	}
	if left := r.standingOn(gapID); len(left) > 0 || r.openOnRecord(gapID) {
		t.Errorf("after the raiser's concession %s is open %v with %v standing on it", gapID, r.openOnRecord(gapID), left)
	}
}

// THE AUTHOR'S ACCEPT OF THE RAISER'S TEXT UNDER A DOCKETING IS ITS CONCESSION: `edit --accept G` lands
// the mint's prescription, answers the gap, and ends the docketing and the proposal it holds unruled.
func TestTheAuthorsAcceptConcedesItsDocketing(t *testing.T) {
	r, lens, gapID := proposalRun(t, dirApply, "--new", "A § fuzz sentence, repaired.")
	d := r.docketProposal(t, lens, "close", gapID)
	r.partiesFileClosings(t, lens)
	// THE RAISER'S ROTATION IS ITS OWN: where it stands decides nothing of the author's.
	rotationAt(t, &concessionTurn, 1)
	rotationAt(t, &authorAcceptTurn, 0)
	r.dispatchSits("blue", "blue-respond")
	r.docketedOffTheList("blue", "blue-respond")
	r.concedeByAccept("blue-respond")
	r.sittingOwesNothing(t, "blue-respond")
	if r.actErr != "" {
		t.Fatalf("blue's concession: %s", r.actErr)
	}
	if got := r.docketTally()["concession:author:edit"]; got != 1 {
		t.Fatalf("concession:author:edit = %d, want 1; tally %v", got, r.docketTally())
	}
	for _, e := range r.docketings() {
		if e.ID == d.ID && (e.Standing() || e.Ruled()) {
			t.Errorf("docketing %s standing %v, ruled %v after blue's accept; want ended unruled", d.ID, e.Standing(), e.Ruled())
		}
	}
	if left := r.standingProposals(gapID); len(left) > 0 {
		t.Errorf("proposal(s) %v still stand on %s after blue's concession", left, gapID)
	}
	// THE CONCESSION IS BLUE'S ANSWER, SO THE NEXT PLAN ENGAGES THE RAISER on the gap (seed 15): the gap it left
	// before the bench when it last sat is its own again, and a plan readying nobody on it fails the run.
	r.presented.add(gapID)
	r.evaluated.add(gapID)
	r.heldOpen.add(gapID)
	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.dispatchReturns("red-chair", false)
	if !engages(plan, lens, gapID) {
		t.Errorf("the plan after blue's concession does not engage %s on %s", lens, gapID)
	}
	if r.tallyLensTurns(plan); r.actErr != "" {
		t.Fatalf("the oracle over that plan: %s", r.actErr)
	}
	for _, final := range []bool{false, true} {
		r.tallyLensTurns(map[string]any{"parties": []any{}, "final_sitting": final})
		if (r.actErr == "") != final {
			t.Errorf("a plan (final %t) engaging nobody on %s: %q", final, gapID, r.actErr)
		}
		r.actErr = ""
	}
	r.planEpoch, r.planLimit = 11, 12
	r.dispatchSits("lens", lens)
	mootPending.Store(false)
	r.closeGap(lens, gapID)
	if r.actErr != "" || r.openOnRecord(gapID) || r.heldOpen.has(gapID) {
		t.Errorf("the raiser's close of %s after blue's concession: open %t, held %t: %s", gapID, r.openOnRecord(gapID), r.heldOpen.has(gapID), r.actErr)
	}
}

// A PRESCRIPTION THE REPORT MOVED UNDER IS NO STATEMENT THE AUTHOR TAKES: the drive leaves its docketing
// to the bench. The state, as the sweep's own drives reach it: the minter restates its prescription as
// the board prints the pair, with the marker of another lens's gap on the sentence typed into it; that
// gap closes and blue retires its marker, which no statement before the bench holds, the prescription
// being no closing's road; blue's regrade is docketed, where the raiser's closing states grades and no
// text, so the statement on the gap is still the prescription. `edit --accept` refuses it as stale.
func TestTheAuthorLeavesAStalePrescriptionToTheBench(t *testing.T) {
	const sentence = "A § fuzz sentence to anchor findings."
	r, lens, gapID := proposalRun(t, dirApply, "--new", "A § fuzz sentence, repaired.")
	other := fuzzLensSeats[1]
	r.chairPlans(t)
	r.dispatchSits("lens", other)
	r.mustExec(t, "--json", "--seat-id", other, "show", "report")
	r.mustExec(t, "--json", "--seat-id", other, "mint", "--quote", sentence,
		"--class", "spec_underspecification", "--check-kind", "document", "--check", "acc", "--problem", "fuzz problem",
		"--fix", dirCounter, "--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason")
	r.dispatchReturns(other, false)
	open := slices.DeleteFunc(r.openGaps(), func(id string) bool { return id == gapID })
	if len(open) != 1 {
		t.Fatalf("the board holds %v open beside %s, want the other lens's one gap", open, gapID)
	}
	sibling := open[0]
	r.noteMint(other, sibling)

	// THE MINTER'S RESTATED PRESCRIPTION IS THE BOARD'S PAIR, as the sweep's amend drive passes it.
	r.dispatchSits("lens", lens)
	cur, err := record.RenderRun(r.run())
	if err != nil {
		t.Fatal(err)
	}
	_, _, pairNew := r.proposalFor(gapID, cur)
	if !strings.Contains(pairNew, anchor.Token(sibling)) {
		t.Fatalf("the board's pair for %s is %q, want it carrying %s's marker", gapID, pairNew, sibling)
	}
	if _, ok := r.admitFresh(gapID, "amend", "--seat-id", lens, "--id", gapID, "--fix-new", pairNew, "--reason", "fuzz: the prescription restated"); !ok {
		t.Fatalf("the minter's restated prescription on %s: %s", gapID, r.actErr)
	}
	r.dispatchReturns(lens, false)

	r.dispatchSits("lens", other)
	r.admitFresh(sibling, "close", "--seat-id", other, "--id", sibling, "--as", "not_a_defect", "--reason", "fuzz: the other lens's close",
		"--verified-by", other, "--verified-with", "fuzz", "--verified-against", "rec")
	r.dispatchReturns(other, false)
	if r.actErr != "" || r.openOnRecord(sibling) {
		t.Fatalf("the other lens's close of %s: %s", sibling, r.actErr)
	}
	r.dispatchSits("blue", "blue-respond")
	r.mustExec(t, "--json", "--seat-id", "blue-respond", "retire", "--anchor", sibling, "--reason", "fuzz: the closed gap's marker leaves its sentence")
	r.dispatchReturns("blue-respond", false)

	d := r.docketProposal(t, lens, "regrade", gapID)
	rotationAt(t, &authorAcceptTurn, 0)
	r.dispatchSits("blue", "blue-respond")
	out, err := r.exec("--json", "--seat-id", "blue-respond", "edit", "--accept", gapID, "--reason", "fuzz: blue takes the prescription")
	if err == nil || !strings.Contains(out, "stale rather than wrong") || !strings.Contains(out, sibling) {
		t.Fatalf("blue's accept of %s's prescription, which carries %s's retired marker: err %v\n%s", gapID, sibling, err, out)
	}
	r.concedeByAccept("blue-respond")
	if r.actErr != "" {
		t.Fatalf("the drive's concession over a stale prescription: %s", r.actErr)
	}
	if tally := r.docketTally(); tally["concession:author:edit"] != 0 || tally["statement_no_longer_plans"] != 1 {
		t.Errorf("concession:author:edit = %d, statement_no_longer_plans = %d over a stale prescription, want no concession and the one statement counted",
			tally["concession:author:edit"], tally["statement_no_longer_plans"])
	}
	// THE ROTATION'S TURN IS KEPT for a docketing the author can take: the sweep gates the concession.
	if got := authorAcceptTurn.Load(); got != 0 {
		t.Errorf("the author's rotation stands at %d after a docketing the drive could not take, want its turn kept", got)
	}
	if ds := r.standingDocketings(gapID); len(ds) != 1 || ds[0].ID != d.ID {
		t.Fatalf("docketings standing on %s = %v, want %s left to the bench", gapID, ds, d.ID)
	}
	r.dispatchReturns("blue-respond", false)

	// THE BENCH ANSWERS IT ON THE GRADES, applying no text.
	r.partiesClose(t, lens)
	r.dispatchSits("bench", "judge", "docket")
	r.benchDisposes("judge", gapID, "repaired", "--reason", "fuzz: the grades as they stand hold")
	if r.actErr != "" {
		t.Fatalf("the bench's ruling: %s", r.actErr)
	}
	if got := r.docketTally()["answer:proposal:raiser"]; got != 1 {
		t.Errorf("answer:proposal:raiser = %d, want the bench's one answer; tally %v", got, r.docketTally())
	}
	r.dispatchReturns("judge", r.envelopeEnds("judge"))
}

// partiesFileClosings is the docketed gap's parties filing their closings on it, as the sweep's
// sittings do before either concedes: the chair plans, and the lens and blue each sit and file theirs.
func (r *runner) partiesFileClosings(t *testing.T, lens string) {
	t.Helper()
	r.chairPlans(t)
	for _, p := range []struct{ role, seat string }{{"lens", lens}, {"blue", "blue-respond"}} {
		r.dispatchSits(p.role, p.seat)
		r.fileClosings(p.seat)
		r.dispatchReturns(p.seat, false)
	}
}

// sittingOwesNothing ends seatID's sitting as the drive does — every item it owes discharged — and holds
// its envelope admitted.
func (r *runner) sittingOwesNothing(t *testing.T, seatID string) {
	t.Helper()
	r.dischargeOwed(seatID)
	if refusal, err := record.EnvelopeRefusal(r.run(), seatID, true); err != nil || refusal != "" {
		t.Errorf("%s's sitting owes after its act: %q (%v)", seatID, refusal, err)
	}
	r.dispatchReturns(seatID, false)
}

// retireAcceptDriven is whether this process has driven the refused `retire --accept` below.
var retireAcceptDriven atomic.Bool

// retireAcceptRefused is blue's `retire --accept G` on an open gap whose raiser states no retire, once per
// process: the record refuses it as a conflict naming the road the statement takes (`edit --accept`).
// A raiser's stated retire is rare — only a closing on an anchor gap makes one — so this is the drive
// that passes the flag on every sweep part; concedeByAccept takes a stated one where it stands.
func (r *runner) retireAcceptRefused(seatID string) {
	for _, id := range r.openGaps() {
		st, found, err := record.StatementOf(r.run(), id)
		if err != nil || !found || st.Retire {
			continue
		}
		if !retireAcceptDriven.CompareAndSwap(false, true) {
			return
		}
		out, err := r.exec("--json", "retire", "--seat-id", seatID, "--accept", id,
			"--reason", "fuzz: blue takes a retire "+id+"'s raiser never stated")
		env, ok := refusalEnvelopeIn(out)
		switch {
		case err == nil:
			r.noteActErr("blue's retire --accept " + id + ", whose raiser states no retire, was admitted: " + firstLine(out))
		case !ok || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, "`edit --accept "+id+"`"):
			r.noteActErr("blue's retire --accept " + id + ", whose raiser states no retire, was refused without naming `edit --accept`: " + firstLine(out))
		}
		return
	}
}
