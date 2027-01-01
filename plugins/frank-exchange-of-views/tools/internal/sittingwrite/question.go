package sittingwrite

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// EVERY SEAT IS HANDED THE QUESTION ITS RUN WAS ASKED, from the one copy setup stored
// (record.AskedQuestion), and no seat is told to fetch it. It is a delivery of its own, apart from the
// seat's work: at dispatch the SubagentStart hook's second entry hands it (WriteQuestion), because each
// hook on that event has the harness's cap to itself; under Antigravity, where no hook fires at
// dispatch, the open call prints it ahead of the work; and a seat its dispatch handed none — a resumed
// run fires no SubagentStart (#1111), and a hook can fail — is handed it after its first tool call
// (WriteNext), its work starting on the call after.
//
// ONE MARK AN AGENT says it was handed (hookgate.QuestionMark). A text that never reached the seat
// leaves none, so the next call hands it.

// Question is the phase that hands a dispatched seat the question, for the SubagentStart hook's second
// entry (WriteQuestion). It opens no sitting.
const Question Phase = "question"

// stagedLines is the most lines a delivery's list of staged files takes; the `question` view lists all.
const stagedLines = 20

const (
	questionArrived = "THE QUESTION THIS RUN WAS ASKED, in the operator's words, whole and unchanged. It is what the report answers."

	// questionCut takes the place of questionArrived where the question is longer than a delivery holds.
	questionCut = "THE QUESTION THIS RUN WAS ASKED, in the operator's words, unchanged but cut to fit: what follows is " +
		"its start, and `question_characters_omitted` is how many characters of its end are left out. Your `question` view holds it whole."

	stagedArrived = "FILES STAGED FOR THIS RUN, under %s:"

	questionUnreadable = "THE QUESTION THIS RUN WAS ASKED COULD NOT BE READ, and that is NOT the same as there being " +
		"none: nothing was determined. What follows is the reason, and no part of the question."
)

// questionCuts says, in fields, what a question delivery leaves out.
type questionCuts struct {
	Question int `json:"question_characters_omitted,omitempty"`
	Staged   int `json:"staged_files_omitted,omitempty"`
}

// QuestionDelivery is the question run was asked as every seat of it is handed it, on either engine: the
// operator's words, then the files staged beside them, within DeliveryBudget. THE LIST GIVES WAY FIRST,
// so it never costs a character of a question that fits; a question over the budget alone is cut at its
// end, and each cut is counted in a field. A question that cannot be read is the reason, never a blank.
func QuestionDelivery(run record.Run) string {
	question, err := record.AskedQuestion(run)
	if err != nil {
		return questionUnreadable + "\n\n" + err.Error() + "\n"
	}
	staged, err := record.StagedInputs(run)
	var lines []string
	for _, s := range staged {
		lines = append(lines, "- "+s.String())
	}
	if err != nil {
		lines = []string{"- (not listed: " + err.Error() + ")"}
	}
	return fittedQuestion(question, filepath.Join(run.Dir(), record.InputsDir)+string(filepath.Separator), lines)
}

// fittedQuestion renders the question and the staged files' lines within DeliveryBudget, measured in
// bytes as every delivery is (fitted).
func fittedQuestion(question, dir string, lines []string) string {
	shown := min(len(lines), stagedLines)
	for ; shown >= 0; shown-- {
		if text := renderQuestion(question, dir, lines[:shown], questionCuts{Staged: len(lines) - shown}); len(text) <= DeliveryBudget {
			return text
		}
	}
	// THE QUESTION ALONE IS OVER THE BUDGET: its end is cut by what the text is over, at a character's
	// start, until it fits.
	total := utf8.RuneCountInString(question)
	for keep := min(len(question), DeliveryBudget); ; {
		for keep > 0 && keep < len(question) && !utf8.RuneStart(question[keep]) {
			keep--
		}
		head := question[:keep]
		text := renderQuestion(head, dir, nil, questionCuts{Question: total - utf8.RuneCountInString(head), Staged: len(lines)})
		if len(text) <= DeliveryBudget || keep == 0 {
			return text
		}
		keep = max(0, keep-(len(text)-DeliveryBudget))
	}
}

