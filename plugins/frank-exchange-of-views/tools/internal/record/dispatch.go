package record

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// Party is one seat the chair engages and the gaps it is engaged on. A lens engaged with no gaps
// has never sat or last sat behind the report head (retirement.go), or owes a check or a gap of a
// failed check of its own, and sits to audit the current report.
type Party struct {
	SeatID string   `json:"seat_id"`
	GapIDs []string `json:"gap_ids" desc:"the gaps this party is engaged on; empty for a lens readied to audit the report — it has never sat, or the report head is past its pin, the head of the latest report text delivered to it in a sitting it sat through (a delivery outside any sitting counts as sat through), or it owes the whole report — its first whole delivery or its full re-read, which readies it at an unmoved head — or by a check of its that failed (a citation it read nothing of, a computation it judged unsound), or by a reading debt of its own (a source its reading read against its sentence and found to say otherwise, with no gap of that class standing — it mints the gap or reads again), or a position the bench upheld naming its area; empty for blue readied to remedy a failed check — fix or retire a computation judged unsound or cut its sentence, retire a citation no check could read or cut its sentence — or to record a fate on an open inquiry, or to split the question or record a question part's coverage; empty for the logic lens readied to check a settled inquiry or a question part's coverage; empty for a lens or blue readied for its closing on a docketed gap alone, which the plan's closing_owed blockers name" bench:"the gaps docketed for the bench: the chair convenes it for its docket, and for nothing else"`
}

// PlanBlocker is one entry of the gate's list (PassBlockers) as the plan relays it: what holds a
// PASS, what it is, and the seat whose act clears it ("" where no seat on the record can). The
// workflow reads the record only through the plan, so this is how it learns that a motion whose
// gavel is the bench's still stands at the exit.
type PlanBlocker struct {
	Kind    BlockerKind `json:"kind"`
	Subject string      `json:"subject" desc:"the reference that names it: a gap id, a motion id, a lens seat, an anchor; empty for the run-wide kinds"`
	Owner   string      `json:"owner"`
}

// RemandOwed is one gap whose remand's exchange the plan readies, and the direction that exchange
// owes — the gap view's `docket_direction`, which the record refuses blank on a remand.
type RemandOwed struct {
	GapID     string `json:"gap_id"`
	Direction string `json:"direction" pattern:"\\S" desc:"never blank: the record refuses a remand without one"`
}

// ExchangeCount is one gap's exchanges as the plan relays them: Count is the total had on the gap
// (GapExchanges.Exchanges — monotone, never reset by a remand), and Unresolved is the engaged
// sittings the record cannot close (GapExchanges.Unresolved), which are not counted and not zero. A
// gap with no counted exchange and an unresolved sitting is NOT MEASURED, and the two fields say so
// apart.
type ExchangeCount struct {
	GapID      string `json:"gap_id"`
	Count      int    `json:"count" min:"0"`
	Unresolved int    `json:"unresolved" min:"0"`
}

// exchangeCountOf is a gap's entry off the fold; x is nil for a gap no exchange fold names.
func exchangeCountOf(gapID string, x *GapExchanges) ExchangeCount {
	if x == nil {
		return ExchangeCount{GapID: gapID}
	}
	return ExchangeCount{GapID: gapID, Count: x.Exchanges, Unresolved: x.Unresolved}
}

// Plan is what `feov-record dispatch next` computes FROM THE BOARD (plans/roundless.md §III.B.1).
// The record stores it as printed (recordpb.Plan); the hook writes that into the chair's envelope
// (ChairEnvelope); the workflow dispatches what it says; nothing in it is a seat's assertion. Capture
// compares what the workflow received with what the record stored.
type Plan struct {
	// Key is the plan's identity: two plans carry one key when they decide the same — every field
	// but those tagged `key:"-"`, which say when the plan was asked (Plan.WithKey). The engine's no-progress
	// valve compares keys across chair sittings, so a plan the record computes the same sitting after
	// sitting is one key repeating.
	Key string `json:"key" pattern:"^[0-9a-f]{16}$" desc:"the plan's identity: the same in two chair sittings whose plans decide the same — everything here but epoch, final_sitting and passed"`
	// Head is the events.id of the latest blue_edit or report_part — the report the parties audit.
	Head int64 `json:"head" min:"0" desc:"events.id of the report head the parties audit"`
	// Parties is who to engage; empty is the termination signal, and empty is [], never null.
	Parties []Party `json:"parties"`
	// Docket names the gaps docketed at impasse THIS chair sitting: the verb files a docket motion
	// for each under the chair's authorship the moment impasse is first computed, so "docketed" and
	// "at impasse" are one fact and no seat's discretion sits between a stalled gap and the bench.
	// Asked again in the same sitting, the plan still names them — the chair relays the plan it asks
	// for last, and the parties of what this sitting docketed owe their closings on it.
	Docket []string `json:"docket" desc:"gaps the verb docketed for the bench at this sitting"`
	// RemandOwed names the gaps whose remand's one more exchange this plan readies (routeRemandOwed),
	// each with the research direction the remand states: blue is among Parties for it until it has
	// acted, and then its minter alone, whose re-audit ends the exchange (partiesOnRoute). The
	// duty lasts exactly as long as the exchange is owed, and it quotes THIS direction, the record's,
	// never the bench envelope's account of its own ruling.
	RemandOwed []RemandOwed `json:"remand_owed" desc:"gaps the bench remanded whose one more exchange this plan readies, each with the research direction the remand states: its author — blue, or the lens whose gap it is about — is among the parties for it until it has acted, and then its raiser alone, whose re-audit ends the exchange"`
	// Exchanges is one entry per gap a party is engaged on, in the order the parties first name
	// them. It is the engine's measure of movement that the head does not carry: a gap marching to
	// impasse keeps its head and its parties while its count advances, so the engine's no-progress
	// valve keys on these and capture holds each to the record.
	Exchanges []ExchangeCount `json:"exchanges" desc:"one entry per gap a party is engaged on: the exchanges had on it, and the engaged sittings the record cannot close — not counted, and not zero"`
	// ToDocket is the docketings this plan writes: one per gap it puts before the bench, with the
	// cause, the basis the bench rules on, and for a proposal its minter did not accept, the
	// proposal. `dispatch next` writes each as a Docketing row. Never relayed.
	ToDocket []docketingEntry `json:"-"`
	// PassPermitted: a report is ingested, nobody is dispatched, and every blocker left on the gate's
	// list (PassBlockers) is the chair's own to clear this sitting — its
	// spot-check of the stale areas. Its work list marks those blocking until they are done.
	PassPermitted bool `json:"pass_permitted"`
	// StaleAreas is every retired lens whose pin the head has moved past with changes no spot-check
	// has borne. The chair reads those changes against that area's duties and records a spot-check of
	// each area, with a bearing for each change; a PASS is refused until it has. An area a spot-check bore owes no repeat until it
	// changes again.
	StaleAreas []StaleArea `json:"stale_areas" desc:"each retired lens whose pin the report head has moved past with changes no spot-check has borne: the chair reads those changes and records one spot-check for each area, with one bearing for each change, before a PASS"`
	// Ceiling is the run at its limit: the run's epoch limit is reached with parties still ready
	// (EpochLimitReached). A gap's own limit ends in a ruling that closes it — a second remand at
	// impasse is refused (requireRemandWithinLimit) — so no open gap holds the run at a ceiling.
	Ceiling bool `json:"ceiling"`
	// MaxEpochs is the run's epoch limit (Params.MaxEpochs); 0 when the run is held to none.
	MaxEpochs int `json:"max_epochs" min:"0" desc:"the run's epoch limit, a term setup records; 0 when the run is held to none"`
	// Epoch is the epoch the record has reached: the chair sittings opened so far, this one included.
	Epoch int `json:"epoch" key:"-" min:"0" desc:"the epoch the record has reached: the chair sittings opened so far, this one included"`
	// FinalSitting: this chair sitting opens the run's last epoch (isFinalEpoch), whoever the board
	// readies. Only the closings owed on docketed gaps are filed after it, by the parties that owe them
	// and nothing else (L44′), and no minter window or exchange follows, so of the motions filed in it
	// only a petition is heard in time to change how the run ends — by the bench at the exit — and
	// `motion … file` refuses the others there (HeardInTime).
	FinalSitting bool `json:"final_sitting" key:"-" desc:"this chair sitting opens the run's last epoch: only the closings owed on docketed gaps are filed after it, and of the motions filed now only a petition is heard, by the bench at the exit"`
	// EpochLimitReached: this chair sitting opens the run's last epoch with parties the board
	// readies, or a hearing a filing is owed, and neither is convened beyond the closings owed — or it
	// opens the last epoch that dispatches a lens with blue the only party, held out of it
	// (blueHeldOut), and owing no closing — and the run ends CEILING. A last epoch with nobody ready and
	// nothing owed is not at the limit: it ends as any empty plan does.
	EpochLimitReached bool `json:"epoch_limit_reached" desc:"the run's epoch limit leaves undispatched a party the board readies — any but for the closings it owes, at the sitting that opens the run's last epoch; blue, the only one and owing no closing, at the sitting before it — so nobody else is dispatched, and ceiling is set for that reason"`
	// Blockers is everything holding a PASS, from the list the verdict gate refuses on, each with the
	// seat that clears it. A blocker whose owner is not the chair readies that owner, once per cause
	// (Why says which); one still standing when the debate ends with the bench as its owner is what
	// the terminal bench sitting rules.
	//
	// EMPTY ONLY WHEN A PASS IS PERMITTED. PassPermitted is a report ingested, nobody ready and every
	// blocker the chair's; without it the plan has a party (each readied by a blocker on this list),
	// no report (no_report), or a blocker another seat owns. The engine's schema refuses a relay that
	// breaks it: o3's chair, refused a nested relay, re-sent the fields with `parties` and `blockers`
	// emptied, and the engine read the fabricated plan as the record's word that nobody sits.
	Blockers []PlanBlocker `json:"blockers" emptyonlywith:"pass_permitted" desc:"everything holding a PASS, from the list the verdict gate refuses on, with the seat whose act clears each; empty only when pass_permitted is true"`
	Why      []string      `json:"why"` // the readiness of each source, in words a reader can check against the board
	// Passed is true when the chair recorded the PASS in the sitting that asked, absent while it has
	// not (chairPassedOf). THE WORKFLOW ENDS THE DEBATE ON THIS FIELD, and the chair's envelope is
	// this plan: the PASS reaches the engine as the record's fact, never as the chair's restatement
	// of it. It says what the asking sitting did, not what the board decides, so the key leaves it
	// out.
	Passed bool `json:"passed,omitempty" key:"-" desc:"true when the chair recorded the PASS in this sitting; absent while it has not"`
}

// ChairPassedAt says whether the chair recorded the PASS in its latest sitting on the record q
// reads: the plan's `passed` as `dispatch next` prints it there. migrate carries it onto a stored
// plan written before the plan held the field.
func ChairPassedAt(q recordsql.Querier) (bool, error) {
	evs, win, err := eventsAt(q)
	if err != nil {
		return false, err
	}
	return chairPassedOf(evs, win), nil
}

// chairPassedOf says whether the chair recorded the PASS in its latest sitting — the one asking for
// the plan.
func chairPassedOf(evs []*Event, win WindowIndex) bool {
	for _, e := range thisSitting(evs, win, chairSeat) {
		if _, ok := recordpb.BodyAs[*recordpb.Gate](e); ok {
			return true
		}
	}
	return false
}

// closingsAwaitedWhy is the plan's reason for a docketed gap whose parties' closings are awaited: due,
// the parties readied to file theirs.
func closingsAwaitedWhy(gapID string, due []string) string {
	return fmt.Sprintf("%s: docketed — the closing of %s is owed on it, and each is readied to file it; the bench sits on the gap once no party's closing is awaited", gapID, strings.Join(due, " and "))
}

