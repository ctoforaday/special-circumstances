package record

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// ONE ADJUDICATION MECHANISM, WITH AN ID (#344).
//
// A governance petition, a docket question and a withheld PASS are ONE
// propose→rule exchange. A motion has an ID: the ask and its answer join on it, once, and one renderer serves
// every subject.
//
// The shape it rules out is one exchange per subject, each with its own vocabulary and no shared
// identity: nothing ties an ask to its answer, a filing goes unrendered in one exchange while a
// ruling goes unrendered in another (#315) because nothing says they are the same mechanism, and
// an answer joined on `(seat, class)` with no id (#312) can only be rendered beside its ask —
// pairing two filings by one seat in one epoch is a guess.

// MotionSubjects are what a motion can be ABOUT. Each carries its own required payload and its
// own ruler, which is why the CLI subgroups them rather than taking a --on flag: cobra cannot
// express "required only when --on=petition", so a flag-discerned subject would put three divergent
// contracts into hand-written RunE validation — a flag combination policed by prose, which is
// the shape this suite exists to remove.
var MotionSubjects = []string{"petition", "docket", "position"}

// MotionVerdicts are the rulings, per subject that rules with a word. The KEY is `ruling` on each and the
// flag is `--as`, which is the point: §I of the plan names `ruling`/`ruling`/`response` as the
// structural defect, and a collapse that kept three spellings would have reproduced it inside the new
// group. THE DOCKET SUBJECT HAS NONE: the bench answers a docketing by naming a side of its pair, a
// grade answer or a remand, and the tool writes the closing word from the side's statement (#1695
// §III.B14), so no flag of the bench's chooses a word.
var MotionVerdicts = map[string][]EnumValue{
	// FROM THE SCHEMA, not typed here: each ruling word and its sentence is the `(means)` on the
	// subject's ruling enum, in declaration order.
	"petition": evsOf(recordpb.PetitionRuling(0).Descriptor()),
	"position": evsOf(recordpb.PositionRuling(0).Descriptor()),
}

// MotionFields are the ENUMERATED payload fields a subject's filing carries, beyond the verdict.
//
// They live here for the reason MotionVerdicts does: the set is keyed on (subject, key) and
// EnumFields cannot express that — it is keyed by event TYPE, and one `motion` event carries a
// petition `class` or a ruling's `binds` depending on what it is about. The CLI's help and the write
// check both read this table, so a flag's enumerated contract cannot drift from the value it stores.
var MotionFields = map[string]map[string][]EnumValue{
	"petition": {
		// FROM THE SCHEMA, not typed here. These four words were hand-listed while PetitionClass
		// carried a different four, and the write path resolves against the enum — so `ethical`
		// and `constitutional` were advertised in --help and REFUSED at the write, 22 of 40 times
		// in the fuzz. Derived, the two cannot disagree.
		"class": evsOf(recordpb.PetitionClass(0).Descriptor()),
		// WHO THE GRANTED RELIEF BINDS. Set on the RULING, not the filing: what a petitioner asks
		// for and what the bench orders are different facts, and only the second binds anyone.
		//
		// Measured (#360): a bench granted a petition in part, issued operative relief for the
		// coming epoch, and recorded in its own friction that it had "issued a direction to red
		// knowing it has no carrier". The engine threaded relief into exactly ONE prompt — blue's
		// — so relief addressed to red reached nothing. Routing needs an addressee, and there was
		// no field for one.
		// AND THE WORSE HALF: the table said `blue | red | both`, RulingBinds said
		// `all | filer | none`, NOTHING overlapped, and --binds is set exactly when a petition is
		// GRANTED — so no granted petition could be recorded at all.
		"binds": evsOf(recordpb.RulingBinds(0).Descriptor()),
	},
}

// AxisMeans is what one grade axis means: the `(means)` on its GradeDimension value, which is the
// sentence every flag that sets the axis prints.
//
// It panics on an axis with no meaning — a schema defect, met when a verb's flags are built.
func AxisMeans(d recordpb.GradeDimension) string {
	vd := d.Descriptor().Values().ByNumber(d.Number())
	if vd == nil {
		panic(fmt.Sprintf("%d is not a grade axis", d.Number()))
	}
	means, err := recordpb.EnumValueDoc(vd)
	if err != nil {
		panic("record: " + err.Error())
	}
	return means
}

