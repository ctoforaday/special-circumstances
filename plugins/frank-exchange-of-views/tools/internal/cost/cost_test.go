package cost

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/modeltier"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatturn"
)

func TestTier(t *testing.T) {
	cases := map[string]string{
		"claude-sonnet-5":   "sonnet",
		"claude-haiku-4-5":  "haiku",
		"claude-opus-4-8":   "opus",
		"CLAUDE-OPUS-4-8":   "opus", // case-insensitive
		"some-future-model": "fable",
		"":                  "fable",
	}
	for in, want := range cases {
		if got := Tier(in); got != want {
			t.Errorf("Tier(%q) = %s, want %s", in, got, want)
		}
	}
	// The fallback IS the dearest rung of the ladder.
	if Tier("") != modeltier.Order[len(modeltier.Order)-1] {
		t.Errorf("fallback %s is not the dearest tier", Tier(""))
	}
}

func usageLine(model string, inp, out, cr, cw int) string {
	return fmt.Sprintf(`{"message":{"model":%q,"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d}}}`, model, inp, out, cr, cw)
}

func TestScanTranscript(t *testing.T) {
	// A half-written final line costs the report nothing.
	txt := strings.Join([]string{
		`{"message":{"role":"user","content":"Red chair, round 2. FIRST ACTION"}}`,
		usageLine("claude-sonnet-5", 1000000, 0, 0, 0),
		`{"message":{"role":"assistant","content":[]}}`, // no usage: not an API turn
		``, // blank lines routine
		`{"message":{"usage":{"input_tokens":999`, // process died here
	}, "\n")
	r := ScanTranscript(txt)
	if r.Seat != "red-chair" || r.Turns != 1 || r.Inp != 1000000 || r.Cost != 2 {
		t.Errorf("scan = %+v (want red-chair, 1 turn, 1M inp, $2 sonnet)", r)
	}
	// THE HEADING'S "round 2" IS NOT READ. The epoch is the count of the chair's stored sittings on
	// the record, and a transcript alone cannot know it; the scan leaves it 0 for the record to
	// bind.
	if r.Epoch != 0 {
		t.Errorf("epoch = %d from a bare transcript, want 0 — the scan must not scrape it from the prompt head", r.Epoch)
	}
	// No usage at all still produces a row; no model → dearest tier.
	// The head names the SEAT, and the bench's four heads all name `judge`. Which of its four
	// sittings this was is the register's occasion, bound by the caller — the scan must not
	// invent one, exactly as it must not scrape the epoch.
	bare := ScanTranscript(`{"message":{"role":"user","content":"Final assembly"}}`)
	if bare.Seat != "judge" || bare.Occasion != "" || bare.Turns != 0 || bare.Cost != 0 || bare.T != "fable" {
		t.Errorf("bare = %+v (want judge, no occasion, 0 turns, $0, fable)", bare)
	}
	// The model is remembered across turns: a later usage record without a model belongs to
	// the model already seen, not the unknown-model fallback.
	mixed := ScanTranscript(strings.Join([]string{
		`{"message":{"role":"user","content":"Blue lane 1"}}`,
		usageLine("claude-haiku-4-5", 1000000, 0, 0, 0),
		`{"message":{"usage":{"input_tokens":1000000}}}`,
	}, "\n"))
	if mixed.T != "haiku" || mixed.Cost != 2 {
		t.Errorf("mixed = %+v (want haiku, $2 = 2M input at $1/MTok)", mixed)
	}
}

func TestAggregate(t *testing.T) {
	row := func(seat string, epoch int, cost float64) Row {
		return Row{Seat: seat, Epoch: epoch, T: "sonnet", Turns: 1, Inp: 1, Cost: cost}
	}
	agg := Aggregate([]Row{row("red-lens", 2, 1), row("red-lens", 2, 2), row("red-lens", 10, 5), row("judge", 2, 3)})
	if len(agg) != 3 {
		t.Errorf("buckets = %d, want 3 (same seat+epoch+tier collapses)", len(agg))
	}
	r2 := agg["02|red-lens|sonnet"]
	if r2.N != 2 || r2.Turns != 2 || r2.Cost != 3 {
		t.Errorf("bucket = %+v (agents, turns, dollars all sum)", r2)
	}
	if !("02|red-lens|sonnet" < "10|red-lens|sonnet") {
		t.Error("zero-padded key must sort epoch 2 before epoch 10")
	}
}

