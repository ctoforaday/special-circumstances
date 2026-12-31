package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
)

// A LENS STARTS WITH REPORT TEXT IN HAND, AS THE HARNESS RUNS ITS HOOKS: hooks.json's three SubagentStart
// commands started together, as processes, for a lens that sat before and never finished its delivery. The
// dispatch hands three contexts, each within what the harness hands whole: the standing, the question, and
// item 1 of the text. One sitting opens. Its first call hands what follows, never item 1 again, and the
// delivery is recorded once, when its last item is handed — at the dispatch, where it is the only one.
//
// EVERY DISPATCH MUST HAND IT, NOT SOME: the entries race, and one that gave up where its sitting was not open
// yet would pass a test that asked only that nothing is handed twice.
func TestTheShippedHooksHandALensItsOpeningTextOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("builds three binaries")
	}
	if runtime.GOOS == "windows" {
		t.Skip("hooks.json's commands are /bin/sh; the record they land is platform-independent")
	}
	for _, v := range []string{seatenv.Var, seatenv.AgentVar, seatenv.TypeVar} {
		t.Setenv(v, "")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "libexec")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"feov-subagentstart", "feov-posttooluse", "feov-sitting-write"} {
		built := testbuild.Binary(t, name)
		if err := os.Symlink(built, filepath.Join(bin, filepath.Base(built))); err != nil {
			t.Fatal(err)
		}
	}
	const lead, asked = "session-lead", "Why did first-quarter costs rise?"
	for name, areas := range map[string]int{"one item": 0, "several items": 6} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			cwd, runDir := t.TempDir(), newRun(t)
			storeQuestion(t, runDir, asked)
			if _, err := runlive.WriteRunLiveMarker(cwd, runDir, nil, time.Now(), "run_test", "", lead); err != nil {
				t.Fatal(err)
			}
			report := "# Costs\n\nQ1 was hard. Costs rose sharply in the first quarter, then fell.\n"
			for i := range areas {
				report += fmt.Sprintf("\n## Area %d\n\nParagraph %d: %s\n", i, i, strings.Repeat("word ", 1200))
			}
			writeReport(t, runDir, report)
			run := runtest.Open(t, runDir)
			for seat, body := range map[string]proto.Message{
				record.HarnessSeat: &recordpb.Cast{SeatIds: []string{lensSeat, "red-chair", "blue-respond", "judge"}}} {
				if _, err := record.Append(record.Identity{Run: run, SeatID: seat}, body); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := record.Append(record.Identity{Run: run, SeatID: "red-chair"}, &recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String(lensSeat)}); err != nil {
				t.Fatal(err)
			}
			agentType := seatclass.Seats[lensSeat].AgentType
			fire := func(event, agent string) []string {
				payload, err := json.Marshal(map[string]any{"hook_event_name": event, "session_id": lead, "cwd": cwd, "agent_id": agent, "agent_type": agentType,
					"tool_name": "Read", "tool_input": map[string]string{}, "tool_response": map[string]string{}})
				if err != nil {
					t.Fatal(err)
				}
				commands := shippedHookCommands(t, event)
				said := make([]string, len(commands))
				var wg sync.WaitGroup
				for i, command := range commands {
					wg.Go(func() {
						hook := exec.Command("/bin/sh", "-c", command)
						hook.Dir, hook.Env, hook.Stdin = cwd, append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root), strings.NewReader(string(payload))
						var stderr strings.Builder
						hook.Stderr = &stderr
						out, err := hook.Output()
						if err != nil || stderr.Len() > 0 {
							t.Errorf("%s: %v: %s", command, err, stderr.String())
						}
						said[i] = additionalContext(t, string(out))
					})
				}
				wg.Wait()
				return said
			}
			deliveries := func() (n int) {
				m, err := record.MergedEvents(runtest.Open(t, runDir))
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range m.Events {
					if e.GetSeatId() == lensSeat && e.GetReportRead() != nil {
						n++
					}
				}
				return n
			}

			const dispatches = 6
			for i := range dispatches {
				agent := fmt.Sprintf("agent_lens_%d", i)
				before := deliveries()
				var standing, question, text int
				for _, c := range fire("SubagentStart", agent) {
					if n := utf8.RuneCountInString(c); n > harnessCap {
						t.Errorf("%s: one entry handed %d characters, past the %d the harness hands whole", agent, n, harnessCap)
					}
					standing += strings.Count(c, `"seat": "`+lensSeat+`"`)
					question += strings.Count(c, asked)
					if strings.HasPrefix(c, "REPORT TEXT, item 1 of ") {
						text++
					}
				}
				if standing != 1 || question != 1 || text != 1 {
					t.Errorf("%s: the dispatch handed the standing %d time(s), the question %d and item 1 of the text %d; want each once", agent, standing, question, text)
				}
				want := before
				if areas == 0 {
					want++
				}
				if got := deliveries(); got != want {
					t.Errorf("%s: %d deliveries on the record after the dispatch, want %d", agent, got, want)
				}
				call := strings.Join(fire("PostToolUse", agent), "")
				if strings.Contains(call, "REPORT TEXT, item 1 of ") || (areas > 0) != strings.HasPrefix(call, "REPORT TEXT, item 2 of ") {
					t.Errorf("%s: its first call handed:\n%.300s", agent, call)
				}
			}
			if n := runtest.SittingsOpened(t, runtest.Open(t, runDir), lensSeat); n != dispatches {
				t.Errorf("%d dispatches opened %d sittings", dispatches, n)
			}
		})
	}
}