// proposalWindowWhy is the plan's reason for a gap a proposal stands on in its minter's window.
func proposalWindowWhy(gapID, motion, minter string, awaited []string) string {
	why := fmt.Sprintf("%s: proposal %s stands in its raiser's window — %s is readied to accept it, or to argue its closing", gapID, motion, minter)
	for _, p := range awaited {
		if p != minter {
			why += fmt.Sprintf(", and %s to file its closing", p)
		}
	}
	return why + "; unaccepted after that sitting, it is docketed for the bench"
}

// proposalBasis is the words the bench rules on at a proposal's docketing: the proposal, its filer and
// its own basis.
func proposalBasis(m *Motion, gapID, minter string) string {
	if m == nil {
		return fmt.Sprintf("a proposal on %s its raiser %s did not accept in its window; the bench owes a ruling", gapID, minter)
	}
	return fmt.Sprintf("%s proposes to %s %s, and its raiser %s did not accept it in its window; the bench owes a ruling. The proposal's basis: %s", m.Filer, m.Act, gapID, minter, m.Basis)
}

// impasseBasis is the ask of the docket motion filed on a gap at impasse.
func impasseBasis(gapID string) string {
	return fmt.Sprintf("at impasse under the run's terms — the exchanges on %s reached their limit without resolving it; the bench owes a ruling", gapID)
}

// docketingEntry is one docketing a plan writes (Plan.ToDocket): the gap, why it is before the
// bench, the words the bench rules on, and for cause PROPOSAL the proposal it holds.
type docketingEntry struct {
	gapID, basis, motionID string
	cause                  recordpb.DocketingCause
}

type openGap struct {
	id, minter, severity string
	// material is the gap view's column — the one definition — and classMaterial the class's
	// default, which the reason names when the class alone makes the gap not material.
	material      bool
	classMaterial string
	// docketing is the gap view's `standing_docketing`, and docketedAt its `standing_docketing_at`:
	// the docketing before the bench on the gap, "" and 0 when none stands. The bench's sitting for it
	// is keyed on its row (benchSatFor).
	docketing  string
	docketedAt int64
	// unruledFiled is the gap view's `unruled_docket_filed`: the events.id of the proposal standing
	// unanswered on the gap, 0 when none stands; unruledMotion its motion id.
	unruledFiled  int64
	unruledMotion string
	// direction is the gap view's `docket_direction`: the research direction the latest remand
	// states, which the plan's reason quotes when the remand's exchange is owed.
	direction string
	// inquiry is the inquiry the gap is about, "" for a gap about anything else (inquiryAbout).
	inquiry string
}

// PlanDispatch computes readiness from four sources — each cast lens the report head has moved past, each
// open material gap below its limits, each docketed gap awaiting the bench, and the owner of each
// blocker another seat must clear (the bench for a motion, a lens for a check of its that failed) — and
// the two derived facts the termination turns on. It writes nothing.
//
// ONE READ TRANSACTION, as a narrowed view reads (readSnapshot). The plan folds the events and reads
// each gap's openness, docket and materiality off the `gap` view; asked of the record at two moments,
// a docket motion filed between them readied the bench for a gap whose motion the plan's own blocker
// list did not hold. Seats write in parallel, so every question the plan asks is asked of the one
// snapshot its events came off.
//
// THE FOLD RUNS AFTER THE TRANSACTION CLOSES. The transaction reads (planReadsAt) and nothing else:
// held across the fold, it would hold the handle's one connection and the WAL read mark for as long
// as the CPU takes over the whole record.
func PlanDispatch(run Run) (Plan, error) {
	var r planReads
	if err := readSnapshot(run, func(q recordsql.Querier) error {
		var err error
		r, err = planReadsAt(q)
		return err
	}); err != nil {
		return emptyPlan(), err
	}
	return planFrom(r, filesOf(run))
}

// planFrom is the plan from what planReadsAt read, under the run's terms — refused where the record
// holds no cast, or where the fold breaks a rule the plan's declaration states.
func planFrom(r planReads, files runFiles) (Plan, error) {
	if r.cast == nil {
		return emptyPlan(), errNoCast
	}
	params, err := files.params()
	if err != nil {
		return emptyPlan(), err
	}
	plan := foldPlan(params, r).WithKey()
	if err := relayable(plan); err != nil {
		return emptyPlan(), err
	}
	return plan, nil
}

// errNoCast is the dispatch's refusal of a record that holds no cast.
var errNoCast = errors.New("the record holds no cast. setup writes the run's admissible seats before any seat registers; a run without one has nothing to dispatch against")

// planReads is every answer the dispatch plan takes off the record, read on one snapshot
// (planReadsAt) and folded after it closes (foldPlan).
type planReads struct {
	cast  []string
	head  int64
	evs   []*Event
	win   WindowIndex
	fresh map[string]bool
	gaps  []openGap
	// found is every located reading (locatedReadingsAt), on the same snapshot: the reading debt's input.
	found   []locatedReading
	remands map[string][]remandRow
	// sat is what the folds take of the stored sittings (sittingAnswersAt), on the same snapshot.
	sat sittingAnswers
	// failed is every failed sitting (failedSittingsAt), on the same snapshot: no turn in an exchange.
	failed []FailedSitting
	// parts is every question part (questionPartsAt), on the same snapshot: the question's blockers.
	parts []QuestionPartRow
}

// planReadsAt reads the plan's answers off q. A record with no cast stops at the cast: the plan
// refuses it, and asks nothing further.
func planReadsAt(q recordsql.Querier) (planReads, error) {
	var r planReads
	var err error
	if r.cast, err = castAt(q); err != nil || r.cast == nil {
		return r, err
	}
	if r.head, err = ReportHeadAt(q); err != nil {
		return r, err
	}
	if r.evs, r.win, err = eventsAt(q); err != nil {
		return r, err
	}
	if r.fresh, err = freshMaterialOf(q); err != nil {
		return r, err
	}
	if r.gaps, err = openGaps(q); err != nil {
		return r, err
	}
	if r.found, err = locatedReadingsAt(q, r.evs, r.win); err != nil {
		return r, err
	}
	if r.parts, err = questionPartsAt(q); err != nil {
		return r, err
	}
	if r.remands, err = remandRulingsOf(q); err != nil {
		return r, err
	}
	if r.failed, err = failedSittingsAt(q); err != nil {
		return r, err
	}
	r.sat, err = sittingAnswersAt(q, r.evs, r.win)
	return r, err
}

// emptyPlan is the plan's empty shape. ARRAYS, NEVER null, AT THE SOURCE. The chair relays this
// JSON and the engine type-checks every field it reads; a nil slice marshals as null, which the relay
// refuses as a missing array. B9's chair relayed a PASS-permitted plan verbatim, "parties": null, and
// the engine aborted the run at the sitting that should have ended it.
func emptyPlan() Plan {
	return Plan{Parties: []Party{}, Docket: []string{}, RemandOwed: []RemandOwed{}, Exchanges: []ExchangeCount{}, Why: []string{}, StaleAreas: []StaleArea{}, Blockers: []PlanBlocker{}}
}

