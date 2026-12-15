package record

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// THE CHANGE LOG CARRIES THE CHANGE (gblock's ruling: "it's meant to have the diff").
//
// `show changes` rendered, per edit, a CHAR COUNT and blue's own prose description of what it did —
// `−106 chars` beside "Removed 'The research cost is…'". A reader auditing a repair was therefore
// taking the edited party's word for the edit, which is the one thing red's contract forbids, and the
// old/new text was in hand at the render (view/changes.go:83 reduced it to `delta()`).
//
// Measured on universe-m10: 23 of 26 `changes` reads were unscoped and got the char counts; 8 of them
// passed `--json`, which did not exist — the filters (`jq '.edits[]'`, `jq 'keys'`, `jq '.error'`)
// are a seat guessing the shape and then inspecting the refusal. Having got counts, the seat went to
// the report and grepped. Six calls to see a diff the record already held.
//
// The scoped form (`--id <gap>`) already rendered a proper diff. This is the same fact, unscoped and
// structured, so a seat can ask for all of it at once and filter it.
type ChangesJSON struct {
	// Gap is red's side of the comparison on the form scoped to one gap (--id): what the gap's mint
	// prescribed, beside the edits answering it. null on the unscoped form, which is about no one gap —
	// NOT omitempty, so the key a seat read on the page is in every document, and null says "unscoped".
	Gap *ChangesGapJSON `json:"gap"`
	// Edits is every recorded change in record order — each edit, and each retire, which takes one
	// anchor off a sentence the report keeps word for word, blue's or the bench's applying a ruling for
	// the raiser — and on the scoped form every one answering the gap. NOT omitempty: an empty list is
	// "no change recorded", which on a run past epoch 0 is itself a defect, and an absent key would read
	// as a projection that does not carry edits.
	Edits []EditJSON `json:"edits"`
	// FatesAndParts is, on the form scoped to one gap, each inquiry fate and each question part blue
	// recorded naming the gap (Inquiry.answers, QuestionPart.answers): the author's answer to a gap about
	// an inquiry or the question, which changes no report text and so is no edit. Empty on the unscoped
	// form, which lists the report's changes. NOT omitempty, as Edits.
	FatesAndParts []FateOrPartJSON `json:"fates_and_parts"`
	Counts        struct {
		Edits         int `json:"edits"`
		FatesAndParts int `json:"fates_and_parts"`
	} `json:"counts"`
}

// FateOrPartJSON is one inquiry fate or question part recorded naming a gap.
type FateOrPartJSON struct {
	EventID int64  `json:"event_id"`
	Seat    string `json:"seat"`
	Sitting int    `json:"sitting"`
	Epoch   int    `json:"epoch"`
	// Kind is "fate" (an inquiry record) or "part" (a question part's coverage or split).
	Kind string `json:"kind"`
	// ID is the inquiry's or the part's id; Word the fate or the coverage recorded.
	ID     string `json:"id"`
	Word   string `json:"word"`
	Reason string `json:"reason"`
}

// ChangesGapJSON is what a gap asks of blue now: the defect, the fix, the exact text where the lens
// prescribed one, and the check it re-audits against — its current version, the latest amend's or the
// mint's — and Versions, each amend's wording in record order. Empty strings are the gap's own empties
// — a gap with no required_fix or no prescribed text — never a field this projection failed to read.
type ChangesGapJSON struct {
	ID              string `json:"id"`
	Problem         string `json:"problem"`
	RequiredFix     string `json:"required_fix"`
	AcceptanceCheck string `json:"acceptance_check"`
	// Location and FixNew are the lens's prescribed pair, and FixBasis how far it was verified against
	// the report when it was minted. FixNew is empty where the lens prescribed no exact text.
	Location string `json:"location"`
	FixNew   string `json:"fix_new"`
	FixBasis string `json:"fix_basis"`
	// Versions is the gap's history after its mint: each amend, its event and the wording it left.
	Versions []GapVersionJSON `json:"versions"`
}

// GapVersionJSON is one amend of a gap: the event that wrote it, its reason, and the gap's wording
// once it stood (Amend.result_*).
type GapVersionJSON struct {
	EventID         int64  `json:"event_id"`
	Reason          string `json:"reason"`
	Problem         string `json:"problem"`
	RequiredFix     string `json:"required_fix"`
	AcceptanceCheck string `json:"acceptance_check"`
	FixNew          string `json:"fix_new"`
	FixBasis        string `json:"fix_basis"`
}

