package fuzz

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// sourceDemandSeed is the seed whose run is FORCED to close a `source` gap nothing answers, and a
// `source` gap minted about a citation on the lens's refuting reading, nothing answering it, each
// refused by the live-answer demand (forceSourceDemand). It is none of the other forced seeds.
//
// Left to the draw, closeGap tries a source gap's close unanswered on a coin, but only after the gap's
// lens is readied on it, and the plan readies the lens only once blue has acted on the gap: blue's
// sitting answers every engaged gap's demand (dischargeOwed) before the lens sits again, so the drawn
// close finds the demand met. MEASURED on eb4166e16: zero such closes refused across 40 runs.

// sourceDemandOpen is the open question blue's half of the forced arm writes its claim after, and
// sourceDemandClaim the claim: a sentence no other drive quotes, and whose citation no drawn drive
// takes while the arm drives (heldForTheSourceDemand), so neither of the arm's gaps meets another gap
// of its class on its sentence.
const (
	sourceDemandOpen  = "Whether the trend outlasts the sample"
	sourceDemandClaim = "Whether the sourced claim holds"
)

// sourceDemandBegun is sourceDemandStage while forcedSourceDemand drives its steps, and
// sourceDemandDriven once it has driven every one.
const (
	sourceDemandBegun  = "begun"
	sourceDemandDriven = "driven"
)

// heldForTheSourceDemand is whether anchor is the forced arm's to act on: while the arm drives its
// steps, the citation blue's half placed — and, until the arm has read that citation's label, every
// citation, since the arm cannot yet tell its own from another. Called with r.mu held.
//
// THE ARM RUNS INSIDE A LENS SITTING, WITH THE OTHER LENSES SITTING ALONGSIDE, and its lens mints about
// the citation on its refuting reading. A sibling's drawn cross-arm drive (crossArmMints) that takes
// the citation first mints a claim_contradicts_source gap quoting its sentence, and the record then
// refuses the arm's mint: one gap per class and subject. CI run 46211402647 (seed 18).
func (r *runner) heldForTheSourceDemand(anchor string) bool {
	return r.forceSourceDemand && r.sourceDemandStage == sourceDemandBegun &&
		(r.sourceDemandCite == "" || anchor == r.sourceDemandCite)
}

// forcedSourceDemand is sourceDemandSeed's arm, at the citation owner's first sitting, before any act
// of its own: blue adds sourceDemandClaim; the lens mints a `source` gap on it and closes it with nothing
// answering, which the live-answer demand refuses; blue cites the claim as the gap's answer and the
// close is admitted; the lens reads that citation as refuted and mints its `source` gap about the
// citation on the reading, whose close with nothing answering is refused the same way. That gap is
// left to the drive.
// It draws from the run's RNG only where the drawn drives it calls do.
func (r *runner) forcedSourceDemand(seatID string) {
	r.mu.Lock()
	due := r.forceSourceDemand && seatID == citationOwner && r.sourceDemandStage == ""
	if due {
		r.sourceDemandStage = sourceDemandBegun
	}
	r.mu.Unlock()
	if !due {
		return
	}
	stage := r.driveSourceDemand(seatID)
	r.mu.Lock()
	r.sourceDemandStage = stage
	r.mu.Unlock()
}

// driveSourceDemand drives forcedSourceDemand's steps and returns how far it reached:
// sourceDemandDriven, or the step that failed.
func (r *runner) driveSourceDemand(seatID string) string {
	const blue = "blue-respond"
	r.register("blue", blue)
	if _, ok := r.do("edit", blue).set("--quote", sourceDemandOpen).set("--new", sourceDemandOpen+". "+sourceDemandClaim).
		set("--reason", "fuzz: a claim added for a source to back").admit(); !ok {
		return "blue's edit adding the claim was refused"
	}
	out, err := r.exec("--json", "mint", "--seat-id", seatID, "--quote", sourceDemandClaim, "--class", mintPoolClasses[0],
		"--problem", "fuzz: a claim no source backs", "--check-kind", "source", "--check", "a source states the claim",
		"--fix", dirCounter, "--severity", "low", "--likelihood", "low", "--impact", "low",
		"--reason", "fuzz: the claim needs a source")
	var minted struct {
		Result struct {
			GapID string `json:"gap_id"`
		} `json:"result"`
	}
	if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &minted) != nil || minted.Result.GapID == "" {
		return "the source gap's mint was refused: " + firstLine(out)
	}
	id := minted.Result.GapID
	r.noteMint(seatID, id)

	if !r.demandRefused(seatID, id) {
		return "the close of source gap " + id + " with nothing answering it was not refused by its live-answer demand"
	}
	cited, ok := r.do("cite", blue).set("--quote", sourceDemandClaim).set("--url", sourceURL("/blue-shared")).set("--title", sourceTitle).
		set("--source-span", sourceBody("/blue-shared")).set("--answers", id).set("--reason", "fuzz: the source the claim needs").bare("--json").admit()
	var label struct {
		Result struct {
			Label string `json:"label"`
		} `json:"result"`
	}
	if r.afterTheDemandCiteLands != nil {
		r.afterTheDemandCiteLands()
	}
	if !ok || json.Unmarshal([]byte(strings.TrimSpace(cited)), &label) != nil || label.Result.Label == "" {
		return "blue's cite --answers " + id + " was refused or named no label: " + firstLine(cited)
	}
	r.mu.Lock()
	r.sourceDemandCite = label.Result.Label
	r.mu.Unlock()
	r.countLifecycle(func(c *lifecycleCounts) { c.sourceAnswers++ })
	if _, ok := r.admit("close", "--seat-id", seatID, "--id", id, "--as", "repaired", "--reason", "fuzz: the citation answers it",
		"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec"); !ok {
		return "the close of source gap " + id + " after blue's cite --answers was refused"
	}

	anchorID := label.Result.Label
	g, ok := r.lifecycleRead(seatID, anchorID, "refutes")
	if !ok || g == "" {
		return "the refuting reading of citation " + anchorID + ", or the source gap minted about it on the reading, was refused: " + r.actErr
	}
	if !r.demandRefused(seatID, g) {
		return "the close of source gap " + g + ", minted about the citation on the reading, with nothing answering it was not refused by its live-answer demand"
	}
	return sourceDemandDriven
}

