package migrate

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite" // the module's own driver; opened directly, never through recordsql.Open

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migration"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatturn"
)

// dbSiblings is the FILE SET a SQLite record is. The database alone is not the record: the
// plan's audit measured the archived record.db reading clean at 691 events while 122 more —
// most of the friction events this migration exists to translate — lived only in the 3.1 MB
// -wal beside it. A truncated source is the plausible-zero shape, so the set is copied
// together and SQLite replays the WAL on the copy.
var dbSiblings = []string{"record.db", "record.db-wal", "record.db-shm"}

// SQLiteSource reads a former-vocabulary record.db. It operates on a COPY: the originals are
// never opened, because opening a database can checkpoint its WAL and the archive is the raw
// record.
type SQLiteSource struct {
	db    *sql.DB
	files []migration.SourceFile
	// unclassified names tables the decomposition rules cannot place. Empty ones are noise
	// (a body table of a word no event used reads identically); one holding rows is refused
	// at read, because rows nobody can attribute are events nobody replays.
	unclassified []string
	// lists are the list tables the schema has, as "word.field" (HoldsList).
	lists map[string]bool
	// words are the event types the source's vocabulary declares, read by Events (HoldsWord).
	words map[string]bool
}

// OpenSQLite copies the record's file set from recordsDir into scratchDir and opens the copy.
func OpenSQLite(recordsDir, scratchDir string) (*SQLiteSource, error) {
	if _, err := os.Stat(filepath.Join(recordsDir, dbSiblings[0])); err != nil {
		return nil, fmt.Errorf("no %s in %s: %w", dbSiblings[0], recordsDir, err)
	}
	if err := os.MkdirAll(scratchDir, 0o755); err != nil {
		return nil, err
	}
	s := &SQLiteSource{}
	for _, name := range dbSiblings {
		from := filepath.Join(recordsDir, name)
		st, err := os.Stat(from)
		if os.IsNotExist(err) {
			continue // a checkpointed record legitimately has no -wal/-shm
		} else if err != nil {
			return nil, err
		}
		sum, err := copyHashing(from, filepath.Join(scratchDir, name))
		if err != nil {
			return nil, err
		}
		s.files = append(s.files, migration.SourceFile{Name: name, SHA256: sum, Bytes: st.Size()})
	}
	// A plain open, read-write ON THE COPY: SQLite needs write access to replay the WAL, and
	// replaying it is the point. Its locks are OFD locks like the record's: the lock mode is
	// process-wide and recordsql's init sets it, which this package's import of recordsql links.
	db, err := sql.Open("sqlite", filepath.Join(scratchDir, dbSiblings[0]))
	if err != nil {
		return nil, err
	}
	s.db = db
	return s, nil
}

func copyHashing(from, to string) (string, error) {
	in, err := os.Open(from)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *SQLiteSource) Files() []migration.SourceFile { return s.files }
func (s *SQLiteSource) Close() error                  { return s.db.Close() }

// Events reads the whole old record, mirroring the schema generator's decomposition in
// reverse: body table per word, `<word>_<field>` list tables (event_id/ord/value),
// `<word>_<arm>` oneof arm tables (event_id primary key).
func (s *SQLiteSource) Events() ([]OldEvent, error) {
	words, err := s.vocabulary()
	if err != nil {
		return nil, err
	}
	s.words = words
	evs, err := s.envelopes()
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*OldEvent, len(evs))
	for i := range evs {
		byID[evs[i].ID] = &evs[i]
	}
	tables, err := s.tables()
	if err != nil {
		return nil, err
	}
	// A body table is named for its MESSAGE, not its word — the `verdict` word's body lives
	// in `round_verdict` (message RoundVerdict). Where the word survives, the current schema
	// is the authority on that spelling; a retired word's table is its own name, and a
	// renamed message under a kept word would surface below as a row-bearing table nobody
	// can place — loud, not folded.
	byTable := map[string]string{}
	for w := range words {
		byTable[tableForWord(w)] = w
	}
	for _, t := range tables {
		if err := s.classify(t, byTable, byID); err != nil {
			return nil, err
		}
	}
	return evs, nil
}

func tableForWord(word string) string {
	if fd, ok := recordpb.BodyField(word); ok {
		return recordsql.TableName(fd.Message())
	}
	return word
}

