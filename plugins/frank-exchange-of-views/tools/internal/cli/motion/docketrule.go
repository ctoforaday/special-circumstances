package motion

import (
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/blue"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE BENCH ANSWERS A DOCKETING BY NAMING A SIDE (#1695 §III.B14). Each docketing puts two statements
// before the bench, each stated by its party: the raiser's statement in its closing, the author's word in its closing, a
// held proposal's act, G's grades, G's closure. The answer names a side of the docketing's pair, keeps
// or restores the moved grades at grade movement, or remands; the tool applies the side's statement
// in the ruling's transaction and writes the closing word it gives (record.Positions.AnswerWord). No
// flag here chooses a word, a grade or a text.

// docketAnswers is every answer flag, in the order the page lists them, with the side each names.
var docketAnswers = []struct {
	flag, help string
	side       recordpb.SidedWith
}{
	{flags.ForRaiser, "side with the raiser, the lens that minted the gap: at impasse and on the author's close proposal, the tool applies what the raiser's closing states — the edit of the span it quotes, the anchor's retire, or, on a gap about a gap, that gap's wording and grades — and the gap closes repaired; on the author's regrade proposal, the gap stays at its grades. Refused where the raiser's closing states no text, or where the text applied leaves another gap's standing statement no longer applying", recordpb.SidedWith_SIDED_WITH_RAISER},
	{flags.ForAuthor, "side with the author of what the gap is about — blue, or, on a gap about a lens's gap, that gap's lens: at impasse the gap closes with the word the author's closing states, or not_a_defect where it states none — what the gap is about stands as it is; on the author's proposal the tool applies it as filed: a close with its word, a regrade at its grades", recordpb.SidedWith_SIDED_WITH_AUTHOR},
	{flags.Keep, "at grade movement: the moved grades stand, and each moved axis is locked at the grade it keeps", 0},
	{flags.Restore, "at grade movement: the tool restores each moved axis to the grade the movement started from, and locks it there", 0},
	{flags.Remand, "send an open gap back for one more exchange on --direction; refused at grade movement and past the remand limit", 0},
}

// docketRuleSays is what the docket ruling's page teaches.
const docketRuleSays = "A DOCKETING PUTS TWO STATEMENTS BEFORE YOU, EACH STATED BY ITS PARTY, AND YOU CHOOSE BETWEEN THEM. Name the docketing with --id (your work list names it, with its cause and basis), and answer with exactly one of its pair — `--for-raiser | --for-author`; `--keep | --restore` at grade movement — or `--remand`. " +
	"THE TWO PARTIES are the gap's raiser, the lens that minted it, and the author of what it is about: blue, or, on a gap about a lens's gap, the lens that minted that one. Each states what it holds in the closing it owes on the docketing: the raiser its text — the span of the report it quotes, ending at the gap's marker (on a gap about a section, within its heading or its opening block), and what it becomes, or the retire of the anchor the gap is about, or, on a gap about a gap, that gap's wording, its grades, or both — and the author its closing word. A held proposal is its filer's statement; the gap's grades are the other side's against a regrade proposal; at grade movement the moved grades stand against the recorded ones. " +
	"THE TOOL APPLIES THE STATEMENT OF THE SIDE YOU NAME, in your ruling's transaction, and writes no word, grade or text of yours: the raiser's text as blue's `edit --accept` applies a prescription, or its wording and grades as your amend and regrade of the gap it is about — each part that gap does not already carry — and the gap closes `repaired`; the author's word, or `not_a_defect` where its closing states none — what the gap is about stands as it is; a proposal as filed — a close with its word, a regrade at its grades; the restored grades on --restore. " +
	"A SIDE WINS ONLY BY WHAT IT STATED: siding with the raiser where its closing states no text — none filed, `--no-text`, or a gap about an inquiry, the question or a part of it, or a section assembly composes — is refused naming what is missing, and you answer for the other side or remand." +
	"\n\nA PARTY MAY CONCEDE BEFORE YOU RULE: the raiser by closing the gap or taking the proposal the docketing holds, the author by taking the raiser's statement — at grade movement, the raiser's close alone. The concession ends the docketing with no ruling: it is off your work list, you owe it nothing, and a ruling of it is refused. Your ruling for the raiser of a gap about a gap ends what stands on the gap it is about the same way, whatever it writes there — an amend, a regrade, or nothing where that gap already carries the statement — but a docketing at grade movement; the author's own taking of that raiser's statement ends it the same way, whatever it writes." +
	"\n\nYOU RULE THE DOCKET ONE DOCKETING AT A TIME, IN THE ORDER IT WAS WRITTEN, ACROSS THE WHOLE RUN: a ruling of any but the docket's first is refused naming the first, and each ruling stands on the one before — a statement an earlier ruling's applied text broke is refused naming that ruling, and you answer for the other side or remand. " +
	"THE RAISER'S STATEMENT IS APPLIED ONLY WHERE A LENS SITS AFTER YOUR RULING TO AUDIT IT, and a remand is open only where both of the gap's parties sit after it: in the epoch that holds blue out, the final one, the terminal sitting and the assembly, an answer that would apply the raiser's statement, and a remand, are refused naming why. " +
	"Every answer but one on a grade closes the gap; a ruling on a grade locks each axis it decided at the grade it leaves, and its minter may not move it back." +
	"\n\nA REMAND SENDS AN OPEN GAP BACK for one more exchange between its raiser and its author, on --direction, whether or not the gap is material, and a PASS is refused until that exchange has been had: the exchange begins only when the author records an act on the gap, and the author's sitting cannot end until it has; the dispatch readies the raiser on the gap once the author has acted, to audit the answer. " +
	"A REMAND PAST THE LIMIT IS REFUSED — " + record.RemandLimitRule + ". So a gap you remanded at impasse, back before you at impasse, takes a side of its pair. A gap's grade movement takes no remand: the question is grades already on the record."

// newDocketRule is the bench's `motion docket rule`.
func newDocketRule(ruleFlags []string) *cobra.Command {
	c := &cobra.Command{
		Use:   "rule",
		Short: "answer a docketing (the bench seat's): side with one party of its pair, keep or restore the moved grades, or remand — the tool applies the side's statement",
		Long: "answer a docketing — this verb is the bench seat's, and it appears only on that surface.\n\n" +
			"EVERY SUBJECT AND ITS GAVEL: " + GavelRoll() + ". The bench's three each convene a sitting of their own: a petition as soon as nothing is running, in the turn it was filed; a position the same way, after the chair sitting that withheld the PASS; a docketing once the parties' closings on it are filed or no longer awaited.\n\n" +
			docketRuleSays + "\n\n" + record.GradeMovementRule + ".",
		RunE: seat.HandlerRunE(func(s seat.Context, cmd *cobra.Command) (seat.Result, error) {
			run, err := s.Run()
			if err != nil {
				return nil, err
			}
			id := seat.Str(cmd, flags.ID)
			p, found, err := record.PositionsOf(run, id)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, feov.Errorf(feov.NotFound, "no docketing %s is on the record: name a docketing your work list names. Nothing was recorded", id)
			}
			opinion, err := prose(cmd, "an unreasoned ruling is the decoration the filer cannot contest, and contesting it is the whole reason a ruling is not a command")
			if err != nil {
				return nil, err
			}
			dr := &recordpb.DocketRuling{
				DocketingId: proto.String(id),
				// AN OMITTED FLAG STAYS ABSENT, so the write refuses omission with the schema's own `why`
				// rather than receiving it as the same "" a passed blank is (#1234).
				Principle:  seat.OptStr(cmd, flags.Principle),
				Tension:    seat.OptStr(cmd, flags.Tension),
				ReviewFlag: seat.OptStr(cmd, flags.ReviewFlag),
				Settled:    seat.OptStr(cmd, flags.Settled),
				Direction:  seat.OptStr(cmd, flags.Direction),
			}
			if seat.Given(cmd, flags.ReopensOn) {
				// GIVEN EMPTY IS NOT ABSENT: an empty --reopens-on read as no flag let --final stand alone
				// over a value the seat typed.
				r := seat.Str(cmd, flags.ReopensOn)
				if strings.TrimSpace(r) == "" {
					return nil, feov.Errorf(feov.Validation, "--reopens-on is empty: state the evidence or condition that would reopen the gap, or pass --final instead to say nothing would")
				}
				dr.ReopensOn = proto.String(r)
			}
			if fin, _ := cmd.Flags().GetBool(flags.Final); fin {
				dr.Final = proto.Bool(true)
			}
			answer, err := docketAnswer(cmd, p)
			if err != nil {
				return nil, err
			}
			switch answer {
			case flags.Remand:
				dr.Disposition = recordpb.Disposition_DISPOSITION_REMANDED.Enum()
			case flags.Keep:
				dr.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum()
			case flags.Restore:
				dr.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_RESTORED.Enum()
			default:
				side := sideOf(answer)
				dr.SidedWith = side.Enum()
				dr.Disposition = p.AnswerWord(side)
			}
			body := &recordpb.MotionRule{Opinion: proto.String(opinion), Ruling: &recordpb.MotionRule_Docket{Docket: dr}}
			if p.MotionID != "" {
				body.MotionId = proto.String(p.MotionID)
			}
			if err := applyAnswer(s, run, p, answer, body, opinion); err != nil {
				return nil, err
			}
			return ruled{ID: p.MotionID, Docketing: id, Ruling: record.RulingWord(body)}, nil
		}),
	}
	seat.Returns(c, ruled{})
	seat.Prose(c)
	c.Flags().Var(flags.DocketingID(), flags.ID, "the docketing you answer — your work list names it")
	seat.Require(c, flags.ID)
	for _, a := range docketAnswers {
		c.Flags().Bool(a.flag, false, a.help)
	}
	for _, f := range ruleFlags {
		switch f {
		case flags.Final:
			c.Flags().Bool(f, false, ruleFlagHelp[f])
		default:
			flags.Text(c, f, ruleFlagHelp[f])
		}
	}
	// The bench's opinion: validate refuses a bench ruling without any of the four.
	seat.SaysRequired(c, flags.Principle, flags.Tension, flags.ReviewFlag, flags.Settled)
	seat.Records(c, "motion_rule")
	seat.FillsArm(c, "docket")
	return c
}