// foldPlan folds the plan from the answers planReadsAt read, under the run's terms. It asks the record
// nothing.
func foldPlan(params Params, r planReads) Plan {
	plan := emptyPlan()
	plan.Head = r.head
	evs, win, fresh := r.evs, r.win, r.fresh
	plan.Passed = chairPassedOf(evs, win)

	// Source 1: each cast lens that has never sat, or whose pin — the head of its latest complete
	// delivery of report text, in a sitting it sat through or outside any sitting — is behind the
	// head, until it retires
	// owing nothing (retirement.go): the same fold the PASS gate refuses from. A lens whose sitting
	// ended without a complete delivery at the head has no new pin, so it stays ready.
	ids := win.IDs(evs)
	dispatches, openings := dispatchLedger(evs, ids, win)
	ends := satThroughOf(r.sat.unsat, openings)
	benchOn := benchOccasionSittings(evs, ids, win)
	folds := lensStates(evs, ids, win, r.sat, plan.Head, fresh, lensOwesOf(evs, ids, win, r.sat, blockerGapsOfOpen(r.gaps, nil), owedBlockersOf(evs, ids, win, r.sat, blockerGapsOfOpen(r.gaps, nil), r.found, r.parts)), composedOwedOf(evs, ids, win, r.sat, blockerGapsOfOpen(r.gaps, nil)))
	plan.StaleAreas = staleAreasOf(folds, plan.Head, borneThroughOf(evs))
	// THE EPOCH LIMIT IS A TERM OF THE RUN, read like k and kMax: the epoch this sitting opens, and
	// whether it is the run's last (isFinalEpoch) or the last that dispatches a lens (blueHeldOut).
	plan.MaxEpochs = params.MaxEpochs
	plan.Epoch = win.LastEpoch(evs)
	plan.FinalSitting = isFinalEpoch(params, plan.Epoch)
	heldOut := blueHeldOut(params, plan.Epoch)
	parties := map[string][]string{}
	order := []string{}
	// heldBlue is a source other than a closing that readied blue in the epoch that holds it out
	// (blueHeldOut): blue is dispatched for nothing but its closings there, and the plan says why.
	heldBlue := false
	// closingParty is each seat readied for a closing it owes (engageClosing): at the final sitting the
	// limit leaves exactly these dispatched, and in the epoch that holds blue out, blue sits for these.
	closingParty := map[string]bool{}
	add := func(seat string, gaps ...string) {
		if _, seen := parties[seat]; !seen {
			order = append(order, seat)
			parties[seat] = []string{}
		}
		parties[seat] = append(parties[seat], gaps...)
	}
	// engage readies a seat on gaps. A seat is one party however many sources ready it.
	engage := func(seat string, gaps ...string) {
		if heldOut && seat == blueRespondSeat {
			heldBlue = true
			return
		}
		add(seat, gaps...)
	}
	// engageClosing readies a party for a closing it owes, on no gap: the closing is no exchange. Blue
	// is readied for one in the epoch that holds it out too (F-HO), for its closings alone.
	engageClosing := func(seat string) {
		closingParty[seat] = true
		add(seat)
	}
	for _, f := range folds {
		if f.ready {
			engage(f.seat)
		}
		plan.Why = append(plan.Why, f.why)
	}
	// The fold's roster is the cast through castOfEvents, which reads the same Cast event castAt read.

	// Source 2 and 3: the open gaps, with their materiality, their exchanges and their docket.
	gaps := r.gaps
	exch := exchangesOf(evs, ids, win, params, WhileRunning, r.remands, r.failed)
	stated := map[string]bool{} // the docketings and proposals a gap's reason below already names
	// closings is what the closing duties read — each gap's subject's author among them (authorOf), the
	// party the route readies on the gap beside its raiser.
	closings := closingReadsOf(evs, ids, win, r.sat.unsat)
	spans := closingSpansOf(evs, ids, win) // the spans the closings answer, read once for the duties and the proposals' rows
	// debate readies the parties the route engages on a gap (partiesOnRoute): the lens sits before blue
	// in an epoch, so readied sooner it audits an answer that does not exist yet. It reports which.
	debate := func(g openGap, route gapRoute, x *GapExchanges) (lens, blue bool) {
		lens, blue = partiesOnRoute(route, x)
		if lens && g.minter != "" {
			engage(g.minter, g.id)
		}
		if blue {
			engage(closings.author(g.id), g.id)
		}
		return lens, blue
	}
	// waiting is the reason's clause for a gap whose minter debate did not ready. A gap whose
	// minter is no lens has no re-audit to wait on.
	waiting := func(g openGap, lens bool) string {
		if lens || seatclass.RoleOfSeat(g.minter) != "lens" {
			return ""
		}
		author := closings.author(g.id)
		if heldOut && author == blueRespondSeat {
			return fmt.Sprintf("; %s, and %s is not ready until blue has acted on it since the lens's last act there", blueHeldOutClause, g.minter)
		}
		return fmt.Sprintf("; %s is ready on it, and %s is not until %s has acted on it since the lens's last act there", seatName(author), g.minter, seatName(author))
	}
	// THE PARTIES ARGUE BEFORE THE BENCH RULES (closingowed.go). Each party owes its closing on a
	// docketing and is readied for it with no gap engaged — the closing is not an exchange on the gap,
	// and its sitting counts none — while the bench is convened only once no party's closing is
	// awaited. A party that sat since the docketing and filed none is missing: it is not readied again
	// for it, and the bench rules on the record as it stands.
	//
	// A CLOSING PARTY SITS IN EVERY EPOCH THE RUN DISPATCHES: at the final sitting, and blue in the epoch
	// that holds it out, each sits for its closings and nothing else (L44′), so the bench waits on each.
	//
	// A docketing whose closings are in is ready for the bench (benchReady), and the bench is convened
	// on the docket's ready run below, in the docket order.
	benchReady := map[string]string{} // a ready docketing's gap → its reason
	awaitClosings := func(gapID string, awaited, missing []string) {
		if len(awaited) > 0 {
			for _, p := range awaited {
				engageClosing(p)
			}
			plan.Why = append(plan.Why, closingsAwaitedWhy(gapID, awaited))
			return
		}
		why := fmt.Sprintf("%s: docketed and unruled — the bench is ready, no party's closing being awaited", gapID)
		if len(missing) > 0 {
			why += fmt.Sprintf("; %s sat since the docketing without filing a closing, and the bench rules on the record as it stands", strings.Join(missing, " and "))
		}
		benchReady[gapID] = why
	}
	duties := map[string][]ClosingDuty{} // each gap's standing docketing's closings
	for _, d := range standingClosingDuties(closingDutiesOf(closings, spans)) {
		duties[d.GapID] = append(duties[d.GapID], d)
	}
	closingsOf := func(ds []ClosingDuty) (awaited, missing []string) {
		for _, d := range ds {
			switch d.State {
			case ClosingAwaited:
				awaited = append(awaited, d.Party)
			case ClosingMissing:
				missing = append(missing, d.Party)
			}
		}
		return awaited, missing
	}
	// docket writes a docketing on a gap: the plan's ToDocket entry, which `dispatch next` writes, and
	// the gap on Docket.
	docket := func(e docketingEntry, why string) {
		plan.Docket = append(plan.Docket, e.gapID)
		plan.ToDocket = append(plan.ToDocket, e)
		plan.Why = append(plan.Why, why)
	}
	// toBench dockets a gap at impasse, or for its grade movement, and readies the gap's parties for
	// their closings. Nothing on the record answers a docketing not yet written, so every party's
	// closing is awaited and the bench is not convened.
	toBench := func(g openGap, cause recordpb.DocketingCause, why, basis string) {
		docket(docketingEntry{gapID: g.id, cause: cause, basis: basis}, why)
		// GRADE MOVEMENT OWES NO CLOSING (closingDutiesOf): the bench is ready on it at once.
		var awaited []string
		if cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			if lens, ok := closingPartiesOf(r.cast, g.minter); ok {
				awaited = append(awaited, lens)
			}
			awaited = append(awaited, closings.author(g.id))
		}
		awaitClosings(g.id, awaited, nil)
	}
	proposals := map[string]*Motion{}
	for _, m := range motionsAt(evs, ids, win) {
		if m != nil && m.Subject == "docket" {
			proposals[m.ID] = m
		}
	}
	// onProposal is the route of a proposal standing on gapID with no docketing (routeProposal): its
	// minter's window, then its docketing. The window is the minter's next sitting — the one it sits
	// through after the filing — and the minter may accept the proposal there; it is its closing
	// sitting too, since a PROPOSAL docketing's span opens at the filing (L30), so blue is readied for its
	// closing alongside. Once the minter has sat through it, the proposal unaccepted, or where the
	// minter is no lens the cast seats and owes no closing (F6), the plan dockets it. A proposal stands
	// only on an open gap: none is filed on a closed one, and the gap's close ends it (concessions).
	onProposal := func(gapID, minter, motion string, filed int64) {
		m := proposals[motion]
		_, party := closingPartiesOf(r.cast, minter)
		_, sat := firstAfter(ends.through[minter], filed)
		rows := closings.dutiesOn(gapID, "", filed, 0, false, holdsOf(spans, "", motion))
		if party && !sat {
			awaited, _ := closingsOf(rows)
			engageClosing(minter)
			for _, p := range awaited {
				if p != minter {
					engageClosing(p)
				}
			}
			plan.Why = append(plan.Why, proposalWindowWhy(gapID, motion, minter, awaited))
			return
		}
		docket(docketingEntry{gapID: gapID, cause: recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, motionID: motion, basis: proposalBasis(m, gapID, minter)},
			fmt.Sprintf("%s: proposal %s was not accepted by its raiser %s in its window — docketed for the bench", gapID, motion, minter))
		awaited, missing := closingsOf(rows)
		awaitClosings(gapID, awaited, missing)
	}
	owed := map[string]bool{}
	for g, x := range exch {
		if x.latestRemandOwed {
			owed[g] = true
		}
	}
	moved := gradeMovementOf(evs, ids, win, openSet(blockerGapsOfOpen(gaps, owed)))
	movedBlocker := map[string]Blocker{}
	for _, b := range moved.blockers() {
		movedBlocker[b.Subject] = b
	}
	// THE DOCKET'S FIRST: the gap of the earliest docketing standing, the one the bench rules next.
	docketFirst := ""
	for _, d := range docketingsAt(evs, ids) {
		if d.Standing() {
			docketFirst = d.GapID
			break
		}
	}
	for _, g := range gaps {
		x := exch[g.id]
		if x == nil {
			x = &GapExchanges{GapID: g.id}
		}
		// THE ROUTE IS routeOf, the one predicate the work lists read too.
		route := routeOf(g.material, g.docketing != "", g.unruledFiled > 0, moved.docketed(g.id), x)
		switch route {
		case routeBench:
			// A DOCKETING PUTS THE GAP BEFORE THE BENCH, whatever wrote it: impasse, grade movement or a
			// proposal its minter did not accept. It stands until the bench rules it or a party concedes, and
			// PASS is refused while it stands. The bench rules only the docket's first, so a first the bench
			// sat for and left unruled would hold every docketing behind it to the terminal sitting: the
			// first is readied again once per chair sitting (benchSatThisSitting), and a docketing that is not
			// the first, sat for and unruled, waits until it is.
			stated[g.docketing] = true
			if benchSatFor(dispatches, benchOn, g.id, g.docketedAt) {
				if g.id != docketFirst {
					plan.Why = append(plan.Why, fmt.Sprintf("%s: docketing %s stands unruled and the bench has sat since it was written — it is not the docket's first, so this gap is not readied again until it is; the run cannot end in a verdict while it stands", g.id, g.docketing))
					continue
				}
				if benchSatThisSitting(dispatches, benchOn, g.id, g.docketedAt, openings[chairSeat]) {
					plan.Why = append(plan.Why, fmt.Sprintf("%s: docketing %s stands unruled, the docket's first, and the bench has sat for it in this chair sitting — it is readied again at the chair's next sitting; the run cannot end in a verdict while it stands", g.id, g.docketing))
					continue
				}
			}
			if docketedThisSitting(openings[chairSeat], g.docketedAt) {
				plan.Docket = append(plan.Docket, g.id)
			}
			awaited, missing := closingsOf(duties[g.id])
			awaitClosings(g.id, awaited, missing)
		// A PROPOSAL IN ITS MINTER'S WINDOW OUTRANKS IMPASSE AND GRADE MOVEMENT (L28).
		case routeProposal:
			stated[g.unruledMotion] = true
			onProposal(g.id, g.minter, g.unruledMotion, g.unruledFiled)
		case routeNobody:
			plan.Why = append(plan.Why, fmt.Sprintf("%s: open and not material (%s) — readies nobody", g.id, notMaterialBecause(g.classMaterial, g.severity)))
		case routeDebate:
			lens, _ := debate(g, route, x)
			if x.Remand == notRemanded {
				plan.Why = append(plan.Why, fmt.Sprintf("%s: open, material, %s — below its limits%s", g.id, x.Counted(), waiting(g, lens)))
			} else {
				plan.Why = append(plan.Why, fmt.Sprintf("%s: open, material, %s — the exchange its remand granted moved it, so its limits count from the bench's ruling, and it is below them%s", g.id, x.Counted(), waiting(g, lens)))
			}
		// THE LENS GOES FIRST, AND THE DOCKET COMES AFTER IT (lensGoesFirst). Blue is not readied: it
		// sits after the lens, and its answer would be one nobody read before the bench was asked.
		case routeLensFirst:
			debate(g, route, x)
			plan.Why = append(plan.Why, fmt.Sprintf("%s: %s — this audit by %s comes before any docket, so it alone is ready on it; if the gap stands after it, the gap is docketed for the bench", g.id, x.Counted(), g.minter))
		// AT IMPASSE, A GAP IS DOCKETED, OR OWED ITS REMAND'S EXCHANGE. A gap the bench has not
		// remanded at impasse goes to the bench; one it remanded goes back to the debate for one
		// exchange that begins with blue's act, carrying the ruling's direction, and back to the
		// bench if that exchange leaves it here — to be closed, since a second remand is refused
		// (requireRemandWithinLimit).
		case routeDocket:
			toBench(g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, fmt.Sprintf("%s: at impasse (%s) — docketed for the bench", g.id, x.Counted()), impasseBasis(g.id))
		case routeRedocket:
			toBench(g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, fmt.Sprintf("%s: at impasse (%s) after the exchange its remand granted — docketed for the bench again, to be closed", g.id, x.Counted()), impasseBasis(g.id))
		// GRADE MOVEMENT PAST THE THRESHOLD IS DOCKETED AS IMPASSE IS, whatever the gap's materiality:
		// a gap regraded below medium readies nobody, and that is the movement the bench rules on.
		case routeGradeMovement:
			b := movedBlocker[g.id]
			toBench(g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, fmt.Sprintf("%s: %s — docketed for the bench, and PASS is not permitted until it rules or its raiser closes the gap", g.id, gradeMovementFact(b)), gradeMovementBasis(b))
		case routeRemandOwed:
			lens, blue := debate(g, route, x)
			author, heldOut := seatName(closings.author(g.id)), heldOut && closings.author(g.id) == blueRespondSeat
			// AN EXCHANGE THAT WAITS ON BLUE'S ACT CANNOT BE HAD WHERE BLUE IS HELD OUT, whoever else the gap
			// readies: the lens's turn there comes from a change that names no gap, which answers no remand.
			if !(blue && heldOut) {
				plan.RemandOwed = append(plan.RemandOwed, RemandOwed{GapID: g.id, Direction: g.direction})
			}
			ready := author + " is ready for the one more exchange the remand grants, and it begins with " + author + "'s act"
			switch {
			case x.subjectClosed && lens:
				ready = "the gap it is about is closed, so no act of its author's answers it: its raiser is ready, to close it or keep it"
			case x.subjectClosed:
				ready = "the gap it is about is closed, so no act of its author's answers it, and its raiser has had its turn on that: its author is ready"
			case lens && blue && heldOut:
				ready = "its raiser is ready on a change to what it is about; " + remandWaitsOnHeldBlue
			case lens && blue:
				ready = "its raiser and " + author + " are ready for the one more exchange the remand grants"
			case lens:
				ready = author + " has acted, and its raiser is ready to audit that answer, which ends the one more exchange the remand grants"
			case heldOut:
				ready = remandWaitsOnHeldBlue
			}
			if !g.material {
				plan.Why = append(plan.Why, fmt.Sprintf("%s: open and not material (%s), and remanded by the bench, whose remand outranks materiality — %s, "+RemandDirectionPrefix+"%s",
					g.id, notMaterialBecause(g.classMaterial, g.severity), ready, g.direction))
				continue
			}
			plan.Why = append(plan.Why, fmt.Sprintf("%s: at impasse (%s) and remanded by the bench — %s, "+RemandDirectionPrefix+"%s",
				g.id, x.Counted(), ready, g.direction))
		}
	}
	// Source 4: THE SEAT THAT OWES ANOTHER SEAT'S BLOCKER SITS. A blocker on the gate's list that
	// the chair cannot clear — an unruled petition, a docket motion on a gap that has since closed,
	// a check that failed — holds the PASS until its owner acts, and an owner nobody
	// readies never acts: the run ended UNVERIFIED with the one seat that could clear it never asked
	// (#1202, #1203). Each owner is readied ONCE PER CAUSE: an owner that has sat since the blocker
	// arose and left it is not readied again — for a lens, sat through (satThrough), so a sitting
	// that never closed readies it again, the reason says so, and the blocker still holds the PASS —
	// the precedent benchSatFor set for the docket.
	//
	// A CITATION OR COMPUTATION WITH NO CHECK OF ITS SENTENCE AS IT STANDS READIES ITS OWNER, once per
	// cause: the edit that changed its sentence, or the act that placed it. Its owner owes the check,
	// so it is not retired (lensOwesOf), but a cite or a computation moves no report head (reportHeadOf), so
	// Source 1 does not ready it for an anchor blue placed after its last sitting — and with nobody
	// ready the run ended UNVERIFIED over the citation (the release fuzz's forced-VERIFIED seed). The
	// owner is ready until it sits through a sitting opened after the cause, and one reason names every
	// anchor it is readied for.
	blockers := passBlockersOf(evs, ids, win, r.sat, blockerGapsOfOpen(gaps, owed), fresh, r.found, r.parts)
	uncheckedFor := map[string][]string{}
	var uncheckedOwners []string
	for _, b := range blockers {
		if b.Kind != BlockerUnchecked || seatclass.RoleOfSeat(b.Owner) != "lens" {
			continue
		}
		if _, sat := firstAfter(ends.through[b.Owner], max(b.since, b.placed)); sat {
			continue
		}
		if uncheckedFor[b.Owner] == nil {
			uncheckedOwners = append(uncheckedOwners, b.Owner)
		}
		uncheckedFor[b.Owner] = append(uncheckedFor[b.Owner], b.Subject)
	}
	for _, owner := range uncheckedOwners {
		engage(owner)
		plan.Why = append(plan.Why, fmt.Sprintf("%s owns %s, placed or changed since the last sitting it sat through, and no check of its sentence as it stands is on the record — ready, to check each", owner, strings.Join(uncheckedFor[owner], ", ")))
	}
	// AN INQUIRY OWES ITS JUDGEMENT (inquirycheck.go). A settled inquiry no check stands on readies its
	// owner once per cause — its latest fate, or an act on a gap about it — as an anchor readies its
	// owner. An open one readies blue-respond for as long as it is open, and the line names each one's
	// latest fate, so a re-recorded `underway` moves the plan rather than repeating it, and a run that
	// cannot settle its inquiries reaches its epoch limit and ends CEILING (ruled by gblock 2026-11-01).
	inquiryCheckFor := map[string][]string{}
	var inquiryCheckOwners, openInquiries []string
	for _, b := range blockers {
		switch {
		case b.Kind == BlockerUncheckedInquiry && seatclass.RoleOfSeat(b.Owner) == "lens":
			if _, sat := firstAfter(ends.through[b.Owner], b.placed); sat {
				continue
			}
			if inquiryCheckFor[b.Owner] == nil {
				inquiryCheckOwners = append(inquiryCheckOwners, b.Owner)
			}
			inquiryCheckFor[b.Owner] = append(inquiryCheckFor[b.Owner], b.Subject)
		case b.Kind == BlockerOpenInquiry:
			openInquiries = append(openInquiries, fmt.Sprintf("%s (%s, its fate recorded at event %d)", b.Subject, b.Detail, b.since))
		}
	}
	for _, owner := range inquiryCheckOwners {
		engage(owner)
		plan.Why = append(plan.Why, fmt.Sprintf("%s owns the check of inquiry %s, settled or put in question since the last sitting it sat through, and no check of its latest fate stands — ready, to check each", owner, strings.Join(inquiryCheckFor[owner], ", ")))
	}
	if len(openInquiries) > 0 {
		engage(blueRespondSeat)
		ready := "ready, to record a fate on each"
		if heldOut {
			ready = blueHeldOutClause
		}
		plan.Why = append(plan.Why, fmt.Sprintf("%s: inquiry %s open, with no fate that settles it — %s", blueRespondSeat, strings.Join(openInquiries, ", "), ready))
	}
	// THE QUESTION OWES ITS PARTS AND THEIR CHECKS (questionpart.go), as an inquiry owes its fate and
	// its check: a question with no part, or a part with no coverage, readies blue-respond for as long
	// as it stands; a part with coverage and no standing check readies its owner once per cause — its
	// latest coverage, or the latest gap about it.
	partCheckFor := map[string][]string{}
	var partCheckOwners, openParts []string
	unsplit := false
	for _, b := range blockers {
		switch {
		case b.Kind == BlockerUncheckedPart && seatclass.RoleOfSeat(b.Owner) == "lens":
			if _, sat := firstAfter(ends.through[b.Owner], b.placed); sat {
				continue
			}
			if partCheckFor[b.Owner] == nil {
				partCheckOwners = append(partCheckOwners, b.Owner)
			}
			partCheckFor[b.Owner] = append(partCheckFor[b.Owner], b.Subject)
		case b.Kind == BlockerOpenPart:
			openParts = append(openParts, b.Subject)
		case b.Kind == BlockerQuestionUnsplit:
			unsplit = true
		}
	}
	for _, owner := range partCheckOwners {
		engage(owner)
		plan.Why = append(plan.Why, fmt.Sprintf("%s owns the check of question part %s, covered or put in question since the last sitting it sat through, and no check of its latest coverage stands — ready, to check each", owner, strings.Join(partCheckFor[owner], ", ")))
	}
	if unsplit || len(openParts) > 0 {
		engage(blueRespondSeat)
		ready := "ready, to split it"
		owed := "the question is split into no question part"
		if !unsplit {
			ready = "ready, to record the coverage of each"
			owed = "question part " + strings.Join(openParts, ", ") + " has no coverage recorded"
		}
		if heldOut {
			ready = blueHeldOutClause
		}
		plan.Why = append(plan.Why, fmt.Sprintf("%s: %s — %s", blueRespondSeat, owed, ready))
	}
	for _, b := range blockers {
		switch {
		case b.Kind == BlockerUnruledMotion && b.Owner == benchSeat:
			if stated[b.Subject] {
				continue
			}
			stated[b.Subject] = true
			plan.Why = append(plan.Why, benchReadiness(b, benchOn))
		// A WHOLE DELIVERY OWED READIES ITS LENS ITSELF, at an unmoved head, until the lens has it.
		case b.Kind == BlockerWholeReportOwed:
			engage(b.Owner)
			plan.Why = append(plan.Why, fmt.Sprintf("%s owes %s — ready at an unmoved head until it has been delivered", b.Owner, wholeOwedWhat(b)))
		// AN UPHELD POSITION THAT NAMES A LENS READIES IT until it has audited its area: its blocker
		// stands until the whole report has been delivered to the lens in a sitting opened after the
		// ruling that it sat through (upheldPositionBlockers), so the readiness ends with it.
		case b.Kind == BlockerUpheldPosition && seatclass.RoleOfSeat(b.Owner) == "lens":
			engage(b.Owner)
			plan.Why = append(plan.Why, fmt.Sprintf("%s: the bench upheld the chair's position %s and named its area — ready, to audit it on the ruling's direction: %s", b.Owner, b.Subject, b.Detail))
		// A READING DEBT READIES ITS LENS, once per cause (gblock, 2026-11-06): the lens whose reading
		// finds against sits to mint the gap on it or read the subject again. The reading's own sitting
		// never counts (it opened before the reading), so a lens that reads `refutes`, mints nothing and
		// ends that sitting is readied at the next plan; one that then sits through a sitting opened
		// after the reading and still leaves the debt is not readied again, is not retired (it owes),
		// and the debt holds the PASS with the lens named. Blue is readied by the GAP, never by the debt.
		case b.Kind == BlockerReadingDebt && seatclass.RoleOfSeat(b.Owner) == "lens":
			if _, sat := firstAfter(ends.through[b.Owner], b.since); sat {
				plan.Why = append(plan.Why, fmt.Sprintf("%s has sat since its reading at event %d found the source against the sentence and left the debt standing — readied once per cause, so not again", b.Owner, b.since))
			} else {
				engage(b.Owner)
				plan.Why = append(plan.Why, fmt.Sprintf("%s: %s and no gap of class %s stands on it — ready, to mint the gap or read again", b.Owner, readingDebtFact(b), recordpb.Word(readingDebtClass(b))))
			}
		// A FAILED CHECK READIES TWO SEATS (gblock, 2026-10-24, for the computation; 2026-10-25, for the
		// citation): the lens whose check failed to mint its gap, until it has, and blue to remedy it —
		// each once per cause, where blue's cause moves when the gap is minted, so blue sits with the
		// gap's fix in hand.
		case b.Kind == BlockerFailedCheck:
			if b.owed() && seatclass.RoleOfSeat(b.Owner) == "lens" {
				if _, sat := firstAfter(ends.through[b.Owner], b.since); sat {
					plan.Why = append(plan.Why, failedCheckReadiness(b, b.Owner, true))
				} else {
					engage(b.Owner)
					plan.Why = append(plan.Why, failedCheckReadiness(b, b.Owner, false))
				}
			}
			cause := max(b.since, b.answeredAt)
			if _, sat := firstAfter(ends.through[blueRespondSeat], cause); sat {
				plan.Why = append(plan.Why, failedCheckReadiness(b, blueRespondSeat, true))
				continue
			}
			engage(blueRespondSeat)
			if heldOut {
				plan.Why = append(plan.Why, fmt.Sprintf("%s: %s stands on a failed check by %s, whose remedy blue owes — %s", blueRespondSeat, failedAnchor(b), ownerOr(b, failedChecker), blueHeldOutClause))
				continue
			}
			plan.Why = append(plan.Why, failedCheckReadiness(b, blueRespondSeat, false))
		}
	}
	// THE READY RUN (the docket order, §III.B4): the bench rules the run's docketings one at a time, in
	// the order written, so the dispatch convenes it on the docket's first and each next ready, up to
	// the first that is not — its closings awaited, or a bench that sat for it and left it unruled (the
	// first itself only within the chair sitting the bench sat in). A ready docketing behind that one
	// waits for it. The docketings this plan writes join the docket's
	// tail in the plan's order.
	var inOrder []string
	for _, d := range docketingsAt(evs, ids) {
		if d.Standing() {
			inOrder = append(inOrder, d.GapID)
		}
	}
	for _, e := range plan.ToDocket {
		inOrder = append(inOrder, e.gapID)
	}
	held := ""
	for _, g := range inOrder {
		why, ready := benchReady[g]
		switch {
		case held != "" && ready:
			plan.Why = append(plan.Why, fmt.Sprintf("%s: docketed and unruled, its closings in — the bench rules the docket in order, and %s is ahead of it and not ready, so it waits", g, held))
		case held != "":
		case ready:
			engage(benchSeat, g)
			plan.Why = append(plan.Why, why)
		default:
			held = g
		}
	}
	for _, s := range order {
		plan.Parties = append(plan.Parties, Party{SeatID: s, GapIDs: parties[s]})
	}
	// PASS_PERMITTED IS THE GATE'S OWN LIST, read through passBlockersOf: nobody is ready, and every
	// blocker left is the chair's to clear in this sitting (its spot-check of the stale areas). A
	// blocker another seat must clear —
	// an unruled petition, a citation or computation
	// with no check of its sentence as it stands, an inquiry open or unchecked — holds it, and its
	// reason is stated here, so the plan never says PASS where the gate refuses one the chair
	// cannot clear (#1202).
	chairOnly := true
	for _, b := range blockers {
		chairOnly = chairOnly && b.ChairOwned()
		plan.Blockers = append(plan.Blockers, PlanBlocker{Kind: b.Kind, Subject: b.Subject, Owner: b.Owner})
		if why := kindOf(b.Kind).why; why != nil && !(b.Kind == BlockerUnruledMotion && stated[b.Subject]) && !(b.Kind == BlockerDocketed && stated[b.Detail]) {
			plan.Why = append(plan.Why, why(b))
		}
	}
	// Blue held out needs no term here: every source that readies blue is a blocker another seat
	// clears, so chairOnly is false wherever heldBlue is true.
	plan.PassPermitted = plan.Head > 0 && len(plan.Parties) == 0 && chairOnly
	// BLUE IS HELD OUT OF THE LAST EPOCH THAT DISPATCHES A LENS (ruled by gblock 2026-11-04): the
	// final sitting dispatches nobody, so an act of blue's there — an edit moving the head, a fate
	// unseating a check, a reopened computation — is one no lens audits, and a PASS is unreachable
	// after it. The lenses' re-audits, the bench and the chair still sit. Where blue was the only
	// party, nobody sits at all, and the run is at its limit one sitting early: the limit is what
	// leaves blue undispatched.
	//
	// BLUE'S CLOSINGS ARE NO ACT A LENS AUDITS (F-HO): a docketing standing in that epoch readies blue for
	// its closing on the docketed gap, and that sitting admits its closings and nothing else (L44′). With
	// those its only engagement, blue is a party, the bench sits once no closing is awaited, and the run
	// is not at its limit here.
	if heldBlue {
		if closingParty[blueRespondSeat] {
			plan.Why = append(plan.Why, fmt.Sprintf("%s: dispatched for its closings only — epoch %d is the last that dispatches a lens under the run's epoch limit of %d, so no lens would audit any other act of blue's in it", blueRespondSeat, plan.Epoch, params.MaxEpochs))
		} else {
			plan.Why = append(plan.Why, fmt.Sprintf("%s: not dispatched — epoch %d is the last that dispatches a lens under the run's epoch limit of %d, so no lens would audit an act of blue's in it", blueRespondSeat, plan.Epoch, params.MaxEpochs))
		}
		if len(plan.Parties) == 0 {
			plan.Why = append(plan.Why, fmt.Sprintf("epoch limit %d reached — blue is the only party the board readies, and it is held out of epoch %d, so nobody is dispatched", params.MaxEpochs, plan.Epoch))
			plan.EpochLimitReached, plan.Ceiling = true, true
		}
	}
	// THE CHAIR SITTING THAT OPENS THE LAST EPOCH DISPATCHES ONLY THE CLOSINGS OWED: the parties the
	// board readies for anything else stay undispatched and the run ends CEILING. A board that permits
	// PASS there readied nobody, so it is not at the limit and the chair records the PASS as ever.
	// RED GETS ITS CLOSING AT A FINAL-SITTING DOCKETING (amendment 5): a docketing standing at this plan
	// — written by it or before it — readies its parties' closings, each party sits for those alone
	// (L44′), and the terminal bench rules the docketing at the exit on them.
	// A HEARING OWED AT THE LAST EPOCH HOLDS THE LIMIT TOO (gblock, 2026-10-30): the engine convenes no
	// hearing there, so the terminal bench hears it at the exit, and a position filed there ends the
	// run CEILING however it is ruled (epochLimitHeldTheBench).
	if plan.FinalSitting && (len(plan.Parties) > 0 || len(benchOwedOf(evs, ids, win)) > 0) {
		kept := []Party{}
		for _, p := range plan.Parties {
			if closingParty[p.SeatID] {
				kept = append(kept, Party{SeatID: p.SeatID, GapIDs: []string{}})
			}
		}
		if len(kept) > 0 {
			plan.Why = append(plan.Why, fmt.Sprintf("epoch limit %d reached — this chair sitting opens the run's last epoch, so of the %d party(ies) above only %d sit, for the closings they owe and nothing else", params.MaxEpochs, len(plan.Parties), len(kept)))
		} else {
			plan.Why = append(plan.Why, fmt.Sprintf("epoch limit %d reached — this chair sitting opens the run's last epoch, so the %d party(ies) above are not dispatched", params.MaxEpochs, len(plan.Parties)))
		}
		plan.Parties = kept
		plan.EpochLimitReached, plan.Ceiling = true, true
	}
	// AFTER THE LIMIT HAS EMPTIED THE PARTIES: an entry is a gap a party of THIS plan is engaged on.
	seen := map[string]bool{}
	for _, p := range plan.Parties {
		for _, g := range p.GapIDs {
			if !seen[g] {
				seen[g] = true
				plan.Exchanges = append(plan.Exchanges, exchangeCountOf(g, exch[g]))
			}
		}
	}
	// A REMAND IS OWED WORK ONLY WHERE THIS PLAN READIES A PARTY FOR ITS EXCHANGE: at the final sitting
	// nobody sits for one. A remand whose exchange waits on blue in the epoch that holds blue out is not
	// listed above, since blue sits neither there nor at the final sitting. Its line says why, and the gap
	// stays open and holds the PASS.
	owedNow := []RemandOwed{}
	for _, o := range plan.RemandOwed {
		if seen[o.GapID] {
			owedNow = append(owedNow, o)
		}
	}
	plan.RemandOwed = owedNow
	return plan
}

