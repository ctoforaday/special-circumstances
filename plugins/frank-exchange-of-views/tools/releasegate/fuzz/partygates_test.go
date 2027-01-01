package fuzz

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE PARTIES' ACTS, GATED OFF THE STREAM (plans/findings-fold.md §III.B10). partyStream folds a run's
// events alone — no docketing, position, answer or tombstone reader of the record's — into each gate's
// count and each oracle's, so a fold of the record's that drops an act cannot hide one the rules
// forbid. partyGateKeys is every count a sweep must reach and partyOracles every count that is a defect
// at any number; each oracle is planted in TestThePartyOraclesCountAPlantedDefect.

// partyGateKeys is every key the sweep gates off the stream and off the drives beside it, with what a
// zero leaves unexercised.
var partyGateKeys = []struct{ key, what string }{
	// proposals_by_author_kind
	{"motion:lens:close", "close proposals filed by a lens, the author of a gap on its gap"},
	{"motion:lens:regrade", "regrade proposals filed by a lens, the author of a gap on its gap"},
	// raiser_accepts_by_act, on a gap on a gap
	{"raiser_accept:gog:close", "a lens author's proposed closes the raiser of the gap on its gap took (close --accept)"},
	{"raiser_accept:gog:regrade", "a lens author's proposed regrades the raiser of the gap on its gap took (regrade --accept)"},
	// author_accepts_by_kind
	{"author_accept:blue_edit:sentence", "edits taking the raiser's text on a sentence (edit --accept)"},
	{"author_accept:blue_edit:section", "edits taking the raiser's text on a section (edit --accept)"},
	{"author_accept:retire:anchor", "retires taking the raiser's stated retire (retire --accept)"},
	{"author_accept:amend:gap", "amends taking the raiser's stated wording (amend --accept G2)"},
	{"author_accept:regrade:gap", "regrades taking the raiser's stated grades (regrade --accept G2)"},
	// turns_by_input
	{"turn:blue_edit", "edits changing a gap's sentence under another name or none, the raiser's turn"},
	{"turn:cut", "cuts taking a gap's own marker, the raiser's turn"},
	{"turn:retire", "retires reaching a gap they do not name, the raiser's turn"},
	{"turn:inquiry", "fates changing what a gap is about without naming it, the raiser's turn"},
	{"turn:question_part", "coverage or splits changing what a gap is about without naming it, the raiser's turn"},
	{"turn:amend", "amends of a gap not naming the gap about it, its raiser's turn"},
	{"turn:regrade", "regrades of a gap not naming the gap about it, its raiser's turn"},
	{"turn:close", "closes of a gap a gap is about, its raiser's turn"},
	{"section_turns", "edits meeting a section a gap is about without naming the gap, its raiser's turn"},
	// answers_by_kind
	{"answers:blue_edit", "edits answering a gap"},
	{"answers:retire", "retires answering a gap"},
	{"answers:cite", "cites answering a gap"},
	{"answers:computation", "computations answering a gap"},
	{"answers:inquiry", "fates answering a gap"},
	{"answers:question_part:cover", "coverage answering a gap"},
	{"answers:question_part:split", "splits answering a gap"},
	{"answers:amend", "amends answering a gap on the author's gap"},
	{"answers:regrade", "regrades answering a gap on the author's gap"},
	// bench_answers_by_cell
	{"bench:close:raiser", "answers for the raiser on a close proposal"},
	{"bench:close:author", "answers for the author on a close proposal"},
	{"bench:close:remand", "remands of a close proposal"},
	{"bench:regrade:raiser", "answers for the raiser on a regrade proposal"},
	{"bench:regrade:author", "answers for the author on a regrade proposal"},
	{"bench:regrade:remand", "remands of a regrade proposal"},
	{"bench_gog:raiser", "answers for the raiser of a gap on a gap"},
	{"bench_gog:author", "answers for the author of a gap on a gap"},
	{"bench_gog:remand", "remands of a gap on a gap"},
	{"bench_sitting:docket", "answers in a sitting the dispatch convened"},
	{"bench_sitting:held_out", "answers in the epoch that holds blue out"},
	{"bench_sitting:terminal", "answers in the terminal sitting"},
	{"bench_sitting:assemble", "answers in the assembly sitting"},
	{"bench_no_lens_after_refused", "answers for the raiser refused because no lens sits after to audit what it applies"},
	{"remand_no_parties_after_refused", "remands refused because the gap's parties do not both sit after"},
	// tombstones_ended_by_kind
	{"tombstone_ended:ruling", "ruling tombstones the subject's next change ended"},
	{"tombstone_ended:estoppel", "estoppel tombstones the subject's next change ended"},
	{"estoppel_other_lens_admitted", "mints by another lens on text its author applied verbatim"},
	{"gap_on_gap", "gaps on a gap"},
	{"gap_on_gap_grades", "statements of a gap's grades"},
	{"gap_on_gap_wording", "statements of a gap's wording"},
	// amends_by_writer
	{"amend:raiser", "amends by the gap's raiser"},
	{"amend:answer", "amends by the gap's raiser answering a gap on it"},
	{"amend:accept", "amends taking the raiser's stated wording"},
	{"amend:bench", "amends the bench's ruling applied"},
	{"author_turns_after_amend", "author's answers after an amend of the gap"},
	{"docketings_ended_by_amend:bench", "docketings the bench's amend ended"},
	{"docketings_ended_by_amend:accept", "docketings the author's accepted amend ended"},
	// concessions_by_party_kind
	{"conceded:raiser:close", "docketings the raiser's close ended"},
	{"conceded:raiser:accept_close", "docketings the raiser's close --accept ended"},
	{"conceded:raiser:accept_regrade", "docketings the raiser's regrade --accept ended"},
	{"conceded:author:blue_edit", "docketings the author's edit --accept ended"},
	{"conceded:author:retire", "docketings the author's retire --accept ended"},
	{"conceded:author:amend", "docketings the author's amend --accept ended"},
	{"conceded:author:regrade", "docketings the author's regrade --accept ended"},
	{"conceded:raiser:impasse", "impasse docketings the raiser conceded"},
	{"conceded:raiser:proposal", "proposal docketings the raiser conceded"},
	{"conceded:author:impasse", "impasse docketings the author conceded"},
	{"conceded:author:proposal", "proposal docketings the author conceded"},
	{"grade_movement_ended_by_close", "grade-movement docketings the raiser's close ended"},
	{"blue_resat_on_late_gap", "engagements of blue by the tool on a gap minted after its dispatch, in the last epoch it answers in"},
	{"late_gap_next_epoch", "gaps minted after blue's dispatch that waited for its sitting of the next epoch"},
	// the drives' own counts
	{"raiser_act_refused_while_standing", "a raiser's own acts on its gap refused while a docketing or a proposal stands on it"},
	{"gap_lock_refused", "a lens's acts on its gap refused while a gap about it is docketed"},
	{"ruling_refused_off_first", "rulings refused because an earlier docketing stands before them"},
	{"bench_ruling_broke_refused", "statements an earlier ruling broke, refused at their own ruling"},
	{"overturn_refused:grades", "a later application moving a grade an earlier ruling decided, refused"},
	{"overturn_refused:wording", "a later application changing wording an earlier ruling decided, refused"},
	{"amended_row_marked", "rows of an amended gap read by a seat and marked amended"},
	{"one_gap_redirects_ruled", "second gaps of a class and subject refused over a gap the bench ruled on"},
}

