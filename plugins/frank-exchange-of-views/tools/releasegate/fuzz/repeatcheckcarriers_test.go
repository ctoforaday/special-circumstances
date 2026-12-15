package fuzz

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A REPEAT FAILED CHECK IS REFUSED OVER ANY OPEN CARRIER, and the drives that expect one admitted or
// refused read the same set. The record refuses a seat's repeat of its standing failed check while
// ANY gap the seat minted about the anchor from the check's sitting on is open
// (record.requireNotARepeatFailedCheck ranges every carrier); a drive that asked the first carrier
// alone read "none open" once that one was closed, and issued the repeat as an act it expects
// admitted. CI run 46203002428, release-fuzz part 2, seed 35: red-lens-evidence's
// `--as supports` reading of the citation whose copy is not the work, refused naming a gap of its own
// about the citation.
//
// Both tests run outside the release gate, each on a state the record admits in one sitting: a gap of
// the lens's own about the anchor, minted and closed before its failed check, and a later one about
// the same anchor, minted after the check — closed first carrier, open second. A carrier's close is
// refused while its check stands (record.requireFailedCheckAnswered), so the first closes before the
// check lands.

// carrierFixture is a staged run with the lanes' parts recorded and blue sitting.
func carrierFixture(t *testing.T) *runner {
	t.Helper()
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	r.sit("blue", "blue-respond")
	return r
}

// mintCarrier is seatID's gap of class about anchorID, and its id.
func (r *runner) mintCarrier(t *testing.T, seatID, anchorID, class string) string {
	t.Helper()
	args := []string{"--json", "mint", "--seat-id", seatID, "--problem", "fuzz: the check of " + anchorID + " failed",
		"--check-kind", "document", "--check", "the anchor is retired or its sentence holds",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--class", class,
		"--about-kind", "anchor", "--about", anchorID, "--reason", "fuzz: carrying a failed check to blue"}
	out, ok := r.admit(args...)
	var env struct {
		Result struct {
			GapID string `json:"gap_id"`
		} `json:"result"`
	}
	if !ok || json.Unmarshal([]byte(strings.TrimSpace(out)), &env) != nil || env.Result.GapID == "" {
		t.Fatalf("%s's gap about %s: %s (%s)", seatID, anchorID, out, r.actErr)
	}
	r.noteMint(seatID, env.Result.GapID)
	return env.Result.GapID
}

// carriersOf is the carriers of seatID's standing failed check of anchorID, and the first of them.
func (r *runner) carriersOf(t *testing.T, seatID, anchorID string) (first string, all []string) {
	t.Helper()
	bs, err := record.PassBlockers(r.run())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Kind == record.BlockerFailedCheck && b.Subject == anchorID && b.Owner == seatID {
			return b.AnsweredBy(), b.Carriers()
		}
	}
	t.Fatalf("%s holds no standing failed check of %s", seatID, anchorID)
	return "", nil
}

// checksOf counts seatID's checks of anchorID on the record: its readings and its judgements.
func (r *runner) checksOf(t *testing.T, seatID, anchorID string) int {
	t.Helper()
	b, ok := r.board()
	if !ok {
		t.Fatal("the record could not be read to count the checks of " + anchorID)
	}
	n := 0
	for _, e := range b.Events {
		if e.GetSeatId() != seatID {
			continue
		}
		if v, isV := recordpb.BodyAs[*recordpb.Verify](e); isV && v.GetAnchor() == anchorID {
			n++
		}
		if p, isP := recordpb.BodyAs[*recordpb.Reproduce](e); isP && p.GetComputationId() == anchorID {
			n++
		}
	}
	return n
}

// closedCarrier is seatID's gap about anchorID, minted and closed in the sitting seatID's failed check
// of the anchor is about to land in: the check's first carrier, closed.
func (r *runner) closedCarrier(t *testing.T, seatID, anchorID string) string {
	t.Helper()
	first := r.mintCarrier(t, seatID, anchorID, mintPoolClasses[0])
	if env, ok := r.lifecycleClose(seatID, first); !ok {
		t.Fatalf("%s's close of %s before its check of %s: %s", seatID, first, anchorID, env.Error)
	}
	return first
}

// laterCarrier leaves seatID's standing failed check of anchorID, landed after closedCarrier's first,
// carried by a second gap of its own about the anchor, minted now and open, and returns it.
func (r *runner) laterCarrier(t *testing.T, seatID, anchorID, first string) string {
	t.Helper()
	second := r.mintCarrier(t, seatID, anchorID, mintPoolClasses[1])
	if r.openOnRecord(first) || !r.openOnRecord(second) {
		t.Fatalf("the fixture wants %s closed and %s open", first, second)
	}
	if answered, all := r.carriersOf(t, seatID, anchorID); answered != first || !slices.Equal(all, []string{first, second}) {
		t.Fatalf("the failed check of %s is answered by %q and carried by %v, want %s and both gaps", anchorID, answered, all, first)
	}
	return second
}