// sideOf is the side an answer flag names, 0 for a grade answer or a remand.
func sideOf(flag string) recordpb.SidedWith {
	for _, a := range docketAnswers {
		if a.flag == flag {
			return a.side
		}
	}
	return 0
}

// docketAnswer is the one answer flag passed, refused where it is none, more than one, or outside the
// docketing's pair — naming the pair, so the bench is told what it may answer.
func docketAnswer(cmd *cobra.Command, p record.Positions) (string, error) {
	var given []string
	for _, a := range docketAnswers {
		if on, _ := cmd.Flags().GetBool(a.flag); on {
			given = append(given, a.flag)
		}
	}
	pair := p.PairWords()
	if len(given) != 1 {
		return "", feov.Errorf(feov.Validation, "docketing %s is answered with exactly one of its pair, %s, or --remand; this passes %d. Nothing was recorded", p.ID, pair, len(given))
	}
	answer := given[0]
	if answer != flags.Remand && !strings.Contains(" "+pair+" ", " --"+answer+" ") {
		return "", feov.Errorf(feov.Validation, "docketing %s is answered with one of its pair, %s, or --remand; --%s is no answer to it. Nothing was recorded", p.ID, pair, answer)
	}
	return answer, nil
}

// applyAnswer writes the ruling with the statement its answer applies, in one transaction: the
// raiser's text as the bench's edit or retire before the ruling; a held regrade, or the
// restoring regrade, as the bench's regrade before it; the
// ruling alone for every other answer. A side that stated nothing writes the ruling alone, which the
// record refuses naming what is missing.
func applyAnswer(s seat.Context, run record.Run, p record.Positions, answer string, body *recordpb.MotionRule, opinion string) error {
	side := sideOf(answer)
	ruling := record.Act{Body: body}
	switch {
	case answer == flags.Restore && p.Restoring != nil:
		r := proto.Clone(p.Restoring).(*recordpb.Regrade)
		r.Basis = proto.String(opinion)
		_, err := record.AppendActs(s.Identity(), record.Act{Body: r}, ruling)
		return err
	case side != 0 && side == p.TextSide && p.Stated(side):
		return applyText(s, run, p, ruling, opinion)
	case side != 0 && side == p.HeldSide():
		if rg, ok := p.Act.(*recordpb.Regrade); ok {
			_, err := record.AppendActs(s.Identity(), record.Act{Body: rg}, ruling)
			return err
		}
	}
	_, err := record.AppendActs(s.Identity(), ruling)
	return err
}