// MotionFieldEnum builds the enum entry for one of those fields, so the CLI's help and the write
// check are generated from one table rather than stated twice. It returns ok=false for a
// (subject, key) with no set, which is how a caller distinguishes "free text" from "empty set".
func MotionFieldEnum(subject, key string, flag string) (EnumField, bool) {
	values, ok := MotionFields[subject][key]
	if !ok {
		return EnumField{}, false
	}
	why := map[string]string{
		"class": "the class is what the seat is ASKING the bench to sit on, and the bench is convened per class; a fifth is a petition heard under whichever standard the ruling seat happened to imagine",
	}[key]
	return EnumField{Key: key, Flag: flag, Values: values, Why: why}, true
}

// motionIDOf returns the motion id an event JOINS ON, and whether the event is part of a motion
// exchange at all.
//
// THIS IS THE JOIN, AND IT IS THE ONE THING IN THIS FILE THAT MUST NOT BE INLINED PER CALLER.
// `motion` and `motion-rule` each carry `motion_id` on their OWN body message — two different Go
// types holding one fact — so a reader that reaches for a body's id without covering both drops a
// whole limb of the exchange silently. And the id it must reach for is
// `motion_id`: a ruling carries NO gap id, so attributing a ruling to a gap from the ruling event
// alone buckets every one of them under the empty key and reports zero forever. The gap lives on
// the FILING (`Motion.docket.gap_id`); the answer knows only the ask's id, and `Motions` is where
// the two are put together.
//
// ok=false means "not a motion event" — distinct from a motion event whose id is empty, which is a
// write the tool should never have produced and which callers still skip on their own terms.
func motionIDOf(e *Event) (string, bool) {
	body, ok := recordpb.Body(e)
	if !ok {
		return "", false
	}
	switch b := body.(type) {
	case *recordpb.Motion:
		return b.GetMotionId(), true
	case *recordpb.MotionRule:
		return b.GetMotionId(), true
	}
	return "", false
}

// motionSubjectWord renders a subject as the word this tool's surfaces use, which is the schema's
// own word for every subject.
func motionSubjectWord(s recordpb.MotionSubject) string {
	return enumWord(s)
}

// MotionSubjectEnum resolves a surface's subject word back to the schema value — the inverse of
// motionSubjectWord, and like it, a straight lookup.
func MotionSubjectEnum(word string) (recordpb.MotionSubject, bool) {
	vd, ok := recordpb.BySpelling(recordpb.MotionSubject(0).Descriptor(), word)
	if !ok {
		return recordpb.MotionSubject_MOTION_SUBJECT_UNSPECIFIED, false
	}
	return recordpb.MotionSubject(vd.Number()), true
}

// enumWord is the schema's own spelling of an enum value — recordpb.Spelling, reached through the
// descriptor the generated type already carries.
//
// IT IS DELIBERATELY NOT A SECOND VOCABULARY. Where recordpb.Spelling disagrees with the word a
// seat types (see the return note on separators), that is one defect in one central function and
// fixing it there corrects every caller, including this one, without an edit here.
func enumWord(v protoreflect.Enum) string {
	vd := v.Descriptor().Values().ByNumber(v.Number())
	if vd == nil {
		return ""
	}
	return recordpb.Spelling(vd)
}

