package sittingwrite

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
)

const (
	dispatchLens = "frank-exchange-of-views:red-lens-evidence"
	dispatchBlue = "frank-exchange-of-views:blue-researcher"
)

// opened is what the opening end hands agent, sitting under engine.
func opened(t *testing.T, dir, agent, agentType, engine string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Write(Sitting{RunDir: dir, Phase: Open, AgentID: agent, AgentType: agentType, Engine: engine}, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func reportRun(t *testing.T, more ...*recordpb.Event) string {
	t.Helper()
	dir := newRun(t)
	recordtest.Seed(t, dir, append([]*recordpb.Event{
		recordtest.At(t, record.HarnessSeat, "harness:cast", &recordpb.Cast{SeatIds: []string{"red-chair", "red-lens-evidence", "blue-respond", "judge"}}),
		recordtest.At(t, record.HarnessSeat, "harness:ingest", &recordpb.ReportPart{Text: proto.String("# report\n\nOne paragraph.\n")}),
		recordtest.At(t, "red-chair", "chair:dispatch", &recordpb.Dispatch{SeatId: proto.String("red-lens-evidence"), Pin: proto.Int64(1)})}, more...)...)
	return dir
}

// UNDER ANTIGRAVITY NO REPORT TEXT ARRIVES, so a lens there is told of none: its dispatch hands its pin
// and the first item that does reach it, and its first call, nothing having moved, hands nothing.
func TestUnderAntigravityADispatchPromisesNoReportText(t *testing.T) {
	agy := string(hookcore.EngineAntigravity)
	dir := reportRun(t)
	asked(t, dir, "Q?")
	_, work, _ := strings.Cut(opened(t, dir, "agent_01", dispatchLens, agy), "\n\nQ?\n\n") // the question comes first
	d := deliveredOf(t, work, dispatchArrived)
	if d.Sitting.LastRead == nil || d.Sitting.LastRead.Kind != "first" {
		t.Errorf("handed last_read %+v, want the lens's pin: first", d.Sitting.LastRead)
	}
	if d.Current == nil || d.Current.Kind != record.ItemAudit {
		t.Errorf("the current item is %+v, want the audit", d.Current)
	}
	var next bytes.Buffer
	if err := WriteNextItem(dir, "agent_01", dispatchLens, agy, &next); err != nil {
		t.Fatal(err)
	}
	if next.Len() != 0 {
		t.Errorf("nothing moved and the lens was handed:\n%s", next.String())
	}
}

// A SEAT ITS DISPATCH HANDED NOTHING — a dispatch the harness resumed fires no SubagentStart — is handed
// its standing with its first item, on its first call.
func TestASeatHandedNothingAtDispatchIsHandedItsStandingOnItsFirstCall(t *testing.T) {
	dir := reportRun(t, recordtest.At(t, "red-chair", "chair:dispatch:blue", &recordpb.Dispatch{SeatId: proto.String("blue-respond"), Pin: proto.Int64(1)}))
	var out bytes.Buffer
	if err := WriteNextItem(dir, "agent_resumed", dispatchBlue, "claude", &out); err != nil {
		t.Fatal(err)
	}
	if d := deliveredOf(t, out.String(), dispatchArrived); d.Sitting == nil || d.Sitting.Seat != "blue-respond" || d.Current == nil {
		t.Errorf("handed %+v, want blue's standing and its first item", d)
	}
}

// WHERE REPORT TEXT OPENS A LENS'S QUEUE, THE INDEX IS ITS OWN QUEUE: another lens's open gap is no line
// of it, and its own is. The board's other gaps come with the list handed after the text.
func TestADispatchThatOpensWithReportTextIndexesTheSeatsOwnQueue(t *testing.T) {
	w := record.WorkJSON{
		Sitting: record.SittingJSON{Seat: "red-lens-logic", Role: "lens", LastRead: &record.LastReadJSON{Kind: "behind", Pin: 3, Head: 9},
			Open: []record.Item{{Kind: record.ItemReportText, Blocks: true, What: "the changes", Subject: &record.ItemSubject{Kind: record.SubjectReport, ID: "9"}}}},
		Open: []record.WorkGapJSON{{ID: "G-own", MintedBy: "red-lens-logic", YourTurn: true}, {ID: "G-other", MintedBy: "red-lens-voice", Problem: "another lens's"}}}
	w.Counts.Open = len(w.Open)
	text := RenderDispatchDelivery(w)
	d := deliveredOf(t, text, textArrives("lens"))
	if got := strings.Join(d.Index, "\n"); !strings.Contains(got, "G-own") || strings.Contains(text, "G-other") {
		t.Errorf("the index is %q, want the lens's own queue alone:\n%s", got, text)
	}
	if d.Sitting.Counts.Open != 2 {
		t.Errorf("the standing counts %d open gaps, want both", d.Sitting.Counts.Open)
	}
}

// THE DISPATCH THAT OPENS WITH REPORT TEXT FITS THE SAME BUDGET, AND COUNTS WHAT IT CUTS, over a board that
// holds more notes, holdings, orders, rulings, gaps found closed and queued gaps than one hook may hand.
func TestADispatchThatOpensWithReportTextFitsAndSaysWhatItCut(t *testing.T) {
	const n = 80
	long := strings.Repeat("Ünïcödé prose — every rune here is more than one byte. ", 20)
	w := record.WorkJSON{Engaged: &record.EngagedJSON{}, Sitting: record.SittingJSON{Seat: "red-lens-logic", Role: "lens",
		LastRead: &record.LastReadJSON{Kind: "behind", Pin: 3, Head: 9},
		Open:     []record.Item{{Kind: record.ItemReportText, Blocks: true, What: "the changes", Subject: &record.ItemSubject{Kind: record.SubjectReport, ID: "9"}}}}}
	for i := range n {
		id := fmt.Sprintf("G-%02d", i)
		w.Open = append(w.Open, record.WorkGapJSON{ID: id, MintedBy: "red-lens-logic", Class: "false_universal", YourTurn: true, Problem: long})
		w.Sitting.Open = append(w.Sitting.Open, record.Item{Kind: record.ItemNews, What: long})
		w.Declarations = append(w.Declarations, record.DeclarationJSON{Holding: long, Epoch: i})
		w.Relief = append(w.Relief, record.ReliefJSON{Motion: id, Relief: long})
		w.Estopped = append(w.Estopped, record.EstoppedJSON{ID: id, Settled: long})
		w.Engaged.FoundClosed = append(w.Engaged.FoundClosed, record.FoundClosedJSON{ID: id, ClosedBySeat: "red-lens-logic", Fate: "repaired"})
	}
	text := RenderDispatchDelivery(w)
	if len(text) > DeliveryBudget {
		t.Fatalf("the delivery is %d bytes, over the budget of %d", len(text), DeliveryBudget)
	}
	d := deliveredOf(t, text, textArrives("lens"))
	if d.Sitting.LastRead == nil || d.Sitting.LastRead.Pin != 3 || d.Current == nil || d.Current.Items[0].What != "the changes" {
		t.Errorf("the pin or the current item gave way: %+v, %+v", d.Sitting.LastRead, d.Current)
	}
	lines := func(v any) int { l, _ := v.([]any); return len(l) }
	for what, got := range map[string]int{
		"index":        len(d.Index) + d.IndexOmitted,
		"estopped":     len(d.Estopped) + d.EstoppedOmitted,
		"notes":        lines(d.Sitting.Notes) + d.Sitting.NotesOmitted,
		"declarations": lines(d.Sitting.Declarations) + d.Sitting.DeclarationsOmitted,
		"relief":       lines(d.Sitting.Relief) + d.Sitting.ReliefOmitted,
		"found_closed": len(d.Sitting.FoundClosed) + d.Sitting.FoundClosedOmitted,
	} {
		if got != n {
			t.Errorf("%s holds %d entries and omitted ones together, want %d: a cut nobody counted", what, got, n)
		}
	}
}