// EditJSON is one recorded change, with the text on both sides: an edit, or a retire (Retired), whose
// Old and New are the one sentence it kept. A cut is an edit: the anchors it took are in no field here.
type EditJSON struct {
	// EventID is the change's event, the id a spot-check's stamped changes name: the changes behind a
	// pin are those with a later id.
	EventID int64 `json:"event_id"`
	// Seat is the seat that recorded the change: a blue seat's, or the bench's where its ruling for the
	// raiser applied the raiser's text.
	Seat    string `json:"seat"`
	Sitting int    `json:"sitting"`
	Epoch   int    `json:"epoch"`
	// Answers is the gap this edit responds to, empty for an edit answering none — which is a real
	// case ("blue's own") and not a missing value.
	Answers string `json:"answers"`
	// Old and New are the spans as the seat stated them and as the tool matched them against the report.
	// They are the POINT of this projection: a reader comparing them is reading the change rather
	// than a description of it.
	Old string `json:"old"`
	New string `json:"new"`
	// Delta is New minus Old in characters, kept because it was the only thing the markdown gave and
	// a reader scanning for the big rewrites uses it.
	Delta int `json:"delta"`
	// Reason is the recording seat's account of the edit. It sits BESIDE the diff rather than instead
	// of it.
	Reason string `json:"reason"`
	// AppliedVerbatim and Accepted are how the edit came about — red's prescribed text taken as
	// given, and taken through the accept path. Estoppel is enforced on the first, on a lens's mint,
	// never on a reading's gap.
	AppliedVerbatim bool `json:"applied_verbatim"`
	Accepted        bool `json:"accepted"`
	// Retired is the anchor a retire took off a sentence it kept, whose words are Old and New alike;
	// empty on an edit.
	Retired string `json:"retired"`
}

