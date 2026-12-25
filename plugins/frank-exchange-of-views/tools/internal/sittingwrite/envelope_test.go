package sittingwrite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
)

// THE WRITER PRINTS THE RECORD'S REFUSAL OF THE AGENT'S ENVELOPE AND LOGS IT under the agent's seat:
// a bench docket sitting convened on two gaps, a docketing standing on each. An agent bound to no seat gets
// nothing printed and nothing logged, and a run with no record is an error the hook refuses on.
func TestTheWriterPrintsAndLogsAnEnvelopeRefusal(t *testing.T) {
	runDir := newRun(t)
	n := 0
	at := func(seat string, body proto.Message) *recordpb.Event {
		n++
		return recordtest.At(t, seat, fmt.Sprintf("%s:%d", seat, n), body)
	}
	sev := recordpb.Grade_GRADE_LOW
	mint := func(gap string) *recordpb.Mint {
		return &recordpb.Mint{GapId: proto.String(gap), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			Problem: proto.String("p"), AcceptanceCheck: proto.String("c"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Severity: &sev, Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}
	}
	// The dispatch's docketing of gap: the gap before the bench at impasse.
	docketing := func(id, gap string) *recordpb.Docketing {
		return &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(gap),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("at impasse")}
	}
	recordtest.Seed(t, runDir,
		at(record.HarnessSeat, &recordpb.Cast{SeatIds: []string{"red-lens-evidence", "red-chair", "blue-respond", "judge"}}),
		at(record.HarnessSeat, &recordpb.ReportPart{Text: proto.String("# report")}),
		at("red-chair", &recordpb.Register{}),
		at("red-lens-evidence", &recordpb.Register{AgentId: proto.String("agent-lens")}),
		at("red-lens-evidence", mint("G1")),
		at("red-lens-evidence", mint("G2")),
		at("red-chair", docketing("D1", "G1")),
		at("red-chair", docketing("D2", "G2")),
		at("red-chair", &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String("judge"), GapIds: []string{"G1", "G2"}}),
		at("judge", &recordpb.Register{AgentId: proto.String("agent-bench"), Occasion: recordpb.Occasion_OCCASION_DOCKET.Enum()}),
	)
	var out bytes.Buffer
	if err := WriteEnvelopeAnswer(runDir, "agent-bench", "claude", []byte(`{}`), &out); err != nil {
		t.Fatal(err)
	}
	// The bench's docket sitting is held by the docket's first (the docket order).
	if !strings.Contains(out.String(), "docketing D1 ") {
		t.Fatalf("the writer did not print the refusal naming the docket's first: %q", out.String())
	}
	var stray bytes.Buffer
	if err := WriteEnvelopeAnswer(runDir, "agent-of-no-seat", "claude", []byte(`{}`), &stray); err != nil || stray.Len() != 0 {
		t.Errorf("an agent bound to no seat had its envelope refused (%v): %q", err, stray.String())
	}
	var none bytes.Buffer
	if err := WriteEnvelopeAnswer(newRun(t), "agent-bench", "claude", []byte(`{}`), &none); err == nil || none.Len() != 0 {
		t.Errorf("a run with no record was checked as one with nothing to refuse (%v): %q", err, none.String())
	}
	evs, _, err := record.EventsOf(mustRun(t, runDir), recordpb.EventType_EVENT_TYPE_LOG)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].GetSeatId() != "judge" {
		t.Fatalf("want the bench's one refusal entry, got %d entr(ies)", len(evs))
	}
	if l, _ := recordpb.BodyAs[*recordpb.Log](evs[0]); l.GetType() != recordpb.LogType_LOG_TYPE_REFUSAL || !strings.Contains(l.GetText(), "docketing D1 ") {
		t.Errorf("the entry is not the tool's refusal naming the docket's first: %v", l)
	}
	if got := admissions(t, runDir); len(got) != 0 {
		t.Errorf("a refused envelope was recorded as admitted: %v", got)
	}
}

