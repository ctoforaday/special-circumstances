package fuzz

import (
	"maps"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE LANES DO NOT CONTRADICT EACH OTHER'S SETTLED FATE (record.requireLanesAgree). On a run that takes
// the part arms, the frontier proposes one inquiry every lane takes up, and each lane settles it at a
// fate of its own: the lanes run concurrently, so whichever lane settles it first is admitted, and
// every lane after it is refused — another lane's settled fate is a different one, or the lanes
// already disagree — and records it `underway` with its own result. The refusal is a conflict that
// names another lane and its fate, the act left open, and no event. partsSeed's run drives it on every
// seed it reaches (partsMissed), and the sweep gates its count at non-zero (partRefusals).
//
// THE GATE OVER THE BASE PHASE (sharedInquiryEndsBase), read off the record once the synthesizer has
// sat: no lane settled the inquiry after the lanes disagreed, and it ends the base phase settled by the
// synthesizer or open.

// partLanesDisagree is the refusal of a lane's settled fate on an inquiry the lanes disagree on,
// tallied with the part refusals: partsSeed's run drives every one of those.
const partLanesDisagree = "a lane's fate the lanes disagree on"

// laneSettles is the fate each lane settles the shared inquiry at: three different settled fates, so
// any two lanes disagree.
var laneSettles = map[string]string{
	seatclass.LaneSeatPrefix + "1": "confirmed",
	seatclass.LaneSeatPrefix + "2": "refuted",
	seatclass.LaneSeatPrefix + "3": "abandoned",
}

// frontierProposesShared is the frontier proposing the inquiry every lane takes up, on a run that takes
// the part arms.
func (r *runner) frontierProposesShared(seatID string) {
	if !r.partsArm() {
		return
	}
	out, ok := r.admit("inquiry", "propose", "--seat-id", seatID, "--question", "fuzz: does every slice settle the shared question",
		"--hypothesis", "every slice's sources agree")
	if !ok {
		return
	}
	id := inquiryIDOf(out)
	if id == "" {
		r.noteInquiryIDErr(seatID + "'s propose named no inquiry id: " + firstLine(out))
		return
	}
	r.noteInquiry(id)
	r.mu.Lock()
	r.sharedInquiry = id
	r.mu.Unlock()
}

// laneSettlesShared is a lane settling the shared inquiry at its own fate: admitted where no other
// lane settled it otherwise, and otherwise refused as the lanes disagreeing, after which the lane
// records it `underway` with its own result.
func (r *runner) laneSettlesShared(seatID string) {
	r.mu.Lock()
	id := r.sharedInquiry
	r.mu.Unlock()
	fate, ok := laneSettles[seatID]
	if id == "" || !ok {
		return
	}
	result := "fuzz: " + seatID + "'s slice finds the shared question " + fate
	args := withJSON([]string{"inquiry", "record", "--seat-id", seatID, "--id", id, "--as", fate, "--reason", result})
	out, err := r.exec(args...)
	if err == nil {
		return
	}
	argv := strings.Join(args, " ")
	env, ok := refusalEnvelopeIn(out)
	switch {
	case !ok:
		r.noteActErr(argv + ": refused under --json with no refusal envelope: " + firstLine(out))
		return
	case env.Code != string(feov.Conflict):
		r.noteActErr(argv + ": refused with code " + env.Code + ", and the drive drives a " + string(feov.Conflict) + " refusal (" + partLanesDisagree + "): " + firstLine(env.Error))
		return
	case !strings.Contains(env.Error, "Record it `underway`, with your own result as the reason"):
		r.noteActErr(argv + ": refused, and not as " + partLanesDisagree + ": " + firstLine(env.Error))
		return
	case !namesAnotherLane(env.Error, seatID):
		r.noteActErr(argv + ": the lanes-disagree refusal names no other lane: " + firstLine(env.Error))
		return
	case strings.Contains(env.Error, "event"):
		r.noteActErr(argv + ": the lanes-disagree refusal names where on the record a fate stands: " + firstLine(env.Error))
		return
	}
	r.mu.Lock()
	if r.partRefused == nil {
		r.partRefused = map[string]int{}
	}
	r.partRefused[partLanesDisagree]++
	r.mu.Unlock()
	r.admit("inquiry", "record", "--seat-id", seatID, "--id", id, "--as", "underway", "--reason", result)
}

// namesAnotherLane reports whether text names a lane other than seatID, with the fate that lane settled
// or took it up at.
func namesAnotherLane(text, seatID string) bool {
	for lane := range laneSettles {
		if lane != seatID && strings.Contains(text, lane) {
			return true
		}
	}
	return false
}

// synthesizerSettlesLeftOpen is the synthesizer recording a fate on each inquiry the lanes left open:
// each is a blocking item on its work list (record.synthesizerInquiryItemsOf), of the open-inquiry
// kind, and its envelope is refused while one stands. One time in five, on a run that keeps inquiries
// open, the research goes on and it records `underway` with what was learned, which clears the item
// and leaves the inquiry open for blue-respond.
func (r *runner) synthesizerSettlesLeftOpen(seatID string) {
	w, err := record.WorkOfSeat(r.run(), "blue", seatID)
	if err != nil {
		r.noteActErr("the synthesizer's work list could not be read: " + err.Error())
		return
	}
	keepOpen := !r.forcedVerdict() && !r.chainWantsBlueAbsent()
	for _, it := range w.Sitting.Open {
		if !it.Blocks || it.Kind != record.ItemKind(record.BlockerOpenInquiry) || it.Subject == nil {
			continue
		}
		c := r.do("inquiry record", seatID).set("--id", it.Subject.ID)
		if keepOpen && r.coin(20) {
			c.set("--as", "underway").set("--reason", "fuzz: the research goes on; what the lanes found narrows it").admit()
			continue
		}
		c.set("--as", pick(r.rng, settlingFates)).set("--reason", "fuzz: what the lanes' parts found, read together").
			on(50, "--method", "fuzz-method").admit()
	}
}

// sharedInquiryEndsBase is the gate over the base phase, once the synthesizer has sat: no lane settled
// the shared inquiry after the lanes disagreed on it, and it ends the base phase settled by the
// synthesizer or open. The walk is the gate's own, read off the inquiry's steps, so it does not lean on
// the predicate the refusal reads.
func (r *runner) sharedInquiryEndsBase(synth string) {
	r.mu.Lock()
	id := r.sharedInquiry
	r.mu.Unlock()
	if id == "" {
		return
	}
	js, ok := r.inquiryJudgements()
	if !ok {
		return
	}
	i := slices.IndexFunc(js, func(j record.InquiryJudgement) bool { return j.ID == id })
	if i < 0 {
		r.noteActErr("the shared inquiry " + id + " is not on the record")
		return
	}
	a := js[i].Inquiry
	latest := map[string]string{}
	disagree := false
	for _, s := range a.Steps {
		if seatclass.RoleOfSeat(s.SeatID) != seatclass.Lane.Role {
			continue
		}
		settles := s.Status != "proposed" && s.Status != "underway"
		if disagree && settles {
			r.noteActErr("lane " + s.SeatID + " settled the shared inquiry " + id + " at " + s.Status + " after the lanes disagreed on it")
			return
		}
		for other, st := range latest {
			if other != s.SeatID && st != "proposed" && st != "underway" && (s.Status == "underway" || settles && s.Status != st) {
				disagree = true
			}
		}
		latest[s.SeatID] = s.Status
	}
	// ONE LANE ALONE DISAGREES WITH NONE: a run whose second lane never reached the inquiry has no
	// refusal to gate. Two or more lanes on it, at different settled fates, disagree.
	if len(latest) < 2 {
		return
	}
	if !disagree {
		r.noteActErr("lanes " + strings.Join(slices.Sorted(maps.Keys(latest)), ", ") + " each recorded the shared inquiry " + id + " at a fate of its own, and the lanes do not disagree on it: a second settled fate was admitted")
		return
	}
	if !a.Open() && a.SeatID != synth {
		r.noteActErr("the shared inquiry " + id + " ends the base phase settled at " + a.Status + " by " + a.SeatID + ", neither open nor settled by the synthesizer")
	}
}