// partyOracles is every oracle over the stream, each a defect at ANY count.
var partyOracles = []struct{ key, what string }{
	{"oracle:docketing_without_landing_answer", "a docketing standing unruled at the end of a run its assembly closed"},
	{"oracle:statement_applied_no_lens_after", "a raiser's statement applied where no lens sits after"},
	{"oracle:turn_counted_as_answer", "a remand's author released by a change that names no gap"},
	{"oracle:non_author_filed", "a proposal filed by a seat that is not the gap's author"},
	{"oracle:accept_written_as_ruling", "a docket motion ruled by a seat that is not the bench"},
	{"oracle:side_stated_nothing", "a ruling for a raiser that stated nothing"},
	{"oracle:bench_grade_of_its_own", "a bench regrade holding a grade no side stated"},
	{"oracle:ruled_off_the_docket_first", "a ruling of a docketing behind another that stood"},
	{"oracle:estopped_landed", "an act a standing tombstone bars"},
	{"oracle:ruling_overturned", "an application changing what an earlier ruling decided"},
	{"oracle:answer_counted_across_amend", "a lens engaged on a gap whose author has not acted since its amend"},
	{"oracle:amend_moved_fixed_field", "an amended gap whose class, subject, location or check kind moved"},
	{"oracle:ruled_after_concession", "a ruling of a docketing a concession ended"},
	{"oracle:proposal_standing_after_concession", "a conceded proposal docketed, taken or ruled after"},
	{"oracle:concession_placed_ruling_tombstone", "a ruling tombstone placed for a conceded docketing"},
	{"oracle:ruled_after_amend_end", "a ruling of a docketing an amend of its gap, or a statement on a gap about it applied, ended"},
	{"oracle:late_gap_waited_epoch", "a gap minted after blue's dispatch that blue neither acted on nor sat again on in its last epoch"},
}

// partyRun is what partyStream reads beside the events: the epoch limit (0 for none), each event's
// epoch, and by gap the acts naming it and the changes to what it is about that name no gap (actsOnGaps).
// named, where it is set, is told which docketing or gap an oracle counted and what the stream holds of it:
// a sweep's run directory goes with its runner, so a count alone says nothing of the defect.
type partyRun struct {
	limit         int
	epoch         func(*record.Event) int
	acts, changes gapActs
	named         func(oracle, what string)
}

// partyGap is one gap as partyStream folds it.
type partyGap struct {
	raiser   string
	about    recordpb.AboutKind
	ref      string
	location string
	fix      string // its prescription now, "" for none
	closed   bool
	minted   int
	amended  int // the place of its latest amend, 0 for none
	answered bool
	axes     [4]recordpb.Grade
	words    [4]string
	// What a ruling decided, by axis and by wording field, while the tombstone on the named gap stands.
	axisBy, wordBy [4]string
	ruled          bool   // a ruling tombstone stands
	estopped       string // the applied text an estoppel tombstone bars, "" for none
	estops         bool
}