// applyText writes the text the raiser's closing states as the bench's act, then the ruling:
// the anchor's retire where the closing states one, else the edit blue's `edit --accept` makes of its
// pair, planned on the report the write lands on. No other statement holds it: the bench rules the
// docket's first, and a later docketing's statement this text breaks is checked again at that
// docketing's own ruling, where a pair that no longer plans is refused naming the ruling that broke it
// (record.Landing.RaiserRulingSince).
func applyText(s seat.Context, run record.Run, p record.Positions, ruling record.Act, opinion string) error {
	if p.AboutKind == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP) {
		return applyGapStatement(s, run, p, ruling, opinion)
	}
	if p.Road.GetRetire() {
		// THE RAISER'S TEXT ALREADY STANDS: the anchor its road retires is out of the report — retired, or cut
		// with its sentence — which matches it, and the freeze admits it (blue.roadPlans), so the answer
		// for the raiser writes its ruling alone.
		if _, removed, err := record.AnchorRemovedAt(run, p.AboutRef); err != nil || removed {
			if err != nil {
				return err
			}
			_, err := record.AppendActs(s.Identity(), ruling)
			return err
		}
		rt := &recordpb.Retire{Reason: proto.String(opinion), Answers: proto.String(p.GapID)}
		_, err := record.AppendActs(s.Identity(), record.Act{Body: rt, Guards: []record.Guard{record.Check(blue.RetireAnchor(rt, p.AboutRef))}}, ruling)
		return err
	}
	// THE RAISER'S TEXT ALREADY STANDS: the report holds the pair's replacement at the gap's place, as an edit
	// of blue's that matched it left it, so the answer for the raiser writes its ruling alone.
	if done, err := record.RaiserTextApplied(run, p.GapID, p.Road.GetLocation(), p.Road.GetFixNew()); err != nil {
		return err
	} else if done {
		_, err := record.AppendActs(s.Identity(), ruling)
		return err
	}
	ed := &recordpb.BlueEdit{Answers: proto.String(p.GapID), Text: proto.String(opinion)}
	plan := record.Check(func(l *record.Landing) error {
		err := blue.AcceptPair(l, ed, p.GapID, p.Road.GetLocation(), p.Road.GetFixNew())
		if err == nil {
			return nil
		}
		broke, rerr := l.RaiserRulingSince(p.ID)
		if rerr != nil || broke == "" {
			return err
		}
		return feov.Wrap(feov.Conflict, err,
			"the raiser's text on %s no longer applies to the report: docketing %s, ruled before this one for its raiser, applied text over the span it quotes. The bench rules the docket in order and each ruling stands on the one before, so a statement an earlier ruling broke cannot win: answer for the author, or remand where both parties sit after. Nothing was recorded",
			p.GapID, broke)
	})
	_, err := record.AppendActs(s.Identity(), record.Act{Body: ed, Guards: []record.Guard{plan}}, ruling)
	return err
}