func TestCacheShare(t *testing.T) {
	if CacheShare(0, 0, 0, 0) != 0 {
		t.Error("empty run → 0%, never NaN")
	}
	if CacheShare(1000000, 0, 3000000, 0) != 75 {
		t.Error("3M cache of 4M total → 75%")
	}
	if CacheShare(1000000, 1000000, 0, 0) != 0 {
		t.Error("output counts against the denominator")
	}
}

func TestTierMismatch(t *testing.T) {
	mkSeats := func(bulk, judgment string) map[string]modeltier.SeatSpec {
		return map[string]modeltier.SeatSpec{
			"red-lens":  {Harness: "claude", Model: bulk},
			"red-chair": {Harness: "claude", Model: judgment},
		}
	}
	// DEARER → FAIL (the fable trap).
	out := TierMismatch([]Row{{Seat: "red-lens", Epoch: 1, T: "fable"}}, mkSeats("haiku", "haiku"))
	if len(out) != 1 || out[0].Verdict != "FAIL" || out[0].Cls != "bulk" || !strings.Contains(out[0].Why, "DEARER") {
		t.Errorf("dearer = %+v", out)
	}
	// CHEAPER → WARN.
	out = TierMismatch([]Row{{Seat: "red-lens", Epoch: 1, T: "haiku"}}, mkSeats("opus", "opus"))
	if len(out) != 1 || out[0].Verdict != "WARN" || !strings.Contains(out[0].Why, "CHEAPER") {
		t.Errorf("cheaper = %+v", out)
	}
	// Exactly configured → PASS (no finding).
	out = TierMismatch([]Row{{Seat: "red-lens", Epoch: 1, T: "sonnet"}, {Seat: "red-chair", Epoch: 1, T: "opus"}}, mkSeats("sonnet", "opus"))
	if len(out) != 0 {
		t.Errorf("pass = %+v", out)
	}
	// A seat with no configured model WARNs "not declared".
	out = TierMismatch([]Row{{Seat: "red-lens", Epoch: 1, T: "haiku"}}, map[string]modeltier.SeatSpec{"red-chair": {Harness: "claude", Model: "opus"}})
	if len(out) != 1 || out[0].Verdict != "WARN" || !strings.Contains(out[0].Why, "not declared") {
		t.Errorf("undeclared = %+v", out)
	}
	// AN UNIDENTIFIABLE SEAT WARNS — it is not exempt, it is unnamed.
	out = TierMismatch([]Row{{Seat: "other", Epoch: 0, T: "fable"}}, mkSeats("haiku", "haiku"))
	if len(out) != 1 || out[0].Verdict != "WARN" || !strings.Contains(out[0].Why, "could not be identified") {
		t.Errorf("unidentifiable = %+v", out)
	}
	// A judgment seat is measured against its own configured spec.
	out = TierMismatch([]Row{{Seat: "red-chair", Epoch: 2, T: "opus"}}, mkSeats("opus", "haiku"))
	if len(out) != 1 || out[0].Verdict != "FAIL" || out[0].Cls != "judgment" {
		t.Errorf("judgment = %+v", out)
	}
	// Per-seat SeatID overrides the shared red-lens prompt class, and non-Anthropic/un-modelled
	// Antigravity transcripts do not fall back to fable.
	perSeat := map[string]modeltier.SeatSpec{
		"red-lens-adversary": {Harness: "claude", Model: "sonnet"},
		"red-lens-dark-side": {Harness: "antigravity", Model: "gpt-oss-120b-medium"},
	}
	out = TierMismatch([]Row{
		{Seat: "red-lens", SeatID: "red-lens-adversary", Epoch: 1, Model: "claude-sonnet-5", T: "sonnet", Turns: 1},
		{Seat: "red-lens", SeatID: "red-lens-dark-side", Epoch: 1, Model: "", T: "unpriced", Turns: 2},
	}, perSeat)
	if len(out) != 0 {
		t.Errorf("per-seat cross-harness with un-modelled Antigravity transcript: got %+v, want none", out)
	}
}