// partyDocketing is one docketing as partyStream folds it.
type partyDocketing struct {
	id, gap, motion string
	cause           recordpb.DocketingCause
	at              int               // the place of its row
	ended           string            // "", ruled, conceded, amended, applied
	closing         *recordpb.Closing // its raiser's latest, nil for none
}

func mintAxes(m *recordpb.Mint) [4]recordpb.Grade {
	return [4]recordpb.Grade{m.GetSeverity(), m.GetLikelihood(), m.GetImpact(), m.GetComplexityCost()}
}

// regradeNamed is each axis a regrade names, unspecified where it names none.
func regradeNamed(r *recordpb.Regrade) [4]recordpb.Grade {
	return [4]recordpb.Grade{r.GetSeverity(), r.GetLikelihood(), r.GetImpact(), r.GetComplexityCost()}
}

func closingNamed(c *recordpb.Closing) [4]recordpb.Grade {
	return [4]recordpb.Grade{c.GetSeverity(), c.GetLikelihood(), c.GetImpact(), c.GetComplexityCost()}
}

// closingStates reports whether a raiser's closing states something the bench could apply.
func closingStates(c *recordpb.Closing) bool {
	return c.GetLocation() != "" || c.GetRetire() || c.GetProblem() != "" || c.GetRequiredFix() != "" ||
		c.GetAcceptanceCheck() != "" || closingNamed(c) != [4]recordpb.Grade{}
}

