package migrate_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// AN ARCHIVED ENGAGEMENT OF BLUE'S IS WRITTEN AS THE TOOL'S (EventSchema 89). The tool engages blue's next
// sitting and no party writes a dispatch row, so the row an archive holds under blue's id goes under the
// harness with its gaps unchanged, the manifest lists it by its source id, and blue's sittings read on
// the migrated record are the archive's: the chair's row opens the epoch's dispatch and the tool's its
// second sitting. Each archive holding one that is owed is migrated here.
func TestAnArchivedEngagementOfBluesIsTheTools(t *testing.T) {
	const byBlue = `SELECT d."event_id" FROM "dispatch" d JOIN "events" e ON e."id" = d."event_id" WHERE e."seat_id" = 'blue-respond' ORDER BY d."event_id"`
	for archive, kept := range map[string]int{
		"2026-12-09_great-wall-leo-visibility.tar.gz":    1,
		"2026-12-17_great-wall-leo.tar.gz":               1,
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": 1,
	} {
		t.Run(archive, func(t *testing.T) {
			written := int64sOf(t, openRO(t, recordtest.RequireArchive(t, archive)), byBlue)
			res, dst := migrateArchive(t, archive)
			if len(res.Refusals) != 0 {
				t.Fatalf("%d refusal(s); the first: %+v", len(res.Refusals), res.Refusals[0])
			}
			if len(res.ToolEngagements) != kept {
				t.Errorf("the manifest lists %v written as the tool's, want %d", res.ToolEngagements, kept)
			}
			if listed := slices.Sorted(slices.Values(slices.Concat(res.ToolEngagements, res.UnowedEngagements))); !slices.Equal(listed, written) {
				t.Errorf("the manifest lists engagements %v, the tool's and the unowed ones together, want every one blue wrote, %v", listed, written)
			}
			m, err := record.MergedEvents(dst)
			if err != nil {
				t.Fatal(err)
			}
			tools, epochs := 0, map[string]int{}
			for _, e := range m.Events {
				d, ok := recordpb.BodyAs[*recordpb.Dispatch](e)
				if !ok {
					continue
				}
				switch e.GetSeatId() {
				case record.HarnessSeat:
					tools++
					if d.GetSeatId() != "blue-respond" || len(d.GetGapIds()) == 0 {
						t.Errorf("the tool's row engages %q on %v", d.GetSeatId(), d.GetGapIds())
					}
					epochs[fmt.Sprint(m.At.Of(e).Epoch)]++
				case "red-chair":
				default:
					t.Errorf("the migrated record holds a dispatch row of %s's", e.GetSeatId())
				}
			}
			if tools != kept {
				t.Errorf("the migrated record holds %d row(s) of the tool's, want %d", tools, kept)
			}
			for epoch, n := range epochs {
				if n != 1 {
					t.Errorf("epoch %s holds %d rows of the tool's, want one at most", epoch, n)
				}
			}
		})
	}
	// A RUN WITH NO SUCH ENGAGEMENT STATES AN EMPTY LIST, never a null one.
	if other, _ := migrateArchive(t, "2026-11-14_is-91-prime-1883.tar.gz"); other.ToolEngagements == nil || len(other.ToolEngagements) != 0 {
		t.Errorf("a run whose every engagement owed none lists %v, want a stated empty list", other.ToolEngagements)
	}
}