// isFinalEpoch reports whether epoch is the run's last under its epoch limit: the chair sitting that
// opens epoch MaxEpochs is the run's final sitting, and after it only the closings owed are filed. The plan
// reads it for who is dispatched, the verdict for CEILING after the exit, and the write path for the
// motions nobody is left to hear. A run held to no limit has no final sitting.
func isFinalEpoch(params Params, epoch int) bool {
	return params.MaxEpochs > 0 && epoch >= params.MaxEpochs
}

// blueHeldOut reports whether epoch is the last that dispatches a lens under the run's epoch limit:
// the one whose next is the final sitting (isFinalEpoch). The plan readies no blue in it but for the
// closings it owes, so every act blue makes is followed by a lens's sitting.
func blueHeldOut(params Params, epoch int) bool {
	return !isFinalEpoch(params, epoch) && isFinalEpoch(params, epoch+1)
}

// BlueHeldOut is blueHeldOut at the epoch this plan was asked in, under the limit it states.
func (p Plan) BlueHeldOut() bool { return blueHeldOut(Params{MaxEpochs: p.MaxEpochs}, p.Epoch) }

// blueHeldOutClause is the plan's words for blue in the epoch blueHeldOut names.
const blueHeldOutClause = "blue is held out of this epoch, the last that dispatches a lens under the run's epoch limit"