// partyStream is the gates and oracles of partyGateKeys and partyOracles the stream holds.
func partyStream(evs []*record.Event, run partyRun) map[string]int {
	out := map[string]int{}
	gaps := map[string]*partyGap{}
	docketings := map[string]*partyDocketing{}
	var order []*partyDocketing
	type motion struct {
		gap     string
		act     string
		axes    [4]recordpb.Grade
		answer  string            // how it was taken or ruled, "" while it stands
		waived  bool              // the author's accept, or a concession, ended it
		closing *recordpb.Closing // its raiser's closing in its window
	}
	motions := map[string]*motion{}
	authorOf := func(gap string) string {
		g := gaps[gap]
		if g == nil {
			return ""
		}
		if g.about == recordpb.AboutKind_ABOUT_KIND_GAP && gaps[g.ref] != nil {
			return gaps[g.ref].raiser
		}
		return "blue-respond"
	}
	isAuthor := func(seat, gap string) bool {
		a := authorOf(gap)
		return seat == a || seatclass.RoleOfSeat(a) == "blue" && seatclass.RoleOfSeat(seat) == "blue"
	}
	onGap := func(gap string) bool { return gaps[gap] != nil && gaps[gap].about == recordpb.AboutKind_ABOUT_KIND_GAP }
	standing := func(gap string) *partyDocketing {
		for _, d := range order {
			if d.ended == "" && d.gap == gap {
				return d
			}
		}
		return nil
	}
	waive := func(gap string) {
		for _, m := range motions {
			if m.gap == gap && m.answer == "" {
				m.waived = true
			}
		}
	}
	occasion := recordpb.Occasion_OCCASION_UNSPECIFIED
	outcome := false
	var bench []*record.Event // the bench's acts since the last event that was none
	remanded := map[string]int{}
	lastAct := map[string]int{}       // the place of the gap's author's latest act naming it, or its proposal there
	blueDispatch := map[int]int{}     // epoch -> the place of the chair's first dispatch of blue in it
	blueEngaged := map[int][]string{} // epoch -> every gap a dispatch row of it names for blue
	lastBlue := map[int]int{}         // epoch -> the place of blue-respond's last work in it
	limitPlan := 0                    // the latest stored plan's epoch
	var prevEdit *recordpb.BlueEdit

	// answering is an author's act naming gap: its answer, and its turn after an amend.
	answering := func(i int, seat, kind, gap string) {
		if gap == "" || seatclass.RoleOfSeat(seat) == "bench" {
			return
		}
		out["answers:"+kind]++
		lastAct[gap] = i
		if g := gaps[gap]; g != nil && g.amended > 0 && !g.answered {
			g.answered = true
			out["author_turns_after_amend"]++
		}
	}
	// applied ends what stands on the gap a gap is about where the raiser's statement on that gap is taken:
	// by the bench's ruling for the raiser, or by the author's accept. It ends it whatever the act writes,
	// nothing included, where the subject carries the statement already (ruled by gblock 2026-12-09); an
	// amend it writes has ended it before. Grade movement stands, its question being the grades.
	applied := func(gap string) {
		if !onGap(gap) {
			return
		}
		if d := standing(gaps[gap].ref); d != nil && d.cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			d.ended = "applied"
		}
	}
	// name tells run.named of what an oracle counted: gap, and every act on it, and on each gap about it,
	// after place from.
	name := func(oracle, what, gap string, from int) {
		if run.named == nil {
			return
		}
		var held []string
		for _, id := range slices.Sorted(maps.Keys(gaps)) {
			if id != gap && (!onGap(id) || gaps[id].ref != gap) {
				continue
			}
			for _, a := range run.acts[id] {
				if a.at > from {
					held = append(held, fmt.Sprintf("%s %s on %s at %d", a.seat, recordpb.Word(evs[a.at].GetType()), id, a.at))
				}
			}
			for _, d := range order {
				if d.gap == id {
					held = append(held, fmt.Sprintf("docketing %s on %s at %d, %s", d.id, id, d.at, cmp.Or(d.ended, "standing")))
				}
			}
		}
		run.named(oracle, fmt.Sprintf("%s; since then: %s", what, cmp.Or(strings.Join(held, ", "), "nothing on it")))
	}
	// accepting is the author's accept of the raiser's statement: it ends the author's proposal, and the
	// docketing standing on the gap, its concession.
	accepting := func(seat, kind, gap string, accepted bool) {
		if !accepted || gap == "" || seatclass.RoleOfSeat(seat) == "bench" {
			return
		}
		out["author_accept:"+kind+":"+subjectWord(gaps[gap])]++
		waive(gap)
		if d := standing(gap); d != nil && d.cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			d.ended = "conceded"
			out["conceded:author:"+kind]++
			out["conceded:author:"+recordpb.Word(d.cause)]++
		}
	}
	for i, e := range evs {
		seat := e.GetSeatId()
		role := seatclass.RoleOfSeat(seat)
		body, _ := recordpb.Body(e)
		if seat == "blue-respond" {
			if _, ok := body.(*recordpb.Register); !ok {
				lastBlue[run.epoch(e)] = i
			}
		}
		switch b := body.(type) {
		case *recordpb.Register:
			if role == "bench" {
				occasion = b.GetOccasion()
			}
		case *recordpb.Outcome:
			outcome = true
		case *recordpb.Mint:
			g := &partyGap{raiser: seat, about: b.GetAboutKind(), ref: b.GetAboutRef(), location: b.GetLocation(), fix: b.GetFixNew(), minted: i, axes: mintAxes(b),
				words: [4]string{b.GetProblem(), b.GetRequiredFix(), b.GetAcceptanceCheck(), b.GetFixNew()}}
			gaps[b.GetGapId()] = g
			if onGap(b.GetGapId()) {
				out["gap_on_gap"]++
			}
			q := anchortext.Visible(b.GetLocation())
			for _, by := range gaps {
				p := anchortext.Visible(by.estopped)
				if q == "" || p == "" || !by.estops || len(p) < estoppelOverlap && len(q) < estoppelOverlap || !strings.Contains(p, q) && !strings.Contains(q, p) {
					continue
				}
				if by.raiser == seat {
					out["oracle:estopped_landed"]++
				} else {
					out["estoppel_other_lens_admitted"]++
				}
			}
		case *recordpb.Docketing:
			d := &partyDocketing{id: b.GetDocketingId(), gap: b.GetGapId(), motion: b.GetMotionId(), cause: b.GetCause(), at: i}
			docketings[d.id] = d
			order = append(order, d)
			if m := motions[d.motion]; m != nil {
				if m.waived {
					out["oracle:proposal_standing_after_concession"]++
				}
				d.closing = m.closing
			}
		case *recordpb.Closing:
			g := gaps[b.GetGapId()]
			if g == nil || seat != g.raiser {
				break
			}
			// A PROPOSAL DOCKETING'S SPAN OPENS AT THE FILING: a closing in the raiser's window is its closing
			// there, as one after the docketing's row is.
			if d := standing(b.GetGapId()); d != nil {
				d.closing = b
			} else {
				for _, m := range motions {
					if m.gap == b.GetGapId() && m.answer == "" && !m.waived {
						m.closing = b
					}
				}
			}
			if onGap(b.GetGapId()) {
				if closingNamed(b) != [4]recordpb.Grade{} {
					out["gap_on_gap_grades"]++
				}
				if b.GetProblem() != "" || b.GetRequiredFix() != "" || b.GetAcceptanceCheck() != "" {
					out["gap_on_gap_wording"]++
				}
			}
		case *recordpb.Motion:
			if b.GetDocket() == nil {
				break
			}
			m := &motion{gap: b.GetDocket().GetGapId(), act: record.ActWord(b), axes: regradeNamed(b.GetRegrade())}
			motions[b.GetMotionId()] = m
			lastAct[m.gap] = i
			if !isAuthor(seat, m.gap) {
				out["oracle:non_author_filed"]++
			}
			if g := gaps[m.gap]; g != nil && g.ruled {
				out["oracle:estopped_landed"]++
			}
		case *recordpb.Amend:
			g := gaps[b.GetGapId()]
			if g == nil {
				break
			}
			how := "raiser"
			switch {
			case role == "bench":
				how = "bench"
			case b.GetAccepted():
				how = "accept"
			case b.GetAnswers() != "":
				how = "answer"
			}
			out["amend:"+how]++
			if how == "bench" || how == "accept" {
				// Grade movement excepted, as record.docketingsAt excepts it: its question is the grades,
				// which an amend leaves as they are, so it stands and its ruling is lawful.
				if d := standing(b.GetGapId()); d != nil && d.cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
					d.ended = "amended"
					out["docketings_ended_by_amend:"+how]++
				}
			}
			for k, w := range [4]*string{b.Problem, b.RequiredFix, b.AcceptanceCheck, b.FixNew} {
				if w == nil || *w == g.words[k] {
					continue
				}
				if how == "bench" && g.wordBy[k] != "" {
					out["oracle:ruling_overturned"]++
				}
				g.words[k] = *w
				if how == "bench" {
					g.wordBy[k] = b.GetAnswers()
				}
			}
			g.fix = b.GetResultFixNew()
			g.amended, g.answered = i, false
			answering(i, seat, "amend", b.GetAnswers())
			accepting(seat, "amend", b.GetAnswers(), b.GetAccepted())
		case *recordpb.Regrade:
			g := gaps[b.GetGapId()]
			if g == nil {
				break
			}
			for k, ax := range regradeNamed(b) {
				if ax == 0 || ax == g.axes[k] {
					continue
				}
				// WHAT A RULING DECIDED NO LATER APPLICATION MOVES, and no act of the raiser's moves back.
				if g.axisBy[k] != "" {
					out["oracle:ruling_overturned"]++
				}
				g.axes[k] = ax
			}
			answering(i, seat, "regrade", b.GetAnswers())
			accepting(seat, "regrade", b.GetAnswers(), b.GetAccepted())
			// THE AUTHOR'S ACCEPT ON A GAP ABOUT ITS GAP is its minter's regrade of that gap.
			if a := gaps[b.GetAnswers()]; b.GetAccepted() && a != nil && a.ref == b.GetGapId() && isAuthor(seat, b.GetAnswers()) {
				applied(b.GetAnswers())
			}
			if m := motions[b.GetAccepts()]; m != nil {
				out["raiser_accept:"+map[bool]string{true: "gog:", false: ""}[onGap(m.gap)]+"regrade"]++
				if m.waived || m.answer != "" {
					out["oracle:proposal_standing_after_concession"]++
				}
				m.answer = "accepted"
				if d := standing(m.gap); d != nil && d.motion == b.GetAccepts() {
					d.ended = "conceded"
					m.waived = true
					out["conceded:raiser:accept_regrade"]++
					out["conceded:raiser:"+recordpb.Word(d.cause)]++
				}
			}
		case *recordpb.Close:
			if b.GetCarriedFrom() != "" {
				break
			}
			if m := motions[b.GetAccepts()]; m != nil {
				out["raiser_accept:"+map[bool]string{true: "gog:", false: ""}[onGap(m.gap)]+"close"]++
				if m.waived || m.answer != "" {
					out["oracle:proposal_standing_after_concession"]++
				}
				m.answer = "accepted"
			}
			if d := standing(b.GetGapId()); d != nil {
				d.ended = "conceded"
				switch {
				case d.cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT:
					out["grade_movement_ended_by_close"]++
				case b.GetAccepts() != "":
					out["conceded:raiser:accept_close"]++
					out["conceded:raiser:"+recordpb.Word(d.cause)]++
				default:
					out["conceded:raiser:close"]++
					out["conceded:raiser:"+recordpb.Word(d.cause)]++
				}
			}
			waive(b.GetGapId())
			if g := gaps[b.GetGapId()]; g != nil {
				g.closed = true
			}
		case *recordpb.BlueEdit:
			prevEdit = b
			answering(i, seat, "blue_edit", b.GetAnswers())
			accepting(seat, "blue_edit", b.GetAnswers(), b.GetAccepted())
			if b.GetOld() == b.GetNew() || role == "bench" {
				break
			}
			for _, g := range b.GetReopened() {
				switch {
				case g == b.GetAnswers() || gaps[g] == nil:
				case gaps[g].about == recordpb.AboutKind_ABOUT_KIND_SECTION:
					out["section_turns"]++
				default:
					out["turn:blue_edit"]++
				}
			}
			for _, a := range b.GetRemovedAnchors() {
				if gaps[a] != nil && a != b.GetAnswers() {
					out["turn:cut"]++
				}
			}
		case *recordpb.Retire:
			answering(i, seat, "retire", b.GetAnswers())
			accepting(seat, "retire", b.GetAnswers(), b.GetAccepted())
		case *recordpb.Cite:
			answering(i, seat, "cite", b.GetAnswers())
		case *recordpb.Computation:
			answering(i, seat, "computation", b.GetAnswers())
		case *recordpb.Inquiry:
			answering(i, seat, "inquiry", b.GetAnswers())
		case *recordpb.QuestionPart:
			kind := "split"
			if b.GetSupersedesCoverage() != "" {
				kind = "cover"
			}
			answering(i, seat, "question_part:"+kind, b.GetAnswers())
		case *recordpb.Plan:
			p, _, err := record.ReadPlan([]byte(b.GetPrinted()))
			if err != nil {
				break
			}
			limitPlan = p.Epoch
			if p.EpochLimitReached {
				break
			}
			for _, g := range p.RemandOwed {
				at, ok := remanded[g.GapID]
				if !ok || lastAct[g.GapID] > at || gaps[g.GapID] == nil || closedSubject(gaps, g.GapID) {
					continue
				}
				author, engaged := authorOf(g.GapID), false
				for _, party := range p.Parties {
					engaged = engaged || party.SeatID == author && slices.Contains(party.GapIDs, g.GapID)
				}
				if !engaged && changedSince(run.changes[g.GapID], at, i) {
					out["oracle:turn_counted_as_answer"]++
					var by, changed []string
					for _, party := range p.Parties {
						if slices.Contains(party.GapIDs, g.GapID) {
							by = append(by, party.SeatID)
						}
					}
					for _, c := range run.changes[g.GapID] {
						if c.at > at && c.at < i {
							changed = append(changed, fmt.Sprintf("%s %s at %d", evs[c.at].GetSeatId(), recordpb.Word(evs[c.at].GetType()), c.at))
						}
					}
					name("turn_counted_as_answer", fmt.Sprintf("%s, remanded at %d, on remand_owed of the plan at %d, epoch %d of %d (blue held out %v), engaging %v on it and not its author %s; changed by %s",
						g.GapID, at, i, p.Epoch, p.MaxEpochs, p.BlueHeldOut(), by, author, strings.Join(changed, ", ")), g.GapID, at)
				}
			}
			for _, party := range p.Parties {
				for _, id := range party.GapIDs {
					g := gaps[id]
					if g != nil && party.SeatID == g.raiser && g.amended > 0 && !g.closed && !closedSubject(gaps, id) &&
						lastAct[id] < g.amended && standing(id) == nil && !changedSince(run.changes[id], g.amended, i) && silentAudit(evs, id, g, authorOf(id), i) {
						out["oracle:answer_counted_across_amend"]++
					}
				}
			}
		case *recordpb.Dispatch:
			if b.GetSeatId() != "blue-respond" {
				break
			}
			ep := run.epoch(e)
			if _, ok := blueDispatch[ep]; !ok {
				blueDispatch[ep] = i
			}
			blueEngaged[ep] = append(blueEngaged[ep], b.GetGapIds()...)
			if seat == record.HarnessSeat {
				out["blue_resat_on_late_gap"] += len(b.GetGapIds())
			}
		case *recordpb.MotionRule:
			if m := motions[b.GetMotionId()]; m != nil {
				if role != "bench" {
					out["oracle:accept_written_as_ruling"]++
				}
				if m.waived || m.answer == "accepted" {
					out["oracle:proposal_standing_after_concession"]++
				}
				m.answer = "ruled"
			}
			dr := b.GetDocket()
			d := docketings[dr.GetDocketingId()]
			if dr == nil || d == nil {
				break
			}
			g := gaps[d.gap]
			switch d.ended {
			case "conceded":
				out["oracle:ruled_after_concession"]++
			case "amended", "applied":
				out["oracle:ruled_after_amend_end"]++
			}
			for _, o := range order {
				if o == d {
					break
				}
				if o.ended == "" {
					out["oracle:ruled_off_the_docket_first"]++
					name("ruled_off_the_docket_first", fmt.Sprintf("docketing %s on %s, at %d, stood when %s was ruled at %d", o.id, o.gap, o.at, d.id, i), o.gap, o.at)
					break
				}
			}
			d.ended = "ruled"
			answer := "remand"
			switch {
			case dr.GetMovedGrades() != 0:
				answer = recordpb.Word(dr.GetMovedGrades())
			case dr.GetSidedWith() != 0:
				answer = recordpb.Word(dr.GetSidedWith())
			}
			m := motions[d.motion]
			if m != nil {
				out["bench:"+m.act+":"+answer]++
			}
			if onGap(d.gap) {
				out["bench_gog:"+answer]++
			}
			ep := run.epoch(e)
			switch {
			case occasion == recordpb.Occasion_OCCASION_TERMINAL || occasion == recordpb.Occasion_OCCASION_ASSEMBLE:
				out["bench_sitting:"+recordpb.Word(occasion)]++
			case limitPlan > 0 && run.limit > 0 && limitPlan == run.limit-1:
				out["bench_sitting:held_out"]++
			default:
				out["bench_sitting:docket"]++
			}
			forRaiser := dr.GetSidedWith() == recordpb.SidedWith_SIDED_WITH_RAISER
			regradeProposal := m != nil && m.act == "regrade"
			if forRaiser && !regradeProposal {
				applied(d.gap)
			}
			if forRaiser && !regradeProposal && (d.closing == nil || !closingStates(d.closing)) && (d.closing.GetNoText() || g == nil || g.fix == "") {
				out["oracle:side_stated_nothing"]++
			}
			var acts []*record.Event
			for _, a := range bench {
				switch body, _ := recordpb.Body(a); body.(type) {
				case *recordpb.BlueEdit, *recordpb.Retire, *recordpb.Amend, *recordpb.Regrade:
					acts = append(acts, a)
				}
			}
			at := limitPlan
			if at == 0 {
				at = ep
			}
			noLens := occasion == recordpb.Occasion_OCCASION_TERMINAL || occasion == recordpb.Occasion_OCCASION_ASSEMBLE || closingsOnlyAt(at+1, run.limit, "lens")
			if forRaiser && len(acts) > 0 && noLens {
				out["oracle:statement_applied_no_lens_after"]++
			}
			for _, a := range acts {
				rg, ok := recordpb.BodyAs[*recordpb.Regrade](a)
				if !ok || d.cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
					continue
				}
				var stated [4]recordpb.Grade
				switch {
				case regradeProposal:
					stated = m.axes
				case d.closing != nil:
					stated = closingNamed(d.closing)
				}
				for k, ax := range regradeNamed(rg) {
					if ax != 0 && ax != stated[k] {
						out["oracle:bench_grade_of_its_own"]++
						break
					}
				}
			}
			// WHAT THE RULING DECIDED holds until its tombstone, on the ruled gap, ends.
			for _, a := range acts {
				if rg, ok := recordpb.BodyAs[*recordpb.Regrade](a); ok && gaps[rg.GetGapId()] != nil {
					for k, ax := range regradeNamed(rg) {
						if ax != 0 {
							gaps[rg.GetGapId()].axisBy[k] = d.gap
						}
					}
				}
			}
			if regradeProposal && answer != "remand" && g != nil {
				for k, ax := range m.axes {
					if ax != 0 {
						g.axisBy[k] = d.gap
					}
				}
			}
			if answer == "remand" {
				remanded[d.gap] = i
				if m != nil {
					m.answer = "ruled"
				}
			}
			if g != nil && recordpb.Closes(dr.GetDisposition()) {
				g.closed = true
			}
		case *recordpb.Tombstone:
			g := gaps[b.GetGapId()]
			if g == nil {
				break
			}
			ruling := b.GetKind() == recordpb.TombstoneKind_TOMBSTONE_KIND_RULING
			switch {
			case b.GetEnds():
				out["tombstone_ended:"+recordpb.Word(b.GetKind())]++
				if !ruling {
					g.estops, g.estopped = false, ""
					break
				}
				g.ruled = false
				for _, o := range gaps {
					for k := range o.axisBy {
						if o.axisBy[k] == b.GetGapId() {
							o.axisBy[k] = ""
						}
						if o.wordBy[k] == b.GetGapId() {
							o.wordBy[k] = ""
						}
					}
				}
			case ruling:
				g.ruled = true
				if d := docketings[b.GetDocketingId()]; d != nil && d.ended == "conceded" {
					out["oracle:concession_placed_ruling_tombstone"]++
				}
			default:
				g.estops = true
				if prevEdit.GetAnswers() == b.GetGapId() {
					g.estopped = prevEdit.GetNew()
				}
			}
		}
		// THE BENCH'S APPLICATION STANDS BEFORE ITS RULING in its transaction: its acts since the last
		// event that was no act of its own.
		switch {
		case role != "bench":
			bench = nil
		case e.GetType() == recordpb.EventType_EVENT_TYPE_MOTION_RULE:
			bench = nil
		default:
			bench = append(bench, e)
		}
	}
	for g, cs := range run.changes {
		for _, c := range cs {
			kind := recordpb.Word(evs[c.at].GetType())
			switch evs[c.at].GetType() {
			case recordpb.EventType_EVENT_TYPE_BLUE_EDIT:
				continue // counted above, by what it changed
			case recordpb.EventType_EVENT_TYPE_AMEND, recordpb.EventType_EVENT_TYPE_REGRADE, recordpb.EventType_EVENT_TYPE_CLOSE:
				if !onGap(g) {
					continue
				}
			}
			out["turn:"+kind]++
		}
	}
	if outcome {
		for _, d := range order {
			if d.ended == "" {
				out["oracle:docketing_without_landing_answer"]++
				name("docketing_without_landing_answer", fmt.Sprintf("%s docketing %s on %s, at %d", recordpb.Word(d.cause), d.id, d.gap, d.at), d.gap, d.at)
			}
		}
	}
	for id, g := range gaps {
		if authorOf(id) != "blue-respond" {
			continue
		}
		ep := run.epoch(evs[g.minted])
		at, dispatched := blueDispatch[ep]
		if !dispatched || g.minted < at || lastBlue[ep] < g.minted || slices.Contains(blueEngaged[ep], id) {
			continue
		}
		// AN ACT OF BLUE'S NAMING THE GAP, after its mint and before the epoch's blue work ends, is its
		// answer, and buys no further sitting (ruled by gblock 2026-11-17). A proposal is no act on its gap,
		// and a change that names none is no answer to it: run.acts holds neither.
		acted := slices.ContainsFunc(run.acts[id], func(a struct {
			seat string
			at   int
		}) bool {
			return a.seat == "blue-respond" && a.at > g.minted && a.at <= lastBlue[ep]
		})
		last := closingsOnlyAt(ep+1, run.limit, "blue")
		switch {
		case !last:
			out["late_gap_next_epoch"]++
		case !closingsOnlyAt(ep, run.limit, "blue") && !acted && !closedBy(evs, id, lastBlue[ep]):
			out["oracle:late_gap_waited_epoch"]++
			name("late_gap_waited_epoch", fmt.Sprintf("%s, minted by %s at %d in epoch %d, blue dispatched at %d and last at work there at %d", id, g.raiser, g.minted, ep, at, lastBlue[ep]), id, g.minted)
		}
	}
	return out
}