// EVERY PRICED MODEL IS ONE THE TIER GUARD CAN NAME, and the charge for an unpriced one is at least
// every row's, component by component — an unknown model over-reports and never under-reports.
func TestThePriceTableIsKeyedByModelsTheLadderKnows(t *testing.T) {
	for m, c := range Prices {
		if !modeltier.Recognized(m) && !modeltier.RecognizedAntigravityServed(m) {
			t.Errorf("%q has a price and no tier: the tier guard would call it unrecognized", m)
		}
		for _, r := range []Rate{c.Rate, c.Long} {
			u := unpricedRate
			if r.Input > u.Input || r.Output > u.Output || r.CacheRead > u.CacheRead || r.Write5m > u.Write5m || r.Write1h > u.Write1h {
				t.Errorf("%q's rate %+v is dearer than the unpriced charge %+v in some component", m, r, u)
			}
		}
	}
}

// THE CLIENT'S OWN BILL IS THE CHECK. Each case is one model's entry in the modelUsage of a run's
// last result event on the client's stream (costBasis: list): its token counts, and the costUSD the
// client computed from them. The counts are a whole run's, priced as one turn; none of these models
// has a second rate card, so the sum prices as its parts do.
//
// A case's rates are the ones its counts exercise. The 2026-12-26 Opus 5.6 counts hold no one-hour
// write (the client reports 12,104,497 of the 12,795,080 written as five-minute and charges all of
// them at that rate), and neither run's Fable 5.2 counts hold any cache traffic: those rates are the
// published list price, pinned by TestTheCurrentModelsArePricedPerTokenClass and by no bill.
func TestPriceReproducesTheClientsBill(t *testing.T) {
	for _, c := range []struct {
		run, model string
		usage      seatturn.Turn
		costUSD    float64
	}{
		// The lead session's usage; all of its cache writes one-hour.
		{"2026-10-17 smoke", "claude-opus-5-5",
			seatturn.Turn{Input: 32, Output: 5370, CacheRead: 491248, CacheCreation: 35653, CacheCreation1h: 35653}, 0.4910016},
		{"2026-12-15 run", "claude-opus-5-5",
			seatturn.Turn{Input: 1462, Output: 596332, CacheRead: 144030261, CacheCreation: 5386963}, 67.6733552},
		// Every cache write one-hour: the Sonnet 5.5 one-hour rate's check.
		{"2026-12-15 run", "claude-sonnet-5-5",
			seatturn.Turn{Input: 28, Output: 6472, CacheRead: 637089, CacheCreation: 113023, CacheCreation1h: 113023}, 0.5805769},
		{"2026-12-15 run", "claude-fable-5-2",
			seatturn.Turn{Input: 1889180, Output: 112956}, 19.63168},
		// The seats' model: input, output, cache read and the five-minute write.
		{"2026-12-26 run", "claude-opus-5-6",
			seatturn.Turn{Input: 1029, Output: 1071106, CacheRead: 110626405, CacheCreation: 12795080}, 107.526917},
		// 163,560 of the 167,078 written are one-hour, the rest five-minute: all five rates.
		{"2026-12-26 run", "claude-sonnet-5-6",
			seatturn.Turn{Input: 58, Output: 20960, CacheRead: 1810406, CacheCreation: 167078, CacheCreation1h: 163560}, 1.0537916},
		{"2026-12-26 run", "claude-fable-5-2",
			seatturn.Turn{Input: 5361942, Output: 347638}, 56.801056},
	} {
		got, ok := Price(c.usage, c.model)
		if !ok || math.Abs(got-c.costUSD) > 1e-7 {
			t.Errorf("%s, %s = $%.7f (priced=%v), want the client's $%.7f", c.run, c.model, got, ok, c.costUSD)
		}
	}
}