// ChangesOf is `show changes`'s ONE SELECTION, and both its renderings read it: the JSON marshals it
// and the markdown formats it. gapID "" is the unscoped form, every recorded edit; a gap id scopes it to
// that gap's mint and the edits answering it.
//
// ONE SELECTION, BECAUSE TWO DRIFTED. The markdown selected its own edits off the event fold and the
// JSON read every row of the `change` view, and only the markdown read --id: as the judge, `show changes
// --id <gap> --json` returned all 55 edits of the run and no required_fix while the bare form beside it
// was scoped. A rendering that formats this value cannot select differently from its sibling.
//
// A QUERY, NOT A FOLD. The edits come from the `change` view, which states the clock (events.sitting, events.epoch) and
// the character delta where every reader can see them, so asking about the edits does not scale with
// the size of the whole record. The gap and its edits are read on one snapshot.
func ChangesOf(run Run, gapID string) (ChangesJSON, error) {
	out := ChangesJSON{Edits: []EditJSON{}, FatesAndParts: []FateOrPartJSON{}}
	err := readSnapshot(run, func(q recordsql.Querier) error {
		if gapID != "" {
			var g ChangesGapJSON
			var problem, fix, check, loc, fixNew, basis sql.NullString
			found := false
			if !noRecord(q) {
				var err error
				if found, err = queryRowAt(q, []any{&problem, &fix, &check, &loc, &fixNew, &basis},
					`SELECT COALESCE(a."result_problem", m."problem"), COALESCE(a."result_required_fix", m."required_fix"),
					        COALESCE(a."result_acceptance_check", m."acceptance_check"), m."location",
					        CASE WHEN a."event_id" IS NULL THEN m."fix_new" ELSE a."result_fix_new" END,
					        CASE WHEN a."event_id" IS NULL THEN m."fix_basis" ELSE a."result_fix_basis" END
					   FROM "mint" m LEFT JOIN "amend" a ON a."event_id" = (SELECT max(a2."event_id") FROM "amend" a2 WHERE a2."gap_id" = m."gap_id")
					  WHERE m."gap_id" = ?`, gapID); err != nil {
					return fmt.Errorf("reading gap %s's mint: %w", gapID, err)
				}
			}
			if !found {
				return fmt.Errorf("no gap %s on the board — --id takes a gap id (a mint created it), and a view that answered for an id nobody minted would be inventing a comparison", gapID)
			}
			g.ID, g.Problem, g.RequiredFix, g.AcceptanceCheck = gapID, problem.String, fix.String, check.String
			g.Location, g.FixNew, g.FixBasis = loc.String, fixNew.String, basis.String
			versions, err := gapVersionsAt(q, gapID)
			if err != nil {
				return err
			}
			g.Versions = versions
			out.Gap = &g
		}
		if noRecord(q) {
			return nil
		}
		// THE SCOPE IS ONE PREDICATE ON THE ROWS, "" selecting them all, so the scoped form is the
		// unscoped one narrowed and never a second query that could read the rows differently.
		rows, err := q.Query(`SELECT "event_id", "seat_id", "sitting", "epoch", "answers", "old", "new",
		    "delta", "reason", "applied_verbatim", "accepted", "retired"
		  FROM "change" WHERE ? = '' OR "answers" = ? ORDER BY "event_id"`, gapID, gapID)
		if err != nil {
			return fmt.Errorf("asking the change view: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var ed EditJSON
			// THE SCAN ORDER IS THE SELECT'S ORDER. Two same-typed neighbours swapped here compile
			// silently and put one edit's text under another's heading, so the two lists are kept
			// literally adjacent above and below.
			if err := rows.Scan(&ed.EventID, &ed.Seat, &ed.Sitting, &ed.Epoch, &ed.Answers, &ed.Old, &ed.New,
				&ed.Delta, &ed.Reason, &ed.AppliedVerbatim, &ed.Accepted, &ed.Retired); err != nil {
				return err
			}
			out.Edits = append(out.Edits, ed)
		}
		if err := rows.Err(); err != nil || gapID == "" {
			return err
		}
		out.FatesAndParts, err = fatesAndPartsAt(q, gapID)
		return err
	})
	if err != nil {
		return ChangesJSON{}, err
	}
	out.Counts.Edits, out.Counts.FatesAndParts = len(out.Edits), len(out.FatesAndParts)
	return out, nil
}

// ChangesJSONBytes renders ChangesOf as indented JSON, mirroring the other structured reads. A run
// with no record yet is an empty log, not an error: `show changes` before blue's first edit is a
// legitimate read, and the empty `edits` list is the honest answer to it.
func ChangesJSONBytes(run Run, gapID string) ([]byte, error) {
	out, err := ChangesOf(run, gapID)
	if err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// fatesAndPartsAt is each inquiry fate and question part on q's record naming gapID, in record order.
func fatesAndPartsAt(q recordsql.Querier, gapID string) ([]FateOrPartJSON, error) {
	out := []FateOrPartJSON{}
	rows, err := q.Query(`SELECT x."event_id", e."seat_id", e."sitting", e."epoch", x."kind", x."id", x."word", x."reason"
	  FROM (SELECT i."event_id" AS "event_id", 'fate' AS "kind", COALESCE(i."inquiry_id", '') AS "id", i."status" AS "word",
	               COALESCE(i."reason", '') AS "reason"
	          FROM "inquiry" i WHERE i."answers" = ?
	        UNION ALL
	        SELECT p."event_id", 'part', COALESCE(p."part_id", ''), COALESCE(p."coverage", ''), COALESCE(p."reason", '')
	          FROM "question_part" p WHERE p."answers" = ?) x
	  JOIN "events" e ON e."id" = x."event_id" ORDER BY x."event_id"`, gapID, gapID)
	if err != nil {
		return nil, fmt.Errorf("reading the fates and parts naming gap %s: %w", gapID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var f FateOrPartJSON
		if err := rows.Scan(&f.EventID, &f.Seat, &f.Sitting, &f.Epoch, &f.Kind, &f.ID, &f.Word, &f.Reason); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// gapVersionsAt is gapID's amends on q's record, in record order, each with the wording it stamped.
func gapVersionsAt(q recordsql.Querier, gapID string) ([]GapVersionJSON, error) {
	out := []GapVersionJSON{}
	rows, err := q.Query(`SELECT "event_id", "basis", COALESCE("result_problem", ''), COALESCE("result_required_fix", ''),
	    COALESCE("result_acceptance_check", ''), COALESCE("result_fix_new", ''), COALESCE("result_fix_basis", '')
	  FROM "amend" WHERE "gap_id" = ? ORDER BY "event_id"`, gapID)
	if err != nil {
		return nil, fmt.Errorf("reading gap %s's amends: %w", gapID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var v GapVersionJSON
		if err := rows.Scan(&v.EventID, &v.Reason, &v.Problem, &v.RequiredFix, &v.AcceptanceCheck, &v.FixNew, &v.FixBasis); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
