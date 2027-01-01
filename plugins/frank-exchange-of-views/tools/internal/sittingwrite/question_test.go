package sittingwrite

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
)

// typedQuestion holds what a shell, a template or a Markdown page would each rewrite.
const typedQuestion = "Is `rm -rf $HOME` ever safe?\n\n## Not a heading of ours\n\"Quoted\", <tagged>, 100% \\ and \u2014 so\n  indented"

// asked stores question as setup does, in dir's settings.
func asked(t *testing.T, dir, question string) {
	t.Helper()
	b, err := json.Marshal(record.RunConfig{Topic: question})
	if err != nil {
		t.Fatal(err)
	}
	settings(t, dir, string(b))
}

func settings(t *testing.T, dir, body string) {
	t.Helper()
	staged(t, dir, record.RunConfigName, body)
}

func staged(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, record.InputsDir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// atDispatch is what the hook's question entry hands agent.
func atDispatch(t *testing.T, dir, agent, agentType string) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteQuestion(dir, agent, agentType, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// afterCall is what agent is handed after a call of its.
func afterCall(t *testing.T, dir, agent, agentType, engine string) hookgate.NextAnswer {
	t.Helper()
	var out bytes.Buffer
	if err := WriteNext(dir, agent, agentType, engine, &out); err != nil {
		t.Fatal(err)
	}
	var a hookgate.NextAnswer
	if err := json.Unmarshal(out.Bytes(), &a); err != nil {
		t.Fatalf("the writer printed %q: %v", out.String(), err)
	}
	return a
}

func marked(dir, agent string) bool {
	_, err := os.Stat(hookgate.QuestionMark(dir, agent))
	return err == nil
}

// everySeatType is each configuration that sits a seat of a run, lanes included.
func everySeatType(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{seatclass.Lane.AgentType: true}
	types := []string{seatclass.Lane.AgentType}
	for _, s := range seatclass.Seats {
		if s.AgentType != "" && !seen[s.AgentType] {
			seen[s.AgentType] = true
			types = append(types, s.AgentType)
		}
	}
	if len(types) < 5 {
		t.Fatalf("the roster names %v; the test has lost its subject", types)
	}
	return types
}

// EVERY SEAT IS HANDED THE STORED QUESTION, BYTE FOR BYTE AND ONCE, on both engines: at its dispatch by
// the hook's question entry on Claude, and by the open call, ahead of its work, on Antigravity. Neither
// hands it again on the seat's calls, and the open call on Claude leaves it to the other entry.
func TestEverySeatIsHandedTheStoredQuestionOnce(t *testing.T) {
	agy := string(hookcore.EngineAntigravity)
	for _, agentType := range everySeatType(t) {
		t.Run(agentType, func(t *testing.T) {
			dir := reportRun(t)
			asked(t, dir, typedQuestion)

			if work := opened(t, dir, "agent_c", agentType, ""); strings.Contains(work, typedQuestion) || marked(dir, "agent_c") {
				t.Errorf("the open call handed or marked the question on Claude:\n%s", work)
			}
			if got := atDispatch(t, dir, "agent_c", agentType); strings.Count(got, "\n\n"+typedQuestion+"\n") != 1 || !strings.HasPrefix(got, questionArrived) {
				t.Errorf("the dispatch handed:\n%s", got)
			}
			if a := afterCall(t, dir, "agent_c", agentType, "claude"); a.Question || strings.Contains(a.Text, typedQuestion) {
				t.Errorf("handed at its dispatch, the question came again on a call: %+v", a)
			}

			got := opened(t, dir, "agent_a", agentType, agy)
			if strings.Count(got, typedQuestion) != 1 || !strings.HasPrefix(got, questionArrived) {
				t.Errorf("the Antigravity open call handed:\n%s", got)
			}
			if a := afterCall(t, dir, "agent_a", agentType, agy); a.Question {
				t.Errorf("handed at its dispatch, the question came again on a call: %+v", a)
			}
		})
	}
}

// ON ANTIGRAVITY THE QUESTION COMES AHEAD OF THE WORK, in one answer that holds both.
func TestTheAntigravityOpenCallHandsTheQuestionAheadOfTheWork(t *testing.T) {
	dir := reportRun(t)
	asked(t, dir, typedQuestion)
	got := opened(t, dir, "agent_01", dispatchLens, string(hookcore.EngineAntigravity))
	q, w := strings.Index(got, typedQuestion), strings.Index(got, dispatchArrived)
	if q < 0 || w < q {
		t.Errorf("question at %d, work at %d:\n%s", q, w, got)
	}
}

// A SEAT WITH NO DISPATCH DELIVERY — a resumed run's, or one whose hook failed — is handed the question
// alone on its first call and its work on the next: a lens whose queue opens with report text, and a
// lane that has not registered.
func TestASeatHandedNoneIsHandedItOnItsFirstCall(t *testing.T) {
	dir := reportRun(t)
	asked(t, dir, typedQuestion)
	first := afterCall(t, dir, "agent_01", dispatchLens, "claude")
	if !first.Question || !strings.Contains(first.Text, typedQuestion) || strings.Contains(first.Text, "One paragraph.") {
		t.Errorf("the first call handed %+v, want the question alone", first)
	}
	opened(t, dir, "agent_01", dispatchLens, "")
	if second := afterCall(t, dir, "agent_01", dispatchLens, "claude"); second.Question || !strings.Contains(second.Text, "One paragraph.") {
		t.Errorf("the second call handed %+v, want the report text", second)
	}
	lane := seatclass.Lane.AgentType
	if a := afterCall(t, dir, "agent_lane", lane, "claude"); !a.Question || !strings.Contains(a.Text, typedQuestion) {
		t.Errorf("an unregistered lane's first call handed %+v, want the question", a)
	}
	if a := afterCall(t, dir, "agent_lane", lane, "claude"); a.Question {
		t.Errorf("the lane was handed the question again: %+v", a)
	}
}

// OF CALLS RETURNING TOGETHER ONE HANDS THE QUESTION, and the others go on to the work.
func TestCallsReturningTogetherHandTheQuestionOnce(t *testing.T) {
	dir := reportRun(t)
	asked(t, dir, typedQuestion)
	const n = 8
	answers := make([]bytes.Buffer, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			errs[i] = WriteNext(dir, "agent_lane", seatclass.Lane.AgentType, "claude", &answers[i])
		})
	}
	wg.Wait()
	handed := 0
	for i := range answers {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		handed += strings.Count(answers[i].String(), `"question":true`)
	}
	if handed != 1 {
		t.Errorf("%d of %d calls handed the question, want 1", handed, n)
	}
}