// remandWaitsOnHeldBlue is the plan's words for a remand whose exchange waits on blue in that epoch.
const remandWaitsOnHeldBlue = "the one more exchange the remand grants begins with blue's act, and " + blueHeldOutClause + ", so that exchange cannot be had before the run ends"

// HeardAtTheExit reports whether a motion of subj filed at the run's final sitting still reaches a
// seat that can change how the run ends. A petition does: the terminal bench hears a petition standing
// at the exit, and it may halt the run there — a petition is the channel for an objection that the run
// must not go on, and the last sitting is no exception. A docket motion does not: the terminal bench
// rules it, and the run ends CEILING however it rules (epochLimitHeldTheBench).
func HeardAtTheExit(subj recordpb.MotionSubject) bool {
	return subj == recordpb.MotionSubject_MOTION_SUBJECT_PETITION
}

// HeardInTime is the guard of a seat's motion filing: at the run's final sitting a motion of a subject
// not HeardAtTheExit is refused and nothing is written. The chair rules no motion after that sitting
// and the bench is convened for none before the exit, so such a motion holds the PASS until the run
// ends, and a docket motion ends the run CEILING however the terminal bench rules it
// (epochLimitHeldTheBench). Asked under the write lock, as every verb's check is. A docketing is the
// tool's row and no seat's motion, and passes no such guard: the terminal bench rules it.
func HeardInTime(subj recordpb.MotionSubject) Guard {
	return Check(func(l *Landing) error {
		if HeardAtTheExit(subj) {
			return nil
		}
		epochs, err := epochsAt(l.w.q)
		if err != nil || len(epochs) == 0 {
			return err
		}
		params, err := l.w.files.params()
		if err != nil {
			return err
		}
		epoch := epochs[len(epochs)-1]
		if !isFinalEpoch(params, epoch) {
			return nil
		}
		word := recordpb.Word(subj)
		return feov.Errorf(feov.Conflict, "a %s motion filed at the run's final sitting is not heard in time: the record is at epoch %d, the last under the run's epoch limit of %d, and after this sitting only the closings owed are filed — no raiser's window or exchange follows. "+
			"Recorded, it would hold the PASS until the run ends, and no ruling on it could change how the run ends. Nothing was recorded. "+
			"At the final sitting the chair records the PASS where the plan permits one, or no verdict, and the run's outcome is derived from the record as it stands. "+
			"What the motion would have argued goes in a position, which the transcript carries to the bench at the exit; an objection that the run must not go on is a petition, which the bench hears at the exit", word, epoch, params.MaxEpochs)
	})
}

// epochLimitHeldTheBench reports whether the chair sitting that opened the run's last epoch left
// the bench ready for a motion the bench has ruled since — the epoch limit, read after the exit.
//
// THE LIMIT IS REACHED AT THE CHAIR'S SITTING, AND THE BENCH RULES AFTER IT. foldPlan asks whether
// anybody is ready NOW, which is the question the chair's verb asks at the sitting. The terminal
// bench sitting then rules every motion whose gavel is the bench's, and `bench outcome` derives the
// verdict after that: where the bench was the only party the limit left undispatched — one gap at
// impasse, docketed at the last sitting, or one petition — its ruling leaves nobody ready, the plan
// stops saying the limit was reached, and the CEILING the engine states is refused as a word the
// record cannot derive.
//
// The bench was ready for a docketing or a motion when it had not had the sitting dispatch convenes it
// for — benchSatFor for a docketing, a petition sitting for a petition, and for the docket's first the
// sitting of the chair's last (benchSatThisSitting) — and no ruling changes that: the
// sittings the engine convenes at the exit answer no dispatch and state neither occasion. A motion
// the bench had already sat for and left readied nobody, so its ruling at the exit moves nothing
// here. A ruling counts when it follows the chair's last sitting opening; at the limit nobody is
// dispatched after that sitting, so every such ruling is the exit's.
func epochLimitHeldTheBench(params Params, r planReads) bool {
	evs, win := r.evs, r.win
	if !isFinalEpoch(params, win.LastEpoch(evs)) {
		return false
	}
	ids := win.IDs(evs)
	dispatches, openings := dispatchLedger(evs, ids, win)
	benchOn := benchOccasionSittings(evs, ids, win)
	for _, m := range motionsAt(evs, ids, win) {
		if m == nil {
			continue
		}
		// Ruled since the chair's last sitting opened: an unruled motion's place is 0, before any.
		if _, chairSatSince := firstAfter(openings[chairSeat], m.ruled); chairSatSince {
			continue
		}
		subj, _ := MotionSubjectEnum(m.Subject) // benchSittingFor holds the bench-ruled subjects only
		switch benchSittingFor[subj] {
		case recordpb.Occasion_OCCASION_PETITION, recordpb.Occasion_OCCASION_POSITION:
			if !benchSatOnOccasionSince(benchOn, benchSittingFor[subj], m.filed) {
				return true
			}
		}
	}
	// A docketing the bench ruled at the exit that it was ready for at the chair's last sitting: one
	// it had not had the sitting the dispatch convenes for it, or the docket's first there, which the
	// plan readies again at each chair sitting that has not had its bench sitting for it
	// (benchSatThisSitting).
	lastChair := int64(0)
	if o := openings[chairSeat]; len(o) > 0 {
		lastChair = o[len(o)-1]
	}
	firstSeen := false
	for _, d := range docketingsAt(evs, ids) {
		standingThere := d.at < lastChair && (d.ruled == 0 || d.ruled > lastChair) && (d.ended == 0 || d.ended > lastChair)
		first := standingThere && !firstSeen
		firstSeen = firstSeen || standingThere
		if _, chairSatSince := firstAfter(openings[chairSeat], d.ruled); chairSatSince {
			continue
		}
		if !benchSatFor(dispatches, benchOn, d.GapID, d.at) || (first && !benchSatThisSitting(dispatches, benchOn, d.GapID, d.at, openings[chairSeat])) {
			return true
		}
	}
	return false
}

// dispatchRow is one dispatch event: where it sits in the stream, the head it pinned, the seat it
// named and the gaps it engaged that seat on.
type dispatchRow struct {
	at, pin int64
	seat    string
	gaps    []string
	// engage is a row the tool wrote (isEngageRow): blue-respond's next sitting, in the epoch the
	// chair's dispatch opened.
	engage bool
}

