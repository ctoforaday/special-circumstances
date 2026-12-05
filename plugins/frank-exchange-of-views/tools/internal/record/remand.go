package record

import (
	"fmt"
	"math"
	"sort"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// A BENCH REMAND SENDS ITS GAP BACK TO THE DEBATE FOR ONE MORE EXCHANGE (gblock, 2026-09-29: a
// remand sends the gap back with a stated research direction, and the dispatch readies the minter
// and blue for one more exchange on it).
//
// WHAT COUNTS AS A REMAND. A bench sitting that remanded the gap WHILE IT WAS AT IMPASSE, once per
// sitting however many of its docket motions that sitting ruled. A remand of a docket a party filed
// early, ruled while the gap was below its limits, sends nothing anywhere the debate was not already
// going, so it spends nothing; two motions remanded in one sitting are one hearing of the gap.
//
// THE REMAND'S EXCHANGE IS THE FIRST ONE IN WHICH BLUE ACTS ON THE GAP (gblock, 2026-10-25; blue's
// act alone, ruled by gblock 2026-10-27). The ruling hands the turn to blue (exchangeFold), so the
// round blue's answer opens begins at the ruling; a round in which blue recorded no act on the gap
// (gapActsOf) spends nothing. The minter's turn comes only after the ruling (lensTurnOn), so
// until blue has acted the dispatch readies blue on the gap and not the lens, and blue's item blocks
// its envelope. Once blue has acted, the dispatch readies the lens alone: THE EXCHANGE ENDS ON THE
// RE-AUDIT THE RULING ORDERS (ruled by gblock 2026-10-31), and it is owed until that audit.
//
// WHAT THE REMAND'S EXCHANGE DECIDES. The exchange count stays monotone. After a counted remand the
// gap stays at impasse until its remand's exchange: if that exchange leaves it unmoved it is still
// where the bench found it, and the dispatch dockets it again; if it moves the gap, the gap leaves
// impasse and the run's terms (k, kMax) are counted afresh from that exchange — the route by which
// the gap first reached impasse does not matter, so a gap that reached the bench on kMax and moves
// on its remand is not docketed again for a count it can never undo. A remand may order no change of
// wording: blue's compliant computation or fate is movement all the same (exchangeFold), so obeying
// the ruling does not re-docket the gap.
//
// ONE COUNTED REMAND IS THE LIMIT (gblock, 2026-10-25). A remand that would be the gap's second at
// impasse is refused at the write (requireRemandWithinLimit), naming the dispositions that close the
// gap: a direction stored for an exchange no dispatch grants reaches no seat. So a gap reaches the
// bench at most twice through the dispatch, the second time to be closed, and the run cannot cycle
// between the bench and the debate.

// remandRow is one row of the "remand" view: a remand ruling on a gap.
type remandRow struct {
	eventID, sitting int64
	direction        string
}

// remandRulingsOf reads the "remand" view, by gap, in record order.
func remandRulingsOf(db recordsql.Querier) (map[string][]remandRow, error) {
	rows, err := db.Query(`SELECT "gap_id", "event_id", "sitting_id", COALESCE("direction", '') FROM "remand" ORDER BY "event_id"`)
	if err != nil {
		return nil, fmt.Errorf("asking the record for the bench's remands: %w", err)
	}
	defer rows.Close()
	out := map[string][]remandRow{}
	for rows.Next() {
		var g string
		var r remandRow
		if err := rows.Scan(&g, &r.eventID, &r.sitting, &r.direction); err != nil {
			return nil, err
		}
		out[g] = append(out[g], r)
	}
	return out, rows.Err()
}

// remandSittingsOf groups a gap's remand rulings by the bench sitting that ruled them, one place
// per sitting — its latest remand ruling's — in record order.
func remandSittingsOf(rows []remandRow) []int64 {
	at := map[int64]int64{}
	for _, r := range rows {
		at[r.sitting] = max(at[r.sitting], r.eventID)
	}
	out := make([]int64, 0, len(at))
	for _, p := range at {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// countedRemands is the remand sittings that found the gap at impasse, each judged with the remands
// counted before it — the second remand is heard at the impasse the first one's exchange left.
func countedRemands(rounds []exchangeRound, sittings, ended []int64, p Params) []int64 {
	var counted []int64
	for _, at := range sittings {
		if impasseOf(rounds, counted, ended, p, at) {
			counted = append(counted, at)
		}
	}
	return counted
}

// impasseOf is the run's terms applied to the exchanges that ended before upto, under the remands
// counted before it. With no remand it is Stalled >= K or Exchanges >= KMax. After one, it is the
// remand's exchange first — the first round begun at the ruling or after it in which blue acted on
// the gap: none had, or it left the gap unmoved, and the gap is still at impasse; it moved the gap,
// and the terms are counted from it. An amend that ended a docketing on the gap (ended) restarts the
// count the same way, with no first exchange owed: the terms are counted from the rounds begun after it.
func impasseOf(rounds []exchangeRound, remands, ended []int64, p Params, upto int64) bool {
	ruled, remanded := int64(math.MinInt64), false
	for _, at := range remands {
		if at < upto {
			ruled, remanded = at, true
		}
	}
	if at := latestBefore(ended, upto-1); at > ruled {
		ruled, remanded = at, false
	}
	var since []exchangeRound
	for _, r := range rounds {
		if r.end >= upto || r.start < ruled || (remanded && len(since) == 0 && !r.acted) {
			continue
		}
		since = append(since, r)
	}
	if remanded && (len(since) == 0 || !since[0].moved) {
		return true
	}
	stalled := 0
	for _, r := range since {
		if r.moved {
			stalled = 0
		} else {
			stalled++
		}
	}
	return stalled >= p.K || len(since) >= p.KMax
}

// latestRemandOwed reports whether the latest of a gap's remand sittings has had no exchange begun
// at its ruling or after it in which blue acted on the gap: the one statement of "its remand's exchange is
// owed", which the counted stage (remandStageOf), a remand of a gap that is not material (routeOf)
// and the PASS gate's list (remandsOwedOf) all read.
func latestRemandOwed(rounds []exchangeRound, sittings []int64) bool {
	if len(sittings) == 0 {
		return false
	}
	ruled := sittings[len(sittings)-1]
	for _, r := range rounds {
		if r.start >= ruled && r.acted {
			return false
		}
	}
	return true
}

// remandsOwedOf is each gap whose latest remand's exchange is owed (latestRemandOwed), off the
// stream's exchanges and the "remand" view's rows — what the PASS gate's list reads where it holds
// no run terms, which the question does not need: whether blue has acted in an exchange since a
// ruling is the same under every k.
func remandsOwedOf(evs []*Event, ids []int64, win WindowIndex, remands map[string][]remandRow, failed []FailedSitting) map[string]bool {
	out := map[string]bool{}
	for g, x := range exchangeFold(evs, ids, win, WhileRunning, remands, failed) {
		if latestRemandOwed(x.rounds, remandSittingsOf(remands[g])) {
			out[g] = true
		}
	}
	return out
}

// remandSubject is what a remand answers, as its refusals name it: the docketing, or the motion.
func remandSubject(r *recordpb.MotionRule) string {
	if id := r.GetDocket().GetDocketingId(); id != "" {
		return "docketing " + id
	}
	return "motion " + r.GetMotionId()
}

// requireRemandWithinLimit refuses a remand that would be the gap's second at impasse (gblock,
// 2026-10-25), naming the dispositions that close it. The bench's first remand at impasse grants
// the gap one more exchange; a second has no exchange to grant — the dispatch dockets the gap again
// after that exchange, and nothing readies a seat on it a third time — so its direction would be
// stored where no seat receives it, as a second remand's was on universe-m34.
//
// seatID is the ruling seat: a remand in the sitting that already remanded the gap is the same
// hearing (remandSittingsOf), and is admitted.
func requireRemandWithinLimit(w writeView, seatID, gapID, what string) error {
	if gapID == "" {
		return nil
	}
	p, err := w.files.params()
	if err != nil {
		return err
	}
	evs, win, err := eventsAt(w.q)
	if err != nil {
		return err
	}
	remands, err := remandRulingsOf(w.q)
	if err != nil {
		return err
	}
	failed, err := failedSittingsAt(w.q)
	if err != nil {
		return err
	}
	x := exchangesOf(evs, win.IDs(evs), win, p, WhileRunning, remands, failed)[gapID]
	at, past := remandPastLimit(x, remands[gapID], win.LatestSittingOf(seatID))
	if !past {
		return nil
	}
	return feov.Errorf(feov.Conflict,
		"%s is about gap %s, which the bench already remanded at impasse (event %d) — "+RemandLimitRule+". "+
			"Nothing was recorded; answer with a side of the docketing's pair (`--for-raiser | --for-author`)",
		what, gapID, at)
}

// RemandLimitRule is why a second remand at impasse is refused, in the words the refusal, the
// bench's work list and `motion docket rule --help` share.
const RemandLimitRule = "one remand at impasse is a gap's limit: it grants one more exchange between the gap's raiser and its author, and a gap that exchange leaves at impasse is docketed again to be closed — a second remand would store a direction no dispatch hands any seat"

// remandPastLimit reports whether a remand of the gap now, ruled in sitting, would be its second at
// impasse, and the place of the remand it already has: the gap is at impasse, the bench has
// remanded it there, and not in this sitting.
func remandPastLimit(x *GapExchanges, rows []remandRow, sitting int64) (int64, bool) {
	if x == nil || !x.Impasse || len(x.remandSittings) == 0 {
		return 0, false
	}
	for _, r := range rows {
		if r.sitting == sitting {
			return 0, false
		}
	}
	return x.remandSittings[0], true
}

// ClosingDispositions is every docket disposition that closes the gap, as the bench types it — the
// rulings left to a gap at its remand limit.
func ClosingDispositions() []string {
	var out []string
	vs := recordpb.Disposition(0).Descriptor().Values()
	for i := range vs.Len() {
		d := recordpb.Disposition(vs.Get(i).Number())
		if recordpb.Closes(d) {
			out = append(out, recordpb.Word(d))
		}
	}
	return out
}

// remandStage is where a gap stands against the bench's counted remands.
type remandStage int

const (
	notRemanded remandStage = iota
	remandOwed              // remanded at impasse, and blue has not acted on it in an exchange since the ruling
	remandSpent             // remanded at impasse, and its exchange has been had: another remand is refused
)

// remandStageWords is the stage as the work list's `remand_stage` field states it (stageOnRoute);
// notRemanded has none.
var remandStageWords = map[remandStage]string{remandOwed: "owed", remandSpent: "spent"}

// remandStageOf reads the stage off the fold's counted remands and rounds.
func remandStageOf(x *GapExchanges) remandStage {
	switch {
	case len(x.remandSittings) == 0:
		return notRemanded
	case latestRemandOwed(x.rounds, x.remandSittings):
		return remandOwed
	}
	return remandSpent
}

// gapRoute is what the dispatch does with one open gap — THE ONE PREDICATE the plan's readiness, the
// remand items on blue's and the minter's work lists, and the chair's row all read, so no
// list offers an exchange the dispatch does not ready, nor withholds one it does.
type gapRoute int

const (
	routeNobody        gapRoute = iota // not material, nothing docketed, no remand's exchange owed: readies nobody
	routeBench                         // a docketing stands on it: the bench's, once the closings owed on it are in
	routeProposal                      // a proposal stands on it and no docketing: its minter's window, then the docketing
	routeGradeMovement                 // its grade movement, with the open gaps', is past the threshold: docketed for the bench
	routeDebate                        // below its limits: blue, and its minter when its turn has come (lensTurnOn)
	routeLensFirst                     // at its limits with the lens's audit still to come (lensGoesFirst): its minter alone, and any docket after it
	routeDocket                        // at impasse, never remanded there: docketed for the bench
	routeRemandOwed                    // at impasse and remanded, or not material and remanded: blue, once, on the direction — then the lens's re-audit
	routeRedocket                      // at impasse after its remand's exchange: docketed for the bench again, to be closed
)

// stageOnRoute is the stage the work list states for an open gap on route, whose counted stage
// (remandStageOf) is counted: owed exactly when the route readies the remand's exchange — a remand of
// a gap that is not material is owed whether or not the bench ruled it at impasse, and one whose
// exchange is unhad states nothing while the route sends the gap to the bench — and spent when that
// exchange has been had. The stage is never computed beside the route: a work list that said "owed"
// for a gap the dispatch had sent to the bench for its grade movement held no remand item, and blue
// read an exchange it was not held to.
func stageOnRoute(route gapRoute, counted remandStage) remandStage {
	switch {
	case route == routeRemandOwed:
		return remandOwed
	case counted == remandSpent:
		return remandSpent
	}
	return notRemanded
}

// routeOf is the route for an open gap: material is the class's answer, docketed whether a docketing
// stands on it, proposal whether a party's proposal stands on it, moved whether its grade movement is
// past the threshold (gradeMovement.docketed) — whatever its materiality, because a gap regraded below
// medium is the movement the bench rules on — and x its exchanges.
//
// A PROPOSAL IN ITS MINTER'S WINDOW OUTRANKS IMPASSE AND GRADE MOVEMENT (L28): the window is one
// sitting, and the minter may still take the act. A docketing holds a proposal exactly when its cause
// is PROPOSAL, so a docketed gap routes to the bench whatever stands on it.
//
// THE BENCH'S REMAND OUTRANKS MATERIALITY (gblock, 2026-10-24). A gap that is not material readies
// nobody — until the bench remands it: then blue is readied for the one more exchange the remand
// grants, as for any remand, and once that exchange has been had it readies nobody again. Whether the bench ruled it at impasse does not matter here: a gap that is not material is
// never docketed for impasse, so its remand came from a party's proposal or its grade movement.
//
// THE LENS GOES FIRST (lensGoesFirst, ruled by gblock 2026-10-31), and it outranks both routes to a
// docketing: no gap is docketed while its lens has an audit still to come.
func routeOf(material, docketed, proposal, moved bool, x *GapExchanges) gapRoute {
	switch {
	case docketed:
		return routeBench
	case proposal:
		return routeProposal
	case moved && (x.lensFirst || x.lensAudit):
		return routeLensFirst
	case moved:
		return routeGradeMovement
	case !material:
		if x.latestRemandOwed {
			return routeRemandOwed
		}
		return routeNobody
	case x.Impasse && x.Remand == remandOwed:
		return routeRemandOwed
	case x.lensFirst:
		return routeLensFirst
	case !x.Impasse:
		return routeDebate
	}
	if x.Remand == remandSpent {
		return routeRedocket
	}
	return routeDocket
}

// partiesOnRoute is whether a route engages the gap's raiser and its author on it: what the plan
// engages (foldPlan), what each row says of its reader's turn (WorkGapJSON.YourTurn), and what the
// lens's re-audit items read (blueAnswers), so no list offers a turn the dispatch does not give.
//
//   - in the debate, blue always, and the lens when its turn has come;
//   - with the lens first, the lens alone;
//   - on a remand's exchange, the lens when its turn has come, and blue until it has acted and the lens
//     has its answer to audit.
func partiesOnRoute(route gapRoute, x *GapExchanges) (lens, blue bool) {
	switch route {
	case routeDebate:
		return x.lensTurn, true
	case routeLensFirst:
		return true, false
	case routeRemandOwed:
		return x.lensTurn, !(x.lensTurn && x.answeredRemand)
	}
	return false, false
}