// AN AGENT THAT IS NO SEAT OF THE RUN is handed nothing and marked on neither route, though it works in
// the lead's own session; one the record binds to a seat is a seat whatever its configuration.
func TestOnlyASeatOfTheRunIsHandedTheQuestion(t *testing.T) {
	dir := reportRun(t)
	asked(t, dir, typedQuestion)
	for _, agentType := range []string{"Explore", "general-purpose", "frank-exchange-of-views:no-such-seat"} {
		if got := atDispatch(t, dir, "agent_x", agentType); got != "" {
			t.Errorf("a dispatched %s was handed:\n%s", agentType, got)
		}
		if a := afterCall(t, dir, "agent_x", agentType, "claude"); a != (hookgate.NextAnswer{}) {
			t.Errorf("a call of a %s was handed %+v", agentType, a)
		}
		if marked(dir, "agent_x") {
			t.Errorf("a %s was marked", agentType)
		}
	}
	recordtest.Seed(t, dir, recordtest.At(t, "red-chair", "chair:register", &recordpb.Register{AgentId: proto.String("agent_bound")}))
	if a := afterCall(t, dir, "agent_bound", "general-purpose", "claude"); !a.Question {
		t.Errorf("an agent the record binds to a seat was handed %+v, want the question", a)
	}
}