// dispatchLedger reads the stream once for what "did this seat sit" is decided from: every
// dispatch row, and each seat's openings, in stream order. seq gives each event's place — the
// events."id" where the reader has them, the position where it holds only the stream. The
// predicate compares order and nothing else, so either answers it the same.
//
// THE OPENINGS ARE THE EVENTS THAT OPENED A SITTING, as the write path stored them (win): a hook's
// sitting_open, or a register no bracket of its agent preceded. A register under an agent the hook
// already bracketed JOINED that sitting, so a bracket and its paired register are one opening here,
// not two: read as two, the register would close the bracket's sitting, and every act after it
// would land in a sitting that answers no dispatch.
func dispatchLedger(evs []*Event, seq []int64, win WindowIndex) ([]dispatchRow, map[string][]int64) {
	var ds []dispatchRow
	openings := map[string][]int64{}
	for i, e := range evs {
		// A SITTING OPENS EITHER WAY, and the seat is whichever one this event opens a sitting for
		// — the registering seat, or the seat a hook's sitting_open resolves to through its
		// configuration. The second arm is how a no-op sitting costs nothing: every reader of "has
		// this seat sat" comes through this map, so a hook-opened sitting satisfies the dispatch,
		// the pin, the lens fold and the work list without the seat running a command.
		if seat, opens := win.Opens(e); opens {
			openings[seat] = append(openings[seat], seq[i])
		}
		if b, ok := recordpb.BodyAs[*recordpb.Dispatch](e); ok {
			ds = append(ds, dispatchRow{at: seq[i], pin: b.GetPin(), seat: b.GetSeatId(), gaps: b.GetGapIds(), engage: isEngageRow(e)})
		}
	}
	return ds, openings
}

// firstAfter is the first of an ascending sequence that follows at.
func firstAfter(xs []int64, at int64) (int64, bool) {
	k := sort.Search(len(xs), func(i int) bool { return xs[i] > at })
	if k == len(xs) {
		return 0, false
	}
	return xs[k], true
}

// lastBefore is the last of an ascending sequence that precedes at, or -1 for none.
func lastBefore(xs []int64, at int64) int64 {
	k := sort.Search(len(xs), func(i int) bool { return xs[i] >= at })
	if k == 0 {
		return -1
	}
	return xs[k-1]
}

// lastAfter is the last of an ascending sequence that follows at.
func lastAfter(xs []int64, at int64) (int64, bool) {
	if len(xs) == 0 || xs[len(xs)-1] <= at {
		return 0, false
	}
	return xs[len(xs)-1], true
}

// sittingFor IS THE ONE ANSWER TO "HAS THIS SEAT SAT FOR WHAT IT WAS DISPATCHED FOR": its sitting
// for a dispatch is the first sitting it opened after the dispatch row (dispatchLedger: the hook's
// bracket, or a register no bracket preceded), and a seat that has not opened one
// since has not sat. Every reader of the question asks it here — the lens's readiness fold
// (lensStates), the bench's sitting for a docketing
// (benchSatFor), the exchange count (exchangesOf), and the seat's own work list (owedSitting). An unsat dispatch is why dispatch
// readies the seat again, and it is why the seat's work list is not complete.
func sittingFor(openings []int64, d dispatchRow) (int64, bool) {
	return firstAfter(openings, d.at)
}

// satThrough IS THE ONE ANSWER TO "DID THIS LENS SIT THROUGH THAT SITTING", which is a different
// question from sittingFor's. A sitting OPENS when the hook brackets it or the seat registers, and
// that satisfies the dispatch: the seat sitting now is not owed its own sitting. Whether the seat
// then did what it was dispatched for is decided at the sitting's END, and one end says it did not:
// NEVER CLOSED — its opening carries an agent, no sitting_close of that agent follows it, and the seat
// has opened a later sitting. The SubagentStop hook writes the close when the agent returns, so a
// sitting without one ended some other way.
//
// A SITTING STILL OPEN IS NOT ONE IT SAT THROUGH, AND NOT ONE IT FAILED. The seat's latest sitting
// with no close may be in flight — a lens reading its own work list is in one — so it is reported
// as not closed yet, never as failed. Neither counts as sat: a reader that needs the sitting over
// (the pin, the retirement count, the lapse of a debt) waits for its close.
//
// AN OPENING WITH NO AGENT CLOSES BY ITS NEXT OPENING ALONE (sittingCloser): no stop can join it,
// so the record can never hold more about it than that it opened, and it is sat through there.
// A register outside any subagent — a headless seat, a run no hook reached — is that case.
//
// The readers of "has this lens sat" ask it here: the lens fold's never-sat and retirement count
// (lensStates), the lapse of what it owes (lensOwesOf) and the once-per-cause readiness (foldPlan).
// The plan, the work lists, the PASS gate and retirement reach it through passBlockersOf, so they
// agree at every state. A delivery's own sat_through — the pin's, a whole delivery's count — is the
// stored row's, asked by the statement that reads the delivery (sittinganswers.go).
type satThrough struct {
	through map[string][]int64 // seat -> the openings of the sittings it sat through, ascending
	short   map[int64]string   // opening -> why the seat did not sit through that sitting
}

// satThroughOf is each seat's sittings it sat through and why it did not sit through the others, by
// opening, compared against the sittings the record holds as not sat through (notSatThrough, the
// stored sat_through read once on the loader's snapshot). An opening that set does not hold was sat
// through: one that carries no agent among them. openings is dispatchLedger's.
func satThroughOf(unsat notSatThrough, openings map[string][]int64) satThrough {
	out := satThrough{through: map[string][]int64{}, short: map[int64]string{}}
	for seat, os := range openings {
		for _, o := range os {
			over, short := unsat[o]
			switch {
			case !short:
				out.through[seat] = append(out.through[seat], o)
			case over:
				out.short[o] = shortNeverClosed
			default:
				out.short[o] = shortNotClosed
			}
		}
	}
	return out
}

// satThrough's reasons a sitting is not one its seat sat through.
const (
	shortNeverClosed = "never closed — its agent's stop is not on the record"
	shortNotClosed   = "has not closed yet"
)

// sat reports whether the seat sat through the sitting that opened at place o.
func (s satThrough) sat(seat string, o int64) bool {
	_, in := slices.BinarySearch(s.through[seat], o)
	return in
}

// benchOccasionSittings is the bench's sittings, by the occasion each one's register states, in stream
// order — the one ledger every reader of "has the bench sat for X" keys on. seq is the same place
// sequence dispatchLedger reads (events.id, or the stream position), so a filing's place and a
// sitting's compare under one rule. The place is the sitting's OPENING, the place dispatchLedger
// holds for it: a bracketed bench states its occasion at the register that joined the bracket's
// sitting, so the register's own place would be a second start for one sitting.
func benchOccasionSittings(evs []*Event, seq []int64, win WindowIndex) map[recordpb.Occasion][]int64 {
	place := placesOf(evs, seq, win)
	on := map[recordpb.Occasion][]int64{}
	for _, e := range evs {
		if e.GetSeatId() != benchSeat {
			continue
		}
		r, ok := recordpb.BodyAs[*recordpb.Register](e)
		if !ok || r.Occasion == nil {
			continue
		}
		if p, sat := place[win.Of(e).SittingID]; sat {
			on[r.GetOccasion()] = append(on[r.GetOccasion()], p)
		}
	}
	return on
}

// placesOf maps each event's row id to its place in seq, so a stored sitting_id — an event id —
// can be compared with the places a fold reads.
func placesOf(evs []*Event, seq []int64, win WindowIndex) map[int64]int64 {
	out := make(map[int64]int64, len(evs))
	for i, e := range evs {
		out[win.Of(e).ID] = seq[i]
	}
	return out
}

// benchRowSitting is a seat's sitting for a row. The bench's is its first docket sitting after the
// row, the occasion its register states: a row convenes the bench for its docket and nothing else, so
// a hearing or an exit sitting answers no row. Every other seat's reads sittingFor's way.
func benchRowSitting(openings []int64, on map[recordpb.Occasion][]int64, d dispatchRow) (int64, bool) {
	if d.seat != benchSeat {
		return sittingFor(openings, d)
	}
	return firstAfter(on[recordpb.Occasion_OCCASION_DOCKET], d.at)
}

// sittingCloser IS THE ONE ANSWER TO "WHERE DID THIS SEAT'S SITTING END", as sittingFor is to where
// it began. Every reader that bounds a seat's sitting asks it here — the exchange count
// (exchangesOf), blue's sittings (BlueSittings, behind the work list's engaged gaps) and the chair's
// (PositionSittings, behind capture's record-parity audit) — so a change to what closes a sitting
// reaches all of them at once.
//
// ONLY FACTS ABOUT THIS SEAT CLOSE IT, AND THE EARLIER OF TWO DOES. A sitting ends at whichever
// comes first after it began:
//
//   - the opening of the seat's next sitting, as the write path stored it — the hook's bracket, or
//     a register no bracket preceded. A register that joined its own bracket's sitting is not one:
//     it is the same sitting, and closing there would cut the sitting at its own register.
//   - the stop of the agent that sat it: a sitting_close whose agent_id is the one on the event
//     that opened THIS sitting. The SubagentStop hook writes it when that agent returns, so it is
//     the harness's observation of this seat, not an act of another seat.
//
// NOTHING ANOTHER SEAT WRITES BOUNDS IT. A read keyed on another seat's act — the chair's next
// register, the chair's next dispatch row — depends on a rule enforced at that seat's write path,
// and a warm chair registers once per run: on five archived runs a chair-keyed exchange fold read
// every party sitting as still open and no gap could reach the bench by impasse (#1002).
//
// A STOP THAT JOINS NO OPENING CLOSES NOTHING. The hook records every typed subagent in a project
// whose run marker is live, a developer's own subagents included, and a register with no agent_id
// (a run the PreToolUse hook never reached) has nothing a stop can join. A headless seat run as a
// `claude -p` main session fires no SubagentStop at all, so its sittings close by their next
// opening alone.
//
// WITH NEITHER PAST IT, WHAT THE SITTING IS DEPENDS ON WHEN THE RECORD IS READ (ReadWhen), and the
// reader says which — the closer never guesses it:
//
//   - WhileRunning: the sitting is UNRESOLVED, not complete and not absent. It may be in flight, or
//     it may have ended with nothing recorded after it, and the record holds no fact that tells the
//     two apart. Each reader states that case as its own answer.
//   - AfterTheRun: the end of the record closes it. A finished run has no sitting in flight, so the
//     last act on the record is the last act of every sitting still open — that is the premise of
//     the read, not an act of another seat.
type sittingCloser struct {
	openings  map[string][]int64 // seat -> the places of the events that opened its sittings, ascending
	agentOf   map[int64]string   // a bracket's or register's place -> the agent_id it carries
	stops     map[string][]int64 // agent_id -> the places of its sitting_close events, ascending
	recordEnd int64              // one past the last place on the record
	when      ReadWhen
}

// ReadWhen is when a reader reads the record: while the run can still be sitting, or after it
// ended. It decides one thing — whether a sitting nothing about its seat has closed is unresolved
// or closed by the end of the record (sittingCloser) — and every reader that bounds a sitting
// takes it from where it runs, never from a default.
type ReadWhen int

const (
	// WhileRunning is a read made while a sitting may be in flight: a seat's work list, the
	// chair's dispatch plan, a live view.
	WhileRunning ReadWhen = iota
	// AfterTheRun is a read of a finished run, which is capture's alone: capture runs once the run
	// has ended, so no sitting is still in flight.
	AfterTheRun
)

