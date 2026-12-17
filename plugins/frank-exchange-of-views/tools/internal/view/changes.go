package view

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// THE DIFF STACK, MADE READABLE (#268 → #267).
//
// `edit` has appended a `blue_edit` event since 0.27.0 and NO PROJECTION RENDERED IT.
// The record's most detailed channel — every span blue replaced, with its reason — was
// written by one seat and read by nobody.
//
// It matters now because estoppel cannot be adjudicated on evidence nobody can see. Red
// answers "did blue fix R1-1?" from the report text the tool delivers it and INFERS. A
// decontextualized diff misleads on research prose, which is why a lens's delivery hands it the
// whole report at its first sitting and its full re-read, and every edit since its pin as the
// whole paragraphs it touched, before and after. This view does not replace that delivery; it
// turns the follow-up question into a COMPARISON: here is the fix red required, and here
// is the change blue actually made, side by side, for the first time.
//
// Two forms, because they answer different questions:
//
//   - UNSCOPED — every recorded edit in record order, grouped by the sitting that made it. A
//     navigation hint: what moved, who
//     moved it, and which gap each edit claims to answer.
//   - SCOPED to a gap (--id) — the comparison. Red's required_fix and acceptance check
//     above the changes recorded against them — blue's, and the bench's where a ruling for the
//     raiser applied the raiser's text — with the exact old→new spans.

// changesMD renders the blue_edit stack. gapID "" is the unscoped form.
//
// THE EDITS ARE record.ChangesOf's, the selection the --json form marshals, so the two renderings
// of one call cannot hold different edits.
func changesMD(in Input, gapID string) ([]byte, error) {
	sel, err := record.ChangesOf(in.Run, gapID)
	if err != nil {
		return nil, err
	}
	if sel.Gap != nil {
		return changesForGap(sel), nil
	}

	out := []string{
		"# changes — RENDERED PROJECTION (source of truth: the record, records/record.db)",
		"",
		"Every recorded change to the report — each edit, and each anchor retired from a",
		"sentence the report keeps — in record order, grouped by the sitting that made it (`seat #N` is that",
		"seat's Nth sitting). This is a navigation hint, not",
		"a substitute for reading the report: a diff decontextualizes research prose, which is why a lens",
		"audits the report text its work list delivers — the whole report, or each edit since its pin as",
		"the whole paragraphs it touched, before and after. To put red's required_fix and blue's actual change side by",
		"side, scope it — `show changes --id <gap>`.",
		"",
	}
	// THE GROUP IS THE SITTING, not an epoch: what a reader catching up wants is "since this seat's
	// previous sitting" — so the heading changes when the editing seat or its sitting ordinal does.
	// The ordinal is the sitting the record holds the edit in (events.sitting): an edit filed under a
	// register that names a repaired sitting is grouped under the sitting it names rather than under a
	// heading of its own.
	var group string
	n, total := 0, len(sel.Edits)
	for _, ed := range sel.Edits {
		if g := fmt.Sprintf("`%s` #%d", ed.Seat, ed.Sitting); g != group {
			group, n = g, 0
			out = append(out, "## "+g, "")
		}
		n++
		answers := "_no gap — blue's own_"
		if id := ed.Answers; id != "" {
			answers = "answers **" + id + "**"
		}
		out = append(out, fmt.Sprintf("- **#%d** (event %d) `%s` %s · %s — %s",
			n, ed.EventID, ed.Seat, answers, what(ed), ed.Reason))
	}
	if total == 0 {
		// SAID, NOT IMPLIED. An empty section reads as "nothing to show"; on a run past
		// epoch 0 it means blue changed the report through no recorded path, or did not
		// respond at all. Both are defects, and neither should look like formatting.
		out = append(out, "_No recorded edits. On a run past epoch 0 that is itself a defect:",
			"either blue answered nothing, or the report moved outside blue's `edit`._", "")
	} else {
		out = append(out, "", fmt.Sprintf("_%d recorded change(s)._", total), "")
	}

	// THE TWO NUMBERS THAT FALSIFY THE DESIGN, in opposite directions (#267 stage 4).
	//
	// DECLINE RATE — blue may apply red's concrete proposal, counter-edit, or dispute.
	// Applying is instant and free; a counter-edit costs an epoch and invites re-audit. The
	// cheapest path is always compliance, so a run where blue NEVER declines is manufacturing
	// agreement rather than earning it — the same pathology this axis exists to fix, inverted.
	//
	// ESTOPPEL REJECTIONS — how often red tried to raise a fresh gap against text it
	// prescribed itself. Zero could mean red is behaving, and it could mean the guard's
	// 40-character overlap floor is not catching the shape; it is a signal to read, never a
	// score to celebrate. Both are printed even at zero, because an absent number reads as
	// "not measured" and that is exactly how a dead measurement survives.
	offered, applied, declined := record.DeclineStatsOf(in.Events, record.GapsByID(in.Gaps))
	estoppel := record.EstoppelRejectionsOf(in.Events)
	out = append(out, "## Measurements", "",
		fmt.Sprintf("- **Concrete proposals**: %d offered · %d applied verbatim · %d declined (blue counter-edited or disputed) · %d unanswered",
			offered, applied, declined, offered-applied-declined),
		fmt.Sprintf("- **Estoppel rejections**: %d — mints refused because their location was text the minting lens prescribed and blue applied verbatim", estoppel),
		"")
	if offered > 0 && declined == 0 {
		out = append(out, "> Blue declined NONE of red's concrete proposals this run. Applying is the cheapest path,",
			"> so a zero decline rate is what manufactured agreement looks like — read it as a question",
			"> about the proposals, not as evidence that they were all right.", "")
	}
	return []byte(strings.Join(out, "\n")), nil
}

