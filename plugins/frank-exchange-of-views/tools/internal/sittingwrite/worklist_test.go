package sittingwrite

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE SEAT'S WORK LIST ARRIVES WHOLE ONCE A SITTING (#1122): at the opening end, or — where the sitting
// opens with report text — as the first item after it.
//
// The list is the seat-facing projection's own bytes, so what is asserted here is DELIVERY and the
// ordering that makes it correct — not the list's content, which record.SittingOf owns and its own
// tests hold. The ordering is the part a reader would get wrong: the sitting_open written just above
// the render is what satisfies the dispatch and excuses the log channel, so a list rendered before
// the append would tell a freshly dispatched seat to register for a sitting it is already in.
func TestTheOpeningEndRendersTheSeatsWorkList(t *testing.T) {
	const declared = "G-00000001 remains open and is material"
	dir := newRun(t)
	recordtest.Seed(t, dir,
		recordtest.At(t, record.HarnessSeat, "harness:cast", &recordpb.Cast{
			SeatIds: []string{"red-chair", "red-lens-evidence", "blue-respond", "judge"}}),
		recordtest.At(t, record.HarnessSeat, "harness:ingest",
			&recordpb.ReportPart{Text: proto.String("# report\n\nOne paragraph.\n")}),
		// THE DISPATCH IS WHAT MAKES THE ORDERING OBSERVABLE. Without one the seat owes no sitting
		// whichever order the render and the append run in, and the assertion below holds nothing.
		recordtest.At(t, "red-chair", "chair:dispatch", &recordpb.Dispatch{
			SeatId: proto.String("red-lens-evidence"), Pin: proto.Int64(1)}),
		// A HOLDING REACHES THE SEAT ON THIS LIST and nowhere else, with the board's word beside each
		// gap the bench declared it about — here none, though its prose names one.
		recordtest.At(t, "judge", "bench:declare", &recordpb.Declare{Holding: proto.String(declared)}))

	var forSeat bytes.Buffer
	if err := Write(Sitting{RunDir: dir, Phase: Open, AgentID: "agent_01", AgentType: "frank-exchange-of-views:red-lens-evidence", TranscriptPath: ""}, &forSeat); err != nil {
		t.Fatal(err)
	}
	// A LENS'S FIRST SITTING OPENS WITH THE WHOLE REPORT, so the opening end hands its standing and says
	// the text arrives on its calls, and the list arrives whole after the text: the first item past it
	// carries the standing as it is then.
	opening := deliveredOf(t, forSeat.String(), textArrives("lens"))
	if lr := opening.Sitting.LastRead; lr == nil || lr.Kind != "first" {
		t.Errorf("the opening end handed last_read %+v, want the lens's pin: first", lr)
	}
	if opening.Current == nil || opening.Current.Kind != record.ItemReportText {
		t.Errorf("the opening end's current item is %+v, want the report text to come", opening.Current)
	}
	if strings.Contains(forSeat.String(), "One paragraph.") {
		t.Errorf("the opening end handed report text:\n%s", forSeat.String())
	}
	var report, listed bytes.Buffer
	if err := WriteNextItem(dir, "agent_01", "frank-exchange-of-views:red-lens-evidence", "claude", &report); err != nil {
		t.Fatal(err)
	}
	// A CLOSE WAITS FOR THE LAST ITEM AS THE ENVELOPE DOES, and each line that says report text is
	// arriving says both: a line naming the envelope alone was read as the whole list (#2006).
	for where, text := range map[string]string{"the opening line": forSeat.String(), "the item": report.String()} {
		if !strings.Contains(text, "your envelope and every close of yours wait until") {
			t.Errorf("%s does not say a close waits for the delivery: %q", where, text)
		}
	}
	if !strings.Contains(report.String(), "One paragraph.") {
		t.Fatalf("the first call did not hand the report text:\n%s", report.String())
	}
	if err := WriteNextItem(dir, "agent_01", "frank-exchange-of-views:red-lens-evidence", "claude", &listed); err != nil {
		t.Fatal(err)
	}
	out := listed.String()
	if !strings.HasPrefix(out, dispatchArrived[:40]) {
		t.Fatalf("the list arrived without the preamble that says it arrived:\n%s", out)
	}
	body := out[strings.Index(out, "{"):]
	var d seatDelivery
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("what was handed to the lens is not its delivery (%v):\n%s", err, body)
	}
	raw, _ := json.Marshal(d.Sitting.Declarations)
	var decls []record.DeclarationJSON
	if err := json.Unmarshal(raw, &decls); err != nil || len(decls) != 1 || decls[0].Holding != declared {
		t.Errorf("the seat was handed declarations %s, want the bench's one as recorded, inline", raw)
	} else if g := decls[0].Gaps; g == nil || len(g) != 0 {
		t.Errorf("the declaration reads gaps %#v, want [] — it was declared about none, and its prose is not read for one", g)
	}
	if !strings.Contains(out[:strings.Index(out, "{")], "`declarations`") {
		t.Errorf("the preamble does not tell the seat where the bench's holdings are:\n%s", out)
	}
	if d.Sitting.Seat != "red-lens-evidence" || d.Sitting.Role != "lens" {
		t.Errorf("the delivery is addressed to %q/%q, not to the seat the configuration names", d.Sitting.Seat, d.Sitting.Role)
	}
	// THE SPAN THIS PROCESS JUST WROTE IS ON THE RECORD THE LIST READS. A lens that has not
	// registered still owes nothing, because the bracket opened its sitting — and if the render ran
	// first, this item would be here.
	var all []record.Item
	rawNotes, _ := json.Marshal(d.Sitting.Notes)
	if err := json.Unmarshal(rawNotes, &all); err != nil {
		t.Fatalf("the notes of a delivery that fits are not whole items: %s", rawNotes)
	}
	if d.Current != nil {
		all = append(all, d.Current.Items...)
	}
	for _, it := range all {
		if it.Kind == record.ItemRegisterOwed {
			t.Errorf("the list was rendered before the span it depends on: %q", it.What)
		}
	}
	// THE FIRST READ IS THE AUDIT, AND THE REPORT TEXT JUST HANDED IS ITS TEXT: once delivered, the
	// audit is a note on the standing, not an item queued again.
	audit := false
	for _, it := range all {
		audit = audit || it.Kind == record.ItemAudit
	}
	if d.Current != nil || !audit {
		t.Errorf("a lens handed its first report text was handed %+v as current, audit noted %v — want nothing queued and the audit on its standing", d.Current, audit)
	}
}