// A RUN WHOSE SETTINGS ANSWER NO QUESTION SAYS SO, with the reason, and never holds the work for more
// than the one call.
func TestAnUnreadableQuestionIsSaidAndTheWorkFollows(t *testing.T) {
	for name, tc := range map[string]struct{ body, reason, work string }{
		"missing":     {"", "is not there", "One paragraph."},
		"malformed":   {`{"topic": `, "run-config.json", "YOUR WORK LIST COULD NOT BE READ"},
		"no question": {`{"topic": "  \n"}`, "holds no question", "One paragraph."},
	} {
		t.Run(name, func(t *testing.T) {
			dir := reportRun(t)
			if tc.body != "" {
				settings(t, dir, tc.body)
			}
			if got := atDispatch(t, dir, "agent_d", dispatchLens); !strings.HasPrefix(got, questionUnreadable) || !strings.Contains(got, tc.reason) {
				t.Errorf("the dispatch handed:\n%s", got)
			}
			first := afterCall(t, dir, "agent_01", dispatchLens, "claude")
			if !first.Question || !strings.HasPrefix(first.Text, questionUnreadable) || !strings.Contains(first.Text, tc.reason) {
				t.Errorf("the first call handed %+v, want the reason", first)
			}
			opened(t, dir, "agent_01", dispatchLens, "")
			if second := afterCall(t, dir, "agent_01", dispatchLens, "claude"); second.Question || !strings.Contains(second.Text, tc.work) {
				t.Errorf("the second call handed %+v, want the work", second)
			}
		})
	}
}