// sittingCloserOf reads the stream once for every fact that can close a sitting. seq and openings
// are dispatchLedger's: the same places the sitting's start was read at.
func sittingCloserOf(evs []*Event, seq []int64, win WindowIndex, openings map[string][]int64, when ReadWhen) sittingCloser {
	c := sittingCloser{openings: openings, agentOf: map[int64]string{}, stops: map[string][]int64{}, when: when}
	if n := len(seq); n > 0 {
		c.recordEnd = seq[n-1] + 1
	}
	for i, e := range evs {
		// THE AGENT THAT SAT IT is on whichever event opened the sitting — the hook's bracket, or a
		// register no bracket preceded.
		if a := recordpb.AgentOpening(e); a != "" {
			c.agentOf[seq[i]] = a
		}
		if b, ok := recordpb.BodyAs[*recordpb.SittingClose](e); ok && b.GetAgentId() != "" {
			c.stops[b.GetAgentId()] = append(c.stops[b.GetAgentId()], seq[i])
		}
	}
	return c
}

// span is a sitting's acts: the places from the event that opened it up to, not including, the act
// that closed it.
type span struct{ from, to int64 }

// holds reports whether a place falls in any of the spans.
func holds(spans []span, at int64) bool {
	for _, s := range spans {
		if at >= s.from && at < s.to {
			return true
		}
	}
	return false
}

// bounds is the seat's sitting that began at start: the one span its acts fall in, where it ends,
// and whether it is closed.
func (c sittingCloser) bounds(seat string, start int64) (spans []span, end int64, closed bool) {
	end, closed = c.end(seat, start)
	return []span{{from: start, to: end}}, end, closed
}

// end is where the sitting that began at from ended: the place of the act that closed it, which is outside it. With nothing about
// this seat past it, end is the end of the record, and closed is false while the run is read as
// running and true after it.
func (c sittingCloser) end(seat string, from int64) (int64, bool) {
	end, closed := firstAfter(c.openings[seat], from)
	if agent := c.agentOf[from]; agent != "" {
		if stop, stopped := firstAfter(c.stops[agent], from); stopped && (!closed || stop < end) {
			end, closed = stop, true
		}
	}
	if !closed {
		return c.recordEnd, c.when == AfterTheRun
	}
	return end, true
}

// DispatchGroup is one chair sitting's dispatch as the record delimits it: the dispatch rows
// written with NO SITTING OPENED BETWEEN THEM, by any seat. Somebody opening a sitting is somebody
// sitting — the chair opening a sitting, or a party sitting for what the chair dispatched — and the
// workflow sequences the two, so a dispatch row after an opening belongs to a later chair sitting,
// and one before any opening belongs to the same.
//
// NOT THE EPOCH, and the difference is measured. The epoch counts the chair's stored sittings, and
// a warm chair — a later sitting resuming the same session — opens none: it registered ONCE per run
// on all four archived is-91-prime B runs (B3–B6), so every chair sitting read as sitting 1 and
// every dispatch of the run as one. Nor one row set per `dispatch next`: the B5 and
// B6 chairs each ran the verb twice in their first sitting, once for the prose and once for
// --json, and wrote the plan twice, 4 s apart, with nobody sitting in between.
type DispatchGroup struct {
	First, Last int      // stream positions of the group's first and last dispatch row
	Parties     []string // each seat the group names, in the order first named
	// Sat is each party's sitting for the group, off the last row naming it: the stream position of
	// the first sitting it opened after that row (sittingFor) — for the bench, of its first docket
	// sitting after it (benchRowSitting).
	// A party absent here has not sat.
	Sat map[string]int
	// PartyRows is each party's LAST row in the group — the row Sat reads: a plan that files a
	// docket is never standing, so a chair that asks twice can leave two rows for one party, and
	// the later is the dispatch.
	PartyRows map[string]PartyRow
	rows      []dispatchRow
}

// PartyRow is one party's dispatch row as recorded: the head it was pinned to and the gaps it
// engaged the party on.
type PartyRow struct {
	Pin    int64
	GapIDs []string
}

// DispatchGroups is the record's dispatches, grouped as DispatchGroup says, in stream order.
func DispatchGroups(evs []*Event, win WindowIndex) []DispatchGroup {
	seq := make([]int64, len(evs))
	for i := range seq {
		seq[i] = int64(i)
	}
	ds, openings := dispatchLedger(evs, seq, win)
	on := benchOccasionSittings(evs, seq, win)
	var anyone []int64
	for _, rs := range openings {
		anyone = append(anyone, rs...)
	}
	sort.Slice(anyone, func(a, b int) bool { return anyone[a] < anyone[b] })
	var groups []DispatchGroup
	for i, d := range ds {
		// AN ENGAGE ROW OPENS NO GROUP: the tool writes it inside blue's sitting for the chair's
		// dispatch, for blue's next sitting in the same epoch, so it joins the dispatch it follows —
		// the bench that sits after blue is still that dispatch's party.
		if i == 0 || (!d.engage && openedBetween(anyone, ds[i-1].at, d.at)) {
			groups = append(groups, DispatchGroup{First: int(d.at), Sat: map[string]int{}, PartyRows: map[string]PartyRow{}})
		}
		g := &groups[len(groups)-1]
		g.Last = int(d.at)
		g.rows = append(g.rows, d)
	}
	for k := range groups {
		g := &groups[k]
		last := map[string]dispatchRow{}
		for _, d := range g.rows {
			if _, seen := last[d.seat]; !seen {
				g.Parties = append(g.Parties, d.seat)
			}
			last[d.seat] = d
		}
		for p, d := range last {
			g.PartyRows[p] = PartyRow{Pin: d.pin, GapIDs: append([]string{}, d.gaps...)}
			if r, ok := benchRowSitting(openings[p], on, d); ok {
				g.Sat[p] = int(r)
			}
		}
	}
	return groups
}

// openedBetween reports whether any of the ascending openings falls strictly between a and b.
func openedBetween(openings []int64, a, b int64) bool {
	r, ok := firstAfter(openings, a)
	return ok && r < b
}

// chairSeat is the seat whose sittings are the record's epochs.
// RemandDirectionPrefix is what a plan's line for a remanded gap prints before the bench ruling's
// direction. The direction is the bench's own words, printed as written and last on its line, so
// everything after the prefix is seat prose: migrate carries that tail of an archived plan as
// written, and compares its own copy of the prefix with this one.
const RemandDirectionPrefix = "on the ruling's direction: "

const chairSeat = "red-chair"

// benchSeat is the bench's seat — the one that holds the gavel for the subjects the schema gives
// the bench.
const benchSeat = "judge"

// evidenceSeat is the evidence lens's seat — the one that owes every citation's check
// (anchorOwnerOf). Another lens's check clears a citation
// as well (uncheckedAnchors).
const evidenceSeat = "red-lens-evidence"

// blueRespondSeat is blue's responding seat — the one the chair dispatches onto gaps.
const blueRespondSeat = "blue-respond"

// PartySeats are the seats a plan's party can name, in the two shapes a party takes: the bench, on
// its docket, and every lens seat on the roster with blue's responding seat. The chair's envelope schema in debate.js states the same two lists: devcmd/enginegen
// writes its two party shapes from this one.
func PartySeats() (bench string, lensOrBlue []string) {
	lensOrBlue = append(seatclass.SeatsOfRole("lens"), blueRespondSeat)
	sort.Strings(lensOrBlue)
	return benchSeat, lensOrBlue
}

// unopenedChairSitting is the chair's latest dispatch when a party has SAT for it (sittingFor) and
// no sitting of the chair's has opened since recording it. The workflow comes back to the chair
// only after the parties sit, so that is a new chair sitting, and the record holds it only once
// something opens it: the hook's bracket, or the chair's register where no bracket did. Unopened,
// its acts land in the previous epoch, and the dispatch groups would have only the parties'
// sittings to split on. A resumed sitting carries no bracket and opens by its register alone; that
// register is the chair's owed one.
//
// AN OPENING IS THE STORED ONE (win.Opens), the same answer the epoch reads: a chair sitting the
// bracket opened is the next epoch on the record, so the gate accepts it as opened.
//
// THE EXCHANGE COUNT DOES NOT DEPEND ON IT. exchangesOf closes a party's sitting at that seat's OWN
// next opening or its own agent's stop, whichever is first (#1002). This item stands on its own
// ground — the epoch and the groups — and the fold stands on the parties'.
func unopenedChairSitting(evs []*Event, win WindowIndex) (DispatchGroup, bool) {
	groups := DispatchGroups(evs, win)
	if len(groups) == 0 {
		return DispatchGroup{}, false
	}
	g := groups[len(groups)-1]
	if len(g.Sat) == 0 {
		return DispatchGroup{}, false // nobody has sat for it: still the sitting that recorded it
	}
	for i := len(evs) - 1; i > g.Last; i-- {
		if seat, opens := win.Opens(evs[i]); opens && seat == chairSeat {
			return DispatchGroup{}, false
		}
	}
	return g, true
}

// requireChairSittingOpened refuses `dispatch next` in a chair sitting nothing opened (see
// unopenedChairSitting), over the stream DispatchNext read in its transaction. It is the write-time
// half of the chair's "register for this sitting" work item: the verb is the chair's first act every
// sitting, so refusing it there puts the register ahead of every act a sitting no bracket opened
// records.
func requireChairSittingOpened(evs []*Event, win WindowIndex) error {
	g, owed := unopenedChairSitting(evs, win)
	if !owed {
		return nil
	}
	return fmt.Errorf("%s", chairRegisterOwed(g))
}

// chairRegisterOwed is the one wording of the chair's owed register, for the refusal and the work
// list alike.
func chairRegisterOwed(g DispatchGroup) string {
	sat := make([]string, 0, len(g.Sat))
	for p := range g.Sat {
		sat = append(sat, p)
	}
	sort.Strings(sat)
	return fmt.Sprintf("%s sat for the dispatch you recorded against report head %d, and no sitting of yours has opened since. The workflow came back to you, so this is a new sitting, and no bracket opened it — a resumed session's sitting is opened by your register alone. Register for this sitting, then ask again",
		strings.Join(sat, ", "), g.rows[0].pin)
}

// dispatchStands reports whether plan is already the record's standing dispatch: no sitting has
// opened since the latest dispatch rows — no bracket, no register opening one, by any seat — and
// those rows name exactly plan's parties, on the
// same gaps, at plan's head. `dispatch next` then records nothing new — asking twice in one
// sitting, for the prose and then for --json, is one decision, and the B5 and B6 chairs each wrote
// it twice. A plan that differs is a new decision and is recorded. It reads the stream DispatchNext
// read in the transaction the plan was folded in and the rows would be written in.
func dispatchStands(evs []*Event, win WindowIndex, plan Plan) bool {
	if len(plan.Parties) == 0 || len(plan.ToDocket) > 0 || evs == nil {
		return false
	}
	groups := DispatchGroups(evs, win)
	if len(groups) == 0 {
		return false
	}
	g := groups[len(groups)-1]
	for _, e := range evs[g.Last+1:] {
		if _, opens := win.Opens(e); opens {
			return false
		}
	}
	// remand_owed is not in the key, and need not be: a gap's remand exchange becomes owed only by a
	// bench ruling, and the bench opens a sitting to rule, which ends the standing decision above
	// before any key is compared.
	key := func(seat string, pin int64, gaps []string) string {
		gs := append([]string{}, gaps...)
		sort.Strings(gs)
		return fmt.Sprintf("%s@%d:%s", seat, pin, strings.Join(gs, ","))
	}
	standing := map[string]bool{}
	for _, d := range g.rows {
		standing[key(d.seat, d.pin, d.gaps)] = true
	}
	asked := map[string]bool{}
	for _, p := range plan.Parties {
		asked[key(p.SeatID, plan.Head, p.GapIDs)] = true
	}
	if len(asked) != len(standing) {
		return false
	}
	for k := range asked {
		if !standing[k] {
			return false
		}
	}
	return true
}