// deliveredOf is the delivery handed under preamble.
func deliveredOf(t *testing.T, text, preamble string) seatDelivery {
	t.Helper()
	body, ok := strings.CutPrefix(text, preamble)
	if !ok {
		t.Fatalf("handed under another preamble than %q:\n%s", preamble[:40], text)
	}
	var d seatDelivery
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("what was handed is not a delivery (%v):\n%s", err, body)
	}
	return d
}

// A CONFIGURATION THAT SEATS SEVERAL GETS NOTHING, AND NOTHING IS THE HONEST ANSWER.
// blue-lane seats every lane, so only a lane's own register can say which one sat. A list addressed to a guessed seat would be worse than silence:
// the seat would act on another seat's work.
func TestAConfigurationSeatingSeveralIsHandedNothing(t *testing.T) {
	dir := newRun(t)
	var forSeat bytes.Buffer
	if err := Write(Sitting{RunDir: dir, Phase: Open, AgentID: "agent_01", AgentType: "frank-exchange-of-views:blue-lane", TranscriptPath: ""}, &forSeat); err != nil {
		t.Fatal(err)
	}
	if forSeat.Len() != 0 {
		t.Errorf("a configuration that seats every lane was handed a list anyway:\n%s", forSeat.String())
	}
}

// THE CLOSING END SAYS NOTHING TO THE SEAT. SubagentStop may not speak at all — an emission there
// re-invokes the seat, nine firings measured — so the writer must not produce text on that phase
// even though it holds the record and could.
func TestTheClosingEndRendersNothing(t *testing.T) {
	dir := newRun(t)
	var forSeat bytes.Buffer
	if err := Write(Sitting{RunDir: dir, Phase: Close, AgentID: "agent_01", AgentType: "frank-exchange-of-views:red-lens-evidence", TranscriptPath: ""}, &forSeat); err != nil {
		t.Fatal(err)
	}
	if forSeat.Len() != 0 {
		t.Errorf("the closing end wrote to the seat's channel:\n%s", forSeat.String())
	}
}

// "I COULD NOT TELL" AND "NOTHING IS OPEN TO YOU" MUST NEVER BE THE SAME BYTES.
//
// A render that failed and delivered nothing would read to the seat as a clean board — the plausible
// zero this repository keeps finding. So the failure is stated, in the seat's own channel, and says
// what it is NOT.
func TestAnUnreadableListSaysSoRatherThanReadingEmpty(t *testing.T) {
	// A record that cannot be opened: the projection fails, and the seat is told so.
	dir := newRun(t)
	if err := os.WriteFile(filepath.Join(dir, "records", "record.db"), []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	var forSeat bytes.Buffer
	injectWorkList(mustRun(t, dir), "agent_01", "frank-exchange-of-views:red-lens-evidence", "", &forSeat)
	out := forSeat.String()
	for _, want := range []string{"COULD NOT BE READ", "NOT the same as nothing being open"} {
		if !strings.Contains(out, want) {
			t.Errorf("the failure does not say %q — a seat would read it as a clean board:\n%s", want, out)
		}
	}
	if strings.Contains(out, dispatchArrived[:40]) {
		t.Errorf("a failed render carried the preamble that says the list arrived:\n%s", out)
	}
}
