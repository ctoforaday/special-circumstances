package lens

import (
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// question check: the logic lens's judgement that a question part's latest coverage stands as the
// report's account of that part of the question (ruled by gblock 2026-11-11, E). A positive judgement
// only, as `inquiry check` is, and with its own reason as that is: which text of the report answers
// the part, and how it meets the part's own test where the part states one. A part whose coverage the
// lens finds misstated gets a gap of class coverage_misstated about it, and a part of the question no
// part covers gets one about the question.
// The record refuses the check of a part with no coverage, a wanting part, one whose coverage or gap
// landed after the seat's sitting opened, one already checked, one that states no reason, and any
// seat but the owner's (record/questionpart.go).
func newQuestion() *cobra.Command {
	c := &cobra.Command{
		Use:          "question",
		Short:        "judge a question part's coverage — `check` records that it stands as the report's account of that part of the question",
		SilenceUsage: true,
	}
	c.AddCommand(newQuestionCheck())
	return c
}

func newQuestionCheck() *cobra.Command {
	c := seat.ProseKeyed(seat.Records(seat.NewKeyed("check", "question-check", questionCheckResult{}, func(s seat.Context, cmd *cobra.Command) (seat.Result, error) {
		run, err := s.Run()
		if err != nil {
			return nil, err
		}
		id := seat.Str(cmd, flags.ID)
		why, err := seat.Reason(cmd)
		if err != nil {
			return nil, err
		}
		// A RETRY OF THE CHECK THAT STANDS records nothing and says so: the same seat, the same
		// part, the same reason. A different reason while a check stands is refused by the write.
		standing, err := record.StandingQuestionPartCheck(run, id)
		if err != nil {
			return nil, err
		}
		if standing != nil && standing.CheckedBy == s.SeatID && standing.Check == strings.TrimRight(why, "\n") {
			return questionCheckResult{ID: id, Repeated: true}, nil
		}
		if _, err := record.Append(s.Identity(), &recordpb.QuestionPartCheck{PartId: proto.String(id), Reason: proto.String(why)}); err != nil {
			return nil, err
		}
		return questionCheckResult{ID: id}, nil
	}), "question_part_check"), "question-check")
	c.Flags().Var(flags.QuestionPartID().WithCheck(record.QuestionPartExists), flags.ID, "the question part you judge — its `S-` id, which `show question` lists with its text, its coverage and the reason for it")
	seat.Require(c, flags.ID)
	// The write refuses a check that says nothing, in its words for what the reason is for.
	return seat.SaysRequired(c, flags.Reason)
}

type questionCheckResult struct {
	ID string `json:"part_id"`
	// Repeated says this call recorded NOTHING: the same check already stands on the part.
	Repeated bool `json:"repeated,omitempty"`
}

func (r questionCheckResult) Human() string {
	if r.Repeated {
		return seat.Repeated("the check of question part " + r.ID)
	}
	return "question part " + r.ID + " checked"
}
