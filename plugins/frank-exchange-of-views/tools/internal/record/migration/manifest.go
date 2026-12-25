// Package migration is the record a migration leaves in the run it published: the manifest at
// inputs/migration.json, its shape, and the one reader every other party uses to ask "is this run a
// migration, and of what".
//
// It is DATA ONLY and imports nothing of the record. Two parties read it — feov-migrate, which
// writes it, and capture, which states it — and only the first may link the migration itself:
// internal/record/migrate links into feov-migrate and no other binary (scripts/pluginparity), so a
// reader of the manifest reads it from here.
package migration

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ManifestName is where a migrated run says what it is. inputs/ because that is where a
// run's provenance lives (run-config.json is the precedent), and a FIELD-bearing file
// because other machinery acts on it — capture's "migrated from" row reads these fields,
// never prose.
const ManifestName = "migration.json"

// Manifest records what a migration did, in fields a writer could have refused.
type Manifest struct {
	// SourcePath is where the old record was read from, as given.
	SourcePath string `json:"source_path"`
	// SourceHash is the LOGICAL hash: sha256 over the event stream as read. The per-file
	// hashes below are byte hashes of what was on disk, labelled as such — the same record
	// hashes differently across WAL checkpoint states, which is why both exist.
	SourceHash  string       `json:"source_hash"`
	SourceFiles []SourceFile `json:"source_files"`
	ToolVersion string       `json:"tool_version"`
	// EventSchema is the epoch the migrated record was WRITTEN at — the migrating binary's. SourceEpoch
	// is the one the source stated, absent when the source predates the field, which is the record a
	// migration most exists for. The pair is what makes "the migration moved the epoch" a fact a
	// reader can check instead of an intention: the destination's stored epoch is this field, and the
	// distance travelled is only legible beside where it started.
	EventSchema int  `json:"event_schema"`
	SourceEpoch *int `json:"source_epoch,omitempty"`
	// RunConfig is what the channel copy did to inputs/run-config.json, the one channel file it does
	// not copy verbatim; absent when the source held no such file.
	RunConfig *RunConfigTranslation `json:"run_config,omitempty"`
	// SeatTurns is how many per-turn measurements were carried across. Zero is a real answer — a run
	// whose capture never went has none — and it is a stated zero rather than an absent field, because
	// a dropped carry and an uncaptured run produce the same empty timing view downstream.
	SeatTurns  int            `json:"seat_turns"`
	MigratedAt string         `json:"migrated_at"`
	In         map[string]int `json:"events_in"`
	Out        map[string]int `json:"events_out"`
	Refusals   []Refusal      `json:"refusals,omitempty"`
	// StatedFills are the values the migration SUPPLIED that the source did not hold: where the
	// source predates a field and no value can say "never recorded" in its own terms — an enum has
	// no such word — and where the tool stamps a field the source held a different value in. Each
	// names where it was written, the slug, the value and why, so the fill is on the record rather
	// than posing as what the archive said.
	StatedFills []StatedFill `json:"stated_fills,omitempty"`
	// ClassTranslations is each archived class slug some mint carried that resolved through an
	// authored row of migrate's gapclass.go — a merged or dropped registry class, or a coined slug —
	// with the GapClass word it became and how many mints carried it. A slug that is a current word
	// respelled (`report-voice`) has no row: the fold states it already. Empty is stated as [].
	ClassTranslations []ClassTranslation `json:"class_translations"`
	// SupersededOutcomes is each source outcome a later outcome replaced, which the replay did not
	// write (migrate/outcomes.go): the record holds one outcome, the latest. Empty is stated as [].
	SupersededOutcomes []SupersededOutcome `json:"superseded_outcomes"`
	Accepted           map[string]string   `json:"accepted_losses,omitempty"`
	// LostActs is each archived act written as no event because the write refuses it and no
	// translation can make it stand: an accepted loss, one row per act, its word's reason in
	// Accepted. An archived close or spot-check that its sitting
	// holds no delivery of report text for is one (record.DeliveredTextRefusal).
	LostActs []Refusal         `json:"lost_acts,omitempty"`
	IDs      map[string]string `json:"ids,omitempty"` // archived id or finding label -> migrated id
	// GapAnchors is what bringing the run's gaps onto anchors did: rewrites per shape, and by name the
	// gaps whose quote never placed (they read gone) and those placed by the fallback.
	GapAnchors GapPlacement `json:"gap_anchors"`
	// ReportOrder is what became of the order of the report's text (migrate's order.go): no_report,
	// in_order, reordered, or as_written for a text out of order that reordering the parts does not
	// replay.
	ReportOrder string `json:"report_order"`
	// ProseRewrites counts, per field, the archived ids rewritten inside a seat's own wording. Such
	// a rewrite cannot tell a reference from a subject word that spells the same — "Q1 revenue" —
	// so the count is stated, and zero is stated too: an absent count and a migration that rewrote
	// no prose would otherwise be the same bytes.
	ProseRewrites map[string]int `json:"prose_rewrites"`
	// Rewritten is each of those rewrites with the text around it, for a reader who judges them —
	// the archive's golden list is read from it.
	Rewritten  []ProseRewrite `json:"-"`
	Serialized map[string]int `json:"serialized_instances,omitempty"` // instance seat -> events moved after instance 1
	// DroppedPlanBlockers is how many archived reading blockers of a stored plan named a reading of a
	// source its lens found and left the plan: a found source's debt is keyed on a sentence the stored
	// plan does not hold (migrate's planids.go). A stated zero: an absent count and a migration that
	// dropped none would otherwise be the same bytes.
	DroppedPlanBlockers int `json:"dropped_plan_blockers"`
	// QuotelessReadings is the source id of each reading whose quote held nothing but a finding's
	// token and a dropped label's, written as no event: with the tokens gone it quotes no report text
	// (EventSchema 86). A stated empty list where there is none.
	QuotelessReadings []int64 `json:"quoteless_readings"`
	// SettledEdits is the source id of each edit written as no event because its change already
	// stands: a finding's token had held a terminator outside an earlier edit's span, this edit removed
	// it, and without the token the earlier edit took it, so no stray stands for it to remove
	// (EventSchema 86). A stated empty list where there is none.
	SettledEdits []int64 `json:"settled_edits"`
	// UnowedEngagements is the source id of each blue engagement written as no event because its
	// sitting owes no engagement on the record as migrated (EventSchema 86). A stated empty list where
	// there is none.
	UnowedEngagements []int64 `json:"unowed_engagements"`
	// ToolEngagements is the source id of each blue engagement written under the harness, with its gaps
	// and pin unchanged: the tool engages blue's next sitting, and no seat writes a dispatch row but the
	// chair (EventSchema 89).
	ToolEngagements []int64 `json:"tool_engagements"`
	// UnchangedAnswers is the source id of each edit, retire, citation or computation written without
	// the gap it named as its answer: the act changes nothing that gap is about (record's subject check,
	// EventSchema 86). The act is kept. A stated empty list where there is none.
	UnchangedAnswers []int64 `json:"unchanged_answers"`
	// ReasonAnswers is each edit written answering the gap its reason names, whose subject it changes,
	// where it answered none once its own answer was asked (record's reason rule, EventSchema 86). A
	// stated empty list where there is none.
	ReasonAnswers []ReasonAnswer `json:"reason_answers"`
	// DocumentChecks is each mint written with check kind `document` because no citation or computation
	// can answer a gap on its subject (record.UnanswerableCheck, EventSchema 86). A stated empty list
	// where there is none.
	DocumentChecks []DocumentCheck `json:"document_checks"`
	// SupersedeLinks is Translation 7 (EventSchema 86): every archived mint that superseded a gap, and
	// what it became — an amend of the chain's first gap, or its own gap with the link dropped and why.
	// A stated empty list where there is none.
	SupersedeLinks []SupersedeLink `json:"supersede_links"`
	// RekeyedAnchors is the source id of each Anchor an amended successor placed on its own marker,
	// written as no event: the successor kept its first gap's location, whose marker stands there
	// (Translation 7). A stated empty list where there is none.
	RekeyedAnchors []int64 `json:"rekeyed_anchors"`
	// AmendedAncestorActs is the source id of each close or regrade naming a gap an amended link
	// restated, written after the successor's mint, as no event: the successor is that gap now, and
	// its own acts go on answering it (Translation 7). A stated empty list where there is none.
	AmendedAncestorActs []int64 `json:"amended_ancestor_acts"`
	// ReasonlessPartChecks is the source id of each question part check that states no reason, written
	// as no event: a check is the logic lens's judgement with its reason, and nothing is synthesized
	// for a reason its seat never gave (EventSchema 88). The part it judged reads unchecked on the
	// migrated record. A stated empty list where there is none.
	ReasonlessPartChecks []int64 `json:"reasonless_part_checks"`
	// Dockets is Translations 3 and 4's residue (EventSchema 86): the source ids written as no event
	// because the bench convenes on a docketing the dispatch writes and sides with a party's stated
	// position. Each list is stated empty where there is none.
	Dockets DocketResidue `json:"dockets"`
	// Unclassified names empty old tables no decomposition rule could place — noise, but
	// noise on the record rather than in a log nobody keeps.
	Unclassified []string `json:"unclassified_tables,omitempty"`
	// Discarded names the shard-era sittings the era's own reader would have dropped
	// (winner-per-seat), with the count of keys the winner never rewrote — the genuine loss.
	Discarded []DiscardedSitting `json:"discarded_sittings,omitempty"`

	// MissingArtifacts names each computation (or re-run) the record holds whose stored program or
	// output the source run did not hold, with where it was looked for. Nothing is written in its
	// place: the migrated run's evidence document says the artifact is missing.
	MissingArtifacts []string `json:"missing_artifacts,omitempty"`
	// Warnings are what the publish could not guarantee — a directory whose sync failed. They arise
	// after the manifest is written, so they are never part of it; feov-migrate prints each.
	Warnings []string `json:"-"`
}