// Motion is one exchange after replay: what was asked and how it was ruled.
type Motion struct {
	ID      string
	Subject string
	Filer   string
	Epoch   int
	Sitting int    // the filer's sitting ordinal, for a reader that names the filer beside it
	Basis   string // the ask, in the filer's words
	Relief  string // what the filer wants, stated so a seat can act on it without the argument

	// Ruling is empty until ruled. THE ABSENCE IS INFORMATION: a motion filed and never ruled
	// means the sitting did not happen, and the report says so rather than omitting the row.
	// GapID is the gap this motion is ABOUT, or "" for a subject that is about no gap.
	//
	// A FIELD RATHER THAN Fields["gap_id"], and the difference decides a defect. The map read
	// returns "" for a motion whose arm nobody folded — indistinguishable from a petition, which
	// legitimately has no gap. That is how a bench-disposed gap could render as one nobody
	// disposed of: the join simply came back empty and every reader treated the honest answer and
	// the broken one the same. Typed, the fold that fills it is the only thing that can be wrong,
	// and the compiler names the arm that was forgotten.
	GapID string
	// Act is the act a docket motion proposes — regrade or close — and "" for none: the
	// dispatch's impasse filing, its no-net grade-movement filing, an archived docket, another subject.
	Act string

	Ruling        string
	RulingBy      string
	RulingEpoch   int
	RulingSitting int
	Opinion       string
	// Principle is the principle a docket ruling states, which the write requires of every one.
	// Only the docket arm carries one; any other subject's ruling leaves it "".
	Principle string
	// Work is what an upheld ruling on a position names; zero on every other ruling.
	Work PositionWork
	// RulingRelief and RulingBinds are a granted petition's order: what the bench ordered, and
	// whom it binds (blue | red | both). Every other ruling leaves both "".
	RulingRelief, RulingBinds string

	// Subject-specific payload, carried rather than re-derived.
	Fields map[string]string

	// filed is the place (motionsAt's seq) of the motion's first filing in the stream; zero for a
	// motion created by its ruling, or one read through MotionsOf, which carries no places.
	filed int64
	// ruled is the place (motionsAt's seq) of the ruling the motion carries. Zero for an unruled
	// motion, or one read through MotionsOf.
	ruled int64
	// pos is the stream position (1-based) of the motion's filing, and ended that of the non-carry
	// Close of its gap written after the filing that ended a docket motion unruled; zero for none.
	pos, ended int
}

// Ruled reports whether the motion has an answer.
func (m Motion) Ruled() bool { return m.Ruling != "" }

// Standing reports whether a docket motion stands as a proposal: unruled, and no act written after
// its filing ended it (concessions) — gap_state.unruled_docket_motion's rule. A petition or a
// position stands while it is unruled.
func (m Motion) Standing() bool { return !m.Ruled() && m.ended == 0 }

// MotionsOf is Motions over the events themselves — the stream is all the join ever read, and
// the run-shaped readers (plans/board-as-views.md wave 1c) fetch events without a fold.
func MotionsOf(evs []*Event, win WindowIndex) []*Motion { return motionsAt(evs, nil, win) }