// EVERY MODEL A RUN'S CLIENT REPORTED HAS A ROW. These are the model ids in the modelUsage of the
// 2026-12-15 and 2026-12-26 runs' result events — the seats' model, the lead session's, the
// advisor's and the client's own small calls. A model with no row is charged the dearest rate and
// its seats' context use goes unmeasured, so a model in use and missing here is a wrong cost.md.
func TestEveryModelARunReportedHasARow(t *testing.T) {
	for _, m := range []string{
		"claude-fable-5-2", "claude-opus-5-6", "claude-opus-5-5",
		"claude-sonnet-5-6", "claude-sonnet-5-5", "claude-haiku-5-5",
	} {
		if _, ok := CardOf(m); !ok {
			t.Errorf("%s has no row in Prices: a run on it is charged the dearest rate of every row", m)
		}
		if w, ok := WindowOf(m); !ok || w != 1_000_000 {
			t.Errorf("WindowOf(%s) = %d, %v — want its 1M window", m, w, ok)
		}
		if r := ScanTranscript(usageLine(m, 1000, 1000, 1000, 1000)); len(r.Unpriced) != 0 {
			t.Errorf("a transcript on %s is reported unpriced: %v", m, r.Unpriced)
		}
	}
}

// THE CURRENT MODELS' ROWS, ONE CASE PER TOKEN CLASS. Each figure is the published first-party list
// price per million tokens; TestPriceReproducesTheClientsBill says which of them a client's bill
// also confirms. A row copied from its neighbour and left wrong in one class fails here.
func TestTheCurrentModelsArePricedPerTokenClass(t *testing.T) {
	const m = 1_000_000
	for model, want := range map[string]Rate{
		"claude-fable-5-2":  {Input: 8, Output: 40, CacheRead: 0.20, Write5m: 10, Write1h: 16},
		"claude-opus-5-6":   {Input: 4, Output: 20, CacheRead: 0.20, Write5m: 5, Write1h: 8},
		"claude-sonnet-5-6": {Input: 2, Output: 10, CacheRead: 0.10, Write5m: 2.50, Write1h: 4},
	} {
		for _, c := range []struct {
			class string
			turn  seatturn.Turn
			want  float64
		}{
			{"uncached input", seatturn.Turn{Input: m}, want.Input},
			{"output", seatturn.Turn{Output: m}, want.Output},
			{"cache read", seatturn.Turn{CacheRead: m}, want.CacheRead},
			{"five-minute cache write", seatturn.Turn{CacheCreation: m}, want.Write5m},
			{"one-hour cache write", seatturn.Turn{CacheCreation: m, CacheCreation1h: m}, want.Write1h},
		} {
			got, ok := Price(c.turn, model)
			if !ok || math.Abs(got-c.want) > 1e-9 {
				t.Errorf("%s: 1M tokens of %s = $%v (priced=%v), want $%v", model, c.class, got, ok, c.want)
			}
		}
	}
}

// A MODEL WITH NO ROW HAS NO WINDOW, and says so: a window borrowed from another row makes a
// percentage of something the model does not have.
func TestAModelWithNoRowHasNoWindow(t *testing.T) {
	for _, m := range []string{"claude-opus-9", ""} {
		if w, ok := WindowOf(m); ok || w != 0 {
			t.Errorf("WindowOf(%q) = %d, %v — want no window", m, w, ok)
		}
	}
	if w, ok := WindowOf("claude-haiku-4-5-20251001"); !ok || w != 200_000 {
		t.Errorf("WindowOf(a dated Haiku 4.5 snapshot) = %d, %v — want its model's 200K", w, ok)
	}
}