// renderQuestion is one question delivery: its preamble, its cuts where it has any, the question byte
// for byte, and the staged files.
func renderQuestion(question, dir string, staged []string, cuts questionCuts) string {
	var b strings.Builder
	if cuts.Question > 0 {
		b.WriteString(questionCut)
	} else {
		b.WriteString(questionArrived)
	}
	if cuts != (questionCuts{}) {
		if j, err := json.Marshal(cuts); err == nil {
			b.WriteString("\n\n" + string(j))
		}
	}
	b.WriteString("\n\n" + question + "\n")
	if len(staged) > 0 {
		b.WriteString("\n" + fmt.Sprintf(stagedArrived, dir) + "\n\n" + strings.Join(staged, "\n") + "\n")
	}
	return b.String()
}

// WriteQuestion prints the question a dispatched seat is handed, and marks it handed to agentID — for a
// seat of the run and for nothing else (seatOfRun).
//
// PRINTED FIRST AND MARKED SECOND, so a text that did not go out is never marked; an error here means
// the seat holds no mark, and its next call hands the question. The hook that passes the text on takes
// the mark back if the seat did not get it.
func WriteQuestion(runDir, agentID, agentType string, out io.Writer) error {
	if err := deliveryAgent(agentID); err != nil {
		return err
	}
	run, err := record.NewRun(runDir)
	if err != nil {
		return err
	}
	if seated, err := seatOfRun(run, agentID, agentType); err != nil || !seated {
		return err
	}
	if _, err := io.WriteString(out, QuestionDelivery(run)); err != nil {
		return err
	}
	if _, err := markQuestion(runDir, agentID); err != nil {
		return fmt.Errorf("the question was printed for %s and could not be marked handed: %w", agentID, err)
	}
	return nil
}

// seatOfRun is whether the agent is one the run's question is handed to: its configuration seats a seat
// of the roster, lanes included, or the record binds the agent to one. AN AGENT OF THE LEAD'S SESSION IS
// NOT ENOUGH: the operator goes on working there, and an agent of another configuration is none of the
// run's. The configuration is asked first, so a dispatch opens no record.
func seatOfRun(run record.Run, agentID, agentType string) (bool, error) {
	if record.SeatsAgentType(agentType) {
		return true, nil
	}
	_, bound, err := record.SeatOfAgent(run, agentID)
	return bound, err
}

// markQuestion marks agentID as handed the question, reporting false where it already was.
func markQuestion(runDir, agentID string) (bool, error) {
	path := hookgate.QuestionMark(runDir, agentID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := f.Close(); err != nil {
		hookgate.TakeBackQuestion(runDir, agentID)
		return false, err
	}
	return true, nil
}

// WriteNext prints, as a hookgate.NextAnswer, what a seat is handed after any call of its: the question,
// alone, where the seat holds no mark that it was handed it, and otherwise its work (WriteNextItem). So
// the question and the work never share one delivery's cap.
//
// THE MARK COMES FIRST HERE, created exclusively, so of two calls returning together one hands the
// question and the other goes on to the work; a write that then fails takes it back. A question that
// cannot be read is said and marked like one that can, so it holds the work for one call and no more.
// Where the mark cannot be created the call hands the work and not the question, and the answer carries
// the fault for the operator: with no mark the next call looks like this one, and a question handed here
// would be handed on every call.
func WriteNext(runDir, agentID, agentType, engine string, out io.Writer) error {
	if err := deliveryAgent(agentID); err != nil {
		return err
	}
	var answer hookgate.NextAnswer
	// A run that does not open, or a record that cannot say whose the agent is, is said by the work's
	// own delivery below, as it is for every call.
	if run, err := record.NewRun(runDir); err == nil {
		if seated, err := seatOfRun(run, agentID, agentType); err == nil && seated {
			marked, err := markQuestion(runDir, agentID)
			if err != nil {
				answer.QuestionFault = err.Error()
			}
			if marked {
				answer.Text, answer.Question = QuestionDelivery(run), true
				if err := json.NewEncoder(out).Encode(answer); err != nil {
					hookgate.TakeBackQuestion(runDir, agentID)
					return err
				}
				return nil
			}
		}
	}
	var text strings.Builder
	if err := WriteNextItem(runDir, agentID, agentType, engine, &text); err != nil {
		if answer.QuestionFault != "" {
			return fmt.Errorf("%w (and the question could not be marked handed: %s)", err, answer.QuestionFault)
		}
		return err
	}
	answer.Text = text.String()
	return json.NewEncoder(out).Encode(answer)
}
