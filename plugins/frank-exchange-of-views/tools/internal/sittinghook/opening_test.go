package sittinghook

import (
	"errors"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

const openingSeat = "frank-exchange-of-views:red-lens-logic"

// openingWriter swaps the spawn seam for a writer that prints said, and answers err for the phase it is asked
// that is failing.
func openingWriter(t *testing.T, said, failing string) *[]string {
	t.Helper()
	capture(t)
	var phases []string
	spawn = func(_, _, phase, _, _, _ string) ([]byte, error) {
		phases = append(phases, phase)
		if phase == failing {
			return nil, errors.New("feov-sitting-write: exit status 1: " + phase)
		}
		if phase == phaseOpening {
			return []byte(said), nil
		}
		return nil, nil
	}
	return &phases
}

// THE OPENING TEXT IS COUNTED ONCE THE RESPONSE THAT HOLDS IT WENT OUT, and never before or without it: the
// entry hands what the writer prints, and asks the writer for nothing else until the response is written.
func TestTheOpeningTextIsCountedOnceItsResponseWentOut(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cwd, _ := liveRun(t)
	phases := openingWriter(t, "REPORT TEXT, item 1: \"so\"\n", "")
	var out response
	settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
		_ = Opening(payload(t, "a1", openingSeat, cwd), &out, rec)
	})
	if !strings.Contains(out.String(), `"additionalContext":"REPORT TEXT, item 1: \"so\"\n"`) {
		t.Errorf("the seat was handed %s", out.String())
	}
	if got := strings.Join(*phases, " "); got != phaseOpening || len(out.sent) != 1 || len(out.undo) != 0 {
		t.Fatalf("before the response went out the writer was asked for %q, with %d to run after it", got, len(out.sent))
	}
	out.sent[0]()
	if got := strings.Join(*phases, " "); got != phaseOpening+" "+phaseReached {
		t.Errorf("the writer was asked for %q", got)
	}

	phases = openingWriter(t, "", "")
	out = response{}
	_ = Opening(payload(t, "a1", openingSeat, cwd), &out, testRecorder())
	if out.Len() != 0 || len(out.sent) != 0 {
		t.Errorf("a dispatch owed no text was answered %q, with %d to count", out.String(), len(out.sent))
	}
}

// EITHER OF ITS TWO WRITES FAILING IS ON THE RECORD UNDER ITS OWN STAGE, and hands or counts nothing.
func TestAFailedOpeningIsRecorded(t *testing.T) {
	for _, failing := range []string{phaseOpening, phaseReached} {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		cwd, _ := liveRun(t)
		openingWriter(t, "REPORT TEXT", failing)
		var out response
		settle(t, "SubagentStart", func(rec *hookfailures.Recorder) {
			_ = Opening(payload(t, "a1", openingSeat, cwd), &out, rec)
			for _, f := range out.sent {
				f()
			}
		})
		if (out.Len() == 0) != (failing == phaseOpening) {
			t.Errorf("%s failed and the seat was handed %q", failing, out.String())
		}
		if got := sittingStages(t); !got[string(StageOpeningWrite)+"@"+cwd] || len(got) != 1 {
			t.Errorf("%s failed and the record holds %v", failing, got)
		}
	}
}