// changesForGap is the comparison form: what red required, then the changes recorded against it.
func changesForGap(sel record.ChangesJSON) []byte {
	g := sel.Gap
	out := []string{
		fmt.Sprintf("# changes answering %s — RENDERED PROJECTION", g.ID),
		"",
		"## What red required",
		"",
	}
	if fix := g.RequiredFix; fix != "" {
		out = append(out, fix, "")
	} else {
		// A gap may legitimately carry no prescription — red states the defect and
		// leaves the remedy to blue. Naming that is not the same as an empty field.
		out = append(out, "_No required_fix was prescribed — red stated the defect and left the remedy to blue._", "")
	}
	// The CONCRETE proposal, when red made one. Shown as the diff blue could apply
	// verbatim — and labelled with what applying it costs and does not cost, because the
	// cheapest path is always compliance and that gradient should be visible, not felt.
	if fn := g.FixNew; fn != "" {
		out = append(out,
			"**Red proposed exact text** (`fix_basis: "+g.FixBasis+"` — red stated this against the live document, so it applies cleanly):",
			"",
			"```diff",
			"- "+oneLine(g.Location),
			"+ "+oneLine(fn),
			"```",
			"",
			"Blue is NOT obliged to apply it. Three paths stay open: apply it verbatim, counter-edit with",
			"blue's own fix, or dispute. Applying is the cheapest, which is exactly why declining has to",
			"stay a real option — a run in which blue never declines is manufacturing agreement, not earning it.",
			"")
	}
	if check := g.AcceptanceCheck; check != "" {
		out = append(out, "**Acceptance check** (what red runs at re-audit): "+check, "")
	}
	if problem := g.Problem; problem != "" {
		out = append(out, "**The defect**: "+problem, "")
	}

	// A FATE OR A PART NAMING THE GAP is blue's answer to a gap about an inquiry or the question: no
	// report text changes, so it is listed beside the edits rather than among them.
	if len(sel.FatesAndParts) > 0 {
		out = append(out, fmt.Sprintf("## Fates and parts blue recorded naming it (%d)", len(sel.FatesAndParts)), "")
		for _, f := range sel.FatesAndParts {
			noun := "inquiry " + f.ID + " recorded " + f.Word
			if f.Kind == "part" {
				noun = "question part " + f.ID + " recorded " + f.Word
			}
			out = append(out, fmt.Sprintf("- (event %d) `%s` #%d · %s — %s", f.EventID, f.Seat, f.Sitting, noun, f.Reason))
		}
		out = append(out, "")
	}
	if len(sel.Edits) == 0 {
		out = append(out,
			"## Changes recorded against it: NONE",
			"",
			"_No seat recorded an edit or an anchor's retire answering this gap. That is not proof",
			"nothing changed — an edit or a retire that omitted `--answers` is invisible here — but it is",
			"the honest state of the join, and the unscoped `show changes` lists every change including",
			"the unattributed ones._", "")
		return []byte(strings.Join(out, "\n"))
	}

	// A CHANGE IS NAMED BY THE SEAT THAT RECORDED IT (record.SeatName): the bench's ruling for the
	// raiser writes the raiser's edit or retire under the bench's seat (plans/findings-fold.md §III.B0).
	var by []string
	for _, e := range sel.Edits {
		if n := record.SeatName(e.Seat); !slices.Contains(by, n) {
			by = append(by, n)
		}
	}
	out = append(out, fmt.Sprintf("## Changes %s recorded against it (%d)", strings.Join(by, " and "), len(sel.Edits)), "")
	for i, e := range sel.Edits {
		reason := "**" + capitalized(record.SeatName(e.Seat)) + "'s reason**: " + e.Reason
		if e.Retired != "" {
			out = append(out,
				fmt.Sprintf("### %d. `%s` #%d · %s", i+1, e.Seat, e.Sitting, what(e)),
				"",
				reason,
				"",
				"The sentence it stood on stays word for word: "+oneLine(e.Old),
				"")
			continue
		}
		out = append(out,
			fmt.Sprintf("### %d. `%s` #%d · %s", i+1, e.Seat, e.Sitting, delta(e.Old, e.New)),
			"",
			reason,
			"",
			"```diff",
			"- "+oneLine(e.Old),
			"+ "+oneLine(e.New),
			"```",
			"")
	}
	return []byte(strings.Join(out, "\n"))
}

// capitalized is s with its first letter upper-cased, as a label opening a line names a seat.
func capitalized(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// what names a change: a retire by the anchor it took off a kept sentence, named by its
// kind's noun, an edit by its size change.
func what(e record.EditJSON) string {
	if e.Retired != "" {
		return "retired " + record.EvidenceNoun(e.Retired) + " " + e.Retired + ", its sentence kept"
	}
	return delta(e.Old, e.New)
}

// delta reports the size change in CHARACTERS (runes, not bytes) — the unit a seat reading
// prose thinks in, and the one that does not make a multi-byte character look like an edit.
func delta(old, new string) string {
	d := utf8.RuneCountInString(new) - utf8.RuneCountInString(old)
	switch {
	case d > 0:
		return fmt.Sprintf("+%d chars", d)
	case d < 0:
		return fmt.Sprintf("%d chars", d)
	default:
		return "same length"
	}
}

// oneLine flattens a span onto a single line so the diff block stays a diff block.
//
// NOTHING IS ELIDED. A truncated span is exactly the decontextualized evidence this view
// exists to stop red reasoning from — a long edit is long, and the reader who wants it
// short can read the reason instead.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
