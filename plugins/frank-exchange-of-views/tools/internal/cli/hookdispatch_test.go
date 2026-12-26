package cli

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
)

// harnessCap is the most characters of one hook's additionalContext the harness hands an agent whole:
// 10,000 arrive, and 10,050 become a two-kilobyte preview of a file (measured on claude 2.1.358, at
// SubagentStart and PostToolUse, counted after the JSON is decoded).
const harnessCap = 10000

// handed is what a seat is handed at dispatch, as it reads it.
type handed struct {
	Sitting struct {
		Seat        string               `json:"seat"`
		LastRead    *record.LastReadJSON `json:"last_read"`
		FoundClosed []string             `json:"found_closed"`
	} `json:"sitting"`
	Current *struct {
		Key  string          `json:"key"`
		Kind record.ItemKind `json:"kind"`
		Gap  *struct {
			ID          string `json:"id"`
			Problem     string `json:"problem"`
			RequiredFix string `json:"required_fix"`
			Clipped     bool   `json:"required_fix_clipped"`
		} `json:"gap"`
	} `json:"current"`
	Index []string `json:"index"`
	text  string
}

// dispatches runs the SubagentStart hook the harness runs, with the payload it sends, and returns the
// additionalContext it answers with, read as a delivery.
func dispatches(t *testing.T, cwd, lead, agent, seat string) handed {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"hook_event_name": "SubagentStart", "cwd": cwd, "session_id": lead,
		"agent_id": agent, "agent_type": seatclass.Seats[seat].AgentType})
	if err != nil {
		t.Fatal(err)
	}
	testbuild.Binary(t, "feov-sitting-write")
	hook := exec.Command(testbuild.Binary(t, "feov-subagentstart"))
	hook.Stdin = strings.NewReader(string(payload))
	var stderr strings.Builder
	hook.Stderr = &stderr
	out, err := hook.Output()
	if err != nil {
		t.Fatalf("the hook: %v: %s", err, stderr.String())
	}
	var doc struct {
		H struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("%s was handed nothing at dispatch (%v): %q; %s", seat, err, out, stderr.String())
	}
	return readHanded(t, seat, doc.H.Context)
}

// readHanded is a delivery read as the seat it is for reads it, held to what the harness hands whole.
func readHanded(t *testing.T, seat, text string) handed {
	t.Helper()
	h := handed{text: text}
	if n := utf8.RuneCountInString(h.text); n > harnessCap {
		t.Errorf("%s was handed %d characters, past the %d the harness hands whole", seat, n, harnessCap)
	}
	at := strings.Index(h.text, "{")
	if at < 0 {
		t.Fatalf("%s was handed no delivery:\n%s", seat, h.text)
	}
	if err := json.Unmarshal([]byte(h.text[at:]), &h); err != nil {
		t.Fatalf("%s's delivery does not read (%v):\n%s", seat, err, h.text)
	}
	if h.Sitting.Seat != seat {
		t.Errorf("the delivery is addressed to %q, want %s", h.Sitting.Seat, seat)
	}
	return h
}

