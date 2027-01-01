package sittingwrite

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// waitAtMost bounds the wait for a sitting to open, for one test.
func waitAtMost(t *testing.T, d time.Duration) {
	t.Helper()
	prev := openingWait
	openingWait = d
	t.Cleanup(func() { openingWait = prev })
}

// lensRun is a run whose evidence lens is owed a report of n paragraphs over whole items: with n 0 one short
// paragraph, one item.
func lensRun(t *testing.T, n int) string {
	t.Helper()
	dir := newRun(t)
	report := "# report\n\nOne paragraph.\n"
	for i := range n {
		report += fmt.Sprintf("\n## Area %d\n\nParagraph %d: %s\n", i, i, strings.Repeat("word ", 1200))
	}
	recordtest.Seed(t, dir,
		recordtest.At(t, record.HarnessSeat, "harness:cast", &recordpb.Cast{SeatIds: []string{"red-chair", "red-lens-evidence", "blue-respond", "judge"}}),
		recordtest.At(t, record.HarnessSeat, "harness:ingest", &recordpb.ReportPart{Text: proto.String(report)}),
		recordtest.At(t, "red-chair", "chair:dispatch", &recordpb.Dispatch{SeatId: proto.String("red-lens-evidence"), Pin: proto.Int64(1)}))
	return dir
}

