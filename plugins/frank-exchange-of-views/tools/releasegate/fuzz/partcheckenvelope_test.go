package fuzz

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// A QUESTION PART A SIBLING'S CLOSE LEFT UNCHECKED IS THE OWNER'S TO CHECK BEFORE ITS ENVELOPE: a
// material gap about a part holds the part wanting, and its check waits for the gap's route. The
// gap's lens, sitting alongside the part's owner, closes it after the owner's pass at the parts; the
// part is then unchecked and the owner's sitting, opened after the gap's mint, is the one that owes
// the check. The envelope is refused naming the part, the drive checks it and offers the envelope
// again. CI run 46391394072 (seed 25): the gap about the part closed at event 457 under the owner's
// sitting opened at 429.
func TestAPartASiblingsCloseLeavesUncheckedIsCheckedBeforeTheOwnersEnvelope(t *testing.T) {
	const sibling = "red-lens-dark-side"
	owner, part := record.QuestionPartOwner(), recordtest.SettledQuestionPart
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	r.sit("lens", sibling)
	out, err := r.exec("--json", "mint", "--seat-id", sibling, "--about-kind", "question", "--about", part, "--class", coverageMisstatedClass,
		"--problem", "fuzz: the report does not answer the part as its coverage says", "--check-kind", "document",
		"--check", "the report answers the part", "--fix", dirCounter, "--severity", "high", "--likelihood", "high", "--impact", "high",
		"--reason", "fuzz: the part's coverage is misstated")
	var minted struct {
		Result struct {
			GapID string `json:"gap_id"`
		} `json:"result"`
	}
	if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &minted) != nil || minted.Result.GapID == "" {
		t.Fatalf("the sibling's gap about the part: %v: %s", err, firstLine(out))
	}
	gap := minted.Result.GapID
	r.noteMint(sibling, gap)
	if p, ok := r.questionPart(part); !ok || p.State != record.PartWanting {
		t.Fatalf("the part under an open material gap about it reads %q (found %v), want wanting", p.State, ok)
	}

	// THE OWNER'S PASS FINDS NOTHING TO CHECK: the part is wanting.
	r.sit("lens", owner)
	r.checkQuestionParts(owner)
	if refusal, err := record.EnvelopeRefusal(r.run(), owner, true); err != nil || refusal != "" || r.actErr != "" {
		t.Fatalf("the owner's envelope before the sibling's close is refused (%v): %q (%s)", err, refusal, r.actErr)
	}

	if _, ok := r.admit("close", "--seat-id", sibling, "--id", gap, "--as", "not_a_defect", "--reason", "fuzz: the part's coverage stands as stated",
		"--verified-by", sibling, "--verified-with", "fuzz", "--verified-against", "rec"); !ok {
		t.Fatalf("the sibling's close of %s: %s", gap, r.actErr)
	}
	refusal, err := record.EnvelopeRefusal(r.run(), owner, true)
	if err != nil || !strings.Contains(refusal, "question part "+part) {
		t.Fatalf("after the sibling's close the owner's envelope does not owe the part's check (%v): %q", err, refusal)
	}

	admitted := r.envelopeEnds(owner)
	if r.actErr != "" || !admitted {
		t.Fatalf("the owner's envelope with the part left unchecked under its sitting: admitted %v: %s", admitted, r.actErr)
	}
	if p, ok := r.questionPart(part); !ok || p.State != record.PartSound || p.CheckedBy != owner {
		t.Errorf("the part reads %q, checked by %q (found %v) — want sound, by its owner", p.State, p.CheckedBy, ok)
	}
}