// RunConfigTranslation is what the migration changed in the run's configuration file: each key the
// configuration no longer declares, dropped; an archived class-tier pair, reshaped into the per-seat
// `seats`; and the epoch key, which states the epoch the migrated
// record is written at (Manifest.EventSchema) whatever the source's file stated there.
type RunConfigTranslation struct {
	// Dropped is each dropped key with its value as the source wrote it. Empty is stated as {}.
	Dropped map[string]json.RawMessage `json:"dropped"`
	// Reshaped is each class-tier key (`model`, `judgmentModel`) the source stated, with its value as
	// the source wrote it; the copy states the seats they stood for under `seats` instead. Absent
	// where the source stated neither.
	Reshaped map[string]json.RawMessage `json:"reshaped,omitempty"`
	// SourceEventSchema is the value the source's file stated under `eventSchema`, as written —
	// absent where it stated none. A source record that states no epoch of its own (a shard-era
	// record, a database predating the field) leaves this the one statement of the source's epoch.
	SourceEventSchema json.RawMessage `json:"source_event_schema,omitempty"`
}

// SourceFile names one file the source was read from, with the hash of its bytes AS FOUND.
// These are file hashes, labelled as such; the manifest's source hash is the LOGICAL one
// (hash over the event stream as read), because file bytes differ across WAL checkpoint
// states of the same record.
type SourceFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Refusal is one event the replay could not land, with the words of whichever layer refused
// it — the registry, or the current write path's own validation. Refusals are the tool's
// OUTPUT: an old record may hold acts that were legal under the rules of their day, and
// each refusal class gets decided in review. There is no flag that skips validation.
type Refusal struct {
	OldID int64  `json:"old_id"`
	Word  string `json:"word"`
	Err   string `json:"error"`
}