// THE CHAIR'S CALL COMES BACK CARRYING THE PLAN THE RECORD STORED, with nothing logged; one that states
// a field of the plan comes back refused, and the refusal is logged under the seat.
func TestTheWriterAnswersTheChairsEnvelopeWithTheStoredPlan(t *testing.T) {
	run := admissionRun(t)
	write(t, Sitting{RunDir: run, Phase: Open, AgentID: "AG", AgentType: chair})
	plan, _, err := record.DispatchNext(record.Identity{Run: mustRun(t, run), SeatID: "red-chair"})
	if err != nil {
		t.Fatal(err)
	}
	logged := func() int {
		evs, _, err := record.EventsOf(mustRun(t, run), recordpb.EventType_EVENT_TYPE_LOG)
		if err != nil {
			t.Fatal(err)
		}
		return len(evs)
	}
	before := logged()
	var out bytes.Buffer
	if err := WriteEnvelopeAnswer(run, "AG", "claude", []byte(`{"notes":"n"}`), &out); err != nil {
		t.Fatal(err)
	}
	var answer hookgate.EnvelopeAnswer
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		t.Fatalf("the writer printed no answer: %v: %q", err, out.String())
	}
	var fields map[string]any
	if err := json.Unmarshal(answer.Envelope, &fields); err != nil {
		t.Fatalf("the answer carries no envelope: %v: %q", err, out.String())
	}
	if fields["notes"] != "n" {
		t.Errorf("the chair's notes did not stay beside the plan: %v", fields["notes"])
	}
	delete(fields, "notes")
	bare, _ := json.Marshal(fields)
	if _, printed, err := record.ReadPlan(bare); err != nil || printed != plan.Printed() || answer.Refusal != "" {
		t.Errorf("the answer is not the stored plan (%v), refusal %q\n got %s\nwant %s", err, answer.Refusal, printed, plan.Printed())
	}
	if n := logged(); n != before {
		t.Errorf("an envelope the record supplied logged %d entries", n-before)
	}
	out.Reset()
	if err := WriteEnvelopeAnswer(run, "AG", "claude", []byte(`{"blockers":[]}`), &out); err != nil {
		t.Fatal(err)
	}
	answer = hookgate.EnvelopeAnswer{}
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		t.Fatalf("the writer printed no answer: %v: %q", err, out.String())
	}
	if !strings.Contains(answer.Refusal, "`blockers`") || answer.Envelope != nil {
		t.Errorf("a stated field of the plan was not refused naming it: %+v", answer)
	}
	if n := logged(); n != before+1 {
		t.Errorf("the refusal logged %d entries, want one", n-before)
	}
}

