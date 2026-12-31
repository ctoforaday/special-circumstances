package hookcmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/sittinghook"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

const questionAgent = "a7cc47571ab8b015d"

func mark(t *testing.T, runDir string) string {
	t.Helper()
	path := hookgate.QuestionMark(runDir, questionAgent)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	return path
}

func gone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}

// EACH ENTRY OF ONE EVENT FAILS UNDER STAGES OF ITS OWN: a panic or an error in either stands while the
// other works, and clears when the entry that had it does.
func TestEachSubagentStartEntryKeepsItsOwnFailures(t *testing.T) {
	type runner func(string, string, Entry, io.Reader, io.Writer) int
	runs := map[string]struct {
		run    runner
		stages runStages
	}{
		"work":     {Run, runStages{StagePanic, StageError, StageDeliver}},
		"question": {RunQuestion, runStages{StageQuestionPanic, StageQuestionError, StageQuestionDeliver}},
		"opening":  {RunOpening, runStages{StageOpeningPanic, StageOpeningError, StageOpeningDeliver}},
	}
	worked := func(io.Reader, io.Writer, *hookfailures.Recorder) error { return nil }
	speaks := func(_ io.Reader, w io.Writer, _ *hookfailures.Recorder) error {
		_, err := io.WriteString(w, "{}")
		return err
	}
	for _, pair := range [][2]string{{"work", "question"}, {"question", "work"}, {"opening", "work"}, {"work", "opening"}, {"opening", "question"}, {"question", "opening"}} {
		failed, other := pair[0], pair[1]
		t.Run(failed+" fails beside "+other, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			fire := func(which string, f Entry, out io.Writer) {
				t.Helper()
				if code := runs[which].run("feov-test", "SubagentStart", f, strings.NewReader("{}"), out); code != 0 {
					t.Fatalf("%s exited %d", which, code)
				}
			}
			fire(failed, func(io.Reader, io.Writer, *hookfailures.Recorder) error { panic("boom") }, io.Discard)
			fire(failed, func(io.Reader, io.Writer, *hookfailures.Recorder) error { return errors.New("no") }, io.Discard)
			fire(failed, speaks, brokenPipe{})
			// The last two cleared the panic and the error of the ones before: put each back beside the rest.
			rec := hookfailures.New("frank-exchange-of-views", "feov-test", "SubagentStart", time.Now(), io.Discard)
			s := runs[failed].stages
			for _, st := range []hookfailures.Stage{s.panicked, s.failed} {
				rec.Fail(st, "seeded")
			}
			rec.Persist()
			fire(other, speaks, io.Discard)
			for _, st := range []hookfailures.Stage{s.panicked, s.failed, s.deliver} {
				if !onRecord(t, string(st), "") {
					t.Errorf("the %s entry worked and %s is off the record", other, st)
				}
			}
			fire(failed, worked, io.Discard)
			for _, st := range []hookfailures.Stage{s.panicked, s.failed, s.deliver} {
				if onRecord(t, string(st), "") {
					t.Errorf("the %s entry worked and %s is still on the record", failed, st)
				}
			}
			fire(failed, func(io.Reader, io.Writer, *hookfailures.Recorder) error { panic("boom") }, io.Discard)
			if !onRecord(t, string(s.panicked), "") {
				t.Errorf("a panic in the %s entry is not on the record as %s", failed, s.panicked)
			}
			fire(failed, func(io.Reader, io.Writer, *hookfailures.Recorder) error { return errors.New("no") }, io.Discard)
			if !onRecord(t, string(s.failed), "") {
				t.Errorf("an error from the %s entry is not on the record as %s", failed, s.failed)
			}
		})
	}
}

// A RESPONSE THAT NEVER REACHED THE CLIENT UNDOES WHAT ITS TEXT WOULD HAVE DONE: one that could not be
// written, and one an entry that panicked never composed. One that was written undoes nothing, and it alone
// runs what waits on the text having gone out.
func TestAnUndeliveredResponseIsUndone(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for name, tc := range map[string]struct {
		out    io.Writer
		panics bool
		undone bool
	}{
		"written":     {io.Discard, false, false},
		"not written": {brokenPipe{}, false, true},
		"panicked":    {io.Discard, true, true},
	} {
		undone, sent := false, false
		RunQuestion("feov-test", "SubagentStart", func(_ io.Reader, w io.Writer, _ *hookfailures.Recorder) error {
			sittinghook.OnUndelivered(w, func() { undone = true })
			sittinghook.OnDelivered(w, func() { sent = true })
			if tc.panics {
				panic("boom")
			}
			_, err := io.WriteString(w, `{"hookSpecificOutput":{}}`)
			return err
		}, strings.NewReader("{}"), tc.out)
		if undone != tc.undone {
			t.Errorf("%s: undone = %v, want %v", name, undone, tc.undone)
		}
		if sent == tc.undone {
			t.Errorf("%s: what waits on delivery ran: %v", name, sent)
		}
	}
}

// THE FIRST-CALL ROUTE: the question goes to the seat alone, its mark is taken back where the response
// did not go out, and a mark that could not be made hands the work and tells the operator, for that
// agent, until its question is handed.
func TestTheQuestionHandedOnACall(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cwd, runDir := hookRun(t)
	var answer hookgate.NextAnswer
	prev := handNextItem
	handNextItem = func(string, string, string, string) (hookgate.NextAnswer, error) { return answer, nil }
	t.Cleanup(func() { handNextItem = prev })
	call := func(out io.Writer) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"tool_name": "Read", "tool_input": map[string]string{}, "cwd": cwd, "session_id": testLead,
			"agent_id": questionAgent, "agent_type": "frank-exchange-of-views:blue-lane", "tool_response": map[string]string{}})
		if code := Run("feov-posttooluse", "PostToolUse", Post, bytes.NewReader(b), out); code != 0 {
			t.Fatalf("exit %d", code)
		}
	}

	answer = hookgate.NextAnswer{Text: "YOUR WORK", QuestionFault: "mkdir: read-only file system"}
	var out bytes.Buffer
	call(&out)
	if !strings.Contains(out.String(), "YOUR WORK") || !onRecord(t, string(StageNextQuestion.Stage), questionAgent) {
		t.Errorf("a question that could not be marked: handed %s, on the record %v", out.String(), onRecord(t, string(StageNextQuestion.Stage), questionAgent))
	}
	if strings.Contains(contextOf(t, out.Bytes()), "read-only") {
		t.Errorf("the operator's fault reached the seat: %s", out.String())
	}

	answer = hookgate.NextAnswer{Text: "THE QUESTION", Question: true}
	path := mark(t, runDir)
	call(brokenPipe{})
	if !gone(path) {
		t.Error("the question did not go out and is marked handed")
	}
	mark(t, runDir)
	out.Reset()
	call(&out)
	if contextOf(t, out.Bytes()) != "THE QUESTION" || gone(path) {
		t.Errorf("handed %s, mark gone %v", out.String(), gone(path))
	}
	if onRecord(t, string(StageNextQuestion.Stage), questionAgent) {
		t.Error("the question was handed and its failure is still on the record")
	}
}

func contextOf(t *testing.T, out []byte) string {
	t.Helper()
	var doc struct {
		HookSpecificOutput struct {
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("%q: %v", out, err)
	}
	return doc.HookSpecificOutput.AdditionalContext
}
