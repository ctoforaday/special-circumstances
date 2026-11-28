package recordsql

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// hookSeat is the envelope a harness bracket, a close and an admission are written under.
const hookSeat = "harness"

// sittingRecord is a record of openings, closes, admissions and report reads, written through Insert.
type sittingRecord struct {
	t  *testing.T
	db *sql.DB
	n  int32
}

func newSittingRecord(t *testing.T) *sittingRecord { return &sittingRecord{t: t, db: store(t)} }

// add inserts body under seat's envelope and returns its events.id.
func (r *sittingRecord) add(seat string, typ recordpb.EventType, body proto.Message) int64 {
	r.t.Helper()
	id, err := r.try(seat, typ, body)
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

// try is add, returning the insert's refusal.
func (r *sittingRecord) try(seat string, typ recordpb.EventType, body proto.Message) (int64, error) {
	r.t.Helper()
	ev := event(r.t, r.n, typ, body)
	ev.SeatId = proto.String(seat)
	ev.Key = proto.String(fmt.Sprintf("%s:act:#%d", seat, r.n))
	r.n++
	return Insert(r.db, ev)
}

// bracket is the harness's bracket of agent on seat: it opens a sitting of seat, or joins the one
// that agent's earlier bracket on that seat opened.
func (r *sittingRecord) bracket(agent, seat string) int64 {
	return r.add(hookSeat, recordpb.EventType_EVENT_TYPE_SITTING_OPEN,
		&recordpb.SittingOpen{AgentId: proto.String(agent), AgentType: proto.String("t"), SeatId: proto.String(seat)})
}

// register is seat's register under agent ("" for none): it opens a sitting, or joins the one that
// agent's bracket on the seat opened.
func (r *sittingRecord) register(seat, agent string) int64 {
	b := &recordpb.Register{ToolVersion: proto.String("v")}
	if agent != "" {
		b.AgentId = proto.String(agent)
	}
	return r.add(seat, recordpb.EventType_EVENT_TYPE_REGISTER, b)
}

func (r *sittingRecord) close(agent string) int64 {
	return r.add(hookSeat, recordpb.EventType_EVENT_TYPE_SITTING_CLOSE, &recordpb.SittingClose{AgentId: proto.String(agent)})
}

func (r *sittingRecord) admit(agent string) int64 {
	return r.add(hookSeat, recordpb.EventType_EVENT_TYPE_ENVELOPE_ADMITTED, &recordpb.EnvelopeAdmitted{AgentId: proto.String(agent)})
}

// read is a completed delivery to seat, its text cut at head (any event's id: the column references events).
func (r *sittingRecord) read(seat string, head int64) int64 {
	return r.add(seat, recordpb.EventType_EVENT_TYPE_REPORT_READ, &recordpb.ReportRead{Head: proto.Int64(head)})
}

// uphold is the bench upholding a position that names lens.
func (r *sittingRecord) uphold(motion, lens string) int64 {
	return r.add("lead-judge", recordpb.EventType_EVENT_TYPE_MOTION_RULE, &recordpb.MotionRule{
		MotionId: proto.String(motion), Opinion: proto.String("the objection holds"),
		Ruling: &recordpb.MotionRule_Position{Position: &recordpb.PositionHearing{
			Ruling: recordpb.PositionRuling_POSITION_RULING_UPHELD.Enum(), Lens: proto.String(lens), Direction: proto.String("read it whole")}}})
}

// sittingStateRefreshDiff is SittingStateRefreshDiff of db, the test failing where it cannot be asked.
func sittingStateRefreshDiff(t *testing.T, db *sql.DB) string {
	t.Helper()
	d, err := SittingStateRefreshDiff(db)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// openingsOffTheSittingsView is how many rows sitting_opened and the sittings view do not share: an
// opening, and the seat that owns it, is the sittings view's, and sitting_opened states it again to
// read the opening's rank, epoch and agent beside it in one join.
func openingsOffTheSittingsView(t *testing.T, db *sql.DB) int {
	t.Helper()
	const opened, sittings = `SELECT "sitting_id", "seat_id" FROM "sitting_opened"`, `SELECT "id", "seat_id" FROM "sittings"`
	var n int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM (` + opened + ` EXCEPT ` + sittings + `)) + (SELECT count(*) FROM (` + sittings + ` EXCEPT ` + opened + `))`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// sittingIs is a truth about the stored sitting an opening made: cond over its sitting_state row. A
// sitting with no row is no truth.
func sittingIs(id *int64, cond string) string {
	return fmt.Sprintf(`SELECT %s FROM "sitting_state" WHERE "sitting_id" = %d`, cond, *id)
}

// deliveryIs is a truth about the stored delivery a report read made: cond over its seat_delivery row.
func deliveryIs(id *int64, cond string) string {
	return fmt.Sprintf(`SELECT %s FROM "seat_delivery" WHERE "event_id" = %d`, cond, *id)
}

// stored is a truth about the stored tables as a whole.
func stored(cond string) string { return `SELECT ` + cond }

// sittingStep is one act on the fixture record and what the stored tables must hold after it.
type sittingStep struct {
	act   func()
	holds func() []string
}

const (
	lensX = "red-lens-logic"
	lensY = "red-lens-evidence"
)

// sittingStateSteps is a record that moves every column of sitting_state and seat_delivery through
// every trigger, one act per step, with the state each act leaves: the shapes no archived run holds
// among them — an opening with no agent, one agent opening on two seats, an agent opening again after
// its own close, a report read in no sitting.
func sittingStateSteps(r *sittingRecord) []sittingStep {
	var x0, x1, x1join, x2, x3, y1, x4, x5, c1, c2, x6, x7 int64
	var d0, d1, d2, d3, d4, d5, dChair, up int64
	at := func(v *int64) string { return fmt.Sprint(*v) }
	const fresh = `"next_opening" IS NULL AND NOT "closed" AND NOT "admitted"`
	return []sittingStep{
		// A REPORT READ IN NO SITTING: the seat has opened none. It is a delivery, in no sitting, and a
		// lens's first is the whole report.
		{func() { d0 = r.read(lensX, 1) }, func() []string {
			return []string{deliveryIs(&d0, `"seat_id" = '`+lensX+`' AND "sitting_id" IS NULL AND "head" = 1 AND "whole" = 1`),
				stored(`(SELECT count(*) FROM "sitting_state") = 0`)}
		}},
		// AN OPENING WITH NO AGENT is a sitting, sat through, with no end.
		{func() { x0 = r.register(lensX, "") }, func() []string {
			return []string{sittingIs(&x0, `"seat_id" = '`+lensX+`' AND "sitting" = 1 AND "agent_id" IS NULL AND "sat_through" AND `+fresh)}
		}},
		// A BRACKET OPENS THE SEAT'S NEXT SITTING, which ends the one before it; the latest keeps a NULL
		// next opening.
		{func() { x1 = r.bracket("a1", lensX) }, func() []string {
			return []string{sittingIs(&x0, `"next_opening" = `+at(&x1)+` AND "sat_through" AND NOT "closed"`),
				sittingIs(&x1, `"seat_id" = '`+lensX+`' AND "sitting" = 2 AND "agent_id" = 'a1' AND NOT "sat_through" AND `+fresh)}
		}},
		// A REGISTER JOINING ITS AGENT'S BRACKET opens nothing and changes nothing.
		{func() { x1join = r.register(lensX, "a1") }, func() []string {
			return []string{stored(`(SELECT count(*) FROM "sitting_state") = 2 AND NOT EXISTS (SELECT 1 FROM "sitting_state" WHERE "sitting_id" = ` + at(&x1join) + `)`),
				sittingIs(&x1, `NOT "sat_through" AND `+fresh)}
		}},
		// The second delivery of a lens, in a sitting not yet sat through: the first, in no sitting,
		// counts, and one is fewer than two.
		{func() { d1 = r.read(lensX, 1) }, func() []string {
			return []string{deliveryIs(&d1, `"sitting_id" = `+at(&x1)+` AND "whole" = 1`)}
		}},
		// CLOSED, THEN ADMITTED AFTER A NUDGE: the first stop closes the sitting and it is sat through;
		// the admission after it admits the same sitting; a second stop changes nothing.
		{func() { r.close("a1") }, func() []string {
			return []string{sittingIs(&x1, `"closed" AND NOT "admitted" AND "sat_through" AND "next_opening" IS NULL`)}
		}},
		{func() { r.admit("a1") }, func() []string {
			return []string{sittingIs(&x1, `"closed" AND "admitted" AND "sat_through"`)}
		}},
		{func() { r.close("a1") }, func() []string {
			return []string{sittingIs(&x1, `"closed" AND "admitted" AND "sat_through" AND "next_opening" IS NULL`), sittingIs(&x0, `NOT "closed" AND NOT "admitted"`)}
		}},
		// ONE AGENT WITH TWO OPENINGS ON ONE SEAT: its close is the later sitting's, and the earlier one,
		// ended by the later opening before any close, is neither closed nor sat through.
		{func() { x2 = r.register(lensX, "a2") }, func() []string {
			return []string{sittingIs(&x1, `"next_opening" = `+at(&x2)+` AND "closed" AND "admitted" AND "sat_through"`),
				sittingIs(&x2, `"sitting" = 3 AND "agent_id" = 'a2' AND NOT "sat_through" AND `+fresh)}
		}},
		{func() { x3 = r.register(lensX, "a2") }, func() []string {
			return []string{sittingIs(&x2, `"next_opening" = `+at(&x3)+` AND NOT "closed" AND NOT "sat_through"`),
				sittingIs(&x3, `"sitting" = 4 AND NOT "sat_through" AND `+fresh)}
		}},
		{func() { r.close("a2") }, func() []string {
			return []string{sittingIs(&x2, `NOT "closed" AND NOT "admitted" AND NOT "sat_through" AND "next_opening" IS NOT NULL`),
				sittingIs(&x3, `"closed" AND NOT "admitted" AND "sat_through" AND "next_opening" IS NULL`)}
		}},
		// The third delivery: two earlier ones stand in sat-through sittings (none, and x1), so it is
		// the changes; x2's sitting holds none.
		{func() { d2 = r.read(lensX, 1) }, func() []string {
			return []string{deliveryIs(&d2, `"sitting_id" = `+at(&x3)+` AND "whole" = 0`)}
		}},
		// ONE AGENT OPENING ON TWO SEATS: its close is the later opening's, and BOTH sittings are sat
		// through — each seat's next opening is still to come — so the close reaches every sitting the
		// agent opened, not its latest alone. Its admission admits the later one.
		{func() { y1 = r.register(lensY, "a3") }, func() []string {
			return []string{sittingIs(&y1, `"seat_id" = '`+lensY+`' AND "sitting" = 1 AND NOT "sat_through" AND `+fresh), sittingIs(&x3, `"next_opening" IS NULL`)}
		}},
		{func() { x4 = r.register(lensX, "a3") }, func() []string {
			return []string{sittingIs(&x3, `"next_opening" = `+at(&x4)+` AND "closed" AND "sat_through"`),
				sittingIs(&x4, `"sitting" = 5 AND NOT "sat_through" AND `+fresh), sittingIs(&y1, `"next_opening" IS NULL AND NOT "sat_through"`)}
		}},
		{func() { r.close("a3") }, func() []string {
			return []string{sittingIs(&y1, `NOT "closed" AND "sat_through" AND "next_opening" IS NULL`), sittingIs(&x4, `"closed" AND "sat_through" AND "next_opening" IS NULL`)}
		}},
		{func() { r.admit("a3") }, func() []string {
			return []string{sittingIs(&y1, `NOT "closed" AND NOT "admitted" AND "sat_through"`), sittingIs(&x4, `"closed" AND "admitted"`)}
		}},
		// A CLOSE AFTER THE SEAT'S NEXT OPENING closes the sitting and does not sit it through: the
		// sitting ended, unclosed, when the seat opened its next.
		{func() { c1 = r.bracket("a4", lensY) }, func() []string {
			return []string{sittingIs(&y1, `"next_opening" = `+at(&c1)+` AND "sat_through"`), sittingIs(&c1, `"sitting" = 2 AND NOT "sat_through" AND `+fresh)}
		}},
		{func() { c2 = r.bracket("a5", lensY) }, func() []string {
			return []string{sittingIs(&c1, `"next_opening" = `+at(&c2)+` AND NOT "closed" AND NOT "sat_through"`)}
		}},
		{func() { r.close("a4") }, func() []string {
			return []string{sittingIs(&c1, `"closed" AND NOT "admitted" AND NOT "sat_through" AND "next_opening" IS NOT NULL`), sittingIs(&c2, `NOT "closed" AND NOT "sat_through"`)}
		}},
		{func() { r.admit("a4") }, func() []string {
			return []string{sittingIs(&c1, `"closed" AND "admitted" AND NOT "sat_through"`), sittingIs(&c2, `NOT "admitted"`)}
		}},
		// lensY's first delivery, in a sitting it has not sat through.
		{func() { d3 = r.read(lensY, 1) }, func() []string {
			return []string{deliveryIs(&d3, `"seat_id" = '`+lensY+`' AND "sitting_id" = `+at(&c2)+` AND "whole" = 1`)}
		}},
		// AN OPENING WITH NO AGENT ENDS THE SEAT'S PREVIOUS SITTING, which was not closed: it is over and
		// not sat through, and the delivery it holds does not count toward the lens's two whole
		// deliveries, so the next is its first again.
		{func() { x5 = r.register(lensY, "") }, func() []string {
			return []string{sittingIs(&c2, `"next_opening" = `+at(&x5)+` AND NOT "closed" AND NOT "sat_through"`),
				sittingIs(&x5, `"agent_id" IS NULL AND "sat_through" AND "sitting" = 4 AND `+fresh)}
		}},
		{func() { d4 = r.read(lensY, 1) }, func() []string {
			return []string{deliveryIs(&d4, `"sitting_id" = `+at(&x5)+` AND "whole" = 1`), deliveryIs(&d3, `"whole" = 1`)}
		}},
		// A seat that is no lens holds a delivery with no whole.
		{func() { r.register("red-chair", "") }, func() []string { return nil }},
		{func() { dChair = r.read("red-chair", 1) }, func() []string {
			return []string{deliveryIs(&dChair, `"seat_id" = 'red-chair' AND "sitting_id" IS NOT NULL AND "whole" IS NULL`)}
		}},
		// AN UPHELD POSITION NAMING THE LENS makes its next delivery the whole report again, and the one
		// after that the changes.
		{func() { up = r.uphold("P-1", lensX) }, func() []string { return []string{stored(`(SELECT count(*) FROM "seat_delivery") = 6`)} }},
		{func() { x6 = r.bracket("a6", lensX) }, func() []string {
			return []string{sittingIs(&x4, `"next_opening" = `+at(&x6)+``), stored(at(&up) + ` < ` + at(&x6))}
		}},
		{func() { d5 = r.read(lensX, 1) }, func() []string {
			return []string{deliveryIs(&d5, `"sitting_id" = `+at(&x6)+` AND "whole" = 1`)}
		}},
		{func() { r.close("a6") }, func() []string { return []string{sittingIs(&x6, `"closed" AND "sat_through"`)} }},
		{func() { r.bracket("a7", lensX) }, func() []string { return nil }},
		{func() { d5 = r.read(lensX, 1) }, func() []string { return []string{deliveryIs(&d5, `"whole" = 0`)} }},
		// AN AGENT THAT OPENS AGAIN AFTER ITS OWN CLOSE AND ADMISSION opens a sitting that holds neither: a
		// close or an admission is a sitting's only when it follows that sitting's opening. The sitting
		// the agent closed keeps both.
		{func() { x7 = r.register(lensX, "a4") }, func() []string {
			return []string{sittingIs(&x7, `"agent_id" = 'a4' AND NOT "sat_through" AND `+fresh),
				sittingIs(&c1, `"closed" AND "admitted" AND NOT "sat_through"`)}
		}},
	}
}

// THE STORED SITTING STATE IS THE RULES', AFTER EVERY APPEND, ON EVERY SHAPE. Each step's act leaves
// the state the fixture states for it, and the stored rows, kept append by append through the
// triggers, are sitting_refresh's and the recomputed deliveries: asserted after each append, because a
// row stale between two appends that a later append repairs is a row some reader read wrong.
func TestTheStoredSittingStateIsTheRules(t *testing.T) {
	r := newSittingRecord(t)
	for i, step := range sittingStateSteps(r) {
		step.act()
		if d := gapStateHolds(t, r.db, step.holds()); d != "" {
			t.Errorf("after step %d the stored state is not the one the step leaves:\n%s", i, d)
		}
		if d := sittingStateRefreshDiff(t, r.db); d != "" {
			t.Fatalf("after step %d the stored state is not the rules asked of the whole record:\n%s", i, d)
		}
		if n := openingsOffTheSittingsView(t, r.db); n != 0 {
			t.Fatalf("after step %d sitting_opened and the sittings view differ in %d opening(s) or owning seat(s)", i, n)
		}
		// THE WRITE PATH'S LATEST SITTING IS THE OWNER RULE'S: LatestSitting asks openingOwnerSQL's
		// rule as two indexed lookups, and every non-opening joins the sitting it names.
		for _, seat := range []string{lensX, lensY, "red-chair", hookSeat} {
			open, rank, err := LatestSitting(r.db, seat)
			var want, wantRank sql.NullInt64
			if qerr := r.db.QueryRow(`SELECT o."sitting_id", o."sitting" FROM "sitting_opened" o
			    WHERE o."sitting_id" = (SELECT max(x."sitting_id") FROM "sitting_opened" x WHERE x."seat_id" = ?)`, seat).Scan(&want, &wantRank); qerr != nil && qerr != sql.ErrNoRows {
				t.Fatal(qerr)
			}
			if err != nil || open != want || rank != wantRank.Int64 {
				t.Fatalf("after step %d LatestSitting(%s) = %v rank %d (%v); the latest opening sitting_opened gives the seat is %v rank %d", i, seat, open, rank, err, want, wantRank.Int64)
			}
		}
	}
	// THE FIXTURE HOLDS EVERY SHAPE IT CLAIMS: a sitting with no agent, one not sat through, one closed
	// and not admitted, a delivery in no sitting, whole and partial deliveries, and one that is no lens's.
	for name, q := range map[string]string{
		"a sitting with no agent":              `SELECT count(*) FROM "sitting_state" WHERE "agent_id" IS NULL`,
		"a sitting not sat through":            `SELECT count(*) FROM "sitting_state" WHERE NOT "sat_through"`,
		"a sitting closed and not admitted":    `SELECT count(*) FROM "sitting_state" WHERE "closed" AND NOT "admitted"`,
		"a sitting over and never closed":      `SELECT count(*) FROM "sitting_state" WHERE "next_opening" IS NOT NULL AND NOT "closed" AND "agent_id" IS NOT NULL`,
		"a delivery in no sitting":             `SELECT count(*) FROM "seat_delivery" WHERE "sitting_id" IS NULL`,
		"a whole delivery":                     `SELECT count(*) FROM "seat_delivery" WHERE "whole" = 1`,
		"a delivery of the changes":            `SELECT count(*) FROM "seat_delivery" WHERE "whole" = 0`,
		"a delivery to a seat that is no lens": `SELECT count(*) FROM "seat_delivery" WHERE "whole" IS NULL`,
	} {
		var n int
		if err := r.db.QueryRow(q).Scan(&n); err != nil || n == 0 {
			t.Errorf("the fixture holds no %s: %d (%v)", name, n, err)
		}
	}
}

// THE COMPUTING VIEWS AND THE STORED ROWS AGREE ON THE FIXTURE, at every step: agent_sitting is the
// stored sittings that carry an agent and report_delivery the stored deliveries with their sittings'
// sat_through, 1 for a row in no sitting (SittingStateViewsDiff), and area_change is its rule read off
// the stored rows (areaChangeOffTheStoredRows).
func TestTheStoredSittingStateIsTheViewsOnTheFixture(t *testing.T) {
	r := newSittingRecord(t)
	r.add(hookSeat, recordpb.EventType_EVENT_TYPE_CAST, &recordpb.Cast{SeatIds: []string{lensX, lensY}})
	part := r.add("blue-respond", recordpb.EventType_EVENT_TYPE_REPORT_PART, &recordpb.ReportPart{Text: proto.String("t")})
	if part != 2 {
		t.Fatalf("the report's part is event %d: the steps' sittings are numbered from the first step", part)
	}
	changes := 0
	for i, step := range sittingStateSteps(r) {
		step.act()
		d, err := SittingStateViewsDiff(r.db)
		if err != nil || d != "" {
			t.Fatalf("after step %d the computing views and the stored rows differ (%v):\n%s", i, err, d)
		}
		n, off := areaChangeOffTheStoredRows(t, r.db)
		if off != 0 {
			t.Fatalf("after step %d area_change and its rule over the stored rows differ in %d row(s)", i, off)
		}
		changes += n
	}
	if changes == 0 {
		t.Error("area_change held no row at any step: its rule over the stored rows was compared with nothing")
	}
}

// areaChangeOffTheStoredRows is how many rows area_change holds, and how many it and its rule read off
// the stored rows (StoredAreaChangeSQL) do not share.
func areaChangeOffTheStoredRows(t *testing.T, q interface {
	QueryRow(string, ...any) *sql.Row
}) (rows, off int) {
	t.Helper()
	const view = `SELECT * FROM "area_change"`
	stored := `SELECT * FROM (` + StoredAreaChangeSQL() + `)`
	if err := q.QueryRow(`SELECT (SELECT count(*) FROM "area_change"),
	    (SELECT count(*) FROM (`+view+` EXCEPT `+stored+`)) + (SELECT count(*) FROM (`+stored+` EXCEPT `+view+`))`).Scan(&rows, &off); err != nil {
		t.Fatal(err)
	}
	return rows, off
}

// THE COMPARISONS WITH THE VIEWS SEE A STORED ROW THE VIEWS DO NOT COMPUTE, on each pair — the views
// diff's two and area_change's: a comparison that reports nothing on a record it was shown wrong
// measures nothing.
func TestTheSittingViewsDiffReportsEachPair(t *testing.T) {
	r := newSittingRecord(t)
	r.add(hookSeat, recordpb.EventType_EVENT_TYPE_CAST, &recordpb.Cast{SeatIds: []string{lensX}})
	a := r.bracket("a1", lensX)
	part := r.add("blue-respond", recordpb.EventType_EVENT_TYPE_REPORT_PART, &recordpb.ReportPart{Text: proto.String("t")})
	r.read(lensX, part)
	r.add("blue-respond", recordpb.EventType_EVENT_TYPE_REPORT_PART, &recordpb.ReportPart{Text: proto.String("u")})
	if d, err := SittingStateViewsDiff(r.db); err != nil || d != "" {
		t.Fatalf("before any drift (%v): %s", err, d)
	}
	var changes int
	if err := r.db.QueryRow(`SELECT count(*) FROM "area_change"`).Scan(&changes); err != nil || changes != 2 {
		t.Fatalf("area_change holds %d row(s) (%v), want the two parts: its pair would compare nothing", changes, err)
	}
	for _, c := range []struct {
		name, pair string
		stmts      []string
	}{
		{"a sitting's end", "agent_sitting", []string{fmt.Sprintf(`UPDATE "sitting_state" SET "closed" = 1 WHERE "sitting_id" = %d`, a)}},
		{"a delivery's whole", "report_delivery", []string{`DROP TRIGGER "seat_delivery_is_append_only_update"`, `UPDATE "seat_delivery" SET "whole" = 0`}},
		{"a lens's pin", "area_change", []string{fmt.Sprintf(`UPDATE "sitting_state" SET "sat_through" = 1 WHERE "sitting_id" = %d`, a)}},
	} {
		tx, err := r.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range c.stmts {
			if _, err := tx.Exec(stmt); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		if c.pair == "area_change" {
			if _, off := areaChangeOffTheStoredRows(t, tx); off == 0 {
				t.Errorf("%s moved off the view, and area_change's rule over the stored rows gives the view's rows", c.name)
			}
		} else if d, err := sittingStateViewsDiff(tx); err != nil || !strings.Contains(d, c.pair+" computes ") {
			t.Errorf("%s moved off the views, and the diff names no row %s computes (%v):\n%s", c.name, c.pair, err, d)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
}

// EVERY TRIGGER IS NEEDED: with any one dropped, some step of the fixture record leaves a stored row
// the rules do not give, or a step's state does not hold. A trigger no fixture misses is a trigger
// nothing shows is right.
func TestEverySittingTriggerIsNeeded(t *testing.T) {
	triggers := []string{"seat_delivery_report_read"}
	for _, m := range sittingMarkers() {
		triggers = append(triggers, "sitting_state_"+m.table)
	}
	if len(triggers) != 5 {
		t.Errorf("%d triggers keep the stored sitting state: the fixture is written for five", len(triggers))
	}
	for _, name := range triggers {
		t.Run(name, func(t *testing.T) {
			r := newSittingRecord(t)
			if _, err := r.db.Exec(`DROP TRIGGER "` + name + `"`); err != nil {
				t.Fatal(err)
			}
			for _, step := range sittingStateSteps(r) {
				step.act()
				if sittingStateRefreshDiff(t, r.db) != "" {
					return
				}
			}
			t.Errorf("with %s dropped every step still leaves the rules' rows: no fixture shows the trigger is needed", name)
		})
	}
}

// AN OPENING IS A REGISTER OR A SITTING_OPEN, and the events table holds every other type to it: a row
// of another type whose sitting_id is its own id would be a sitting no trigger stores. THE CHECK, THE
// TRIGGERS AND THE WRITE PATH NAME THE SAME TYPES: over every event type, the CHECK admits an own-id
// sitting_id exactly where sittingMarkers carries an opening's trigger, and that is exactly where
// recordpb.SeatOpeningSitting can say the event opens a sitting.
func TestAnOpeningIsARegisterOrASittingOpen(t *testing.T) {
	db := store(t)
	insert := func(id int64, typ string, sitting any, rank int) error {
		_, err := db.Exec(`INSERT INTO "events" ("id", "seat_id", "ts", "type", "sitting_id", "sitting", "epoch") VALUES (?, 's', 't', ?, ?, ?, 0)`,
			id, typ, sitting, rank)
		return err
	}
	stores := map[string]bool{}
	for _, m := range sittingMarkers() {
		if m.opening {
			stores[m.table] = true
		}
	}
	var opener int64
	admitted := 0
	for n := range recordpb.EventType_name {
		typ := recordpb.EventType(n)
		if typ == recordpb.EventType_EVENT_TYPE_UNSPECIFIED {
			continue
		}
		word, id := recordpb.Word(typ), int64(n)
		ev := &recordpb.Event{Type: typ.Enum()}
		if typ == recordpb.EventType_EVENT_TYPE_SITTING_OPEN {
			if _, err := recordpb.SetBody(ev, &recordpb.SittingOpen{SeatId: proto.String("s")}); err != nil {
				t.Fatal(err)
			}
		}
		if _, opens := recordpb.SeatOpeningSitting(ev); opens != stores[word] {
			t.Errorf("the write path can open a sitting with a %s = %v, and a trigger stores an opening on that table = %v", word, opens, stores[word])
		}
		err := insert(id, word, id, 1)
		switch {
		case stores[word] && err != nil:
			t.Errorf("a %s whose sitting_id is its own id: %v", word, err)
		case stores[word]:
			opener = id
			admitted++
		case err == nil || !strings.Contains(err.Error(), "CHECK constraint failed"):
			t.Errorf("a %s whose sitting_id is its own id = %v, want refused by the CHECK", word, err)
		}
	}
	if admitted != len(stores) || admitted == 0 {
		t.Fatalf("%d event type(s) admitted as an opening, and %d table(s) carry an opening's trigger", admitted, len(stores))
	}
	if err := insert(1001, "log", opener, 1); err != nil {
		t.Errorf("a log joining an opening's sitting: %v", err)
	}
	if err := insert(1002, "log", nil, 0); err != nil {
		t.Errorf("a log in no sitting: %v", err)
	}
}

// ONE REPORT READ PER SEAT AND SITTING IS THE RECORD'S OWN: a second report read in a seat's sitting is
// refused by seat_delivery's unique index whoever writes it, and writes no event. A seat that has
// opened no sitting holds each of its deliveries in none, and a later sitting holds its own.
func TestASittingHoldsOneStoredDelivery(t *testing.T) {
	r := newSittingRecord(t)
	r.read(lensX, 1)
	r.read(lensX, 1)
	r.bracket("a1", lensX)
	r.read(lensX, 1)
	var before int
	if err := r.db.QueryRow(`SELECT count(*) FROM "events"`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	_, err := r.try(lensX, recordpb.EventType_EVENT_TYPE_REPORT_READ, &recordpb.ReportRead{Head: proto.Int64(1)})
	if err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed: seat_delivery.seat_id, seat_delivery.sitting_id") {
		t.Fatalf("a second report read in the sitting = %v, want refused by the unique index", err)
	}
	var events, deliveries, reads int
	if err := r.db.QueryRow(`SELECT (SELECT count(*) FROM "events"), (SELECT count(*) FROM "seat_delivery"), (SELECT count(*) FROM "report_read")`).
		Scan(&events, &deliveries, &reads); err != nil || events != before || deliveries != 3 || reads != 3 {
		t.Errorf("after the refused read: %d event(s) (%d before it), %d stored deliveries, %d report reads (%v); want none written", events, before, deliveries, reads, err)
	}
	r.read(lensY, 1)
	r.bracket("a2", lensX)
	r.read(lensX, 1)
	if d := sittingStateRefreshDiff(t, r.db); d != "" {
		t.Errorf("the stored rows are not the rules': %s", d)
	}
}

// A DELIVERY IS FIXED AT ITS REPORT READ: the stored row is neither edited nor removed.
func TestAStoredDeliveryIsAppendOnly(t *testing.T) {
	r := newSittingRecord(t)
	id := r.read(lensX, 1)
	if _, err := r.db.Exec(`UPDATE "seat_delivery" SET "whole" = 0 WHERE "event_id" = ?`, id); err == nil || !strings.Contains(err.Error(), "cannot be edited") {
		t.Errorf("editing a stored delivery = %v, want refused", err)
	}
	if _, err := r.db.Exec(`DELETE FROM "seat_delivery" WHERE "event_id" = ?`, id); err == nil || !strings.Contains(err.Error(), "cannot be removed") {
		t.Errorf("removing a stored delivery = %v, want refused", err)
	}
}

// THE REFRESH DIFF SEES WHAT A TRIGGER WOULD HAVE MISSED: a stored row moved off the rules, a stored
// row with no opening behind it, an opening with no stored row. An oracle that reports nothing on a
// record it was shown wrong measures nothing.
func TestTheSittingRefreshDiffReportsEachKindOfDrift(t *testing.T) {
	r := newSittingRecord(t)
	a := r.bracket("a1", lensX)
	b := r.bracket("a2", lensX)
	r.close("a2")
	if d := sittingStateRefreshDiff(t, r.db); d != "" {
		t.Fatalf("before any drift: %s", d)
	}
	for name, stmt := range map[string]string{
		"an end moved off the rules":        fmt.Sprintf(`UPDATE "sitting_state" SET "sat_through" = 0 WHERE "sitting_id" = %d`, b),
		"a next opening left unset":         fmt.Sprintf(`UPDATE "sitting_state" SET "next_opening" = NULL WHERE "sitting_id" = %d`, a),
		"an opening with no stored row":     fmt.Sprintf(`DELETE FROM "sitting_state" WHERE "sitting_id" = %d`, b),
		"a stored row no opening is behind": `INSERT INTO "sitting_state" VALUES (9999, 's', 1, 0, NULL, NULL, 0, 0, 1)`,
	} {
		tx, err := r.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		stored, err := rowStrings(tx, `SELECT * FROM "sitting_state" ORDER BY "sitting_id"`)
		if err != nil {
			t.Fatal(err)
		}
		ruled, err := rowStrings(tx, `SELECT * FROM "sitting_refresh" ORDER BY "sitting_id"`)
		if err != nil {
			t.Fatal(err)
		}
		if d := rowsDiff("sitting_state", stored, ruled); len(d) == 0 {
			t.Errorf("%s: the stored rows and the rules' rows are reported equal", name)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
}