// THE HOOK ENGAGES BLUE'S NEXT SITTING AS IT LETS BLUE'S ENVELOPE THROUGH (record.ReadAtClose), on either
// engine: in the last epoch blue answers in, a gap minted after its dispatch leaves one dispatch row, under
// the harness and never blue's name, and the read on the envelope names it. A close the record refuses
// writes none; the call made again — the harness handed the envelope back, or it was returned twice —
// writes no second; and no other seat's close writes one.
func TestTheWriterEngagesBluesNextSittingOnce(t *testing.T) {
	const lens, carried, late = "red-lens-evidence", "G-0a000001", "G-0a000002"
	for _, engine := range []string{"claude", string(hookcore.EngineAntigravity)} {
		t.Run(engine, func(t *testing.T) {
			runDir := newRun(t)
			n := 0
			at := func(seat string, body proto.Message) *recordpb.Event {
				n++
				return recordtest.At(t, seat, fmt.Sprintf("%s:%d", seat, n), body)
			}
			mint := func(gap string) *recordpb.Mint {
				return &recordpb.Mint{GapId: proto.String(gap), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
					Problem: proto.String("p"), AcceptanceCheck: proto.String("c"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
					Severity: recordtest.P(recordpb.Grade_GRADE_HIGH), Likelihood: recordtest.P(recordpb.Grade_GRADE_HIGH), Impact: recordtest.P(recordpb.Grade_GRADE_HIGH)}
			}
			dispatch := func(seat string) *recordpb.Dispatch {
				return &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(seat), GapIds: []string{carried}}
			}
			recordtest.Seed(t, runDir, append([]*recordpb.Event{
				at(record.HarnessSeat, &recordpb.Cast{SeatIds: []string{lens, "red-chair", "blue-respond", "judge"}}),
				at(record.HarnessSeat, &recordpb.ReportPart{Text: proto.String("# report")})},
				append(recordtest.SettledQuestion(t),
					at("blue-lane-1", &recordpb.Inquiry{InquiryId: proto.String("Q-0a000001"), Question: proto.String("q"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()}),
					at(lens, &recordpb.Register{AgentId: proto.String("agent-lens-0")}),
					at(lens, mint(carried)),
					at("red-chair", &recordpb.Register{AgentId: proto.String("agent-chair")}),
					at("red-chair", &recordpb.Plan{Printed: proto.String(lastEpochPlan(t))}),
					at("red-chair", dispatch(lens)),
					at("red-chair", dispatch("blue-respond")),
					at(lens, &recordpb.Register{AgentId: proto.String("agent-lens")}),
					at(lens, mint(late)),
				)...)...)
			write(t, Sitting{RunDir: runDir, Phase: Open, AgentID: "agent-blue", AgentType: "frank-exchange-of-views:blue-researcher"})

			rows := func() []string {
				evs, _, err := record.EventsOf(mustRun(t, runDir), recordpb.EventType_EVENT_TYPE_DISPATCH)
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, e := range evs {
					if d, _ := recordpb.BodyAs[*recordpb.Dispatch](e); e.GetSeatId() != "red-chair" {
						out = append(out, fmt.Sprintf("%s engages %s on %v", e.GetSeatId(), d.GetSeatId(), d.GetGapIds()))
					}
				}
				return out
			}
			ask := func(agent string) (hookgate.EnvelopeAnswer, record.RecordRead) {
				t.Helper()
				var out bytes.Buffer
				if err := WriteEnvelopeAnswer(runDir, agent, engine, []byte(`{}`), &out); err != nil {
					t.Fatal(err)
				}
				var answer hookgate.EnvelopeAnswer
				var read record.RecordRead
				if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
					t.Fatalf("%s's answer does not parse (%v): %q", agent, err, out.String())
				}
				if answer.Read != nil {
					if err := json.Unmarshal(answer.Read, &read); err != nil {
						t.Fatal(err)
					}
				}
				return answer, read
			}

			registerAs(t, runDir, "agent-blue", "blue-respond")
			if answer, _ := ask("agent-blue"); answer.Refusal == "" || len(rows()) != 0 {
				t.Fatalf("a close over an open inquiry was answered %+v and left the tool's rows %v; want it refused, and none", answer, rows())
			}
			recordtest.Seed(t, runDir, at("blue-respond", &recordpb.Inquiry{InquiryId: proto.String("Q-0a000001"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_ABANDONED.Enum(), Reason: proto.String("r")}))
			for _, other := range []string{"agent-lens", "agent-chair"} {
				if ask(other); len(rows()) != 0 {
					t.Fatalf("%s's close engaged blue: %v", other, rows())
				}
			}
			want := []string{fmt.Sprintf("harness engages blue-respond on [%s]", late)}
			for call := 1; call <= 2; call++ {
				answer, read := ask("agent-blue")
				if answer.Refusal != "" || !slices.Equal(read.Engage, []string{late}) {
					t.Fatalf("call %d of blue's close was answered refusal %q, engaged on %v; want none, and %s", call, answer.Refusal, read.Engage, late)
				}
				if got := rows(); !slices.Equal(got, want) {
					t.Fatalf("after call %d of blue's close the rows beside the chair's are %v, want %v", call, got, want)
				}
			}
		})
	}
}

// lastEpochPlan is a stored plan of epoch 4 under a limit of 6, the last epoch blue answers in.
func lastEpochPlan(t *testing.T) string {
	t.Helper()
	return record.Plan{Head: 2, Epoch: 4, MaxEpochs: 6}.WithKey().Printed()
}