// motionsAt is MotionsOf carrying each motion's filing place and its ruling's, off seq — evs's
// places (events.id, or the stream position), aligned with it. The one walk that folds the motions
// is the one that knows where each was filed and ruled, so a reader asking "has its owner sat
// since" or "what followed the ruling" needs no second pass and no second rule for which ruling.
//
// A MOTION'S ANSWER IS ITS FIRST RULING — the rule the write enforces
// (requireUnanswered) and motion_answers states in SQL.
// TestEveryMotionReaderStatesTheRulingThatStands holds this walk and the view to one answer;
// recordsql's TestMotionAnswersStatesFirstWinsOnce holds the view to first-wins on the two rulings
// only a raw insert produces.
//
// Each filing and ruling carries the epoch and sitting the record stored it in (win): a
// filing made before its seat's paired register is the hook-opened sitting's.
func motionsAt(evs []*Event, seq []int64, win WindowIndex) []*Motion {
	byID := map[string]*Motion{}
	var order []string

	// The positions the bench hears: each is a position motion, filed by the position itself.
	heard := heardPositionsOf(evs, win)

	// TWO PASSES, SO THE JOIN DOES NOT DEPEND ON THE ORDER THE EVENTS ARRIVE IN.
	//
	// A single pass that files-then-rules drops every ruling it meets ahead of its filing,
	// silently: the motion still renders, as an ask nobody answered. The prose gate (#320) is what
	// catches that — "judge-petition/motion-rule prose absent from report", on 25 of 60 seeds
	// when a ruling could replay first.
	for i, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			// No body at all. Not an empty motion — an event this pass has nothing to read, and
			// falling through would ask a nil message for an id.
			continue
		}
		switch f := body.(type) {
		case *recordpb.Position:
			// A HEARD POSITION IS ITS OWN FILING (heardPositionsOf), joined on the position's id. A
			// position the bench does not hear is no motion.
			if !heard[e] || f.GetPositionId() == "" {
				continue
			}
			id := f.GetPositionId()
			w := win.Of(e)
			m := &Motion{ID: id, Subject: positionSubject, Filer: e.GetSeatId(), Epoch: w.Epoch, Sitting: w.Sitting,
				Basis: f.GetText(), Fields: map[string]string{"position_id": id}}
			// THE CLASS BINDS THE HEARING (requirePositionHearing), so the bench reads it on the row.
			if f.Class != nil {
				m.Fields["class"] = recordpb.Word(f.GetClass())
			}
			if seq != nil {
				m.filed = seq[i]
			}
			byID[id] = m
			order = append(order, id)
		case *recordpb.Motion:
			// THE FILING CARRIES THE ID EVERYTHING ELSE JOINS ON. It is read from the filing's own
			// message rather than from a key that might be present on anything.
			id := f.GetMotionId()
			if id == "" {
				continue
			}
			m, ok := byID[id]
			if !ok {
				m = &Motion{ID: id, Fields: map[string]string{}}
				byID[id] = m
				order = append(order, id)
				if seq != nil {
					m.filed = seq[i]
				}
				m.pos = i + 1
			}
			w := win.Of(e)
			m.Subject, m.Filer, m.Epoch, m.Sitting = motionSubjectWord(f.Subject()), e.GetSeatId(), w.Epoch, w.Sitting
			m.Basis, m.Relief = f.GetBasis(), f.GetRelief()
			m.Act = ActWord(f)
			// THE SUBJECT-SPECIFIC FIELDS COME OFF THE SUBJECT'S OWN MESSAGE, which is what the
			// `filing` oneof buys: a docket motion cannot carry a petition's `class`, so the loop
			// over five payload keys that used to stand in for that guarantee is gone. The KEYS
			// stay as they were — report/motions.go and motionview.go read `gap_id`, `dimension`,
			// `proposed` and `class` by name.
			//
			// Each is set only when PRESENT. The old read skipped an empty string; an absent enum
			// would otherwise render as its UNSPECIFIED spelling and put a word on the report where
			// the seat wrote nothing.
			switch fil := f.GetFiling().(type) {
			case *recordpb.Motion_Petition:
				if fil.Petition.Class != nil {
					m.Fields["class"] = enumWord(fil.Petition.GetClass())
				}
			case *recordpb.Motion_Docket:
				if fil.Docket.GapId != nil {
					m.Fields["gap_id"] = fil.Docket.GetGapId()
					m.GapID = fil.Docket.GetGapId()
				}
			case *recordpb.Motion_Position:
				// NOTHING WRITES THIS ARM: the position is the filing (the Position case above). An
				// arm a stored motion carries anyway is folded as what it says.
				if fil.Position.PositionId != nil {
					m.Fields["position_id"] = fil.Position.GetPositionId()
				}
			default:
				// A FILING ARM NOBODY FOLDED RENDERS AS A MOTION WITH NO ASK IN IT. Fields stays
				// empty, GapID stays "", and every reader shows the subject and nothing else —
				// which reads as a motion that was filed carelessly rather than as a binary that
				// is behind its own schema. There is no error return here, so the loudness has to
				// be in what the reader sees.
				m.Fields["unfolded_arm"] = fmt.Sprintf("%T", fil)
			}
		}
	}

	// PASS 2 attaches each motion's answer: the first ruling in the stream, wherever it sits
	// relative to the filing. A later one is not read at all, so no field of the answer mixes two
	// acts.
	//
	// THE ANSWER KNOWS ONLY THE ASK'S ID. A `motion-rule` carries `motion_id` and nothing else that
	// identifies what it is about — no gap id — so this lookup IS the attribution.
	// Reading a ruling's subject matter from the ruling event alone would key every one of them on
	// the empty string and report a board with no rulings on it.
	ruled := map[*Motion]bool{}
	for i, e := range evs {
		// THE RAISER'S ACT TAKING A PROPOSAL ANSWERS IT (accepts on a regrade or a close), and reads as
		// AcceptedWord — motion_answers' word for it. First answer wins, as for a ruling.
		if m := byID[acceptsOf(e)]; m != nil && !ruled[m] {
			ruled[m] = true
			w := win.Of(e)
			m.Ruling, m.RulingBy, m.RulingEpoch, m.RulingSitting = AcceptedWord, e.GetSeatId(), w.Epoch, w.Sitting
			if seq != nil {
				m.ruled = seq[i]
			}
			continue
		}
		id, ok := motionIDOf(e)
		if !ok || id == "" {
			continue
		}
		m, ok := byID[id]
		if !ok {
			continue // a ruling naming no filing; the write-side ref checks refuse these
		}
		f, ok := recordpb.BodyAs[*recordpb.MotionRule](e)
		if !ok || ruled[m] {
			continue
		}
		ruled[m] = true
		w := win.Of(e)
		m.Ruling, m.RulingBy, m.RulingEpoch, m.RulingSitting = rulingWord(f), e.GetSeatId(), w.Epoch, w.Sitting
		m.Opinion = f.GetOpinion()
		m.Principle = f.GetDocket().GetPrinciple()
		if h := f.GetPosition(); h != nil {
			m.Work = PositionWork{Lens: h.GetLens(), GapIDs: h.GetGapIds(), Direction: h.GetDirection()}
		}
		m.RulingRelief, m.RulingBinds = f.GetRelief(), recordpb.Word(f.GetBinds())
		if seq != nil {
			m.ruled = seq[i]
		}
	}

	// PASS 3: AN ACT WRITTEN AFTER A PROPOSAL'S FILING ENDS IT UNRULED (concessions, §III.B14, L42): a
	// party's concession — the raiser's act taking it, the author's act answering its gap with accepted;
	// a non-carry Close of its gap (a carry restates an earlier epoch's closure and answers nothing); an
	// amend of its gap; the bench's for-raiser application on a gap about its gap; the author's accept on a
	// gap about its gap. A proposal has no grade-movement cause, so none of these is exempt here.
	concessions(evs, func(i int, c concession) {
		for _, id := range order {
			m := byID[id]
			if ((c.gap != "" && m.GapID == c.gap) || (c.motion != "" && m.ID == c.motion)) && !m.Ruled() && m.ended == 0 && m.pos != 0 && m.pos <= i {
				m.ended = i + 1
			}
		}
	})

	out := make([]*Motion, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

// rowQuerier is what a motion guard reads through: the run's handle, or the writing transaction,
// which holds the write lock from its BEGIN.
type rowQuerier interface {
	QueryRow(string, ...any) *sql.Row
}

// rowOf is queryRow over a querier the caller already holds. found=false is no row.
func rowOf(q rowQuerier, dest []any, query string, args ...any) (found bool, err error) {
	if err := q.QueryRow(query, args...).Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("asking the record: %w", err)
	}
	return true, nil
}

