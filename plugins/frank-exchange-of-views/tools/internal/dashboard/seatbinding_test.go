package dashboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"google.golang.org/protobuf/proto"
)

func registered(t *testing.T, seat, agent string) *recordpb.Event {
	t.Helper()
	return recordtest.Event(t, seat, &recordpb.Register{AgentId: proto.String(agent)})
}

// A SEAT'S IDENTITY IS THE RECORD'S, NOT THE TRANSCRIPT HEAD'S. The journal names an agent; the
// record binds it to a seat — by its latest register, or by its hook bracket where that names one —
// and holds which sitting of that seat it was and which epoch it sat in. The label is
// `seat #sitting`. An agent the record never
// bound keeps the bare class from its prompt head, with no number to invent.
func TestSeatsAreLabelledFromTheRecordsRegisters(t *testing.T) {
	runDir := recordtest.TmpRun(t)
	recordtest.Seed(t, runDir,
		registered(t, "red-lens-evidence", "L1"), // before any chair: epoch 0, sitting 1
		registered(t, "red-chair", "C1"),         // opens epoch 1
		registered(t, "red-chair", "C2"),         // opens epoch 2
		registered(t, "red-lens-evidence", "L2"), // epoch 2, sitting 2
	)
	tr := t.TempDir()
	journal := ""
	for _, id := range []string{"L1", "C1", "C2", "L2", "UNBOUND"} {
		journal += `{"agentId":"` + id + `"}` + "\n"
		head := `{"message":{"role":"user","content":"Red audit — a lens"}}` + "\n"
		if id == "UNBOUND" {
			head = `{"message":{"role":"user","content":"Final assembly"}}` + "\n"
		}
		if err := os.WriteFile(filepath.Join(tr, "agent-"+id+".jsonl"), []byte(head+
			`{"agentId":"`+id+`","message":{"model":"claude-haiku-4-5","usage":{"input_tokens":1000,"output_tokens":500}}}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tr, "journal.jsonl"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}

	m := BuildModel(runtest.Open(t, runDir), tr, Config{}, 1737000000000)

	// THE CLASS IS THE BOUND SEAT'S BASE TOO. Every bound agent's head here names no seat, as a
	// frontier's does under a long topic, and each is still classed by the seat the record names.
	want := map[string]struct {
		label, class   string
		epoch, sitting int
	}{
		"L1": {"red-lens-evidence #1", "red-lens", 0, 1},
		"C1": {"red-chair #1", "red-chair", 1, 1},
		"C2": {"red-chair #2", "red-chair", 2, 2},
		"L2": {"red-lens-evidence #2", "red-lens", 2, 2},
		// AN AGENT THE RECORD NEVER BOUND falls back to the prompt head, which names the SEAT and
		// not the sitting — `judge` for all four bench prompts. It carries no occasion because
		// nothing measured one, and that absence is the honest answer rather than `assemble`.
		"UNBOUND": {"judge", "judge", 0, 0},
	}
	if len(m.Seats) != len(want) {
		t.Fatalf("seats = %d, want %d: %+v", len(m.Seats), len(want), m.Seats)
	}
	for _, s := range m.Seats {
		w := want[s.AgentID]
		if s.Label != w.label || s.Seat != w.class || s.Epoch != w.epoch || s.Sitting != w.sitting {
			t.Errorf("%s: label %q class %q epoch %d sitting %d, want %q/%q/%d/%d", s.AgentID, s.Label, s.Seat, s.Epoch, s.Sitting, w.label, w.class, w.epoch, w.sitting)
		}
	}

	// AND THE COST BREAKDOWN BUCKETS BY THE SAME EPOCH: the two lenses fall in epochs 0 and 2, the
	// two chair sittings in 1 and 2, the unbound agent in the dash bucket (epoch 0).
	got := map[int]int{}
	for _, r := range m.CostRows {
		got[r.Epoch] += r.Agents
	}
	if got[0] != 2 || got[1] != 1 || got[2] != 2 {
		t.Errorf("cost agents by epoch = %v, want {0:2 1:1 2:2}: %+v", got, m.CostRows)
	}
	// And by the same seat: no bound agent's spend is counted under `other`.
	bySeat := map[string]int{}
	for _, r := range m.CostRows {
		bySeat[r.Seat] += r.Agents
	}
	if bySeat["red-lens"] != 2 || bySeat["red-chair"] != 2 || bySeat["judge"] != 1 || len(bySeat) != 3 {
		t.Errorf("cost agents by seat = %v, want red-lens 2, red-chair 2, judge 1: %+v", bySeat, m.CostRows)
	}
}

// AN AGENT WHOSE LATEST BRACKET NAMES NO SEAT IS UNBOUND, and keeps the bare class from its prompt
// head: the later bracket says its configuration seats several, so the seat an earlier bracket
// named is not this agent's label. The rule is the record's (agent_binding).
func TestAnAgentWhoseLatestBracketNamesNoSeatKeepsItsClassLabel(t *testing.T) {
	bracket := func(seat string) *recordpb.Event {
		open := &recordpb.SittingOpen{AgentId: proto.String("E"), AgentType: proto.String("frank-exchange-of-views:x")}
		if seat != "" {
			open.SeatId = proto.String(seat)
		}
		return recordtest.Event(t, "harness", open)
	}
	runDir := recordtest.TmpRun(t)
	recordtest.Seed(t, runDir, registered(t, "red-chair", "C1"), bracket("red-lens-voice"), bracket(""))
	tr := t.TempDir()
	if err := os.WriteFile(filepath.Join(tr, "agent-E.jsonl"), []byte(`{"message":{"role":"user","content":"Final assembly"}}`+"\n"+
		`{"agentId":"E","message":{"model":"claude-haiku-4-5","usage":{"input_tokens":1000,"output_tokens":500}}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tr, "journal.jsonl"), []byte(`{"agentId":"E"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := BuildModel(runtest.Open(t, runDir), tr, Config{}, 1737000000000)
	if len(m.Seats) != 1 || m.Seats[0].Label != "judge" || m.Seats[0].Epoch != 0 || m.Seats[0].Sitting != 0 {
		t.Errorf("seats = %+v, want E labelled by its class alone (judge), in no epoch or sitting", m.Seats)
	}
}