// demandRefused is whether closer's close of gap id, driven by demandCloseRefused, was counted as
// refused by the live-answer demand.
func (r *runner) demandRefused(closer, id string) bool {
	r.mu.Lock()
	closes := r.sourceClosesRefused
	r.mu.Unlock()
	r.demandCloseRefused(closer, id)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sourceClosesRefused > closes
}

// sourceDemandForcedErr is why sourceDemandSeed's run failed its arm, or "" where it drove it or is not
// forced. Called with r.mu held.
func (r *runner) sourceDemandForcedErr() string {
	switch {
	case !r.forceSourceDemand || r.sourceDemandStage == sourceDemandDriven:
		return ""
	case r.sourceDemandStage == "":
		return "forced live-answer demand: " + citationOwner + " never sat"
	}
	return "forced live-answer demand: " + r.sourceDemandStage
}

// THE FORCED LIVE-ANSWER DEMAND RUN DRIVES BOTH REFUSALS at the citation owner's first sitting, as the
// sweep's sitting drives it (envelopeFor): the close of a `source` gap nothing answers, then, once blue's
// citation answers it and the close is admitted, the close of the `source` gap the lens mints about that
// citation on its refuting reading. With the run not forced, none of it is driven and the run owes nothing.
func TestTheSourceDemandSeedDrivesBothRefusals(t *testing.T) {
	stage := func(t *testing.T, force bool) *runner {
		t.Helper()
		r := stagedRunner(t)
		r.forceSourceDemand = force
		if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
			t.Fatalf("record the lanes' parts: %v", err)
		}
		// THE SYNTHESIS FRAMES THE PARTS, writing the open question blue's half adds its claim after.
		r.synthesize("blue-synthesize")
		if r.actErr != "" {
			t.Fatalf("the synthesis: %s", r.actErr)
		}
		return r
	}
	t.Run("forced", func(t *testing.T) {
		r := stage(t, true)
		r.mu.Lock()
		if msg := r.sourceDemandForcedErr(); !strings.Contains(msg, "never sat") {
			t.Fatalf("a forced run nothing has driven reads %q, want the sitting it never reached", msg)
		}
		r.mu.Unlock()
		r.envelopeFor(citationOwner, "")
		r.mu.Lock()
		msg, closes, minted := r.sourceDemandForcedErr(), r.sourceClosesRefused, r.reading.mintsLanded[classContradicts+"/about"]
		r.mu.Unlock()
		if msg != "" || closes < 2 || minted != 1 || r.actErr != "" {
			t.Fatalf("the forced arm reached %q: %d close(s) refused, %d gap(s) minted about the citation on the reading — want both refusals driven (%s)", msg, closes, minted, r.actErr)
		}
		// THE FIRST GAP CLOSED once blue's citation answered it.
		closed := r.closedGapIDs()
		answered := 0
		for _, g := range closed {
			if d, err := record.EvidenceDemandOf(r.run(), g); err == nil && d.Answered {
				answered++
			}
		}
		if answered == 0 {
			t.Errorf("no gap the arm minted closed with its demand answered (closed: %v)", closed)
		}
	})
	t.Run("not forced", func(t *testing.T) {
		r := stage(t, false)
		r.forcedSourceDemand(citationOwner)
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.sourceDemandStage != "" || r.sourceClosesRefused != 0 || r.sourceDemandForcedErr() != "" {
			t.Errorf("a run not forced drove the arm (stage %q, %d closes refused) or owes it", r.sourceDemandStage, r.sourceClosesRefused)
		}
	})
}