// RequireMotionSubjectRef refuses a ruling naming a motion no filing created — the same
// discipline every other cross-reference gets, for the same reason: a dangling reference is
// accepted at write time and dropped at replay, where nobody sees it go.
//
// It takes the SUBJECT because the subjects do not share a filing verb. `docket` and `petition` are
// filed by `motion <subject> file` and join on the M-id it mints; `position` has no file verb —
// the chair's position is the filing — so it joins on the position's own id, and the thing that
// must exist is the position, not a motion event. Passing the subject keeps that difference in one
// place instead of pushing it into each RunE.
//
// IT RETURNS THE SUBJECT THE MOTION WAS FILED UNDER, read by the same lookup that proves it exists,
// so the reference is resolved once and the answer passed down.
func RequireMotionSubjectRef(run Run, subject recordpb.MotionSubject, id string) (filed string, err error) {
	db, err := openRunForRead(run)
	if err != nil {
		return "", err
	}
	return requireMotionSubjectRef(db, subject, id)
}

// requireMotionSubjectRef is RequireMotionSubjectRef asked of q — the write path's transaction, or
// the run's handle.
func requireMotionSubjectRef(q recordsql.Querier, subject recordpb.MotionSubject, id string) (filed string, err error) {
	if id == "" {
		if subject == recordpb.MotionSubject_MOTION_SUBJECT_DOCKET {
			return "", fmt.Errorf("--id is required — a docket ruling names the docketing it answers, and through it the proposal the docketing holds, if any")
		}
		return "", fmt.Errorf("--id is required — a ruling names the motion it answers, and that join is the whole of #312")
	}
	// A heard position has no filing event — the position is the filing — so an id that resolves to
	// a position the bench hears IS a position motion by construction.
	if subject == recordpb.MotionSubject_MOTION_SUBJECT_POSITION {
		if err := requirePositionRef(q, id); err != nil {
			return "", err
		}
		return motionSubjectWord(subject), nil
	}
	// THE FILING'S ARM IS ITS SUBJECT: `filing_case` names the arm the motion was filed with, and
	// the arms are spelled as the subjects they carry (recordpb.Motion.Subject). The SURFACE word
	// goes through the same motionSubjectWord mapping the fold uses.
	var word sql.NullString
	found, err := queryRowAt(q, []any{&word},
		`SELECT "filing_case" FROM "motion" WHERE "motion_id" = ? ORDER BY "event_id" LIMIT 1`, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("--id names motion %s, which no filing created — a dangling reference is accepted here and dropped at replay", id)
	}
	if vd, ok := recordpb.BySpelling(recordpb.MotionSubject(0).Descriptor(), word.String); ok {
		return motionSubjectWord(recordpb.MotionSubject(vd.Number())), nil
	}
	return word.String, nil
}