// applyGapStatement writes the raiser's statement on a gap about a gap G′ as the bench's acts, then the
// ruling (§III.B0's last row): its amend of G′'s wording where the statement names one G′ does not
// carry, and its regrade of G′'s grades where it names grades G′ does not carry, each answering the
// docketed gap. G′ keeps its id and its minter; the ruling ends what stands on G′ unruled whatever acts
// it writes (record.concessions' applied arm). A part G′ already carries — its author took it, or the statement restates what G′
// holds — is written by no act, and where G′ carries the whole statement the answer writes its ruling
// alone.
func applyGapStatement(s seat.Context, run record.Run, p record.Positions, ruling record.Act, opinion string) error {
	wording, grades, err := record.GapCarriesParts(run, p.AboutRef, p.Road)
	if err != nil {
		return err
	}
	var acts []record.Act
	r := p.Road
	if !wording && (r.Problem != nil || r.RequiredFix != nil || r.AcceptanceCheck != nil) {
		acts = append(acts, record.Act{Body: &recordpb.Amend{GapId: proto.String(p.AboutRef), Problem: r.Problem, RequiredFix: r.RequiredFix,
			AcceptanceCheck: r.AcceptanceCheck, Basis: proto.String(opinion), Answers: proto.String(p.GapID)}})
	}
	if !grades && (r.Severity != nil || r.Likelihood != nil || r.Impact != nil || r.ComplexityCost != nil) {
		acts = append(acts, record.Act{Body: &recordpb.Regrade{GapId: proto.String(p.AboutRef), Severity: r.Severity, Likelihood: r.Likelihood,
			Impact: r.Impact, ComplexityCost: r.ComplexityCost, Basis: proto.String(opinion), Answers: proto.String(p.GapID)}})
	}
	_, err = record.AppendActs(s.Identity(), append(acts, ruling)...)
	return err
}