// StatedFill is one value the migration supplied that its source did not hold.
type StatedFill struct {
	Where string `json:"where"` // "mint <gap_id>": a mint whose migrated class_material is not the source's
	Slug  string `json:"slug"`
	Value string `json:"value"`
	Why   string `json:"why"`
}

// SupersededOutcome is one source outcome the replay did not write, and the one that replaced it.
type SupersededOutcome struct {
	OldID        int64  `json:"old_id"`
	Seat         string `json:"seat"`    // the source's seat id, as written
	Verdict      string `json:"verdict"` // the dropped outcome's verdict, as the record spells it
	SupersededBy int64  `json:"superseded_by"`
}

// ClassTranslation is one archived class slug an authored row carried onto a GapClass word.
type ClassTranslation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Mints int    `json:"mints"`
}

// GapPlacement is what bringing an archived run's placements onto anchors did (F-c): each Anchor
// added and each rewrite counted by its shape, and by name the gaps with no place in the report — a
// quote that never placed, or an anchor an edit's replacement holds no prose sentence to carry —
// and those placed by the fallback. The shapes are named where each is counted.
type GapPlacement struct {
	Shapes      map[string]int `json:"shapes,omitempty"`
	NeverPlaced []string       `json:"never_placed,omitempty"`
	Fallback    []string       `json:"fallback,omitempty"`
	// SectionMissing is each section gap about a heading of blue's text that the report did not hold,
	// or held twice, at its mint (Translation 6): it takes no token.
	SectionMissing []string `json:"section_missing,omitempty"`
}