// WHERE THE MARK CANNOT BE MADE the call hands the work, with the fault for the operator, and the
// question is not handed on every call for ever. At dispatch the text is an error, so the hook hands
// none and the next call does.
func TestAnUnmarkableQuestionHandsTheWork(t *testing.T) {
	dir := newRun(t)
	asked(t, dir, typedQuestion)
	if err := os.WriteFile(filepath.Join(dir, hookgate.DeliveryDir), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		a := afterCall(t, dir, "agent_lane", seatclass.Lane.AgentType, "claude")
		if a.Question || a.QuestionFault == "" || strings.Contains(a.Text, typedQuestion) {
			t.Errorf("a call that could not mark the question handed %+v", a)
		}
	}
	if err := WriteQuestion(dir, "agent_lane", seatclass.Lane.AgentType, &bytes.Buffer{}); err == nil {
		t.Error("a dispatch that could not mark the question reported nothing")
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// A TEXT THAT WAS NEVER WRITTEN IS NEVER MARKED, on either route.
func TestAQuestionThatDidNotGoOutIsNotMarked(t *testing.T) {
	dir := newRun(t)
	asked(t, dir, typedQuestion)
	if err := WriteQuestion(dir, "agent_d", dispatchLens, brokenPipe{}); err == nil || marked(dir, "agent_d") {
		t.Errorf("the dispatch: err %v, marked %v", err, marked(dir, "agent_d"))
	}
	if err := WriteNext(dir, "agent_c", dispatchLens, "claude", brokenPipe{}); err == nil || marked(dir, "agent_c") {
		t.Errorf("the call: err %v, marked %v", err, marked(dir, "agent_c"))
	}
}

// cutsOf is the fields a cut delivery states.
func cutsOf(t *testing.T, text string) questionCuts {
	t.Helper()
	parts := strings.SplitN(text, "\n\n", 3)
	var cuts questionCuts
	if err := json.Unmarshal([]byte(parts[1]), &cuts); err != nil {
		t.Fatalf("the delivery states no cut: %v\n%s", err, text[:min(len(text), 600)])
	}
	return cuts
}

// THE LIST OF STAGED FILES GIVES WAY FIRST: the longest archived question, beside 300 staged files with
// long names, arrives whole, with the list cut and the number left out stated.
func TestTheStagedListGivesWayToTheQuestion(t *testing.T) {
	dir := newRun(t)
	question := strings.Repeat("a question of the longest archived length; ", 200)[:4770]
	asked(t, dir, question)
	for i := range 300 {
		staged(t, dir, fmt.Sprintf("%03d-%s.pdf", i, strings.Repeat("n", 240)), "x")
	}
	got := QuestionDelivery(mustRun(t, dir))
	if len(got) > DeliveryBudget || !strings.Contains(got, "\n\n"+question+"\n") {
		t.Fatalf("%d bytes; the question whole: %v", len(got), strings.Contains(got, question))
	}
	shown := strings.Count(got, "\n- ")
	if cuts := cutsOf(t, got); shown == 0 || shown >= stagedLines || cuts != (questionCuts{Staged: 300 - shown}) {
		t.Errorf("%d files listed and %+v left out, of 300", shown, cuts)
	}
}

// THE LIST NAMES WHAT A PERSON STAGED: a file by its name, a directory with its count of files at any
// depth, 20 lines at most, and none of what the tool writes there.
func TestTheStagedListNamesWhatWasStaged(t *testing.T) {
	dir := newRun(t)
	asked(t, dir, "Q?")
	if got := QuestionDelivery(mustRun(t, dir)); strings.Contains(got, "STAGED") || strings.Contains(got, "omitted") {
		t.Errorf("nothing is staged, and the delivery says:\n%s", got)
	}
	staged(t, dir, "paper.pdf", "x")
	staged(t, dir, "corpus/a.txt", "x")
	staged(t, dir, "corpus/deep/b.txt", "x")
	got := QuestionDelivery(mustRun(t, dir))
	if !strings.HasSuffix(got, filepath.Join(dir, "inputs")+string(filepath.Separator)+":\n\n- corpus/ (2 files)\n- paper.pdf\n") {
		t.Errorf("the delivery ends:\n%s", got)
	}
	for i := range 30 {
		staged(t, dir, fmt.Sprintf("z%02d", i), "x")
	}
	got = QuestionDelivery(mustRun(t, dir))
	if n := strings.Count(got, "\n- "); n != stagedLines || cutsOf(t, got) != (questionCuts{Staged: 32 - stagedLines}) {
		t.Errorf("%d lines, %+v", n, cutsOf(t, got))
	}
}

// A QUESTION OVER THE BUDGET is cut at a character's end, says how many characters it lost, and names
// the view that holds the whole.
func TestAnOverlongQuestionIsCutAndSaysSo(t *testing.T) {
	dir := newRun(t)
	question := strings.Repeat("\u4e16\u754c?\u00e9 ", 2500)
	asked(t, dir, question)
	staged(t, dir, "paper.pdf", "x")
	got := QuestionDelivery(mustRun(t, dir))
	if len(got) > DeliveryBudget || len(got) < DeliveryBudget-8 || !utf8.ValidString(got) {
		t.Fatalf("%d bytes, valid %v; want just under %d", len(got), utf8.ValidString(got), DeliveryBudget)
	}
	head := strings.TrimSuffix(strings.SplitN(got, "\n\n", 3)[2], "\n")
	want := questionCuts{Question: utf8.RuneCountInString(question) - utf8.RuneCountInString(head), Staged: 1}
	if !strings.HasPrefix(question, head) || cutsOf(t, got) != want || !strings.HasPrefix(got, questionCut) {
		t.Errorf("cuts %+v, want %+v; the start of the question: %v", cutsOf(t, got), want, strings.HasPrefix(question, head))
	}
	if !strings.Contains(questionCut, "`question` view") {
		t.Error("a cut question names no view that holds it whole")
	}
}