// vocabulary is the OLD record's own event-type set: the enum_event_type table where the
// record carries one, else the distinct types actually written. The fallback is sound for
// classification because a side table can only be misread as a body table (or vice versa)
// when its word holds rows, and rows imply the word appears in events.
func (s *SQLiteSource) vocabulary() (map[string]bool, error) {
	words := map[string]bool{}
	rows, err := s.db.Query(`SELECT "value" FROM "enum_event_type"`)
	if err != nil {
		rows, err = s.db.Query(`SELECT DISTINCT "type" FROM "events"`)
		if err != nil {
			return nil, fmt.Errorf("reading the old vocabulary: %w", err)
		}
	}
	defer rows.Close()
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		words[w] = true
	}
	return words, rows.Err()
}

func (s *SQLiteSource) envelopes() ([]OldEvent, error) {
	// THE ROUND IS READ ONLY WHERE THE RECORD HAS ONE. The envelope lost its round column
	// (plans/roundless.md §III.A.2), so a roundless-era record that predates a later table has no
	// such column — and a double-quoted identifier SQLite cannot resolve is read as a STRING
	// LITERAL, not refused, so the Scan failed on the word "round" instead of naming the cause.
	// Asked of the schema, not guessed: a roundless record carries round 0, which is what
	// serializeInstances already reads as "one round".
	var hasRound int
	if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_info('events') WHERE "name" = 'round'`).Scan(&hasRound); err != nil {
		return nil, fmt.Errorf("reading the old envelope's columns: %w", err)
	}
	round := `0`
	if hasRound > 0 {
		round = `"round"`
	}
	rows, err := s.db.Query(`SELECT "id", "seat_id", ` + round + `, "ts", "type", "key" FROM "events" ORDER BY "id"`)
	if err != nil {
		return nil, fmt.Errorf("reading the old envelope: %w", err)
	}
	defer rows.Close()
	var out []OldEvent
	for rows.Next() {
		var ev OldEvent
		var key *string
		if err := rows.Scan(&ev.ID, &ev.SeatID, &ev.Round, &ev.TS, &ev.Word, &key); err != nil {
			return nil, err
		}
		if key != nil {
			ev.Key = *key
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *SQLiteSource) tables() ([]string, error) {
	rows, err := s.db.Query(`SELECT "name" FROM "sqlite_master" WHERE "type" = 'table' ORDER BY "name"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// classify routes one table's rows to the events they belong to. The longest word that
// prefixes the name wins, so `motion_rule_docket` is an arm of the WORD `motion_rule`, not
// of `motion` — the same care, read from either end, the legacy shard regex documents.
// renamedBodyTables maps a body table an ARCHIVED record may carry to the word it recorded, for
// the messages renamed since. `round_verdict` was message RoundVerdict; the epoch left the record
// (plans/roundless.md §III.A.2) and the message is Gate, so a live record's table is `gate` and
// tableForWord already says so — this is only the old spelling, read at migration and nowhere else.
// A retired word whose table is its own name needs no row here: byTable already places it.
var renamedBodyTables = map[string]string{
	"round_verdict": "verdict",
}

func (s *SQLiteSource) classify(t string, byTable map[string]string, byID map[int64]*OldEvent) error {
	switch {
	// THE ENVELOPE, THE VOCABULARIES AND THE RECORD'S OWN METADATA ARE NOT EVENTS.
	//
	// `schema_epoch` is the shape the SOURCE was written at — one row, no event, and the one fact in
	// the database that describes the database rather than the run. It is read separately (SourceEpoch)
	// and deliberately NOT replayed: the destination is stamped with THIS binary's epoch by the write
	// path, which is what makes a migration move the epoch forward instead of carrying the old one into
	// a fresh run this binary would refuse for the same reason.
	case t == "events" || t == "schema_epoch" ||
		strings.HasPrefix(t, "sqlite_") || strings.HasPrefix(t, "enum_"):
		return nil
	// `seat_turn` is a MEASUREMENT ABOUT a seat, not an act by one: taken from outside by whoever read
	// the transcript, keyed on the agent rather than on an event, and held apart from the log for that
	// reason (AppendSeatTurns says why). So it is not classifiable as an event — and it is not
	// discardable either. It is carried verbatim by its own pass (SeatTurns, replayed in Migrate),
	// because the transcripts it was read FROM are not part of an archived run: dropping it here loses
	// the only copy, and loses it silently, since an empty decomposition reads exactly like a run whose
	// capture never went.
	case t == "seat_turn":
		return nil
	// `report_checkpoint` is the report's text as it stands, a fold of the events' report ops that the
	// write path restamps beside them. The replay writes every event through that path, so the
	// destination's checkpoint is its own fold; the source's is not carried.
	case t == "report_checkpoint":
		return nil
	// `demand_lineage` is each gap's demand lineage, a fold of the mints' rows that the write path's triggers
	// write at each mint. The replay writes every mint through those triggers, so the destination's
	// demand lineage is its own fold; the source's is not carried.
	case t == "demand_lineage":
		return nil
	// `gap_state` is each gap's stored state, which the write path's triggers refresh at every append
	// that touches the gap; `gap_dirty` and `gap_flush` are empty between appends. The replay writes
	// every event through those triggers, so the destination's gap state is its own fold; the
	// source's is not carried.
	case t == "gap_state" || t == "gap_dirty" || t == "gap_flush":
		return nil
	// `sitting_state` is each sitting's stored ends, which the write path's triggers set at every
	// opening, close and admission; `seat_delivery` is each completed delivery's stored row, which a
	// trigger writes at its report read. The replay writes every event through those triggers, so the
	// destination's rows are its own fold; the source's are not carried.
	case t == "sitting_state" || t == "seat_delivery":
		return nil
	case byTable[t] != "":
		return s.readBody(t, byID, byTable[t])
	case renamedBodyTables[t] != "":
		// A RENAMED MESSAGE UNDER A KEPT WORD — the case the comment above calls "loud, not
		// folded". Loud is right for a rename nobody wrote down; this one is written down here,
		// which is the difference between a table nobody can place and one the migration places
		// on purpose. The old table's columns are read into the CURRENT message for the word.
		return s.readBody(t, byID, renamedBodyTables[t])
	}
	owner, ownerTable, field := "", "", ""
	for bt, w := range byTable {
		if strings.HasPrefix(t, bt+"_") && len(bt) > len(ownerTable) {
			owner, ownerTable, field = w, bt, t[len(bt)+1:]
		}
	}
	if owner == "" {
		// Not the envelope, not a vocabulary, not any word's table. Empty is noise; rows are
		// events nobody can replay, and that must not fold into a clean run.
		var n int
		if err := s.db.QueryRow(fmt.Sprintf(`SELECT count(*) FROM %q`, t)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("table %q holds %d row(s) and belongs to no word this record declares — "+
				"rows nobody can attribute are events nobody replays, so this is a refusal rather than a skip", t, n)
		}
		s.unclassified = append(s.unclassified, t)
		return nil
	}
	cols, err := s.columns(t)
	if err != nil {
		return err
	}
	if isListShape(cols) {
		if s.lists == nil {
			s.lists = map[string]bool{}
		}
		s.lists[owner+"."+field] = true
		return s.readList(t, owner, field, byID)
	}
	return s.readArm(t, owner, field, byID)
}

func isListShape(cols []string) bool {
	if len(cols) != 3 {
		return false
	}
	set := map[string]bool{}
	for _, c := range cols {
		set[c] = true
	}
	return set["event_id"] && set["ord"] && set["value"]
}

func (s *SQLiteSource) columns(t string) ([]string, error) {
	rows, err := s.db.Query(`SELECT "name" FROM pragma_table_info(?)`, t)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *SQLiteSource) readBody(t string, byID map[int64]*OldEvent, word string) error {
	return s.eachRow(t, func(id int64, fields map[string]any) error {
		ev, ok := byID[id]
		if !ok {
			return fmt.Errorf("%q row for event %d, which the envelope does not hold", t, id)
		}
		if ev.Word != word {
			return fmt.Errorf("%q row for event %d, whose word is %q not %q", t, id, ev.Word, word)
		}
		ev.Fields = fields
		return nil
	})
}

func (s *SQLiteSource) readArm(t, owner, arm string, byID map[int64]*OldEvent) error {
	return s.eachRow(t, func(id int64, fields map[string]any) error {
		ev, ok := byID[id]
		if !ok {
			return fmt.Errorf("%q row for event %d, which the envelope does not hold", t, id)
		}
		if ev.Word != owner {
			return fmt.Errorf("%q row for event %d, whose word is %q not %q", t, id, ev.Word, owner)
		}
		if ev.Arms == nil {
			ev.Arms = map[string]map[string]any{}
		}
		ev.Arms[arm] = fields
		return nil
	})
}

func (s *SQLiteSource) readList(t, owner, field string, byID map[int64]*OldEvent) error {
	rows, err := s.db.Query(fmt.Sprintf(`SELECT "event_id", "ord", "value" FROM %q ORDER BY "event_id", "ord"`, t))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ord int64
		var v string
		if err := rows.Scan(&id, &ord, &v); err != nil {
			return err
		}
		ev, ok := byID[id]
		if !ok {
			return fmt.Errorf("%q row for event %d, which the envelope does not hold", t, id)
		}
		if ev.Word != owner {
			return fmt.Errorf("%q row for event %d, whose word is %q not %q", t, id, ev.Word, owner)
		}
		if ev.Lists == nil {
			ev.Lists = map[string][]string{}
		}
		ev.Lists[field] = append(ev.Lists[field], v)
	}
	return rows.Err()
}