func opening(t *testing.T, dir, agent, agentType string) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteOpening(dir, agent, agentType, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func reached(t *testing.T, dir, agent, agentType string) {
	t.Helper()
	if err := WriteOpeningReached(dir, agent, agentType); err != nil {
		t.Fatal(err)
	}
}

func nextItem(t *testing.T, dir, agent, agentType string) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteNextItem(dir, agent, agentType, "claude", &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// reads and opens count the seat's report_read rows and the agent's sitting_open rows.
func reads(t *testing.T, dir, seat string) (n int) {
	t.Helper()
	m, err := record.MergedEvents(mustRun(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Events {
		if e.GetSeatId() == seat && e.GetReportRead() != nil {
			n++
		}
	}
	return n
}

func opens(t *testing.T, dir, agent string) (n int) {
	t.Helper()
	m, err := record.MergedEvents(mustRun(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Events {
		if e.GetSittingOpen().GetAgentId() == agent {
			n++
		}
	}
	return n
}

const lensSeatID = "red-lens-evidence"

// THE EVENT'S ENTRIES RUN AT ONCE, AND EVERY ORDER HANDS THE FIRST ITEM ONCE. The opening text is asked for
// before the sitting opens, after it opened and before its standing is rendered, and after both; the seat sat
// before under another agent and never finished that delivery, so a read made too soon would be of that
// sitting. In each order one entry opens one sitting, item 1 is in the opening text and nowhere else, and
// the next call hands what follows it.
func TestTheOpeningTextIsHandedOnceInEveryOrder(t *testing.T) {
	item := func(i int) string { return fmt.Sprintf("REPORT TEXT, item %d of ", i) }
	for _, tc := range []struct {
		name       string
		paragraphs int
	}{{"one item", 0}, {"several items", 6}} {
		for _, order := range []string{"before the sitting opens", "after it opens", "counted before the standing is read"} {
			t.Run(tc.name+", "+order, func(t *testing.T) {
				dir := lensRun(t, tc.paragraphs)
				opened(t, dir, "agent_earlier", dispatchLens, "")
				var text, standing string
				switch order {
				case "before the sitting opens":
					waitAtMost(t, time.Minute)
					printed := make(chan string, 1)
					go func() {
						var out bytes.Buffer
						if err := WriteOpening(dir, "agent_01", dispatchLens, &out); err != nil {
							t.Error(err)
						}
						printed <- out.String()
					}()
					select {
					case early := <-printed:
						t.Fatalf("the opening text was cut before the agent's sitting opened:\n%s", early)
					case <-time.After(150 * time.Millisecond):
					}
					standing = opened(t, dir, "agent_01", dispatchLens, "")
					text = <-printed
					reached(t, dir, "agent_01", dispatchLens)
				case "after it opens":
					standing = opened(t, dir, "agent_01", dispatchLens, "")
					text = opening(t, dir, "agent_01", dispatchLens)
					reached(t, dir, "agent_01", dispatchLens)
				default:
					// The sitting_open is appended and its writer has not read the work list yet.
					if err := Write(Sitting{RunDir: dir, Phase: Open, AgentID: "agent_01", AgentType: dispatchLens}, nil); err != nil {
						t.Fatal(err)
					}
					text = opening(t, dir, "agent_01", dispatchLens)
					reached(t, dir, "agent_01", dispatchLens)
					var out bytes.Buffer
					injectWorkList(mustRun(t, dir), "agent_01", dispatchLens, "claude", &out)
					standing = out.String()
				}

				if !strings.HasPrefix(text, item(1)) || !strings.Contains(text, "One paragraph.") {
					t.Fatalf("the opening text is not the report's first item:\n%.600s", text)
				}
				if strings.Contains(standing, "One paragraph.") || !strings.Contains(standing, `"last_read"`) {
					t.Errorf("the standing holds report text, or no pin:\n%.900s", standing)
				}
				if n := opens(t, dir, "agent_01"); n != 1 {
					t.Errorf("%d sittings opened, want 1", n)
				}
				one := tc.paragraphs == 0
				wantReads := 0
				if one {
					wantReads = 1
				}
				if n := reads(t, dir, lensSeatID); n != wantReads {
					t.Errorf("%d deliveries on the record after the dispatch, want %d", n, wantReads)
				}
				if done := one && order == "counted before the standing is read"; strings.Contains(standing, "OPENS WITH REPORT TEXT") == done {
					t.Errorf("the delivery is complete (%v) and the standing says:\n%.900s", done, standing)
				}
				call := nextItem(t, dir, "agent_01", dispatchLens)
				switch {
				case !one && !strings.HasPrefix(call, item(2)):
					t.Errorf("the first call handed, want item 2:\n%.300s", call)
				case one && strings.Contains(call, "REPORT TEXT, item"):
					t.Errorf("the first call handed report text again:\n%.300s", call)
				}
				for range 20 {
					if call = nextItem(t, dir, "agent_01", dispatchLens); !strings.HasPrefix(call, "REPORT TEXT") {
						break
					}
				}
				if n := reads(t, dir, lensSeatID); n != 1 {
					t.Errorf("%d deliveries on the record once every item was handed, want 1", n)
				}
			})
		}
	}
}

// A ONE-ITEM DELIVERY IS COMPLETE ONCE ITS TEXT WENT OUT: nothing says so while it has only been printed, and
// then the seat's envelope and closes no longer wait, with no call of the seat's made.
func TestAnOpeningTextIsOnTheRecordOnlyOnceItWentOut(t *testing.T) {
	dir := lensRun(t, 0)
	opened(t, dir, "agent_01", dispatchLens, "")
	owed := func() bool {
		w, err := record.WorkOfSeat(mustRun(t, dir), "lens", lensSeatID)
		if err != nil {
			t.Fatal(err)
		}
		q := record.QueueOf(w)
		return len(q) > 0 && q[0].Kind == record.ItemReportText
	}
	if text := opening(t, dir, "agent_01", dispatchLens); !strings.Contains(text, "item 1 of 1 ") {
		t.Fatalf("fixture: the delivery is not one item:\n%s", text)
	}
	if n := reads(t, dir, lensSeatID); n != 0 || !owed() {
		t.Errorf("printed and not gone out: %d deliveries recorded, text owed %v", n, owed())
	}
	reached(t, dir, "agent_01", dispatchLens)
	if n := reads(t, dir, lensSeatID); n != 1 || owed() {
		t.Errorf("gone out: %d deliveries recorded, text owed %v", n, owed())
	}
	reached(t, dir, "agent_01", dispatchLens)
	if n := reads(t, dir, lensSeatID); n != 1 {
		t.Errorf("said twice, it is recorded %d times", n)
	}
	if list := nextItem(t, dir, "agent_01", dispatchLens); !strings.HasPrefix(list, dispatchArrived) {
		t.Errorf("the call after the last item handed no list:\n%.300s", list)
	}
}

// A TEXT THAT DID NOT GO OUT IS HANDED BY THE FIRST CALL, whole and from the same cut; and a text a call
// already handed is not handed again by a dispatch entry that comes late.
func TestATextThatDidNotGoOutIsHandedOnTheFirstCall(t *testing.T) {
	for _, n := range []int{0, 6} {
		dir := lensRun(t, n)
		opened(t, dir, "agent_01", dispatchLens, "")
		text := opening(t, dir, "agent_01", dispatchLens)
		if err := WriteOpening(dir, "agent_01", dispatchLens, brokenPipe{}); err == nil {
			t.Error("a text that could not be printed reported nothing")
		}
		if got := nextItem(t, dir, "agent_01", dispatchLens); got != text {
			t.Errorf("the first call handed, want the item that did not go out:\n%.300s", got)
		}
		if late := opening(t, dir, "agent_01", dispatchLens); late != "" {
			t.Errorf("a late dispatch entry handed:\n%.300s", late)
		}
	}
}

// A SITTING THAT NEVER OPENS HANDS NOTHING, STORES NOTHING AND OPENS NOTHING, and says so to the hook, though
// the seat's earlier sitting still owes its text.
func TestNoOpeningTextWithoutASitting(t *testing.T) {
	waitAtMost(t, 60*time.Millisecond)
	dir := lensRun(t, 0)
	opened(t, dir, "agent_earlier", dispatchLens, "")
	var out bytes.Buffer
	if err := WriteOpening(dir, "agent_01", dispatchLens, &out); err == nil || out.Len() != 0 {
		t.Errorf("err %v, handed:\n%s", err, out.String())
	}
	if files, _ := filepath.Glob(filepath.Join(dir, hookgate.DeliveryDir, "agent_01*")); len(files) != 0 || opens(t, dir, "agent_01") != 0 {
		t.Errorf("stored %v, %d sittings", files, opens(t, dir, "agent_01"))
	}
}

// NO SEAT BUT A LENS AND THE CHAIR WAITS OR IS HANDED ANYTHING: the others' work never opens with report text.
func TestOnlyASeatDeliveredReportTextWaitsForIt(t *testing.T) {
	waitAtMost(t, time.Millisecond) // a wait here is an error
	dir := lensRun(t, 0)
	waits := 0
	for _, agentType := range append(everySeatType(t), "Explore") {
		var out bytes.Buffer
		err := WriteOpening(dir, "agent_x", agentType, &out)
		role := ""
		if seat, ok := record.SeatOfAgentType(agentType); ok {
			role = seatclass.RoleOfSeat(seat)
		}
		if (err != nil) != (role == "lens" || role == "chair") || out.Len() != 0 {
			t.Errorf("%s (%s): err %v, handed %q", agentType, role, err, out.String())
		}
		if err != nil {
			waits++
		}
	}
	if waits < 2 {
		t.Errorf("%d configurations waited: the test has lost its subject", waits)
	}
}

// A SEAT WHOSE QUEUE OPENS WITH SOMETHING ELSE IS HANDED NO OPENING TEXT, and what its dispatch stored stands.
func TestNoOpeningTextWhereNoneIsOwed(t *testing.T) {
	dir := staleAreaRun(t)
	const chair = "frank-exchange-of-views:red-chair"
	opened(t, dir, "agent_c", chair, "")
	recordtest.Seed(t, dir, passPlan(t, "chair:plan:2"))
	w, err := record.WorkOfSeat(mustRun(t, dir), "chair", "red-chair")
	if err != nil {
		t.Fatal(err)
	}
	if q := record.QueueOf(w); len(q) == 0 || q[0].Kind == record.ItemReportText {
		t.Fatalf("fixture: the chair's queue is %+v, want one that opens with something other than text", q)
	}
	files, _ := filepath.Glob(filepath.Join(dir, hookgate.DeliveryDir, "agent_c-*.json"))
	if len(files) != 1 {
		t.Fatalf("fixture: the chair's dispatch stored %v", files)
	}
	before, _ := os.ReadFile(files[0])
	if got := opening(t, dir, "agent_c", chair); got != "" {
		t.Errorf("handed:\n%s", got)
	}
	if after, _ := os.ReadFile(files[0]); !bytes.Equal(before, after) {
		t.Errorf("the chair's delivery file moved:\n%s\n%s", before, after)
	}
}

// THE CHAIR'S OPENING TEXT IS ITS STALE AREAS' CHANGES, where its queue opens with them.
func TestTheChairsOpeningTextIsAStaleAreasChange(t *testing.T) {
	dir := staleAreaRun(t)
	const chair = "frank-exchange-of-views:red-chair"
	recordtest.Seed(t, dir, recordtest.At(t, record.HarnessSeat, "harness:ingest:2", &recordpb.ReportPart{Text: proto.String("# report\n\nTwo paragraphs.\n")}))
	opened(t, dir, "agent_c", chair, "")
	if got := opening(t, dir, "agent_c", chair); !strings.HasPrefix(got, "REPORT TEXT, item 1 of ") || !strings.Contains(got, "Two paragraphs.") {
		t.Fatalf("the chair was handed:\n%s", got)
	}
	reached(t, dir, "agent_c", chair)
	if got := nextItem(t, dir, "agent_c", chair); strings.Contains(got, "Two paragraphs.") {
		t.Errorf("the change was handed again:\n%s", got)
	}
}

// THE STANDING SAYS WHAT IS TRUE WHETHER THE OPENING TEXT CAME OR NOT.
func TestTheStandingHoldsWhetherTheOpeningTextCameOrNot(t *testing.T) {
	said := textArrives("lens")
	for _, want := range []string{"Item 1 is handed to you beside this, under `REPORT TEXT`", "and so does item 1 where it is not here"} {
		if !strings.Contains(said, want) {
			t.Errorf("the standing does not say %q: %s", want, said)
		}
	}
	if !strings.HasPrefix(reportItemPreamble, "REPORT TEXT, item %d of %d") {
		t.Errorf("the standing names a heading the item does not open with: %s", reportItemPreamble)
	}
}