// ProseRewrite is one archived id rewritten inside a seat's own wording: the field, the id as
// archived, the id it became, and the text around it as the source wrote it.
type ProseRewrite struct {
	Field   string `json:"field"`
	Old     string `json:"old"`
	New     string `json:"new"`
	Context string `json:"context"`
}

// DiscardedSitting is one superseded dispatch the era's own reader would have dropped, kept
// VISIBLE: the seat, the sitting, how many events it held, and how many of its keys the
// winning sitting never rewrote — the part that is genuine loss rather than a retry's echo.
type DiscardedSitting struct {
	Seat            string `json:"seat"`
	Nonce           string `json:"nonce"`
	Events          int    `json:"events"`
	UnrewrittenKeys int    `json:"unrewritten_keys"`
}

// Write lands the manifest in the migrated run's inputs/.
func (m *Manifest) Write(runDir string) error {
	dir := filepath.Join(runDir, "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ManifestName), append(b, '\n'), 0o644)
}

// ReadManifest reports whether a run is a migration, and of what. The nil, nil return is
// the honest common case — a native run — and it is DISTINGUISHABLE from an unreadable
// manifest, which is an error: a run that says it is a migration and cannot say of what
// must not read as native.
func ReadManifest(runDir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(runDir, "inputs", ManifestName))
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s is present and unreadable — a run that claims to be a migration and cannot say of what must not read as native: %w", ManifestName, err)
	}
	return &m, nil
}

// DocketResidue is the archived bench acts and arguments Translations 3 and 4 write as no event, by
// source id, one list per reason (EventSchema 86).
type DocketResidue struct {
	// Opinions is each bench opinion: the engine convened the bench there and no party stated a
	// position the bench could side with, so its gap reads as the opinion found it.
	Opinions []int64 `json:"opinions"`
	// PartyDockets is each docket motion no dispatch filed (a chair's by hand, a minter's own, blue's)
	// and its ruling: a motion stores an act, and these stored none.
	PartyDockets []int64 `json:"party_dockets"`
	// EndedRulings is each ruling of a docketing a Close of its gap had ended before it.
	EndedRulings []int64 `json:"ended_rulings"`
	// BenchRegrades is each regrade the bench wrote of its own: the bench writes no grade of its own.
	BenchRegrades []int64 `json:"bench_regrades"`
	// SpotChecks is each spot-check naming a gap the bench's dropped close had closed, which is open
	// on the migrated record.
	SpotChecks []int64 `json:"spot_checks"`
	// InquiryChecks is each inquiry check whose inquiry only gaps the bench's dropped closes had closed
	// hold wanting on the migrated record, which refuses a check while one stands.
	InquiryChecks []int64 `json:"inquiry_checks"`
	// RestatedClosings is each closing a party filed on a docketing or proposal it had already argued:
	// a party states its position once per docketing (record.RestatedClosingRefusal).
	RestatedClosings []int64 `json:"restated_closings"`
}

// ReasonAnswer is one archived edit and the gap migrate wrote as its answer.
type ReasonAnswer struct {
	// OldID is the edit's source id; Gap the gap its reason names, as migrated.
	OldID int64  `json:"old_id"`
	Gap   string `json:"gap"`
}

// DocumentCheck is one archived mint and the check kind the source held.
type DocumentCheck struct {
	// OldID is the mint's source id; Gap the gap as migrated; Was its archived check kind.
	OldID int64  `json:"old_id"`
	Gap   string `json:"gap"`
	Was   string `json:"was"`
}

// SupersedeLink is one archived supersede link and what Translation 7 made of it.
type SupersedeLink struct {
	// OldID is the source id of the mint that carried the link.
	OldID int64 `json:"old_id"`
	// Successor is the gap id the mint named itself; Ancestor the gap it superseded, as migrated.
	Successor string `json:"successor"`
	Ancestor  string `json:"ancestor"`
	// Outcome is what the link became: `amended` (an Amend of Ancestor, with a Regrade where the
	// grades differ, and every later reference to Successor re-keyed to Ancestor), or the reason it
	// dropped, the successor standing as its own gap: `cross_seat`, `closed_ancestor`, `moved_field`
	// or `absent_ancestor`.
	Outcome string `json:"outcome"`
	// Regraded is whether the amend was written with a regrade.
	Regraded bool `json:"regraded,omitempty"`
	// Moved names the fixed fields a `moved_field` link's successor changed.
	Moved []string `json:"moved,omitempty"`
}