// estoppelOverlap is the shortest text an estoppel bars, as the record's minEstoppelOverlap.
const estoppelOverlap = 40

// subjectWord is the kind of subject g stands on.
func subjectWord(g *partyGap) string {
	if g == nil || g.about == recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED {
		return "sentence"
	}
	return recordpb.Word(g.about)
}

// closedSubject reports whether id is a gap about a gap that is closed, which no act of its author's moves.
func closedSubject(gaps map[string]*partyGap, id string) bool {
	g := gaps[id]
	return g != nil && g.about == recordpb.AboutKind_ABOUT_KIND_GAP && gaps[g.ref] != nil && gaps[g.ref].closed
}

// changedSince reports whether a change naming no gap stands in cs after from and before to.
func changedSince(cs []struct {
	seat string
	at   int
}, from, to int) bool {
	return slices.ContainsFunc(cs, func(c struct {
		seat string
		at   int
	}) bool {
		return c.at > from && c.at < to
	})
}

// silentAudit reports whether nothing but an answer before the amend explains raiser's engagement on id
// at place to: its author was dispatched onto the gap by no row since the amend, so no sitting of its
// author's ended the exchange in silence, and no edit changed the gap's sentence.
func silentAudit(evs []*record.Event, id string, g *partyGap, author string, to int) bool {
	for _, e := range evs[g.amended+1 : to] {
		switch b, _ := recordpb.Body(e); b := b.(type) {
		case *recordpb.Dispatch:
			if b.GetSeatId() == author && slices.Contains(b.GetGapIds(), id) {
				return false
			}
		case *recordpb.BlueEdit:
			if slices.Contains(b.GetReopened(), id) {
				return false
			}
		case *recordpb.MotionRule:
			return false // a ruling on the gap readies its raiser on its own terms
		}
	}
	return true
}