// A SIBLING LENS'S DRAWN DRIVE LEAVES THE ARM'S CITATION ALONE WHILE THE ARM DRIVES: the cross-arm drive
// of a lens sitting alongside asks for a citation between blue's cite and the citation owner's reading
// of it, where a sweep's concurrent lenses land it at will. It is offered none, and the arm drives both
// refusals; once the arm is driven the citation is any drive's.
func TestASiblingsDrawnDriveLeavesTheSourceDemandsCitationAlone(t *testing.T) {
	const sibling = "red-lens-architecture"
	r := stagedRunner(t)
	r.forceSourceDemand = true
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	r.synthesize("blue-synthesize")
	r.sit("lens", sibling)
	if r.actErr != "" {
		t.Fatalf("the synthesis and the sibling's sitting: %s", r.actErr)
	}
	landed, taken := false, ""
	r.afterTheDemandCiteLands = func() {
		landed = true
		if taken = r.someCitation(); taken != "" {
			// What crossArmMints drives on the citation it drew: the quote mint on its sentence.
			r.crossArmChain(sibling, taken, 2)
		}
	}
	r.envelopeFor(citationOwner, "")
	r.mu.Lock()
	msg, cite := r.sourceDemandForcedErr(), r.sourceDemandCite
	r.mu.Unlock()
	if !landed || cite == "" {
		t.Fatalf("the arm never reached blue's cite (landed %v, citation %q): %s", landed, cite, r.actErr)
	}
	if taken != "" {
		t.Errorf("the sibling's drawn drive was offered citation %s while the arm drove", taken)
	}
	if msg != "" || r.actErr != "" {
		t.Errorf("with a sibling's drive landing under it the arm reached %q: %s", msg, r.actErr)
	}
	if b, ok := r.board(); !ok || !slices.Contains(r.liveCitations(b), cite) {
		t.Errorf("the arm is driven and its citation %s is still held from the drawn drives", cite)
	}
}

// THE ARM'S CITATION IS NO DRAWN DRIVE'S WHILE THE ARM IS DRIVEN (CI run 46652615376, seed 18): the lenses
// sit concurrently, and one whose cross-arm drive took it raised the one gap of its class there first.
// While the arm drives, the drawn pool holds no such citation (heldForTheSourceDemand); once the arm is
// driven the citation is drawn like any other. A lens that mints about it anyway leaves the owner's
// refuting reading owing nothing: the gap standing on the citation holds it.
func TestTheSourceDemandCitationIsNoDrawnDrives(t *testing.T) {
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatal(err)
	}
	r.synthesize("blue-synthesize")
	const blue, other = "blue-respond", "red-lens-logic"
	r.register("blue", blue)
	r.register("lens", citationOwner)
	r.register("lens", other)
	r.do("edit", blue).set("--quote", sourceDemandOpen).set("--new", sourceDemandOpen+". "+sourceDemandClaim).set("--reason", "fuzz: the claim").admit()
	cite := r.lifecycleCite(blue, sourceDemandClaim, "/blue-shared", "")
	if cite == "" || r.actErr != "" {
		t.Fatalf("the arm's citation: %s", r.actErr)
	}
	drawn := func() bool {
		b, ok := r.board()
		if !ok {
			t.Fatal("the board could not be read")
		}
		return slices.Contains(r.liveCitations(b), cite)
	}
	r.forceSourceDemand = true
	for _, c := range []struct {
		stage string
		want  bool
	}{{"", true}, {sourceDemandBegun, false}, {sourceDemandDriven, true}} {
		if r.sourceDemandStage = c.stage; drawn() != c.want || r.forcedChainCitation(cite) == c.want {
			t.Errorf("at stage %q the citation is drawn %t, want %t", c.stage, !c.want, c.want)
		}
	}
	// WITH IT NOT RESERVED, THE RED'S SHAPE: the other lens's gap lands first, the owner's mint is refused
	// naming it, and the owner's refuting reading owes nothing.
	if why := r.crossArmChain(other, cite, 0); why != "" || r.actErr != "" {
		t.Fatalf("the other lens's gap about the citation: %s (%s)", why, r.actErr)
	}
	r.firstThisSitting(citationOwner, cite)
	r.mustExec(t, "--json", "--seat-id", citationOwner, "verify", "--anchor", cite, "--as", "refutes", "--confidence", "high", "--reason", "fuzz: read")
	if out, err := r.exec(append(readingMintArgs(citationOwner, classContradicts), aboutArgs(cite)...)...); err == nil || !strings.Contains(out, oneGapWords) {
		t.Errorf("the owner's mint over the other lens's gap is not refused by the one-gap rule: %s", firstLine(out))
	}
	if debts, stands := r.debtOf(citationOwner, cite); stands {
		t.Errorf("the owner's refuting reading owes %q, want nothing: a gap of its class stands on the citation", debts.WorkItem())
	}
}