// eachRow scans a whole event_id-keyed table, handing each row over as loose fields with
// event_id extracted and SQL NULLs omitted.
func (s *SQLiteSource) eachRow(t string, fn func(id int64, fields map[string]any) error) error {
	rows, err := s.db.Query(fmt.Sprintf(`SELECT * FROM %q ORDER BY "event_id"`, t))
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		var id int64
		fields := map[string]any{}
		for i, c := range cols {
			v := vals[i]
			if v == nil {
				continue
			}
			if c == "event_id" {
				n, ok := v.(int64)
				if !ok {
					return fmt.Errorf("%q event_id is %T, not an integer", t, v)
				}
				id = n
				continue
			}
			fields[c] = v
		}
		if err := fn(id, fields); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Unclassified lists the empty tables no rule could place, for the manifest.
func (s *SQLiteSource) Unclassified() []string {
	out := append([]string(nil), s.unclassified...)
	sort.Strings(out)
	return out
}

// HoldsList is whether the source's schema has the table of word's list field, empty or not: a
// source without it predates the field, and one with it states the field's value, none included.
func (s *SQLiteSource) HoldsList(word, field string) bool { return s.lists[word+"."+field] }

// HoldsWord is whether the source's vocabulary declares the event type word, written or not: a source
// that does not predates it. Read once Events has read the vocabulary.
func (s *SQLiteSource) HoldsWord(word string) bool { return s.words[word] }

// SourceEpoch is the event-schema epoch the source record states, and whether it states one.
//
// A record predating the field says nothing, which is not an error: that is precisely the record a
// migration exists to bring forward, and refusing to read it would make the field impossible to
// introduce. The value is reported rather than acted on — migrate translates by CONTENT, and an epoch
// that disagreed with the content would be the record lying about itself.
func (s *SQLiteSource) SourceEpoch() (int, bool) {
	var epoch int
	if err := s.db.QueryRow(`SELECT "epoch" FROM "schema_epoch" WHERE "id" = 1`).Scan(&epoch); err != nil {
		return 0, false
	}
	return epoch, true
}

// SeatTurns is the source's per-turn measurements, by agent, in turn order.
//
// These are carried rather than replayed, and the distinction is the point: a turn is not an event, so
// no translation registry has anything to say about it, and the columns mean today exactly what they
// meant when they were written. They are read here and written through AppendSeatTurns, the same path
// capture uses, so the destination's key and its refusals apply.
//
// WHY THEY ARE CARRIED AT ALL. The transcripts a turn was read from live in the client's project
// directory, not the run, so an archived run holds no copy: a migration that dropped these would
// destroy the only per-turn record the run has, and the loss would be invisible — every timing view
// would return empty, which is what a run whose capture never went also returns.
func (s *SQLiteSource) SeatTurns() (map[string][]seatturn.Turn, error) {
	rows, err := s.db.Query(`SELECT "agent_id","turn_idx","ts_ms","model","input_tokens","output_tokens",
	  "cache_read","cache_creation","is_thinking","is_tool" FROM "seat_turn" ORDER BY "agent_id","turn_idx"`)
	if err != nil {
		// An absent table is a record written before per-turn measurement existed, which is a run with
		// nothing to carry rather than a broken one.
		return nil, nil
	}
	defer rows.Close()
	out := map[string][]seatturn.Turn{}
	for rows.Next() {
		var agent string
		var t seatturn.Turn
		var thinking, tool int
		if err := rows.Scan(&agent, &t.Index, &t.TSMillis, &t.Model, &t.Input, &t.Output,
			&t.CacheRead, &t.CacheCreation, &thinking, &tool); err != nil {
			return nil, fmt.Errorf("reading a seat turn from the source record: %w", err)
		}
		t.Thinking, t.Tool = thinking == 1, tool == 1
		out[agent] = append(out[agent], t)
	}
	return out, rows.Err()
}
