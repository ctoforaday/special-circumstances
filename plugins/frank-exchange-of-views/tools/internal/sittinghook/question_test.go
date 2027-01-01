package sittinghook

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

const questionSeat = "frank-exchange-of-views:blue-lane"

// writes swaps the spawn seam for a writer that marks the question handed, as the real one does once it
// has printed, and then answers said and err.
func writes(t *testing.T, said string, err error) {
	t.Helper()
	capture(t)
	spawn = func(_, runDir, phase, agentID, _, _ string) ([]byte, error) {
		if phase == phaseQuestion {
			mark := hookgate.QuestionMark(runDir, agentID)
			if e := errors.Join(os.MkdirAll(filepath.Dir(mark), 0o755), os.WriteFile(mark, nil, 0o644)); e != nil {
				t.Fatal(e)
			}
		}
		return []byte(said), err
	}
}

func isMarked(runDir, agentID string) bool {
	_, err := os.Stat(hookgate.QuestionMark(runDir, agentID))
	return err == nil
}

// THE QUESTION ENTRY ASKS THE WRITER FOR THE QUESTION AND OPENS NOTHING: one handoff, of its own phase.
func TestTheQuestionEntryHandsWhatTheWriterPrints(t *testing.T) {
	cwd, runDir := liveRun(t)
	got := capture(t)
	if err := Question(payload(t, "agent_01", questionSeat, cwd), &bytes.Buffer{}, testRecorder()); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 || (*got)[0].phase != phaseQuestion || (*got)[0].runDir != runDir || (*got)[0].agentType != questionSeat {
		t.Errorf("handed over %+v, want one handoff of the question phase", *got)
	}
	writes(t, "THE QUESTION: is \"91\" prime?\n", nil)
	var out bytes.Buffer
	if err := Question(payload(t, "agent_01", questionSeat, cwd), &out, testRecorder()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"additionalContext":"THE QUESTION: is \"91\" prime?\n"`) || !isMarked(runDir, "agent_01") {
		t.Errorf("the seat was handed %s; marked %v", out.String(), isMarked(runDir, "agent_01"))
	}
}

// response is hookcmd.Run's buffer to this package: it keeps what undoes a text that never went out, and
// what records one that did.
type response struct {
	bytes.Buffer
	undo, sent []func()
}

func (r *response) OnDelivered(f func()) { r.sent = append(r.sent, f) }

func (r *response) OnUndelivered(f func()) { r.undo = append(r.undo, f) }

// A RESPONSE THAT NEVER REACHED THE CLIENT TAKES THE MARK BACK, so the seat's next call hands the question.
func TestAnUndeliveredQuestionLeavesNoMark(t *testing.T) {
	cwd, runDir := liveRun(t)
	writes(t, "THE QUESTION", nil)
	var out response
	if err := Question(payload(t, "agent_01", questionSeat, cwd), &out, testRecorder()); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 || !isMarked(runDir, "agent_01") {
		t.Fatalf("handed %q, marked %v", out.String(), isMarked(runDir, "agent_01"))
	}
	for _, f := range out.undo {
		f()
	}
	if isMarked(runDir, "agent_01") {
		t.Error("the response did not go out and the question is marked handed")
	}
}

// A WRITER THAT FAILS LEAVES THE QUESTION FOR THE SEAT'S NEXT CALL, whatever it printed and marked
// before it failed: the seat is handed nothing, and holds no mark.
func TestAFailedQuestionWriterLeavesNoMark(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cwd, runDir := liveRun(t)
	writes(t, "half a ques", errors.New("feov-sitting-write: signal: killed"))
	var out bytes.Buffer
	settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
		_ = Question(payload(t, "agent_01", questionSeat, cwd), &out, rec)
	})
	if out.Len() != 0 || isMarked(runDir, "agent_01") {
		t.Errorf("handed %q, marked %v", out.String(), isMarked(runDir, "agent_01"))
	}
	if !sittingStages(t)[string(StageQuestionWrite)+"@"+cwd] {
		t.Errorf("the failure is not on the record: %v", sittingStages(t))
	}
}

// THE ENTRIES' FAILURES ARE APART: each stage of one, failed, stands while the other works, and
// clears when its own entry next works. A question handed to no seat of the run is no success.
func TestNeitherEntryClearsTheOthersFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cwd, _ := liveRun(t)
	of := map[string][]hookfailures.Stage{
		"question": {StageQuestionInput, StageQuestionWriterMissing, StageQuestionWrite},
		"opening":  {StageOpeningInput, StageOpeningWriterMissing, StageOpeningWrite},
		"work":     {StageInput, StageWriterMissing, StageWrite},
	}
	entry := map[string]func(rec *hookfailures.Recorder){
		"question": func(rec *hookfailures.Recorder) {
			_ = Question(payload(t, "a1", questionSeat, cwd), &bytes.Buffer{}, rec)
		},
		"opening": func(rec *hookfailures.Recorder) {
			var out response
			_ = Opening(payload(t, "a1", questionSeat, cwd), &out, rec)
			for _, f := range out.sent {
				f()
			}
		},
		"work": func(rec *hookfailures.Recorder) {
			_ = Start(payload(t, "a1", questionSeat, cwd), &bytes.Buffer{}, rec)
		},
	}
	scope := func(s hookfailures.Stage) string {
		if s == StageWrite || s == StageQuestionWrite || s == StageOpeningWrite {
			return cwd
		}
		return ""
	}
	for _, pair := range [][2]string{{"question", "work"}, {"work", "question"}, {"opening", "work"}, {"work", "opening"}, {"opening", "question"}, {"question", "opening"}} {
		failed, other := pair[0], pair[1]
		writes(t, "text", nil)
		settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
			for _, s := range of[failed] {
				rec.FailIn(s, scope(s), "seeded")
			}
		})
		settle(t, "SubagentStart", entry[other])
		for _, s := range of[failed] {
			if !sittingStages(t)[string(s)+"@"+scope(s)] {
				t.Errorf("the %s entry cleared the %s entry's %s", other, failed, s)
			}
		}
		if failed != "work" {
			writes(t, "", nil)
			settle(t, "SubagentStart", entry[failed])
			if !sittingStages(t)[string(of[failed][2])+"@"+cwd] {
				t.Errorf("a dispatch the %s entry handed nothing cleared the failure of one that was not handed", failed)
			}
			writes(t, "text", nil)
		}
		settle(t, "SubagentStart", entry[failed])
		for _, s := range of[failed] {
			if sittingStages(t)[string(s)+"@"+scope(s)] {
				t.Errorf("the %s entry worked and left its own %s", failed, s)
			}
		}
	}
}

// A QUESTION ENTRY'S PAYLOAD AND WRITER FAIL UNDER ITS OWN STAGES, and which run the agent is in is for the
// entry that opens the sitting to note.
func TestTheQuestionEntryFailsUnderItsOwnStages(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
		_ = Question(strings.NewReader("{ not json"), &bytes.Buffer{}, rec)
	})
	cwd, _ := liveRun(t)
	if writerPath() == "" {
		settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
			_ = Question(payload(t, "a1", questionSeat, cwd), &bytes.Buffer{}, rec)
		})
		if !sittingStages(t)[string(StageQuestionWriterMissing)+"@"] {
			t.Errorf("a missing writer: %v", sittingStages(t))
		}
	}
	bad := t.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(bad, ".claude"), 0o755), os.WriteFile(filepath.Join(bad, ".claude", "run-live.json"), []byte("{ not json"), 0o644)); err != nil {
		t.Fatal(err)
	}
	settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
		_ = Question(payload(t, "a1", questionSeat, bad), &bytes.Buffer{}, rec)
	})
	got := sittingStages(t)
	if got[string(StageInput)+"@"] || got[string(StageWriterMissing)+"@"] || got[string(runlive.StageUnusable)+"@"+bad] {
		t.Errorf("the question entry recorded the sitting entry's stages: %v", got)
	}
}
