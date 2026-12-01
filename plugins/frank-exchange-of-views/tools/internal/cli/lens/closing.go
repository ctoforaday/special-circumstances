package lens

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/blue"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/enumhelp"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE RAISER BRINGS THE TEXT (#1695 §III.B14, L37, L49). Its closing on a gap docketed at impasse, or
// for a close proposed on it, states the text it holds the gap's sentence should carry — one
// road: the span of the report as it stands, ending at the gap's marker, with what it becomes; or, on a
// gap about a citation or a computation, that anchor's retire — or --no-text where every road it can
// state is refused. The pair is planned as blue's `edit --accept` applies it (blue.PlanAccept), on the
// report the closing lands on, so a pair the accept would refuse is refused here and nothing is
// recorded; a for-raiser ruling applies it as the bench's edit. Which questions take text is the write's
// to say (record's requireClosingStatement).

// ON A GAP ABOUT A GAP (§III.B0's last row) the raiser's statement is that gap's wording, its grades,
// or both — what the bench's ruling for the raiser applies as its amend and regrade of the gap — and
// a lens that is the gap's author, that gap's minter, states its closing word with --as, as blue does.

// closingRed is a lens's closing on a docketed gap: the raiser's statement, or, where the lens is the
// gap's author, its word.
func closingRed() *cobra.Command {
	var severity, likelihood, impact, cx flags.GradeValue
	return seat.Closing("closing-red", func(c *cobra.Command) {
		flags.Text(c, flags.Problem, "on a gap about a gap: the problem that gap should state, in the mint's sense — applied as the bench's amend of it when the bench sides with you")
		flags.Text(c, flags.RequiredFix, "on a gap about a gap: the required fix that gap should state, in the mint's sense")
		flags.Text(c, flags.AcceptanceCheck, "on a gap about a gap: the acceptance check that gap should state, in the mint's sense")
		c.Flags().Var(&severity, flags.Severity, "on a gap about a gap: the severity that gap should carry — applied as the bench's regrade of it when the bench sides with you")
		c.Flags().Var(&likelihood, flags.Likelihood, "on a gap about a gap: the likelihood that gap should carry")
		c.Flags().Var(&impact, flags.Impact, "on a gap about a gap: the impact that gap should carry")
		c.Flags().Var(&cx, flags.Complexity, "on a gap about a gap: the complexity cost that gap should carry")
		enumhelp.Flag(c, flags.As, record.MustEnum("closing", "closure_class"),
			"where you are the gap's author — another lens's gap about your gap — at impasse: the closing word a ruling for you writes; omit it and that ruling writes not_a_defect, your gap standing as it is")
		flags.Text(c, flags.Quote, "your text, the span: the words of the report as it stands, ending at the gap's marker — the span a for-raiser ruling replaces. With --new")
		flags.Text(c, flags.New, "your text, what the span becomes — applied verbatim, as blue applies a prescription it accepts, when the bench sides with the raiser. With --quote")
		c.Flags().Bool(flags.Retire, false, "your text, on a gap about a citation or a computation: that anchor's retire, its sentence kept word for word, applied when the bench sides with the raiser")
		c.Flags().Bool(flags.NoText, false, "you state no text on this docketing, where every road you can state is refused — blue's accept of a prescription refuses every pair (an anchor stands inside the span), or no retire of the anchor lands. The bench then sides with the author or remands")
	}, func(s seat.Context, cmd *cobra.Command, body *recordpb.Closing) ([]record.Guard, error) {
		gapID := body.GetGapId()
		if seat.Given(cmd, flags.Quote) {
			body.Location = proto.String(seat.Str(cmd, flags.Quote))
		}
		if seat.Given(cmd, flags.New) {
			body.FixNew = proto.String(seat.Str(cmd, flags.New))
		}
		if on, _ := cmd.Flags().GetBool(flags.Retire); on {
			body.Retire = proto.Bool(true)
		}
		if on, _ := cmd.Flags().GetBool(flags.NoText); on {
			body.NoText = proto.Bool(true)
		}
		for _, f := range []struct {
			flag string
			to   **string
		}{{flags.Problem, &body.Problem}, {flags.RequiredFix, &body.RequiredFix}, {flags.AcceptanceCheck, &body.AcceptanceCheck}} {
			if seat.Given(cmd, f.flag) {
				*f.to = proto.String(seat.Str(cmd, f.flag))
			}
		}
		body.Severity, body.Likelihood = seat.GradeOrNil(&severity), seat.GradeOrNil(&likelihood)
		body.Impact, body.ComplexityCost = seat.GradeOrNil(&impact), seat.GradeOrNil(&cx)
		if w := seat.Str(cmd, flags.As); w != "" {
			d, ok := record.DispositionOf(w)
			if !ok {
				return nil, feov.Errorf(feov.Validation, "--as %q is not a closing word", w)
			}
			body.ClosureClass = &d
		}
		// THE ROAD IS PLANNED ON THE REPORT THE CLOSING LANDS ON, as the for-raiser ruling will plan it.
		var guards []record.Guard
		switch {
		case body.Location != nil && body.FixNew != nil:
			loc, fix := body.GetLocation(), body.GetFixNew()
			guards = append(guards, record.Check(func(l *record.Landing) error {
				// A GAP ABOUT A GAP STATES NO TEXT: the write refuses the pair in its own words.
				if onGap, err := l.AboutGap(gapID); err != nil || onGap {
					return err
				}
				report, err := l.Report()
				if err != nil {
					return err
				}
				// A SECTION GAP'S PAIR IS PLANNED WITHIN ITS SECTION, which the heading holding its marker
				// bounds (blue.PlanAccept): with no heading holding it, no pair over the section can be.
				heading, section, err := l.AboutSection(gapID)
				if err != nil {
					return err
				}
				where := "the span ending at " + gapID + "'s marker"
				if section {
					if _, ok := anchortext.HeadingHolding(report, gapID); !ok {
						return feov.Errorf(feov.Validation, "gap %s is about the section %q, and no heading of the report holds its marker, so no pair within that section can be planned: file --no-text. Nothing was recorded", gapID, heading)
					}
					where = "the section's heading, or its opening block"
				}
				ed := &recordpb.BlueEdit{Answers: proto.String(gapID)}
				no := func(why string) error {
					return feov.Errorf(feov.Validation,
						"--quote and --new are no pair blue's `edit --accept` applies to the report as it stands: %s. Quote %s, word for word, and what it becomes; where an anchor stands inside every span you can quote, no pair can be stated — file --no-text. What blue may do in its own edits is not your road: you state another pair, or --no-text. Nothing was recorded", why, where)
				}
				// THE PLANNER NAMES BLUE'S ROADS, a cut and a retire, which no lens has: the closing says
				// the same fact, the anchor and its sentence, as the mint does (verifiedFix).
				var dropped *bluedoc.ErrAnchorDropped
				a, err := blue.PlanAccept(report, gapID, loc, fix)
				switch {
				case errors.As(err, &dropped):
					return no(fmt.Sprintf("the span carries %s %s %s, and --new neither carries it nor keeps that sentence word for word", anchor.Kind(dropped.ID), anchor.Token(dropped.ID), dropped.On()))
				case err != nil:
					return no(err.Error())
				}
				if bared := blue.BaredAnchors(report, a.Planned); len(bared) > 0 {
					return no(fmt.Sprintf("--new leaves %s bare, with no words before it in its sentence", strings.Join(bared, ", ")))
				}
				if err := blue.AcceptPair(l, ed, gapID, loc, fix); err != nil {
					return no(err.Error())
				}
				// THE STATEMENT IS CHECKED AS ITS APPLICATION WOULD BE (§III.B2): the answer for the raiser, and
				// blue's accept, write the pair as an edit answering the gap, which must change its subject.
				err = l.ClosingPairRefusal(ed)
				var unchanged *record.UnchangedSubjectError
				if errors.As(err, &unchanged) {
					return feov.Errorf(feov.Validation,
						"--quote and --new are an edit that changes nothing %s is about, and the answer for you and blue's `edit --accept` apply them as an edit answering it. Quote %s and state what it becomes. Nothing was recorded", gapID, where)
				}
				return err
			}))
		case body.GetRetire():
			guards = append(guards, record.Check(func(l *record.Landing) error {
				ref, err := l.AboutAnchor(gapID)
				if err != nil || ref == "" {
					return err // a gap about no anchor: the write refuses --retire in its own words
				}
				return blue.RetireAnchor(&recordpb.Retire{}, ref)(l)
			}))
		}
		return guards, nil
	})
}