// THE SONNET 5.5 ROW, ONE CASE PER TOKEN CLASS, then the client's bill for all of them together.
// The total is the 2026-11-10 development run's modelUsage for claude-sonnet-5-5 from the stream's
// result event (costBasis: list; every cache write five-minute). A cache read is the class that
// carries the run: 53M tokens of it against 354K of output.
func TestSonnetFivePointFiveIsPricedPerTokenClass(t *testing.T) {
	const m = 1_000_000
	for _, c := range []struct {
		class string
		turn  seatturn.Turn
		want  float64
	}{
		{"uncached input", seatturn.Turn{Input: m}, 2},
		{"output", seatturn.Turn{Output: m}, 10},
		{"cache read", seatturn.Turn{CacheRead: m}, 0.10},
		{"five-minute cache write", seatturn.Turn{CacheCreation: m}, 2.50},
		{"one-hour cache write", seatturn.Turn{CacheCreation: m, CacheCreation1h: m}, 4},
	} {
		got, ok := Price(c.turn, "claude-sonnet-5-5")
		if !ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("1M tokens of %s = $%v (priced=%v), want $%v", c.class, got, ok, c.want)
		}
	}
	run := seatturn.Turn{Input: 1001, Output: 354300, CacheRead: 53255246, CacheCreation: 4415339}
	got, ok := Price(run, "claude-sonnet-5-5")
	if !ok || math.Abs(got-19.9088741) > 1e-7 {
		t.Errorf("Sonnet 5.5 = $%.7f (priced=%v), want the client's $19.9088741", got, ok)
	}
}

// SONNET 5 KEEPS ITS OWN CACHE-READ RATE. The two Sonnet rows differ in that one figure, and a row
// copied from its neighbour is how the 5.5 row came to be wrong.
func TestSonnetFiveReadsItsCacheAtItsOwnRate(t *testing.T) {
	got, ok := Price(seatturn.Turn{CacheRead: 1_000_000}, "claude-sonnet-5")
	if !ok || math.Abs(got-0.20) > 1e-9 {
		t.Errorf("1M cache-read tokens on Sonnet 5 = $%v (priced=%v), want $0.20", got, ok)
	}
}

// A HAIKU 5.5 PROMPT OVER 100K TOKENS PAYS THE LONG CARD, and the threshold is the PROMPT — uncached
// input, cache read and cache write — not any one of them.
func TestHaikuFivePointFiveHasTwoRateCards(t *testing.T) {
	short := seatturn.Turn{Input: 0, Output: 1_000_000, CacheRead: 100_000}
	long := seatturn.Turn{Input: 1, Output: 1_000_000, CacheRead: 100_000}
	s, _ := Price(short, "claude-haiku-5-5")
	l, _ := Price(long, "claude-haiku-5-5")
	if math.Abs(s-(0.50+0.001)) > 1e-9 {
		t.Errorf("a 100,000-token prompt = $%.6f, want the short card's $0.501", s)
	}
	if math.Abs(l-(2.50+0.005+0.0000005)) > 1e-9 {
		t.Errorf("a 100,001-token prompt = $%.7f, want the long card's $2.5050005", l)
	}
}

// A ONE-HOUR CACHE WRITE COSTS TWICE THE INPUT RATE, a five-minute one 1.25x.
func TestCacheWritesArePricedByLifetime(t *testing.T) {
	five, _ := Price(seatturn.Turn{CacheCreation: 1_000_000}, "claude-opus-5")
	hour, _ := Price(seatturn.Turn{CacheCreation: 1_000_000, CacheCreation1h: 1_000_000}, "claude-opus-5")
	if five != 6.25 || hour != 10 {
		t.Errorf("1M written: five-minute $%v, one-hour $%v — want $6.25 and $10", five, hour)
	}
}

func TestADatedSnapshotIsPricedAsItsModel(t *testing.T) {
	if _, ok := CardOf("claude-haiku-4-5-20251001"); !ok {
		t.Error("a pinned snapshot id found no row")
	}
}

