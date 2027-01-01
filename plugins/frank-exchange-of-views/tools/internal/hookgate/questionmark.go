package hookgate

import (
	"os"
	"path/filepath"
)

// DeliveryDir holds, under the run directory, what each seat was handed: a file per seat sitting for
// its work (sittingwrite.WriteNextItem), and each agent's question mark (QuestionMark).
const DeliveryDir = ".work-delivery"

// QuestionMark is the file whose presence says agentID was handed the question its run was asked. It is
// a file of its own beside the agent's work deliveries, so setting it races none of them, and it is
// created exclusively, so of two calls returning together one hands the question.
//
// IT IS NAMED HERE BECAUSE BOTH HALVES OF A DELIVERY TOUCH IT: the writer sets it, and the hook takes it
// back (TakeBackQuestion) when what the writer printed did not reach the seat.
func QuestionMark(runDir, agentID string) string {
	return filepath.Join(runDir, DeliveryDir, agentID+".question")
}

// TakeBackQuestion removes agentID's question mark, so its next call hands the question: a text that
// did not reach the seat is never marked as handed.
func TakeBackQuestion(runDir, agentID string) { _ = os.Remove(QuestionMark(runDir, agentID)) }

// NextAnswer is what the writer tells the PostToolUse hook about what a seat is handed after a call.
type NextAnswer struct {
	// Text is what the seat is handed, "" where nothing it was handed has changed.
	Text string `json:"text"`
	// Question marks Text as the question the run was asked, or the reason it could not be read, handed
	// on this call because the seat's dispatch handed it none.
	Question bool `json:"question,omitempty"`
	// QuestionFault is why the question could not be handed on this call, which hands the work instead.
	// It is the operator's, and is in no text a seat reads.
	QuestionFault string `json:"question_fault,omitempty"`
}