func TestAReadingThatReadsNothingIsNotDrawnOverAnOpenLaterCarrier(t *testing.T) {
	r := carrierFixture(t)
	const blue, lens = "blue-respond", citationOwner
	r.citeNotTheWork(blue)
	cite := r.notTheWorkCite
	if cite == "" {
		t.Fatalf("blue's cite of the copy that is not the work: %s", r.actErr)
	}
	// THE OWNER'S FIRST READING READS NOTHING: the copy is not the work, whatever the outcome.
	r.sit("lens", lens)
	first := r.closedCarrier(t, lens, cite)
	r.do("verify", lens).set("--anchor", cite).set("--as", "weak").set("--confidence", "high").
		set("--reason", "fuzz: the page the source answered with is its sign-in page").admit()
	second := r.laterCarrier(t, lens, cite, first)
	if r.actErr != "" {
		t.Fatalf("the fixture: %s", r.actErr)
	}

	// THE RECORD'S RULE, asked of the record: a second reading that reads nothing is refused naming the
	// open carrier, whichever outcome it carries.
	out, err := r.do("verify", lens).set("--anchor", cite).set("--as", "supports").set("--confidence", "medium").
		set("--reason", "fuzz: what the source actually says").bare("--json").result()
	env, isRefusal := refusalEnvelopeIn(out)
	if err == nil || !isRefusal || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, "gap "+second+", which you minted about the citation, is still open") {
		t.Fatalf("a second reading of %s that reads nothing, over open carrier %s: err %v, answer %s", cite, second, err, out)
	}

	// THE DRIVE'S MODEL IS THE RECORD'S: the state in which the repeat is refused.
	if !r.ownUnreadGapOpen(lens, cite) {
		t.Errorf("ownUnreadGapOpen(%s, %s) = false with carrier %s open — the drive reads the first carrier alone, and the record refuses over any", lens, cite, second)
	}
	// THE DRAWN READING ISSUES NOTHING, at every outcome the draw hands it, a sitting at a time.
	axes := func(outcome string, c *cmd) *cmd {
		return c.set("--as", outcome).set("--confidence", "medium").set("--reason", "fuzz: what the source actually says")
	}
	before := r.checksOf(t, lens, cite)
	for _, outcome := range []string{"supports", "weak", "refutes", "absent", "unreachable", "supports", "supports", "supports"} {
		r.sit("lens", lens)
		r.readCitation(lens, cite, outcome, false, false, axes)
	}
	if r.actErr != "" {
		t.Errorf("the drawn reading of %s over its open carrier: %s", cite, r.actErr)
	}
	if after := r.checksOf(t, lens, cite); after != before {
		t.Errorf("%s holds %d checks of %s after the drawn readings, %d before — a repeat was recorded", lens, after, cite, before)
	}
	// THE OWNER'S HALF DRIVES THE SAME REFUSAL, on its coin: `unreachable` again over the open carrier.
	for i := 0; i < 20; i++ {
		r.sit("lens", lens)
		r.answerFailed(lens)
	}
	if r.actErr != "" {
		t.Errorf("the owner's unreadable repeat over an open carrier: %s", r.actErr)
	}
	if r.unreadRepeats == 0 {
		t.Error("no unreadable repeat over an open carrier was driven to its refusal in 20 sittings — the drive this pins is unexercised")
	}
}

func TestARepeatUnsoundJudgementIsDrivenRefusedOverAnOpenLaterCarrier(t *testing.T) {
	r := carrierFixture(t)
	const blue, judge = "blue-respond", computationOwner
	// SEVERAL COMPUTATIONS, so the judge's drawn judgement is `unsound` over an open carrier at least
	// once whatever the draw: a `sound` one clears its check, and a lone computation drawn `sound`
	// first would leave the refusal undriven.
	claims := []string{"A § fuzz sentence to anchor findings", "The cost is rising over time",
		"Across the sampled corpus the rise holds in every year measured", "The sample closed with costs rising steeply"}
	var comps []string
	for i, claim := range claims {
		k := r.lifecycleCompute(blue, claim, "fuzz-carrier-"+string(rune('a'+i))+".js", "", "")
		if k == "" {
			t.Fatalf("blue's computation of %q: %s", claim, r.actErr)
		}
		comps = append(comps, k)
	}
	r.sit("lens", judge)
	first, second := map[string]string{}, map[string]string{}
	for _, k := range comps {
		first[k] = r.closedCarrier(t, judge, k)
	}
	for _, k := range comps {
		if !r.lifecycleJudge(judge, k, "unsound") {
			t.Fatalf("%s's unsound judgement of %s: %s", judge, k, r.actErr)
		}
	}
	for _, k := range comps {
		second[k] = r.laterCarrier(t, judge, k, first[k])
	}
	if r.actErr != "" {
		t.Fatalf("the fixture: %s", r.actErr)
	}

	// THE RECORD'S RULE, asked of the record: `unsound` again is refused naming the open carrier.
	out, err := r.do("reproduce", judge).set("--anchor", comps[0]).set("--as", "unsound").
		set("--reason", "fuzz: judged the sentence its gap carried again").bare("--json").result()
	env, isRefusal := refusalEnvelopeIn(out)
	if err == nil || !isRefusal || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, "gap "+second[comps[0]]+", which you minted about the computation, is still open") {
		t.Fatalf("a second unsound judgement of %s over open carrier %s: err %v, answer %s", comps[0], second[comps[0]], err, out)
	}

	// THE JUDGE'S HALF, a sitting at a time: its drawn `unsound` is driven to the refusal, never issued
	// as an act the drive expects admitted.
	for i := 0; i < 20; i++ {
		r.sit("lens", judge)
		r.answerFailed(judge)
	}
	if r.actErr != "" {
		t.Errorf("the judge's drawn judgement over an open carrier: %s", r.actErr)
	}
	if r.unsoundRepeats == 0 {
		t.Error("no drawn `unsound` over an open carrier was driven to its refusal in 20 sittings — the drive this pins is unexercised")
	}
}