// closedBy reports whether the gap is closed at or before place to.
func closedBy(evs []*record.Event, id string, to int) bool {
	for _, e := range evs[:min(to+1, len(evs))] {
		if c, ok := recordpb.BodyAs[*recordpb.Close](e); ok && c.GetGapId() == id {
			return true
		}
	}
	return false
}

// partyTally is the run's party gates and oracles: partyStream over its record, and each amended gap's
// fixed fields held to its mint's as the record reads them.
func (r *runner) partyTally() map[string]int {
	b, ok := r.board()
	if !ok {
		r.noteActErr("the parties' gates: the record could not be read")
		return nil
	}
	carried, ok := r.carryingOf()
	if !ok {
		r.noteActErr("the parties' gates: the record's carrying readings could not be read")
		return nil
	}
	p, err := record.RunParams(r.run())
	if err != nil {
		r.noteActErr("the parties' gates: the run's terms could not be read: " + err.Error())
		return nil
	}
	acts, changes, _ := actsOnGaps(b.Events, carried)
	named := map[string]string{}
	out := partyStream(b.Events, partyRun{limit: p.MaxEpochs, epoch: func(e *record.Event) int { return b.At.Of(e).Epoch }, acts: acts, changes: changes,
		named: func(oracle, what string) {
			if named["oracle:"+oracle] == "" {
				named["oracle:"+oracle] = what // the first says it
			}
		}})
	r.mu.Lock()
	r.partyNamed = named
	r.mu.Unlock()
	board, err := record.BoardJSONOfRun(r.run())
	if err != nil {
		r.noteActErr("the parties' gates: the board could not be read: " + err.Error())
		return nil
	}
	minted := map[string]*recordpb.Mint{}
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			minted[m.GetGapId()] = m
		}
	}
	for _, g := range slices.Concat(board.Open, board.Closed) {
		if amendMoved(minted[g.ID], g) {
			out["oracle:amend_moved_fixed_field"]++
		}
	}
	return out
}

// amendMoved reports whether the row the board reads of a gap differs from its mint in a field no amend
// moves. A marked gap's location is its sentence as it stands, which edits move.
func amendMoved(minted *recordpb.Mint, now record.GapJSON) bool {
	return now.Class != recordpb.Word(minted.GetClass()) || now.CheckKind != recordpb.Word(minted.GetCheckKind()) ||
		now.AboutKind != recordpb.Word(minted.GetAboutKind()) || now.AboutRef != minted.GetAboutRef() ||
		(now.LocationState != record.LocationMarked && now.Location != minted.GetLocation())
}

// addParty joins the party tally into out; a count the drives kept under one of its keys adds.
func addParty(out, party map[string]int) {
	for _, k := range slices.Sorted(maps.Keys(party)) {
		out[k] += party[k]
	}
}
