package record

import (
	"database/sql"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// eventReads is a Querier that counts the record's event replays: each read of the events stream
// with its windows (recordsql.Events, through eventsAt).
type eventReads struct {
	recordsql.Querier
	n int
}

func (q *eventReads) Query(s string, args ...any) (*sql.Rows, error) {
	if strings.HasPrefix(strings.TrimSpace(s), `SELECT e."id", e."seat_id", e."ts", e."type", e."key", e."epoch"`) {
		q.n++
	}
	return q.Querier.Query(s, args...)
}

// THE STANDING ROADS ARE ONE REPLAY OF THE RECORD (#1955's speed concern; R9 finding 5). Every blue
// act that can break a standing statement reads them twice (roadsHold), so a replay per standing
// docketing multiplies each write's read by the docket's length. With three docketings standing, each
// with its raiser's road, StandingRoads reads the events once, and the roads are the ones each
// docketing's own positions state.
func TestTheStandingRoadsAreOneReplay(t *testing.T) {
	const other, third = "red-lens-logic", "red-lens-dark-side"
	b := newStage(t).cast(evLens, other, third, "red-chair", "blue-respond", "judge").ingest()
	gaps := []struct{ lens, gap, d string }{{evLens, "G1", "D1"}, {other, "G2", "D2"}, {third, "G3", "D3"}}
	for _, g := range gaps {
		b = b.register(g.lens).mint(g.lens, g.gap, "high")
	}
	for _, g := range gaps {
		b = b.register("red-chair").add("red-chair", &recordpb.Docketing{DocketingId: proto.String(g.d), GapId: proto.String(g.gap),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("impasse")})
	}
	for _, g := range gaps {
		b = b.register(g.lens).add(g.lens, &recordpb.Closing{GapId: proto.String(g.gap), Text: proto.String("the case"),
			Location: proto.String("span " + g.gap), FixNew: proto.String("new " + g.gap)})
	}
	db, err := openRunForRead(b.seed())
	if err != nil {
		t.Fatal(err)
	}
	q := &eventReads{Querier: db}
	got, err := standingRoadsAt(q)
	if err != nil {
		t.Fatal(err)
	}
	if q.n != 1 {
		t.Errorf("StandingRoads replayed the record %d times with %d docketings standing, want once", q.n, len(gaps))
	}
	if len(got) != len(gaps) {
		t.Fatalf("the roads standing = %+v, want one per docketing", got)
	}
	for i, g := range gaps {
		p, found, err := positionsAt(db, g.d)
		if err != nil || !found {
			t.Fatalf("positions of %s: found %v, %v", g.d, found, err)
		}
		want, ok := roadOf(p.Road, g.d, g.gap, p.AboutRef)
		if !ok || got[i] != want {
			t.Errorf("road %d = %+v, want %+v (its docketing's own positions)", i, got[i], want)
		}
	}
}