// AT DISPATCH A LENS HOLDS ITS PIN AND ITS STANDING, AND BLUE HOLDS ITS GAPS, from the hook the harness
// fires and not from a read the seat makes: no prompt tells either to read its list. Each is read as the
// seat starts, so an act after the chair's dispatch is in it, and a retried sitting is handed it again.
func TestTheSubagentStartHookHandsALensItsPinAndBlueItsGaps(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	for _, v := range []string{seatenv.Var, seatenv.AgentVar, seatenv.TypeVar} {
		t.Setenv(v, "")
	}
	const lead = "session-lead"
	cwd, runDir := t.TempDir(), newRun(t)
	if _, err := runlive.WriteRunLiveMarker(cwd, runDir, nil, time.Now(), "run_test", "", lead); err != nil {
		t.Fatal(err)
	}
	writeReport(t, runDir, "# Costs\n\nQ1 was hard. Costs rose sharply in the first quarter, then fell. Prices held in the second.\n")
	first, err := mintQuote(t, runDir, "k1", "Costs rose sharply")
	if err != nil {
		t.Fatal(err)
	}
	// A GAP PAST WHAT ONE HOOK MAY HAND, so what blue is handed of it is cut, and says so.
	const hugeFix = 24000
	second, err := mintQuote(t, runDir, "k2", "Prices held", "--fix", strings.Repeat("x", hugeFix))
	if err != nil {
		t.Fatal(err)
	}
	run := runtest.Open(t, runDir)
	appendAs := func(seat string, body proto.Message) {
		t.Helper()
		if _, err := record.Append(record.Identity{Run: run, SeatID: seat}, body); err != nil {
			t.Fatalf("%s: %v", seat, err)
		}
	}
	// A lens that minted neither gap.
	const other = "red-lens-architecture"
	appendAs(record.HarnessSeat, &recordpb.Cast{SeatIds: []string{lensSeat, other, "red-chair", "blue-respond", "judge"}})
	recordtest.SettleQuestion(t, runDir) // a question with no part is blue's to split first
	appendAs("red-chair", &recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String(other)})
	appendAs("red-chair", &recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String("blue-respond"), GapIds: []string{first, second}})

	for _, agent := range []string{"lens_01", "lens_02"} { // the second is the sitting retried
		lens := dispatches(t, cwd, lead, agent, other)
		if lens.Sitting.LastRead == nil || lens.Sitting.LastRead.Kind != "first" {
			t.Errorf("%s: the lens was handed last_read %+v, want its pin: first", agent, lens.Sitting.LastRead)
		}
		if lens.Current == nil || lens.Current.Kind != record.ItemReportText {
			t.Errorf("%s: the lens's current item is %+v, want the report text to come", agent, lens.Current)
		}
		if strings.Contains(lens.text, first) || strings.Contains(lens.text, "Costs rose sharply") {
			t.Errorf("%s: the lens was handed another lens's gap, or report text, at dispatch:\n%s", agent, lens.text)
		}
	}

	// UNDER ANTIGRAVITY the engine runs the writer itself (debate.py, whose argv devcmd/enginegen's test
	// holds) and appends what it prints to the prompt: no report text reaches a seat there, so the lens is
	// handed its pin and the audit, and is told of no text to come.
	argv := []string{"-run", runDir, "-phase", "open", "-agent-id", "agy_lens_01", "-agent-type", seatclass.Seats[other].AgentType, "-engine", "antigravity"}
	printed, err := exec.Command(testbuild.Binary(t, "feov-sitting-write"), argv...).Output()
	if err != nil {
		t.Fatalf("the writer under antigravity: %v", err)
	}
	if lens := readHanded(t, other, string(printed)); lens.Sitting.LastRead == nil || lens.Current == nil || lens.Current.Kind != record.ItemAudit || strings.Contains(lens.text, "report_text") {
		t.Errorf("under antigravity the lens was handed, want its pin and the audit, and no report text promised:\n%s", lens.text)
	}

	blue := dispatches(t, cwd, lead, "blue_01", "blue-respond")
	if blue.Current == nil || blue.Current.Gap == nil || blue.Current.Gap.ID != first || blue.Current.Gap.Problem == "" {
		t.Fatalf("blue was handed %+v as its current item, want %s in full", blue.Current, first)
	}
	if !strings.Contains(strings.Join(blue.Index, "\n"), second) {
		t.Errorf("blue's index %v does not name its other gap, %s", blue.Index, second)
	}
	// THE RECORD AS THE SEAT STARTS, NOT AS THE CHAIR PLANNED: blue answered the first gap and its sitting
	// failed, so the retried one is handed the second.
	appendAs("blue-respond", &recordpb.Computation{ComputationId: proto.String("K-0a000001"), Answers: proto.String(first),
		Argv: []string{"python3", "p.py"}, Basis: recordpb.Basis_BASIS_REPRODUCIBLE.Enum(), BundleSha: proto.String("sha-1")})
	again := dispatches(t, cwd, lead, "blue_02", "blue-respond")
	if again.Current == nil || again.Current.Gap == nil || again.Current.Gap.ID != second {
		t.Errorf("the retried sitting was handed %+v, want %s, which the failed one left", again.Current, second)
	} else if n := len(again.Current.Gap.RequiredFix); n >= hugeFix || !again.Current.Gap.Clipped {
		t.Errorf("blue was handed %d bytes of a fix of %d, marked clipped %v: a cut must be said", n, hugeFix, again.Current.Gap.Clipped)
	}
}