// owedSitting is the latest dispatch naming seatID that the seat has not sat for, by sittingFor.
// The stream's positions stand in for events.id: evs is in id order.
func owedSitting(evs []*Event, win WindowIndex, seatID string) (dispatchRow, bool) {
	seq := make([]int64, len(evs))
	for i := range seq {
		seq[i] = int64(i)
	}
	ds, openings := dispatchLedger(evs, seq, win)
	on := benchOccasionSittings(evs, seq, win)
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].seat != seatID {
			continue
		}
		_, sat := benchRowSitting(openings[seatID], on, ds[i])
		// AN ENGAGE ROW IS OWED ONCE THE SITTING IT WAS WRITTEN IN HAS CLOSED: the tool writes it
		// as blue's envelope is let through, in a sitting that owes nothing on it. The close is what
		// tells the two sittings apart — the next one reads its list before it registers, so waiting for an opening hands it the
		// dispatch before (universe-p247, epoch 10: dispatched on six gaps, told of eight).
		if ds[i].engage && !sat {
			writtenIn := lastBefore(openings[seatID], ds[i].at)
			_, _, closed := sittingCloserOf(evs, seq, win, openings, WhileRunning).bounds(seatID, writtenIn)
			return ds[i], closed
		}
		return ds[i], !sat
	}
	return dispatchRow{}, false
}

// engagedNext is the gaps blue-respond's latest dispatch row engages its next sitting on: the row is
// the tool's (isEngageRow), and no sitting of blue's has opened since. Empty where the row is the
// chair's or blue has sat for it. The engine sits blue again on exactly these (RecordRead.Engage), and
// once the sitting the row was written in has closed they are what the next one's work list names
// (owedSitting): one row, read twice.
func engagedNext(evs []*Event, win WindowIndex) []string {
	seq := make([]int64, len(evs))
	for i := range seq {
		seq[i] = int64(i)
	}
	ds, openings := dispatchLedger(evs, seq, win)
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].seat != blueRespondSeat {
			continue
		}
		if _, sat := sittingFor(openings[blueRespondSeat], ds[i]); ds[i].engage && !sat {
			return ds[i].gaps
		}
		break
	}
	return nil
}

// occasionPetition and occasionPosition are the Occasion enum's words for the two sittings a filing
// convenes (RecordRead.BenchOwed), and the bench types the same word at its register.
var (
	occasionPetition = recordpb.Word(recordpb.Occasion_OCCASION_PETITION)
	occasionPosition = recordpb.Word(recordpb.Occasion_OCCASION_POSITION)
)

// benchSittingFor is the sitting that hears a motion of each subject whose gavel the schema gives the
// bench: the docket's the chair convenes, and a petition's and a position's the engine convenes when
// a close reports one owed. A bench-ruled subject with no row has no route to a
// ruling, and TestEveryBenchRuledSubjectHasASitting fails naming it.
var benchSittingFor = map[recordpb.MotionSubject]recordpb.Occasion{
	recordpb.MotionSubject_MOTION_SUBJECT_PETITION: recordpb.Occasion_OCCASION_PETITION,
	recordpb.MotionSubject_MOTION_SUBJECT_DOCKET:   recordpb.Occasion_OCCASION_DOCKET,
	recordpb.MotionSubject_MOTION_SUBJECT_POSITION: recordpb.Occasion_OCCASION_POSITION,
}

// failedCheckReadiness is the plan's reason for seat on a failed-check blocker: the lens whose unread
// or unsound check failed, ready to mint its gap, or blue, ready to remedy the anchor — or, where it
// has sat since the cause, that it is not readied again. Only an owed check (Blocker.owed) readies its
// lens.
func failedCheckReadiness(b Blocker, seat string, satSince bool) string {
	what, failed := "citation "+b.Subject, "read nothing of its source"
	if b.state == CheckUnsound {
		what, failed = "computation "+b.Subject, "judged it unsound"
	}
	if seat == blueRespondSeat {
		if satSince {
			return fmt.Sprintf("%s has sat since %s's check failed and left it standing — readied once per cause, so not again", seat, what)
		}
		return fmt.Sprintf("%s: %s stands on a failed check by %s — ready to remedy it: blue %s", seat, what, ownerOr(b, failedChecker), failedRemedy(b))
	}
	if satSince {
		return fmt.Sprintf("%s has sat since its check of %s %s and minted no gap about it — readied once per check, so not again", seat, what, failed)
	}
	return fmt.Sprintf("%s's check of %s %s and no gap of its carries that to blue — ready, to mint its gap about the anchor", seat, what, failed)
}

// failedAnchor names the anchor a failed check stands on: a computation judged unsound, a citation
// otherwise.
func failedAnchor(b Blocker) string {
	if b.state == CheckUnsound {
		return "computation " + b.Subject
	}
	return "citation " + b.Subject
}

// benchReadiness states why one unruled motion whose gavel is the bench's — a petition or a position —
// holds the PASS. Neither is on the plan: the engine hears them when a close's read reports them owed
// (RecordRead.BenchOwed), so all a plan says of them is that they stand.
//
// A FILING IS HEARD AT ITS OWN SITTING, AND ONLY ONE COUNTS. The guard is a bench sitting opened after
// the filing whose register states the occasion, not any bench sitting: a docket sitting that sat
// after the filing was convened for something else, and counting it would leave the filing unheard
// while the plan said it had been.
func benchReadiness(b Blocker, on map[recordpb.Occasion][]int64) string {
	subj, _ := MotionSubjectEnum(b.motionSubject)
	switch occ, routed := benchSittingFor[subj]; {
	case routed && occ == recordpb.Occasion_OCCASION_POSITION:
		if benchSatOnOccasionSince(on, recordpb.Occasion_OCCASION_POSITION, b.since) {
			return fmt.Sprintf("%s: the chair's position on the PASS it withheld, unruled, and the bench has sat to hear positions since it was filed — one position sitting per filing, so it is not heard again; the run cannot end in a verdict while it stands", b.Subject)
		}
		return fmt.Sprintf("%s: the chair withheld the PASS its plan permitted and argued why — the bench hears the position as soon as nothing is running, in this turn, and rules it upheld, naming the work the debate continues on, or overruled, sending the PASS back to the chair", b.Subject)
	case routed && occ == recordpb.Occasion_OCCASION_PETITION:
		if benchSatOnOccasionSince(on, recordpb.Occasion_OCCASION_PETITION, b.since) {
			return fmt.Sprintf("%s: petition, unruled, and the bench has sat to hear petitions since it was filed — one petition sitting per filing, so it is not heard again; the run cannot end in a verdict while it stands", b.Subject)
		}
		return fmt.Sprintf("%s: petition, unruled — the bench hears it as soon as nothing is running, in this turn", b.Subject)
	}
	return fmt.Sprintf("%s: %s motion, unruled, and no sitting convenes the bench for its subject — nobody is readied; the run cannot end in a verdict while it stands", b.Subject, b.motionSubject)
}

// requireBenchDocket refuses a bench row with no gaps, at the write: a row convenes the bench for its
// docket and nothing else, and a docket is the bench engaged on gaps. A hearing has no row: the engine
// convenes it off a close's read.
func requireBenchDocket(b *recordpb.Dispatch) error {
	if SeatOwesOccasion(b.GetSeatId()) && len(b.GetGapIds()) == 0 {
		return fmt.Errorf("a bench row convenes the bench for its docket, and this one names no gap; a petition or a position has no row, the engine convenes its hearing")
	}
	return nil
}

// docketedThisSitting reports whether the docketing written at `at` was written in the chair's current
// sitting — after the event that opened its latest one — which is where `dispatch next` writes it. A
// plan asked for again in that sitting names the gap in Docket still, so the plan the chair relays last
// says what the sitting docketed.
func docketedThisSitting(chairRegisters []int64, at int64) bool {
	return len(chairRegisters) > 0 && at > chairRegisters[len(chairRegisters)-1]
}

// benchSatThisSitting reports whether the bench has had its sitting for the docketing standing on
// gapID, written at docketedAt, within the chair's current sitting — benchSatFor, counting only the
// dispatches written after the chair's latest sitting opened. The docket's first, sat for and left
// unruled, is readied again at each chair sitting that has not had its bench sitting for it, so a
// bench that rules nothing is convened on it once per chair sitting, and the run's epoch limit bounds
// how often.
func benchSatThisSitting(dispatches []dispatchRow, on map[recordpb.Occasion][]int64, gapID string, docketedAt int64, chairRegisters []int64) bool {
	since := docketedAt
	if len(chairRegisters) > 0 {
		since = max(since, chairRegisters[len(chairRegisters)-1])
	}
	return benchSatFor(dispatches, on, gapID, since)
}

// benchSatOnOccasionSince reports whether the bench opened a sitting of the occasion after at — off
// the same register ledger, and the same place sequence, as benchSatFor.
func benchSatOnOccasionSince(on map[recordpb.Occasion][]int64, occ recordpb.Occasion, at int64) bool {
	_, ok := firstAfter(on[occ], at)
	return ok
}

// benchSatFor reports whether the bench has had its sitting for the docketing standing on gapID,
// written at docketedAt (the gap view's `standing_docketing_at`) — one bench sitting per docketing. A
// sitting counts for it when the bench OPENED it AFTER BOTH a dispatch engaging it on the gap and the
// docketing: for a dispatch naming gapID written after the docketing, the first docket sitting opened
// after that dispatch. A bench that sat for a docketing and ruled nothing is not readied for it again
// unless it is the docket's first, and that once per chair sitting (benchSatThisSitting); a docketing
// the bench has not sat since is a new one.
//
// THE SITTING THAT COUNTS IS A DOCKET SITTING: a hearing the bench sat answers no docketing.
func benchSatFor(dispatches []dispatchRow, on map[recordpb.Occasion][]int64, gapID string, docketedAt int64) bool {
	for _, d := range dispatches {
		if d.seat != benchSeat || !slices.Contains(d.gaps, gapID) {
			continue
		}
		// THE ROW CONVENES THE SITTING FOR A DOCKETING IT FOLLOWS (docketHeld).
		if d.at <= docketedAt {
			continue
		}
		if r, ok := firstAfter(on[recordpb.Occasion_OCCASION_DOCKET], d.at); ok && r > docketedAt {
			return true
		}
	}
	return false
}

// openGaps reads the open gaps with what the plan needs of each: who minted it, its current
// severity, its standing docketing, its standing proposal and its remand's direction — all off the gap
// view, the same fold every reader uses (how many remands count is the exchange fold's, exchangesOf).
// "A docketing stands" is the view's `standing_docketing` and "a proposal stands" its
// `unruled_docket_motion` (recordsql/gapstate.go); the PASS gate asks the same questions of the
// events (docketingsAt, motionsAt), and
// TestTheDispatchPlanReadiesTheBenchForTheMotionsItListsWhileMotionsAreFiled holds the two level.
func openGaps(db recordsql.Querier) ([]openGap, error) {
	rows, err := db.Query(`SELECT g."gap_id", COALESCE(g."minted_by", ''), COALESCE(g."current_severity", ''),
	    g."material", COALESCE(g."class_material", ''),
	    COALESCE(g."standing_docketing", ''), COALESCE(g."standing_docketing_at", 0),
	    COALESCE(g."unruled_docket_filed", 0),
	    COALESCE(g."unruled_docket_motion", ''),
	    COALESCE(g."docket_direction", ''),
	    COALESCE(g."about_kind", ''), COALESCE(g."about_ref", '')
	  FROM "gap" g WHERE g."open" ORDER BY g."minted_event"`)
	if err != nil {
		return nil, fmt.Errorf("asking the record for its open gaps: %w", err)
	}
	defer rows.Close()
	var out []openGap
	for rows.Next() {
		var g openGap
		var aboutKind, aboutRef string
		if err := rows.Scan(&g.id, &g.minter, &g.severity, &g.material, &g.classMaterial, &g.docketing, &g.docketedAt, &g.unruledFiled, &g.unruledMotion,
			&g.direction, &aboutKind, &aboutRef); err != nil {
			return nil, err
		}
		g.inquiry = inquiryAbout(aboutKind, aboutRef)
		out = append(out, g)
	}
	return out, rows.Err()
}

// notMaterialBecause is the one wording of WHY an open gap is not material: its class says never,
// or its class goes by grade and its current grade is below the floor. The dispatch's reasons and
// the chair's work list both say it.
func notMaterialBecause(classMaterial, severity string) string {
	if classMaterial == recordpb.Word(recordpb.ClassMaterial_CLASS_MATERIAL_NEVER) {
		return "its class is never material"
	}
	if severity == "" {
		return "ungraded"
	}
	return "graded " + severity
}
