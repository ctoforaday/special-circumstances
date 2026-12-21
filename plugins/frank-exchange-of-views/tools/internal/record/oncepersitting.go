package record

import (
	"database/sql"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// THE ONCE-PER-SITTING DUTY AND THE IDEMPOTENCY KEY NOW READ THE SAME FACT, AND THAT IS THE FIX.
//
// They were ONE query, then two, and the two drifted. The duty was enforced only by a singleton
// act's key colliding, so both halves of #1002's ruling came off one number: which act this IS (an
// identifier) and which sitting it belongs to (an attribution). Splitting them gave each its own
// count of what opens a sitting, and the counts could disagree. Both now read `sitting_id`, stamped
// once at the write (#1151), so the duty asks an equality and the key asks a rank over the same
// rows. The refusal's own words ("has already recorded a %s this sitting") are true of that
// reading because the record says so rather than because two queries happened to agree.
//
// THE ACTS THIS COVERS ARE THE `singleton` SET — position, verdict and a spot_check naming no area —
// enumerated by TestTheOncePerSittingActsAreRefusedASecondTimeInOneSitting, which fails when a type
// joins that map without a row.

// oncePerSittingSQL is the standing act of this word in the seat's attributed sitting, or no row.
//
// IT ASKS FOR THE SITTING ITSELF. Every act carries the opening it belongs to as a field
// (schema.go), so "this sitting" is an equality on sitting_id rather than a window opened by
// recounting what a register means.
//
// THE COMPARISON IS `IS`, NOT `=`, AND THAT IS THE SEAT THAT NEVER OPENED ONE. Its acts carry NULL,
// and NULL = NULL is NULL — so a plain equality matches no row and the duty stops applying to
// exactly the seat with no sitting boundary to hide behind. `IS` is null-safe, which gives that
// seat the whole record as its sitting: the answer the old window reached by COALESCEing its start
// to 0, kept here rather than lost to a cleaner-looking operator.
//
// It asks for the first such act rather than a count: one row is the whole answer.
//
// A SPOT-CHECK NAMING AN AREA IS NO STANDING ACT OF ITS TYPE: it is once per area (onceInASitting), so
// one filed for an area leaves the sitting its one spot-check naming none.
const oncePerSittingSQL = `SELECT e."key" FROM "events" e
     WHERE e."seat_id" = ?1 AND e."type" = ?2
       AND e."sitting_id" IS ?3
       AND NOT EXISTS (SELECT 1 FROM "spot_check_areas" a WHERE a."event_id" = e."id")
     ORDER BY e."id" LIMIT 1`

// onceInASitting is whether a sitting holds one act of this type and body. Every singleton is, but a
// spot-check naming an area: the chair owes one for each stale area, so a sitting holds as many as it
// has areas, and a second for one area is refused because the first bore its changes (judgeSpotCheck).
func onceInASitting(typ recordpb.EventType, body proto.Message) bool {
	sc, spot := body.(*recordpb.SpotCheck)
	return singleton[typ] && !(spot && len(sc.GetAreas()) > 0)
}

// requireOncePerSitting refuses a second singleton act of this word attributed to the seat's current
// sitting. It runs inside the writing transaction, which holds the write lock from its BEGIN, so the
// read and the insert cannot straddle another write.
//
// THE FIRST STANDS FOR THE SITTING. The refusal's tail names the act that answers it and when the
// write path admits that act — the seat's next sitting — read from the table every such refusal
// reads (supersede.go).
func requireOncePerSitting(q interface {
	QueryRow(string, ...any) *sql.Row
}, seatID string, typ recordpb.EventType, body proto.Message) error {
	if !onceInASitting(typ, body) {
		return nil
	}
	word := recordpb.Word(typ)
	sitting, _, err := recordsql.LatestSitting(q, seatID)
	if err != nil {
		return fmt.Errorf("asking which sitting %s is in: %w", seatID, err)
	}
	var stands string
	switch err := q.QueryRow(oncePerSittingSQL, seatID, word, sitting).Scan(&stands); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("asking whether %s has already recorded a %s this sitting: %w", seatID, word, err)
	}
	tail := ""
	if a := SupersedingAnswer(seatID, typ, body); a != "" {
		tail = " " + a
	}
	return feov.Errorf(feov.Validation,
		"%s has already recorded a %s this sitting, and it is a once-per-sitting act — "+
			"the record keeps your first one rather than quietly replacing it.%s",
		seatID, word, tail)
}
