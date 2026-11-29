package cli

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// A REMANDED GAP ON A GAP WHOSE SUBJECT IS CLOSED HAS TWO ROADS: its author proposes to close it, and its
// raiser closes it; each takes the remand's item off the author's list, which blocks until then. The
// subject is closed by its minter or the bench, before the remand or after it.
func TestARemandedGapOnAClosedGapHasRoads(t *testing.T) {
	for _, closed := range []struct {
		by     string
		before bool
	}{{"minter", true}, {"minter", false}, {"bench", true}, {"bench", false}} {
		for _, road := range []string{"propose", "raiser"} {
			name := closed.by + " after the remand, " + road
			if closed.before {
				name = closed.by + " before the remand, " + road
			}
			t.Run(name, func(t *testing.T) {
				runDir := acceptRun(t)
				g, err := mintQuote(t, runDir, "G", acceptS+".")
				if err != nil {
					t.Fatal(err)
				}
				seedCastWith(t, runDir, lensSeat, otherLens)
				asSeat(t, runDir, otherLens, "register")
				g2, err := mintOnGap(t, runDir, otherLens, "on", g)
				if err != nil {
					t.Fatal(err)
				}
				// sit dispatches seat engaged on gap and opens its sitting.
				sit := func(seat, gap string) {
					t.Helper()
					if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "red-chair"},
						&recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String(seat), GapIds: []string{gap}}); err != nil {
						t.Fatal(err)
					}
					if out, err := run(t, "register", "--run", runDir, "--seat-id", seat); err != nil {
						t.Fatalf("%s's sitting: %v\n%s", seat, err, out)
					}
				}
				for range 6 { // the author leaves the gap unanswered to impasse
					sit(lensSeat, g2)
				}
				verified := []string{"--verified-by", lensSeat, "--verified-with", "a read of the record", "--verified-against", "the gap as it stands", "--reason", "the subject stands closed"}
				closeSubject := func() {
					t.Helper()
					if closed.by == "minter" {
						sit(lensSeat, g)
						asSeat(t, runDir, lensSeat, append([]string{"close", "--id", g, "--as", "not_a_defect"}, verified...)...)
						return
					}
					d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
					conveneBench(t, runDir, g)
					if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
						t.Fatalf("the bench's close of %s: %v\n%s", g, err, out)
					}
				}
				if closed.before {
					closeSubject()
				}
				d := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				conveneBench(t, runDir, g2)
				if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "look again"); err != nil {
					t.Fatalf("the remand: %v\n%s", err, out)
				}
				if !closed.before {
					closeSubject()
				}
				sit(lensSeat, g2)
				blocks := func() bool {
					t.Helper()
					w, err := record.WorkOfSeat(runtest.Open(t, runDir), "lens", lensSeat)
					if err != nil {
						t.Fatal(err)
					}
					for _, it := range w.Sitting.Open {
						if it.Blocks && it.Kind == record.ItemKind(record.BlockerRemandOwed) && strings.Contains(it.What, g2) {
							return true
						}
					}
					return false
				}
				if !blocks() {
					t.Fatalf("the remand of %s does not block its author's list", g2)
				}
				if road == "propose" {
					asSeat(t, runDir, lensSeat, append([]string{"motion", "docket", "file", "close", "--id", g2, "--as", "moot"}, verified...)...)
				} else {
					sit(otherLens, g2)
					asSeat(t, runDir, otherLens, append([]string{"close", "--id", g2, "--as", "moot"}, verified...)...)
				}
				if blocks() {
					t.Errorf("the remand of %s still blocks its author's list", g2)
				}
			})
		}
	}
}