// RequireSubjectMatches refuses a ruling whose SUBGROUP disagrees with the motion's own subject.
//
// `motion <subject> rule` takes its subject from its POSITION IN THE TREE — which subgroup you
// typed — and the motion's own subject is on the record. A ruling under the wrong subgroup would
// answer with a gavel and a verdict vocabulary the motion does not have.
//
// A fact recovered from tree position rather than read from the record is exactly what
// facts-are-fields is about. The record carries the subject; this reads it, once.
func RequireSubjectMatches(run Run, subject recordpb.MotionSubject, id string) error {
	db, err := openRunForRead(run)
	if err != nil {
		return err
	}
	return requireSubjectMatches(db, subject, id)
}

// requireSubjectMatches is RequireSubjectMatches asked of q — the write path's transaction, or the
// run's handle.
func requireSubjectMatches(q recordsql.Querier, subject recordpb.MotionSubject, id string) error {
	filed, err := requireMotionSubjectRef(q, subject, id)
	if err != nil {
		return err
	}
	if subject == recordpb.MotionSubject_MOTION_SUBJECT_UNSPECIFIED {
		return fmt.Errorf("%q is not a motion subject — one of %s", recordpb.Word(subject), strings.Join(MotionSubjects, " | "))
	}
	asked := motionSubjectWord(subject)
	if filed == asked {
		return nil
	}
	// THE NEXT ACT IS NAMED AS THE FILED SUBJECT'S, because it is often not the reader's verb: a
	// seat ruling a petition as a docket motion is told `motion petition rule`, the petition's
	// ruler's verb.
	ruler := "its ruler"
	if subj, ok := MotionSubjectEnum(filed); ok {
		if r, err := recordpb.SubjectRuler(subj); err == nil {
			ruler = "the " + r
		}
	}
	return fmt.Errorf("motion %s was filed as a %s motion and you are ruling it as a %s — it is ruled with %s's `motion %s rule`. The subject decides BOTH who holds the gavel and which verdicts exist, so ruling under the wrong one answers with a vocabulary the motion does not have",
		id, filed, asked, ruler, filed)
}