// AN UNPRICED MODEL IS CHARGED THE DEAREST RATE AND NAMED, so the over-report is never read as a
// measurement.
func TestAnUnpricedModelIsChargedHighAndNamed(t *testing.T) {
	r := ScanTranscript(usageLine("claude-opus-9", 1_000_000, 0, 0, 0))
	if r.Cost != unpricedRate.Input {
		t.Errorf("cost = %v, want the unpriced input rate %v", r.Cost, unpricedRate.Input)
	}
	if len(r.Unpriced) != 1 || r.Unpriced[0] != "claude-opus-9" {
		t.Errorf("Unpriced = %v, want [claude-opus-9]", r.Unpriced)
	}
	var b strings.Builder
	if err := Report(writeTranscripts(t, usageLine("claude-opus-9", 1, 0, 0, 0)), record.Run{}, &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "Unpriced model(s): claude-opus-9") {
		t.Errorf("cost.md does not name the unpriced model:\n%s", b.String())
	}
	// A turn with no tokens (the client's synthetic turns) is not a charge to name.
	if z := ScanTranscript(usageLine("<synthetic>", 0, 0, 0, 0)); len(z.Unpriced) != 0 {
		t.Errorf("a zero-token turn named %v", z.Unpriced)
	}
	// Non-Anthropic and un-modelled Antigravity turns sum tokens cleanly at $0 and mark Unpriced
	// without falling back to fable rates.
	agyTxt := `{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","input_tokens":1000000,"output_tokens":500,"cache_read_tokens":2000}` + "\n"
	agyRow := ScanTranscript(agyTxt)
	if agyRow.Cost != 0 || agyRow.T != "unpriced" || agyRow.Inp != 1000000 || len(agyRow.Unpriced) != 1 {
		t.Errorf("antigravity row = %+v (want $0, unpriced, 1M input)", agyRow)
	}
	// Priced Gemini Antigravity turns compute published rates and report no Unpriced entries.
	gemTxt := `{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-3.5-flash-lite","input_tokens":1000000,"output_tokens":1000000,"cache_read_tokens":1000000}` + "\n"
	gemRow := ScanTranscript(gemTxt)
	wantGem := 0.30 + 2.50 + 0.03
	if math.Abs(gemRow.Cost-wantGem) > 1e-9 || len(gemRow.Unpriced) != 0 {
		t.Errorf("gemini-3.5-flash-lite row = %+v (want cost=%v, unpriced=[])", gemRow, wantGem)
	}
}

// ONE REQUEST WRITTEN AS SEVERAL LINES IS PRICED ONCE. The client writes a line per content block and
// repeats the usage on each; the 2026-10-17 smoke read 2.1x its cache reads by summing the lines.
func TestScanTranscriptPricesEachRequestOnce(t *testing.T) {
	line := func(out int) string {
		return fmt.Sprintf(`{"agentId":"a1","message":{"id":"msg_1","model":"claude-haiku-5-5","content":[{"type":"tool_use"}],"usage":{"input_tokens":2,"output_tokens":%d,"cache_read_input_tokens":50000,"cache_creation_input_tokens":10000}}}`, out)
	}
	r := ScanTranscript(strings.Join([]string{line(8), line(8), line(600)}, "\n"))
	if r.Turns != 1 || r.Cr != 50000 || r.Cw != 10000 || r.Out != 600 {
		t.Errorf("row = %+v — want 1 turn, 50000 cache read, 10000 written, 600 out", r)
	}
	want := (2*0.10 + 600*0.50 + 50000*0.01 + 10000*0.125) / 1e6
	if math.Abs(r.Cost-want) > 1e-12 {
		t.Errorf("cost = %v, want %v", r.Cost, want)
	}
}

// writeTranscripts writes each body to a file and lists them as the record names them, agent a<n>.
func writeTranscripts(t *testing.T, bodies ...string) []record.Transcript {
	t.Helper()
	m := map[string]string{}
	for i, b := range bodies {
		m[fmt.Sprintf("a%d", i)] = b
	}
	return transcriptsOf(t, m)
}