// requireUnanswered is the first-wins half of the motion guards: a second ruling. It runs INSIDE
// the writing transaction (writeIn's), which takes the write lock at BEGIN. Read before the
// transaction it is check-then-insert: every seat that reads "unanswered" before the first answer
// commits lands its own, and the record holds two answers to one motion.
//
// A DOCKETING IS ANSWERED ONCE TOO: the bench answers it, and its gap comes before the bench again only
// on a new docketing. One holding a proposal is refused as its motion's second answer; one holding none
// names no motion, so its second answer is asked of the docketing, in words rather than by the
// column's key.
func requireUnanswered(q rowQuerier, seatID string, body proto.Message) error {
	b, ok := body.(*recordpb.MotionRule)
	if !ok {
		return nil
	}
	if d := b.GetDocket().GetDocketingId(); d != "" && b.GetMotionId() == "" {
		var gap string
		found, err := rowOf(q, []any{&gap},
			`SELECT k."gap_id" FROM "motion_rule_docket" r JOIN "docketing" k ON k."docketing_id" = r."docketing_id" WHERE r."docketing_id" = ?`, d)
		if err != nil {
			return err
		}
		if found {
			return feov.Errorf(feov.Conflict, "docketing %s is already ruled: the bench answers a docketing once, and gap %s comes before it again only on a new docketing. Nothing was recorded", d, gap)
		}
	}
	if b.GetMotionId() == "" {
		return nil
	}
	return RequireUnruledMotion(q, b.GetMotionId(), SupersedingAnswer(seatID, recordpb.EventType_EVENT_TYPE_MOTION_RULE, b))
}

// RequireUnruledMotion refuses a SECOND ruling on a motion already answered.
//
// Replay keeps whichever of two rulings the ordering happens to favour, so without this refusal
// the answer a reader sees is decided by shard interleaving: a petition ruled `granted` and then
// `denied` shows ONE of them with no sign the other existed.
//
// THE SEAT THIS REFUSES IS THE RULER, repeating its own ruling — one seat holds each gavel: answer
// is the tail for the motion's subject, the act that answers a wrong ruling (supersede.go), ""
// where the ruler holds none.
//
// q is the writing transaction (requireUnanswered).
func RequireUnruledMotion(q rowQuerier, id, answer string) error {
	// motion_answers is the one statement of first-wins: the FIRST ruling is the one quoted,
	// its word whichever arm the rule carried.
	var word, seat sql.NullString
	found, err := rowOf(q, []any{&word, &seat},
		`SELECT a."ruling", a."ruled_by" FROM "motion_answers" a WHERE a."motion_id" = ?`, id)
	if err != nil {
		return err
	}
	if found {
		return fmt.Errorf("motion %s is already ruled %q by %s. A second ruling does not overturn the first — the second is simply the one a later reader sees, and the first stops being the answer%s",
			id, word.String, seat.String, sentenceAfter(answer))
	}
	return nil
}

// sentenceAfter joins a refusal's tail to the sentence before it, or adds nothing.
func sentenceAfter(tail string) string {
	if tail == "" {
		return ""
	}
	return ". " + tail
}

// MotionVerdictEnum builds the enum entry for a subject's ruling, so the CLI's help and the write
// check are generated from one table rather than stated twice.
func MotionVerdictEnum(subject string) EnumField {
	return EnumField{
		Key: "ruling", Flag: flags.As, Values: MotionVerdicts[subject],
		Why: "the ruling is what BINDS the coming seats, and every downstream reader switches on it; an unrecognized verdict reads as no ruling at all, so a refusal silently becomes permission",
	}
}

// AcceptedWord is the answer a proposal reads as when its raiser takes it by its own act: the word
// the motion_answers view writes for an act carrying accepts.
const AcceptedWord = "accepted"

// acceptsOf is the docket motion e's act takes (Regrade.accepts, Close.accepts), "" for none.
func acceptsOf(e *Event) string {
	switch b := recordBody(e).(type) {
	case *recordpb.Regrade:
		return b.GetAccepts()
	case *recordpb.Close:
		return b.GetAccepts()
	}
	return ""
}

// recordBody is e's body, nil for none.
func recordBody(e *Event) proto.Message {
	b, _ := recordpb.Body(e)
	return b
}
