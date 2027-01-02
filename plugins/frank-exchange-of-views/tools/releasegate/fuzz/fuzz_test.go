package fuzz

// Fuzz the ACTUAL debate.js orchestrator against the REAL feov-record binary. goja runs the
// unmodified script (harness faked); each agent() call is a seat that makes coherent, random,
// VALID tool calls into a real run directory and returns a randomised envelope to drive
// debate.js's own branches (verdict, gap counts, epochs, petitions). A failing run is a real
// finding (in debate.js, the tool, or verify), reproducible from its seed.
//
// COVERAGE CONTRACT. envelopeFor drives every eligible seat to exercise its whole verb surface,
// not a happy path: lens (verify/mint/inquiry/log/closing), merge (position/
// mint/close/regrade any axis/
// dispute-respond/spot-check/verdict/petition), blue (closing/dispute
// across all four dimensions/inquiry/retire/petition), bench
// (opinion/outcome/certify/assemble/petition-rule). The
// disputes docket is driven through the ENVELOPE (raiseDisputes/answerDisputes) and the
// petition->petition-rule docket through the RECORD and the plan that relays it
// (maybePetition/rulePetitions), so debate.js's routing runs too.
//
// ORACLES per run: (1) verify passes — whatever path the debate took, the record satisfies every
// invariant; (2) the JSON views (board/log/debate) exit 0 and parse; (2c) the six markdown
// views (ledger/archive/debate/changelog/citation-ledger/inquiries) render in-memory via
// view.Markdown and exit 0; (3) every dialectic prose renders in the report (the A1-A3
// write-here/read-there class); (4) #111 tier — every seat dispatched on the configured tier.
// COVERAGE GATE: across the run set, every event-emitting verb
// in verbsWithEvents must fire at least once (a regression that silently drops one fails loudly).
// `halt` terminates the run, so it is covered by the dedicated TestFuzzHaltPath, not the sweep.
//
// Run: go test ./releasegate/fuzz -run TestFuzzDebate -count=1   (respects -short by shrinking N).
// Confidence sweep: FUZZ_N=1000 go test ./releasegate/fuzz -run TestFuzzDebate -timeout 1200s.
// FUZZ_C overrides concurrency (runs are subprocess-bound, so the default oversubscribes cores).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/compute"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/consistency"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/eventloop"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/debatejs"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	reportdoc "github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatprobe"
)

// Capture only seat-id characters — NOT the trailing "." in "SEAT_ID: red-chair." — or the
// malformed id makes every tool call fail silently and the fuzz degrades to trivial PASS runs.
var seatRe = regexp.MustCompile(`SEAT_ID:\s*([A-Za-z0-9-]+)`)

// THE CITATION AXIS NEEDS A SOURCE TO FETCH (#256). `feov-record fetch` performs a REAL http GET —
// that IS the code under test, caps and all — so this harness serves it from 127.0.0.1 rather than
// stubbing it out. Loopback only: the same discipline internal/fetchcache's own tests use, so CI
// touches no external network while the whole fetch → cache → cite → anchor path runs end to end
// through the real binary. One server per test binary; the path varies so distinct URLs exercise
// cache misses as well as hits.
var (
	sourceSrvOnce sync.Once
	sourceSrvURL  string
)

func sourceURL(path string) string {
	sourceSrvOnce.Do(func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			// ONE REAL SCAN, so the one-page render has a success path to run: a PDF with no text
			// layer, cached with --ocr=false and never read.
			if req.URL.Path == "/scan.pdf" {
				w.Header().Set("Content-Type", "application/pdf")
				_, _ = w.Write(seatprobe.ScannedFixturePDF())
				return
			}
			fmt.Fprintln(w, sourceBody(req.URL.Path))
		}))
		sourceSrvURL = srv.URL // deliberately never closed: it lives for the test binary
	})
	return sourceSrvURL + path
}

// sourceBody is the text the loopback source serves at path, which a cite of it quotes: one
// sentence, so a span of all of it starts and ends where the source starts and ends a sentence.
func sourceBody(path string) string { return "Fuzz source body for " + path + "." }

// sourceFragment is a span sourceBody holds once that starts inside its clause, which the tool
// refuses (fetchcache.SpanBoundary).
func sourceFragment(path string) string { return "source body for " + path }

// sourceTruncation is a span sourceBody holds once that starts its sentence and stops inside its
// clause, which the tool refuses (fetchcache.SpanBoundary).
func sourceTruncation(string) string { return "Fuzz source body" }

// mootPending and mootSpent carry the sweep's single `close --as moot` drive. Package-level and
// atomic because the sweep runs its seeds concurrently and each seed runs its seats concurrently:
// the drive belongs to the SWEEP, so its namespace has to be the sweep's. Reset by TestFuzzDebate
// so -count=2 measures twice rather than reporting the first run's fact for the second; a sweep
// split into parts arms it in part 0 alone (sweeptally_test.go).
var (
	mootPending atomic.Bool
	mootSpent   atomic.Bool
)

// mintPoolClasses are the GapClass words a random mint draws from: every value whose
// material_default is `by_grade`, bar the catch-all, which has its own drive (r.mint). Read off the
// enum, so a value added to the closed set joins the pool or the deliberate drive by its facet.
var mintPoolClasses, mintDrivenClasses = gapClassesByMateriality()

// gapClassesByMateriality splits the GapClass vocabulary by its material_default facet: the
// `by_grade` words (the catch-all excepted) and the `always`/`never` words.
func gapClassesByMateriality() (byGrade, fixed []string) {
	vals := recordpb.GapClass(0).Descriptor().Values()
	for i := 0; i < vals.Len(); i++ {
		c := recordpb.GapClass(vals.Get(i).Number())
		if c == recordpb.GapClass_GAP_CLASS_UNSPECIFIED || c == recordpb.GapClass_GAP_CLASS_UNCLASSIFIED {
			continue
		}
		switch recordpb.MaterialDefault(c) {
		case recordpb.ClassMaterial_CLASS_MATERIAL_BY_GRADE:
			byGrade = append(byGrade, recordpb.Word(c))
		case recordpb.ClassMaterial_CLASS_MATERIAL_ALWAYS, recordpb.ClassMaterial_CLASS_MATERIAL_NEVER:
			fixed = append(fixed, recordpb.Word(c))
		}
	}
	return byGrade, fixed
}

// classDrive carries the sweep's deliberate mints: each `always`/`never` class is minted ONCE per
// sweep, as closeGap closes as `moot`. Sweep-wide for the same reason, reset by TestFuzzDebate, and
// armed in part 0 alone of a split sweep.
// pending is what is still owed; landed is what a mint landed under.
var classDrive struct {
	mu      sync.Mutex
	pending []string
	landed  map[string]bool
}

// resetClassDrive clears what landed, and arms the sweep's deliberate class mints when armed: a
// split sweep arms them in one part only.
func resetClassDrive(armed bool) {
	classDrive.mu.Lock()
	defer classDrive.mu.Unlock()
	classDrive.pending = nil
	if armed {
		// A CLASS A READING DEFINES LANDS ON A READING ALONE (record.ReadingMintedClasses): the reading
		// drive mints it and settles it landed; the pool's drawn mint of it would be refused for want of a
		// standing reading at every try.
		for _, c := range mintDrivenClasses {
			if !slices.ContainsFunc(record.ReadingMintedClasses(), func(rc recordpb.GapClass) bool { return recordpb.Word(rc) == c }) {
				classDrive.pending = append(classDrive.pending, c)
			}
		}
	}
	classDrive.landed = map[string]bool{}
}

// takeClassDrive hands out one owed class, or false when none is owed.
func takeClassDrive() (string, bool) {
	classDrive.mu.Lock()
	defer classDrive.mu.Unlock()
	if len(classDrive.pending) == 0 {
		return "", false
	}
	c := classDrive.pending[0]
	classDrive.pending = classDrive.pending[1:]
	return c, true
}

// settleClassDrive records a deliberate class's mint: landed spends it; a refusal puts it back,
// because the word's whole coverage is this one drive.
func settleClassDrive(c string, landed bool) {
	classDrive.mu.Lock()
	defer classDrive.mu.Unlock()
	if landed {
		if classDrive.landed == nil {
			classDrive.landed = map[string]bool{}
		}
		classDrive.landed[c] = true
		return
	}
	classDrive.pending = append(classDrive.pending, c)
}

// unlandedClassDrive is the deliberate classes no mint landed under, sorted.
func unlandedClassDrive(landed map[string]bool) []string {
	var out []string
	for _, c := range mintDrivenClasses {
		if !landed[c] {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

// lockedRand is the seed's generator, safe for the concurrent seats phase 3 introduces.
//
// A WRAPPER RATHER THAN A MUTEX AT EVERY CALL SITE: there are 23 draws across this file, all
// Intn, and a lock the caller has to remember is a lock somebody eventually does not. The type
// makes the guarantee structural — a draw cannot be taken without it.
//
// It does NOT preserve per-seed determinism, and that is stated rather than hidden: the SEQUENCE
// is deterministic, but which seat takes which draw depends on the interleaving, so a seed no
// longer reproduces its own run. That cost is #630's, argued there; the run directory is kept on
// failure and the record carries the true ordering, which is what a failing seed is read from.
type lockedRand struct {
	mu sync.Mutex
	r  *rand.Rand
}

// registerArgs is a seat's `register` argv. THE BENCH NAMES WHAT ITS SITTING IS FOR and no other
// seat may, so this asks the write path's own question rather than keeping a list of which ids are
// the bench. `docket` is the sitting the chair dispatches, which is what the fuzz drives.
//
// A bench register without one is REFUSED, and these call sites discard the error — so the miss
// arrived many steps later as a TypeError out of the engine, on a run whose bench had simply never
// sat. That discard is its own defect and is filed separately; this is the fix for the argv.
func registerArgs(seatID, occasion string) []string {
	args := []string{"register", "--seat-id", seatID}
	if record.SeatOwesOccasion(seatID) {
		// THE SITTING NAMES ITSELF. Hardcoding `docket` would register all four bench sittings as
		// docket rulings, which is the fact this field exists to stop being guessed — and it would
		// leave three of the four words undriven while the surface census counted the flag covered.
		if occasion == "" {
			occasion = "docket"
		}
		args = append(args, "--occasion", occasion)
	}
	return args
}

func newLockedRand(seed int64) *lockedRand {
	return &lockedRand{r: rand.New(rand.NewSource(seed))}
}

func (l *lockedRand) Intn(n int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Intn(n)
}

// run is the runner's resolved handle. NewRun rather than OpenRun: a runner is constructed
// before the directory necessarily exists, and a fuzz iteration that cannot resolve should
// fail on the assertion it was testing, not here.
//
// RESOLVED BY THE CONSTRUCTOR, NOT ON FIRST USE. It was written lazily — resolve once, cache,
// return the cached handle — on a base where the seats were serial. Phase 3 made them
// concurrent, and `envelopeFor` runs on a goroutine per seat, so every board read below reaches
// this from several goroutines at once: the lazy write is a data race that no reordering of the
// draws would make safe. A cached resolution is a snapshot, and a snapshot taken lazily is
// taken at a moment the caller does not control. newRunner does it once, up front, where both
// call sites already hold a runDir that resolves.
func (r *runner) run() record.Run { return r.runHandle }

// newRunner resolves the run once and hands back a runner whose handle is immutable.
func newRunner(bin, runDir string, rng *lockedRand) *runner {
	run, _ := record.NewRun(runDir)
	// THE WRITER IS FOUND BESIDE THE BINARY, as the hooks find it beside themselves
	// (sittinghook.writerPath): buildBinary builds both into one directory.
	writer := filepath.Join(filepath.Dir(bin), testbuild.ExeName(sittingWriterName))
	r := &runner{bin: bin, writer: writer, runDir: runDir, runHandle: run, rng: rng, registered: map[string]bool{}}
	// EVERY RUN IS ASKED A QUESTION, which its seats are handed (handNext). A drive that states terms wrote
	// its settings already, or writes them over these; a staged record that states none holds the question
	// alone, and its terms stay unstated.
	settings := filepath.Join(runDir, record.InputsDir, record.RunConfigName)
	if _, err := os.Stat(settings); errors.Is(err, fs.ErrNotExist) {
		body, err := json.Marshal(map[string]string{"topic": fuzzQuestion})
		if err == nil {
			err = writeSetup(settings, body)
		}
		if err != nil {
			r.noteActErr("store the run's question: " + err.Error())
		}
	}
	return r
}

// gapSet is a set of gap ids that concurrent seats mark and read. Each carries its OWN lock rather
// than r.mu: the seats mark these from envelopeFor, which runs on a goroutine per seat on purpose
// (sibling lanes contend on one run directory — the contention this gate exists to create), and a
// lock scoped to one set is held for a map access and nothing else, so it can neither span a
// subprocess nor nest inside a caller that already holds r.mu.
type gapSet struct {
	mu sync.Mutex
	m  map[string]bool
}

func (g *gapSet) add(ids ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m == nil {
		g.m = map[string]bool{}
	}
	for _, id := range ids {
		g.m[id] = true
	}
}

func (g *gapSet) remove(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.m, id)
}

func (g *gapSet) has(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.m[id]
}

// runner shells the real binary for one run's seats. runDir + bin are fixed per fuzz iteration.
type runner struct {
	// mu guards every mutable field below that has no guard of its own (each gapSet's lock is
	// named where it sits). The seats run concurrently as of #630 phase 3, and
	// these were single-threaded by accident rather than by design. It is held around the state
	// itself and NEVER across r.exec — a lock spanning a subprocess would put the serialization
	// back one layer down and buy nothing but a slower version of the old behaviour.
	mu          sync.Mutex
	bin, runDir string
	// anchorOracle is the per-act oracles' replay of the report, behind a lock of its own
	// (anchororacle_test.go).
	anchorOracle anchorReplay
	// drawnCuts numbers blue's drawn pure cuts of a cited sentence (drawnCitedCut).
	drawnCuts int
	// drawnAppliedCuts counts those whose citation a computation applied, each retiring that computation
	// before its cut lands, so a count of the lifecycle arm's own retires can leave them out.
	drawnAppliedCuts int
	// writer is the feov-sitting-write binary the hooks hand a sitting's harness-observed facts to:
	// its envelope's admission at PostToolUse and its close at SubagentStop (dispatchReturns).
	writer string
	// sittingAgent is the agent id of each seat's open sitting, where its opening carried one
	// (registerTwice, lookThenRegister): the agent whose stop dispatchReturns writes.
	sittingAgent map[string]string
	// workedItem is the key of the item each sitting of a lens or of blue was last handed as current by
	// the writer's next phase (headMovesOnlyOnDischarge), by seat and sitting.
	workedItem map[string]string
	// unreturned counts, per seat, the dispatches opened (dispatchOpens) that have not yet returned
	// (dispatchReturns), whether or not the sitting's opening carried an agent. It counts DISPATCHES,
	// not registers: a seat a drive registers between dispatches (register, from closeGap or
	// minterOf) opens none. runOne and every test that drives sittings assert it is zero at the end
	// (unreturnedDispatches), so a dispatch that skips its return fails them, and dispatchReturns
	// records a return with no open dispatch as a harness error.
	unreturned map[string]int
	// returnsUnopened counts the returns dispatchReturns saw with no dispatch of their seat open.
	returnsUnopened int
	// openUnderAgent makes every sitting sit opens carry an agent (registerTwice), for a test that
	// needs a close to join on no draw.
	openUnderAgent bool
	// endWithoutEnvelope is how many of the next agent-bearing sittings' dispatches end without their
	// envelope (endsWithoutEnvelope), for a test that drives that shape on no draw.
	endWithoutEnvelope int
	// forceBlueFails drives blueFailsSeed's run (failedblue_test.go), and blueFails holds it for the
	// forced-UNVERIFIED run too: every blue-respond sitting opens
	// under an agent and ends without its envelope, until the engine stops the run on it.
	forceBlueFails bool
	// failedSittings counts the sittings dispatchReturns closed with no admission written, of a
	// seat whose work arrives as items: the sittings the record must read as failed
	// (record.FailedSittings), which runOne compares with what the record does read.
	failedSittings int
	// runHandle is runDir RESOLVED, filled by the constructor and never written again. It is
	// the one field mu does not guard, and deliberately so: it is immutable after construction,
	// which is what makes it safe to read from the concurrent seats above.
	runHandle record.Run
	rng       *lockedRand
	// anchorOfferErr is the first lens sitting whose work list offered a citation or computation it does
	// not own.
	anchorOfferErr string
	// owedRecheck is, by seat, the latest reason dischargeOwed left an owed anchor standing.
	owedRecheck map[string]string
	// offeredToOwner counts, by kind, the owner sittings whose work list offered an anchor of that
	// kind for its first check (checkAnchorOffers).
	offeredToOwner map[string]int

	// progress is when a command of this run last finished (UnixNano) — what driveDebate's stall
	// tripwire reads. Atomic: every seat's goroutine writes it.
	progress atomic.Int64
	// maxEpochs is the epoch limit this run's config states; zero is setup's default, which every
	// run but the forced-limit seed's carries.
	maxEpochs int

	registered map[string]bool
	// lensSittings is each lens's sittings this run, by seat: the cost the retirement rule bounds.
	lensSittings map[string]int
	// blueSittings is blue-respond's sittings this run, and blueAgain those it sat on the gaps
	// the tool engaged it on (X22a): the cost the second sitting adds, and how often it is driven.
	blueSittings, blueAgain int
	// againOn is the gaps the tool engaged blue's next sitting on, which the engine sits it on next:
	// the plan's party names the chair's gaps, so the second sitting reads its own here. It is set
	// from an envelope the ENGINE RECEIVED (envelopeReceived): one the harness gave up on names
	// nothing debate.js reads, so the engine sits blue on nothing more.
	againOn []string
	// chairRegisters is how many times red-chair has registered — with no hook bracket in this
	// driver each register opens a chair sitting, so it is the epoch the record derives for the
	// next write — kept here so the driver can name a prior epoch to --carried-from without reading
	// it back out of a seat id, which carries none.
	chairRegisters int
	// declared is how many `declare` calls the record accepted — the count every role's work list
	// must carry, read back by the declarations oracle.
	declared int
	// minter: gap id -> the LENS seat whose mint created it. THE ORIGINATOR CLOSES (roundless
	// §III.B.3): the record refuses a `close` (without --carried-from) or a `regrade` on a gap
	// from any seat but the one whose mint created it, so every close and regrade this driver
	// issues has to be issued as that lens. The chair mints nothing now; its acts on a gap are
	// `carry`, `spot-check`, `position`, `verdict` and `dispatch`.
	minter map[string]string
	// planThisSitting is the plan `dispatch next` printed at the start of the chair sitting in progress.
	planThisSitting map[string]any
	// areaSpotChecks counts the spot-checks of a stale area this run filed, and reReadied is set where
	// one of the chair sitting in progress bore a change re_ready (spotCheckAreas, takeReReadied).
	areaSpotChecks int
	reReadied      bool
	// planEpoch and planLimit are the epoch the latest chair plan opened and the run's epoch limit, read
	// off that plan under mu: the sittings it dispatches act in that epoch (blueClosingsOnly).
	planEpoch, planLimit int
	// lastPassRefusal is the gate's refusal of a PASS the plan permitted — the chair's duty undone.
	lastPassRefusal string
	// passOverAnotherSeat names a blocker another seat must clear, standing when the plan permitted
	// the PASS the gate then refused. pass_permitted means only the chair's own items remain, so this
	// is the plan and the gate disagreeing (#1202), never the chair's lapse.
	passOverAnotherSeat string
	// passBlockersErr is the oracle's own failure to read the blocker list when the gate refused a
	// PASS the plan permitted. It fails the run: read as "no other seat's blocker" it would pass the
	// oracle it disabled.
	passBlockersErr string
	// inquiryReadErr is the drive's first failure to read the inquiries' judged states. It fails the
	// run: read as "no inquiries" it would leave blue's open inquiries unsettled and the logic lens's
	// unchecked ones unchecked, and the inquiry oracle would then find a PASS nothing reached.
	inquiryReadErr string
	// inquiryChecks counts the checks the tool ADMITTED from the owning lens, and
	// inquiryCheckRefused each refusal class of `inquiry check` the drive drove and the tool refused
	// with the code the class carries (inquiryCheckClasses). The sweep gates both at zero.
	inquiryChecks       int
	inquiryCheckRefused map[string]int
	// questionParts guards the question's drive (questionparts_test.go): the refusal classes of
	// `question check` driven this run, and the parts' read failure, which fails the run.
	questionCheckRefused map[string]bool
	questionReadErr      string
	// inquiryUnseats counts the gaps below material minted about a checked inquiry after which the
	// owner's check was owed again, its item naming the gap (unseatInquiryCheck). The sweep gates it
	// at zero.
	inquiryUnseats int
	// inquiryIDErr is the first `inquiry propose` that SUCCEEDED and whose result carried no inquiry
	// id the harness could read. It fails the run: read as "nothing to record" it would leave the
	// record of a fate and the inquiry `--about` reference undriven behind a green sweep.
	inquiryIDErr string
	// inquiryRecords counts the fates the tool ACCEPTED on an id read from a propose result — the
	// drive inquiryIDOf feeds. The sweep gates it at zero.
	inquiryRecords int
	// closingsFiled counts the closings a party filed on a docketed gap its plan said it owed, and
	// closingsRefused the envelopes refused while one stood unfiled, so the refusal is driven too.
	// closingWaits counts the plans that held a closing owed on a gap and convened no bench on
	// it — the bench waiting; the sweep gates each at zero. positionsWithheld counts the chair
	// sittings that withheld a PASS their plan permitted and argued why, reported and not gated.
	closingsFiled, closingsRefused, closingWaits, positionsWithheld int
	// ordersRefused counts the edits the tool REFUSED for a section out of the order the report
	// ships in (orderRefused). The sweep gates it at zero. orderAdmittedErr is the first such edit
	// the tool recorded, or refused without naming the order; it fails the run.
	ordersRefused    int
	orderAdmittedErr string
	// spansRefused counts the cites the tool REFUSED for a source span the source's text does not
	// hold (citeSpan). The sweep gates it at zero. spanAdmittedErr is the first such cite the tool
	// recorded, or refused without saying the span is not in the text; it fails the run.
	spansRefused    int
	spanAdmittedErr string
	// pureCutsRemoved counts the pure cuts of an evidenced sentence whose removed_anchors hold its
	// anchors and whose report holds none of them after; proseDropRefused counts the rewrites of it the
	// tool REFUSED for dropping an anchor, or for leaving one on no words (cutEvidencedClaim). The sweep
	// gates each at zero, and evidencedCutSeed's run fails without them. evidencedCutErr is the first
	// such rewrite the tool recorded, refused without naming the anchor, or a cut that did not take its
	// anchors; it fails the run.
	pureCutsRemoved, proseDropRefused int
	evidencedCutErr                   string
	// anchorRetiresKept counts blue's drawn retires that took one anchor off a sentence that stayed word
	// for word; openMarkerRetiresRefused counts its drawn retires of an open gap's own marker, refused
	// naming the gap (F14). The sweep gates each at zero.
	anchorRetiresKept, openMarkerRetiresRefused int
	// mintBareRefused counts the mints the tool REFUSED for a prescription that would leave an anchor
	// bare (mintBaringCitation). The sweep gates it at zero, and mintBareSeed's run fails without one of
	// each kind (mintBareKinds).
	// mintBareAdmittedErr is the first such mint the tool recorded, or refused without saying so; it
	// fails the run. mintBareOther is the first other refusal the drive met, which a run that never
	// counts one names.
	mintBareRefused                    int
	mintBareAdmittedErr, mintBareOther string
	// mintBareKinds is the anchor kinds whose bare prescription the tool refused; mintBareSeed's run
	// fails without every kind (anchor.Kinds).
	mintBareKinds map[string]bool
	// sourceSearches counts the source searches whose hits round-tripped through `cite --source-span`
	// (sourceSearchCited). The sweep gates it at zero. sourceSearchErr is the first search that was
	// refused, found nothing, or printed a hit whose source_span is not the span cite took; it fails
	// the run.
	sourceSearches  int
	sourceSearchErr string
	// copiesRead counts, per reading form, the copy words its results named (noteCopy). The sweep
	// gates that `verify --url` named every seeded copy.
	copiesRead map[string]map[string]int
	// fragmentsDriven counts the cites driven to be refused for a span that starts mid-clause
	// (sourceFragment), and truncationsDriven for one that ends mid-clause (sourceTruncation);
	// refuse holds each to the refusal. bogusSpans rotates the three refused spans with no draw of
	// its own. The sweep gates both counts at zero.
	fragmentsDriven, truncationsDriven, bogusSpans int
	// heldCites counts the cites of a held span, every second of which names its words by line
	// (byLine); lineCites counts those admitted, each holding the words the line names. Each line cite
	// first drives one locator refusal, in turn both locators, neither, and lines past the text's
	// end (nextLocatorRefusal), counted in locatorRefusals. The sweep gates every count at zero.
	heldCites, lineCites int
	locatorRefusals      [3]int
	// reopenedReadied counts the plans that readied the owner of every reopened blocker they hold
	// (readiedForReopened), and reopenedPlans the plans holding one, whoever they readied.
	// computationReopenedReadied counts, by owner, the reopened COMPUTATIONS whose owner a plan readied; the
	// sweep gates both owners at zero. owedKept counts the lenses a plan's fold kept from retiring
	// because they owed work (three barren sittings or more, and a debt), and computationOwedKept those
	// whose debt held an unjudged computation; the sweep gates each at zero (THE DEBT GATE says why the
	// second is fed). reopenedOwnerErr is the first
	// reopened computation a plan gave an owner other than the run's computation owner; it fails the run.
	// owedKeptBy counts those folds by each kind of debt they held (owedKind).
	reopenedReadied, reopenedPlans int
	// unsoundReadied counts the plans holding an unsound-computation blocker that readied its judge or blue,
	// unsoundPlans the plans holding one, and unsoundAnswers the gaps a judge minted about a computation it
	// judged unsound. unsoundReadyErr is the first plan that held one and readied neither, with no
	// reason saying either had sat since. unsoundRepeats counts the repeat unsound judgements the tool
	// refused over the judge's open gap, and unsoundOverOpen the gaps a judge minted about a computation
	// while a gap of its own about that computation was open.
	unsoundReadied, unsoundPlans, unsoundAnswers int
	unsoundRepeats, unsoundOverOpen              int
	unsoundReadyErr                              string
	// unreadAnswers counts the gaps a lens minted about a citation whose source its check could not
	// read, unreadRepeats the repeat unreadable readings the tool refused over that gap, unreadRetires
	// blue's retires of such a citation, and unreadClosesRefused and unsoundClosesRefused the closes
	// the tool refused of a gap carrying a failed check that still stood — an unread citation, an
	// unsound computation (refuseStandingClose). unreadRetiresJoined is the citation retires that named the
	// gap about the citation and that the gap's change log lists (changeLogJoins).
	unreadAnswers, unreadRepeats, unreadRetires int
	unreadRetiresJoined                         int
	unreadClosesRefused, unsoundClosesRefused   int
	// THE READING AND ITS DEBT (plans/gap-is-the-one-holder.md §III.10): reading holds every count of
	// the standing-reading mint, the debt and its discharges (readingCounts, readingdebt_test.go), each
	// taken after the record's answer was read; the sweep gates each at zero. sourceClosesRefused is a
	// close of a `source` gap nothing answers refused by its live-answer demand (demandCloseRefused);
	// notTheWorkReadingsUnread the readings of a copy that is not the work that left the citation unread;
	// markedSentenceRefused a backing found-source reading of a marked sentence refused;
	// foundSourceRetriesRefused the identical found-source reading in one sitting refused.
	reading                   readingCounts
	sourceClosesRefused       int
	notTheWorkReadingsUnread  int
	markedSentenceRefused     int
	foundSourceRetriesRefused int
	// debtLeft marks each seat whose sitting in progress leaves its reading debts standing (leaveDebt):
	// its envelope is refused over them and the sitting ends without one (envelopeEnds).
	debtLeft map[string]bool
	// debtTried is, by lens, what answerReadingDebt's latest pass did about each reading debt it left
	// standing, and debtDetail the latest silent refusal or give-up one of its acts met: envelopeEnds
	// names both beside an envelope refused over a debt, which the anchor note (owedRecheck) never covers.
	debtTried  map[string][]string
	debtDetail map[string]string
	// crossArmRuns is how many times the cross-arm drive ran this run (crossArmMints), and oneURLDone
	// whether the one-url drive did (oneURLTwoSentences).
	crossArmRuns int
	oneURLDone   bool
	// notTheWorkCite is blue's cite of the copy that is not the work, and notTheWorkTried whether the
	// run's one try at it ran (citeNotTheWork).
	notTheWorkCite                string
	notTheWorkTried               bool
	computationReopenedReadied    map[string]int
	owedKept, computationOwedKept int
	owedKeptBy                    map[string]int
	reopenedOwnerErr              string
	// quotesRefused counts the found-source readings the tool REFUSED for a quote the report does
	// not hold (sourceQuoteRefused). The sweep gates it at zero. quoteAdmittedErr is
	// the first such act the tool recorded, or refused without saying whose sentence the quote
	// is; it fails the run.
	quotesRefused    int
	quoteAdmittedErr string
	// bridgesRefused counts the supports_with_bridge readings refused for naming no --bridge;
	// bridgesNamed the ones recorded with one; bridgeAdmittedErr is the first kindless one the tool
	// recorded. The sweep gates both counts at zero and the error at set.
	bridgesRefused, bridgesNamed int
	bridgeAdmittedErr            string
	// quoteDrives counts the lens drives that reached sourceQuoteRefused, which fires on every seventh.
	quoteDrives int
	// pagelessPageDriven is whether the citation owner's `verify --page` on a citation with no pages
	// has been refused in this run (pagelessPageRefused).
	pagelessPageDriven bool
	// repeatsRefused counts the second acts the tool refused in a sitting that holds one — a
	// position, a closing on a gap — each naming the act that answers the first. The sweep gates
	// it at zero.
	repeatsRefused int
	// oneGapRefused counts the mints the tool refused because an open gap of their class stood on
	// their sentence or inquiry. The sweep gates it at zero.
	oneGapRefused int
	// oneGapRedirects counts those refusals by the road they state — "own" for the refused seat's own
	// gap, "another" for another seat's — and oneGapNamingFinding the ones whose road names a finding
	// (plans/findings-fold.md §III.A2, §III.A6). The
	// sweep gates each road at zero and the finding count above it.
	oneGapRedirects     map[string]int
	oneGapNamingFinding int
	// movedDisputed is whether this run drove its one dispute of a gap its raiser regraded while
	// blue sat (disputeMovedGap), and movedDisputes how many met the stale refusal and
	// landed on the retry.
	movedDisputed bool
	movedDisputes int
	// unclassifiedMinted counts the mints under the catch-all `unclassified` that landed, and
	// unclassifiedRefused the ones the record refused for carrying no --reason. The sweep gates
	// both at zero.
	unclassifiedMinted, unclassifiedRefused int
	// unanswerableMintsRefused counts the mints refused because no citation or computation answers a gap
	// on their subject (unanswerableMint). The sweep gates it at zero.
	unanswerableMintsRefused int
	// repeatErr is the first repeated act the tool admitted, or refused without naming the act
	// that answers the first. It fails the run: an act stands as filed, and the refusal of a
	// second is where a seat learns what answers a wrong one.
	repeatErr string
	// rulerFilingsRefused counts the filings the tool refused the seat that rules their subject —
	// the bench's docket motion. The sweep gates it at zero.
	rulerFilingsRefused int
	// rulerFilingErr is the first such filing the tool admitted, or refused for another reason
	// than the gavel. It fails the run: a motion its own ruler filed is one no other seat can rule.
	rulerFilingErr string
	// trifleRemanded is the remanded gaps that are not material whose exchange no plan has yet
	// readied, and trifleRemandsRouted those a plan readied (remandroute_test.go). The sweep gates
	// the count at zero.
	trifleRemandsRouted int
	trifleRemanded      map[string]bool
	// blueRemandActs counts blue's acts on a remanded gap the remand's blocking item held it to
	// (answerRemands), and pastLimitRemandsRefused the bench's remands past the limit the tool refused
	// naming the dispositions that close the gap (remandroute_test.go). The sweep gates each at zero.
	blueRemandActs          int
	pastLimitRemandsRefused int
	// remandHolds counts the remand items blue's list held blocking before blue registered, on the
	// gaps the plan dispatching it owed a remand's exchange, and remandReleases those it rightly held
	// unblocked — blue had acted since the ruling (remandHeldBeforeRegister); blueSatSincePlan is
	// whether blue has sat since that plan. The sweep gates remandHolds at zero and reports releases.
	remandHolds, remandReleases int
	blueSatSincePlan            bool
	// lensTurns counts the lens engagements the relayed plans made on a gap blue had acted on since
	// the lens's last act there, and lensWaits the gaps a plan engaged blue on and not their
	// minter, whose turn had not come (lensturn_test.go). The sweep gates each at zero.
	lensTurns, lensWaits int
	// fateTurns counts the lens engagements on a gap about a report section whose turn a fate blue
	// changed helped bring (ruled by gblock 2026-11-05): those of lensTurns, and those that engage the
	// lens alone. The sweep gates it at zero.
	fateTurns int
	// lensAlone counts the gaps a plan engaged their minter on and not blue (the last audit before
	// the limits); docketsAfterAudit the plan's dockets on a gap whose lens had sat on it since its
	// floor; docketedClosesRefused the raiser's closes refused naming the author's undocketed proposal;
	// docketedOffList the docketed gaps a party's list was read and held off (remandroute_test.go,
	// lensturn_test.go). The sweep gates each at zero.
	lensAlone, docketsAfterAudit, docketedClosesRefused, docketedOffList int
	// lockRefused counts the minter's moves of an axis a ruling on a grade locked, which the tool
	// refused (benchorders_test.go); the rulings that locked an axis are read off the record at the
	// run's end (lockedAxes). forceBenchOrders is benchOrdersSeed's run, which takes every arm. The
	// sweep gates each count at zero.
	lockRefused      int
	forceBenchOrders bool
	// forceAuthorProposal is authorProposalSeed's run: every blue sitting that finds a gap to propose
	// on files, and the raiser leaves those proposals to the bench (authorproposal_test.go).
	forceAuthorProposal bool
	// authorProposalsFiled counts this run's forced author proposals.
	authorProposalsFiled int
	// forceGapOnGap is gapOnGapSeed's run: a lens raises a material gap on another lens's gap, the
	// dispatch dockets it at impasse, both lenses file their closings on it, and its author concedes
	// one docketing by taking the raiser's statement (gapongapseed_test.go). gogMints counts the gaps
	// the drive raised, gogLive is the latest, and gogConceded is set once the author's take landed.
	forceGapOnGap bool
	gogMints      int
	// party is the party seed whose play the run drives (partydrive_test.go), 0 for none; partyGaps is
	// the play's gaps by key, partySteps the steps it has taken, and partyHolds what held a step of a
	// play that states its steps (partyPlays), in the order recorded.
	party       int64
	partyGaps   map[string]string
	partySteps  map[string]bool
	partyHolds  []partyHold
	gogLive     string
	gogConceded bool
	// betweenStaleRetries is called after each stale refusal admitFresh records again, before the
	// act is recorded again: a deterministic test lands the other seats' acts there that a sweep's
	// concurrent seats land at will. nil in the sweep.
	betweenStaleRetries func(seatID, gapID string)
	// betweenCloseReadAndAct is called after closeGap read that gapID carries no standing failed check
	// and before its close is issued: a deterministic test lands there the sibling's reading that a
	// sweep's concurrent lenses land at will. nil in the sweep.
	betweenCloseReadAndAct func(gapID string)
	// betweenBareMintReadAndAct is called after mintBaringKind counted the lens's mints on the record
	// and before its mint of kind is issued: a deterministic test lands there the sibling lens's write
	// that a sweep's concurrent lenses land at will. nil in the sweep.
	betweenBareMintReadAndAct func(kind string)
	// betweenRefusalAndItsItems is called after refusedOverLeftDebt read the record's refusal of
	// seatID's envelope and before it reads the items that refusal is over: a deterministic test lands
	// there the other seat's act that a sweep's concurrent seats land at will. nil in the sweep.
	betweenRefusalAndItsItems func(seatID string)
	// actErr is the run's first act the tool answered otherwise than the drive expects
	// (acts_test.go): an admitted act refused, or a refused act admitted or refused for another
	// reason. driveDebate fails the run on it ahead of every oracle downstream of the act.
	actErr string
	// laterActErrs are the next few after it, for the failure to quote.
	laterActErrs []string
	// judged is, by seat, the anchors the seat has verified or reproduced in its sitting in
	// progress: the record keeps one such act per anchor per sitting, so a drive picking an anchor
	// for one asks here first (firstThisSitting). sit() clears a seat's set.
	judged map[string]map[string]bool
	// closedNow is the gaps each seat filed its closing on in its sitting in progress: a docket
	// motion it files on one of them is refused (record.requireNoClosingThisSitting).
	closedNow map[string]map[string]bool
	// lensMints: lens seat -> mints that LANDED, which fuzzLensStock bounds; the driver spreads its
	// mints over the lenses debate.js dispatches.
	lensMints map[string]int
	// lensReadings: lens seat -> the drawn readings its sittings made, which fuzzLensReadings bounds.
	lensReadings map[string]int
	// verbatimGaps: gap id -> the fix_new text blue applied verbatim from red's own mint. The
	// estoppel drive reads it to build a --quote that red's OWN prescription must refuse.
	verbatimGaps map[string]string
	// inquiryIDs: the tool-assigned inquiry ids this run has proposed. `--about-kind inquiry`
	// CHECKS its reference against the record, so a drive needs a real one — a composed id
	// would drive the refusal and never the success.
	inquiryIDs []string
	// disputeFiled records the gaps blue's proposed regrade was admitted on: a dispute is filed once
	// per gap, and its minter or the bench answers it.
	disputeFiled gapSet
	// presented records the gaps a responder was actually shown: a gap minted in the terminal
	// round never reaches blue, so its scenario was never dispatched and cannot be asserted.
	presented gapSet
	// evaluated records the gaps red actually SAT ON after blue had responded — the only ones
	// whose terminal fate red is answerable for. Blue repairing in the final round leaves a
	// satisfied gap legitimately open, because red never sits again.
	evaluated gapSet
	// heldOpen records the gaps the record held open when red last sat to close them (closeGap), so
	// their open fate is the record's, not work left unfinished: a close refused over a failed check
	// standing on the gap (standingCloseRefused); a gap before the bench, which is the bench's to rule
	// unless red concedes it; a gap a docketed gap about it locks; and a live-answer demand nothing meets,
	// in an epoch that takes no answer of blue's. closeGap clears it before each attempt.
	heldOpen gapSet
	// reproduced records the COMPUTE gaps whose computation a lens re-ran and confirmed. Red closes on
	// THIS, not on its own assertion that a computation happened.
	reproduced gapSet
	// applyMisses counts, by CAUSE, every time the verbatim-apply branch declined to apply.
	// Reported beside the verbatim tally so a zero there names its reason instead of implying one.
	applyMisses map[string]int
	// estoppelMisses is the same accounting one layer on, for the drive that turns a verbatim
	// apply INTO an estoppel refusal. `verbatimApplied` proved the precondition and the gate then
	// reported `estoppels=0` with nothing between the two numbers to say which step lost it —
	// which is how a red gate could name the guard as gone when the drive had simply declined.
	estoppelMisses map[string]int
	// schemas holds each dispatch's envelope schema compiled, and schemaRefusals every envelope
	// one of them refused, by seat (envelopeschema_test.go).
	schemas        envelopeSchemas
	schemaRefusals []string
	// disputeRefusals is why a proposed regrade was REFUSED, per gap. The scenario oracle reports a
	// missing dispute event; without this it cannot distinguish a drive that never ran from one
	// that ran and was told no, and those want opposite fixes.
	disputeRefusals map[string]string
	// unanswered is why blue's latest edit answering a gap did not land, per gap (noteUnanswered).
	unanswered map[string]string
	// #111: every model an agent() call carried, one per dispatch ("unset" if absent). The tier
	// oracle asserts all equal the configured tier — map-free, needs no bulk-seat list here.
	models []string
	// petition docket: petitions a party seat FILED on the record, awaiting the petition sitting the
	// chair's next plan convenes. Each: {who, class, motion}. Mirrors the disputes machinery
	// (raised) so the fuzz drives the petition/petition-rule path end to end.
	petitioned []map[string]any
	// petitionsFiled is every petition filed, with the chair sitting it was filed in; petitionRuledAt
	// is the bench occasion each was ruled at. The petition oracle reads the two.
	petitionsFiled  []filedPetition
	petitionRuledAt map[string]string
	// positionsHeard is every position the chair filed on a PASS it withheld; positionRuledAt the
	// bench occasion each was ruled at. overruledPending is the position the bench overruled since
	// the chair last sat, whose next sitting owes the verdict. The counts are the rulings and the
	// refusals driven (positionheard_test.go).
	positionsHeard   []string
	positionRuledAt  map[string]string
	overruledPending string
	// positionClass is the class a heard position named, by position; one that is always material
	// is upheld, never overruled (rulePositions). positionClassFrom is where a drawn run's rotation
	// through the classes starts (positionClassOf), and positionsClassed counts the positions its
	// chair has named a class on.
	positionClass     map[string]string
	positionClassFrom int64
	positionsClassed  int
	// positionFiled says the chair sitting in progress filed a position the bench hears, so the
	// plan it relays is the one it asks for after it (chairEnvelope).
	positionFiled bool
	// forcePosition is the bench ruling a position seed's run is forced to (positionFormOf): its
	// chair withholds its first permitted PASS its ruling's route fits the epoch limit
	// (lastWithholdEpoch), and its bench rules the position this way. "" in
	// every other run. positionForced is set once that chair has withheld, and heldTrifle once the
	// gaps run's lens has minted the gap it holds open for the bench to name (mintHeldTrifle).
	forcePosition string
	// forcePetitionSeat is the party whose first sitting a petition seed's run files one
	// (petitionSeatOf), and petitionForced is set once it has. hearingsAfter counts each hearing by
	// the party whose barrier convened it, and lastParty is the party that returned last.
	forcePetitionSeat, lastParty string
	petitionForced               bool
	hearingsAfter                map[string]int
	// positionNamedGaps is each gap a bench's upholding of a position named, in ruling order;
	// positionNamedAt is, by gap, the occasion and the chair sitting of that ruling, which the
	// forced-position oracle's failure names.
	positionNamedGaps          []string
	positionNamedAt            map[string]string
	positionForced, heldTrifle bool
	// trifleRefusals is each refusal of the gaps run's held-trifle mint (mintHeldTrifle), which the
	// forced-position oracle's failure names when no trifle landed; mintRefusal is, by lens, the
	// first line of its last mint the record refused.
	trifleRefusals []string
	mintRefusal    map[string]string
	// positionWithheldAt is the epoch whose chair sitting withheld the forced run's PASS, and
	// positionRuledAtEpoch the epoch of the chair sitting the bench's ruling on it followed;
	// positionPassedLate is the first epoch whose permitted PASS came past the route's window
	// (lastWithholdEpoch) and was passed, and positionLimit the epoch limit that window was read
	// under. The forced runs' failures name them: an exit at the limit is otherwise a guess.
	positionWithheldAt, positionRuledAtEpoch         int
	positionPassedLate, positionLimit                int
	positionsUpheldLens, positionsUpheldGaps         int
	positionsOverruled                               int
	positionRulingsRefused, repeatedPositionsRefused int
	// forceUnverified drives the run to the UNVERIFIED terminal verdict on a deterministic path: its
	// first-epoch lenses each mint a material gap blue disputes (mintWith, severityGrade), so the PASS is
	// held by construction, and every blue-respond sitting ends without its envelope (blueFails), so the
	// engine stops the debate UNVERIFIED at blue's third failed sitting in a row (debate.js seatStop). The
	// random sweep reaches UNVERIFIED only by such a stop, and an enum gate cannot stand on a draw.
	forceUnverified bool
	// benchOccasion is the occasion of the bench's sitting the drive holds now: who sits after its
	// ruling depends on it (sitsAfterRuling).
	benchOccasion string
	// standingAtPlan is the ids of the docketings standing when the latest chair plan was read: a
	// docketing a party's concession ended after it is one the bench was rightly convened on.
	standingAtPlan map[string]bool
	// forceEstoppel drives the ORDERED PAIR the estoppel guard needs — red prescribes concrete
	// text, blue applies it verbatim, red then mints against that same text — on one dedicated
	// seed, instead of hoping the sweep draws it.
	//
	// Left to the draw it is a chain of coins: the gap must be minted dirApply (2 in 10), must
	// carry a concrete proposal (40%), blue must reach the apply branch with the span still on
	// the page, and the estoppel mint must then win a 35% coin. Measured across 13 uncached
	// sweeps on clean main, that chain failed 6 times — a 46% red on the gate that guards a tag,
	// which runs it ONCE. More verbatim applications do not help: reds were observed with 6, 8
	// and 9 of them, so what is missing is not applications but the PAIR.
	forceEstoppel bool
	// staleOnSubject is set once the run has driven a Stale on a gap about a gap (staleOnASubject).
	staleOnSubject bool
	// staleOnSubjectMints is how many tries staleOnASubject has taken.
	staleOnSubjectMints int
	// subjectActs is the acts asked of a minter sitting now and not yet taken up (askSubjectAct).
	subjectActs []*subjectAct
	// forceVerified drives the VERIFIED terminal verdict on one seed instead of leaving it to the
	// draw. VERIFIED needs a board with no gap left at its limit, and every gap the sweep mints has
	// about a one-in-four chance of ending there (see directives), so the chance a run reaches
	// VERIFIED falls with every gap a run mints: seven lenses mint about seven.
	forceVerified bool
	// forceQualified is a forced-PASS run whose PASS derives QUALIFIED: blue covers its question part
	// as not obtained (nextPartCoverage), and the chair's PASS over it is the one a PASS over a part not
	// covered derives. Only the forced runs reach a PASS, so a drawn coverage never meets one
	// (forcedPassSeeds names which forced run takes which outcome).
	forceQualified bool
	// forceReopenedComputation drives one computation through judgement and reopening on a reopenedComputationSeed
	// run: blue computes on the sentence the edit drive rewrites, the owner judges the computation when its
	// work list offers it, blue rewrites the sentence, and the next plan readies the owner for the
	// reopened computation. Each step reads the record, never a count of sittings, so the chain holds on
	// every interleaving. reopenStage is the last step it reached, which the run's error names
	// when no plan readied the owner.
	forceReopenedComputation bool
	reopenStage              string
	// forceUnsoundComputation drives one computation to a standing unsound judgement on unsoundComputationSeed's run:
	// blue computes on the seeded sentence, the owner judges it unsound when its work list offers it, the
	// owner's gap carries it, and the next plan readies the judge or blue. unsoundStage is the last
	// step it reached, which the run's error names when no plan was readied for it.
	forceUnsoundComputation bool
	unsoundStage            string
	// forceOwedComputation makes blue-respond's sitting in owedComputationSeed's run compute on the seeded sentence
	// afresh whenever the computation lens has retired (computeOwed), so the plan after it holds a computation
	// nobody has checked, owed by a lens past its barren limit; owedComputations counts them, naming each script.
	forceOwedComputation bool
	owedComputations     int
	// ownerWhys is, in owedComputationSeed's run, the computation owner's line of every plan, in order: what the
	// sweep logs, so a forced run that keeps the owner fewer times than it plans says why.
	ownerWhys []string
	// ownerActs counts, in owedComputationSeed's run, the computation owner's admitted productive calls by
	// verb (countOwnerAct).
	ownerActs map[string]int
	// forceAbsentSpan drives one cite of a span its source does not hold on absentSpanSeed's run,
	// and absentSpanDriven is whether it has fired.
	forceAbsentSpan, absentSpanDriven bool
	// forceReadingDebt drives readingDebtSeed's run through a reading debt's whole life on a cited
	// source (readingdebtseed_test.go): debtChainCite is blue's citation the chain reads
	// (citeForDebtChain), debtChainCiteTried whether blue's one try at it ran, debtChainGap the
	// owner's gap on its reading, debtChainMinted whether that gap stands, debtChainDone whether
	// the chain completed, and debtChainStage the last step it reached, which the run's error names.
	forceReadingDebt bool
	// forceFateTurn drives fateTurnSeed's run through a fate turn (fateturnseed_test.go): fateTurnGap is
	// the lens's gap about the composed section, fateTurnInquiry the inquiry whose fate it prints,
	// fateTurnChanged whether blue has changed that fate answering it, and fateTurnStage the last step
	// the chain reached, which the run's error names when no fate turn was counted.
	forceFateTurn, fateTurnChanged              bool
	fateTurnGap, fateTurnInquiry, fateTurnStage string
	debtChainDone, debtChainMinted              bool
	debtChainStage                              string
	debtChainCite, debtChainGap                 string
	debtChainCiteTried                          bool
	// forceReadingRemoval drives readingRemovalSeed's run through the reading debt's discharges no drawn
	// act reaches (readingremovalseed_test.go); removal is its state.
	forceReadingRemoval bool
	removal             readingRemoval
	// composedGap is the voice lens's gap about composedInquiry's account, minted from a composed
	// source its list handed it, and composedAnswered whether blue has recorded that fate again
	// answering it (composedsource_test.go). composedHanded, composedGaps and composedAnswers count
	// the sources handed, those gaps and those answers; the sweep gates each at zero.
	composedGap, composedInquiry                  string
	composedAnswered                              bool
	composedHanded, composedGaps, composedAnswers int
	// forceEvidencedCut drives cutEvidencedClaim on evidencedCutSeed's run, once.
	forceEvidencedCut, evidencedCutDriven bool
	// forceMintBare drives citeForBareMint and then mintBaringCitation on mintBareSeed's run;
	// mintBareCited is whether blue's half has fired, and mintBareDriving holds the lens's half to one
	// sitting at a time.
	forceMintBare, mintBareCited, mintBareDriving bool
	// forceSourceDemand drives forcedSourceDemand on sourceDemandSeed's run, once; sourceDemandStage is
	// how far it reached, sourceDemandDriven where it drove every step. sourceDemandCite is the citation
	// blue's half placed, "" until the arm has read its label; afterTheDemandCiteLands is called
	// between the cite's landing and that read: a test's seam for the lens sitting alongside.
	forceSourceDemand       bool
	sourceDemandStage       string
	sourceDemandCite        string
	afterTheDemandCiteLands func()
	// forceLifecycle drives forcedLifecycle on lifecycleSeed's run, once; lifecycleStage is how far it
	// reached, lifecycleDriven where it drove every step, and lifecycleLeftOpen the gap its reaching
	// retire left open for the next plan to engage its lens on.
	forceLifecycle                    bool
	lifecycleStage, lifecycleLeftOpen string
	// lifecycle is the anchor lifecycle's counts (lifecycleCounts).
	lifecycle lifecycleCounts
	// forceStaleness drives forcedStaleness on a stalenessSeeds run, once; stalenessStage is how far it
	// reached, stalenessDriven where it drove every step, and stalenessAnchor the computation whose
	// judgement the seam forges standing once the debate ends.
	forceStaleness                  bool
	stalenessStage, stalenessAnchor string
	// forceScreenUnsound drives screenBeforeHeldOut and screenAtLimit on limitSeed's run;
	// screenUnsoundComputation is blue's computation they judge, "refused" where blue's compute was, and
	// "" until the first chair sitting.
	forceScreenUnsound       bool
	screenUnsoundComputation string
	// screenJudged is each owner whose half of the lenses' half of that arm has run (screenAtLimit).
	screenJudged map[string]bool
	// limitDebtCite is blue's citation the citation owner reads `refutes` in the epoch that holds blue
	// out, so the run ends on a reading debt (screenAtLimit); "refused" where blue's cite was, "" until
	// blue cites it (screenBeforeHeldOut).
	// limitDebtSentenceCited is the sentence it sits in, and limitDebtRead the owner's reading's
	// events.id, 0 until it lands — what limitDebtDischarge reads the record from.
	limitDebtCite, limitDebtSentenceCited string
	limitDebtRead                         int64
	// provedExpectedError fires the --expect-error drive once per run. A computation whose FAILURE is
	// the result — proving a path is absent, a command missing — is a distinct contract from the
	// answering computation beside it, and the sweep had never passed the flag that says so.
	provedExpectedError bool
	// registering closes when a seat's register HAS LANDED. `registered` above answers whether
	// one was started; this answers whether it finished, which is what every append needs.
	registering map[string]chan struct{}
	// forceHalt makes the judge-petition sitting rule HALT (the dedicated halt-path test), instead
	// of the granted/denied the random path uses. A halt ends the run HALTED; kept out of the
	// random oracle on purpose (it reshapes every downstream expectation).
	forceHalt bool
	// forceParts is partsSeed's run, which drives every part refusal (parts_test.go); partRefused
	// counts each by kind, partsRecorded the lanes' parts the run recorded, and withheld the lane that
	// records none.
	forceParts    bool
	partRefused   map[string]int
	partsRecorded int
	withheld      map[string]bool
	// sharedInquiry is the inquiry the frontier proposes for every lane to settle, "" on a run that
	// proposes none (lanesdisagree_test.go).
	sharedInquiry string
	// proposalGates counts the proposed-act and docketing drives the sweep gates by key (countGate):
	// the sides that stated nothing refused, the acts a closings-only sitting refuses and the closings
	// it files, the proposals a ruling's tombstone bars. The counts read off the stream at the
	// run's end — docketings by cause, the bench's answers by cause and side, ruling tombstones by side —
	// join them in the run's outcome (docketTally).
	proposalGates map[string]int
	// partyNamed is what the first defect each party oracle counted is, by its key (partyTally).
	partyNamed map[string]string
}

func (r *runner) coin(pct int) bool { return r.rng.Intn(100) < pct }

// maybe runs fn with pct% probability — the coin-gated-action idiom, without the `if` nesting.
func (r *runner) maybe(pct int, fn func()) {
	if r.coin(pct) {
		fn()
	}
}

// applyTurn alternates the two verbatim-apply arms ACROSS THE WHOLE SWEEP. Package-level and
// atomic because runs execute in parallel goroutines and each reaches the apply branch only
// about once — a per-run counter never reaches its second turn. See its use for the measurement.
var applyTurn atomic.Int64

// inquiryIDOf pulls the tool-assigned inquiry id out of a propose result, or "" when the result
// names none.
func inquiryIDOf(out string) string { return inquiryIDPat.FindString(out) }

// THE SHAPE IS THE TABLE's. The record mints the id, it comes back on stdout and is never
// recomposed here; the pattern that finds it there is anchor.IDPattern, the one id matcher, so a
// change to the id shape moves this reader with it. A pattern kept by hand matches nothing after
// such a change, and every drive fed from it — the record of a proposed inquiry's fate, the inquiry
// `--about` reference — silently stops: see runner.inquiryIDErr and the inquiry-record gate.
var inquiryIDPat = regexp.MustCompile(`\b` + anchor.IDPattern("inquiry") + `\b`)

// gapIDPat folds a gap id out of a stated reason, so the reasons tally by what they say.
var gapIDPat = regexp.MustCompile(`\b` + anchor.IDPattern("gap") + `\b`)

// unmintedCitation and unmintedGap are ids of the RIGHT SHAPE that no run mints (a mint is four
// random bytes; these are one value in 2^32). The probes that pass them test the record's
// refusal of a reference it does not hold — a value of the wrong shape is refused by the flag
// before any view is asked, and would pass the probe without reaching what it probes.
var (
	unmintedCitation = anchor.ID("citation", [4]byte{0xff, 0xff, 0xff, 0xff})
	unmintedGap      = anchor.ID("gap", [4]byte{0xff, 0xff, 0xff, 0xff})
)

// refusedByShape reports whether out is a flag's SHAPE refusal of id (flags.ShapedValue.Set)
// rather than the record's refusal of a reference it does not hold.
func refusedByShape(out []byte, id string) bool {
	return strings.Contains(string(out), strconv.Quote(id)+" is not ")
}

// cmd is a small fluent builder for a seat verb — `<role> <verb> --seat-id <seatID> …` (exec
// appends --run). It collapses the conditional-flag arg-slice boilerplate: set() always adds a
// flag, on() adds it with pct% probability, bare() adds a boolean flag. run() shells the binary.
type cmd struct {
	r    *runner
	args []string
	// command is the program after `--` (compute's), which the invocation places last.
	command []string
}

// do takes the verb as it is TYPED, so a verb under a subgroup is passed as the words a seat
// would write ("inquiry propose") rather than needing a second parameter for the group.
// do builds one invocation. THE ROLE IS GONE FROM THE ARGS: the tree is scoped to the seat, so the
// seat id is the only thing that says which verbs exist.
func (r *runner) do(verb, seatID string) *cmd {
	return &cmd{r: r, args: append(strings.Fields(verb), "--seat-id", seatID)}
}
func (c *cmd) set(flag, val string) *cmd { c.args = append(c.args, flag, val); return c }

// runs sets the command after `--`.
func (c *cmd) runs(argv []string) *cmd { c.command = argv; return c }

// keyed adds, pct times in a hundred, a --key drawn from everything the act states so far: a key
// names one act, so two acts under one key state the same thing (contentKey).
func (c *cmd) keyed(pct int, prefix string) *cmd {
	if c.r.coin(pct) {
		c.args = append(c.args, "--key", contentKey(prefix, c.args))
	}
	return c
}
func (c *cmd) bare(flag string) *cmd { c.args = append(c.args, flag); return c }
func (c *cmd) on(pct int, flag, val string) *cmd {
	if c.r.coin(pct) {
		c.args = append(c.args, flag, val)
	}
	return c
}

// sentenceOrEdited is what an anchoring act quotes: the seeded sentence no edit touches (reportQuote,
// whose moved it returns), or, one act in four, the one the edit drive rewrites.
func (r *runner) sentenceOrEdited() (quote string, moved bool) {
	if r.coin(25) {
		// THE EDITED SENTENCE'S WORDS, while the report holds them: the edit drive rewrites that
		// sentence, and a cite of words it took out is refused by the report's placement.
		if cur, err := record.RenderRun(r.run()); err == nil {
			if _, _, lerr := anchortext.LocateOnce(string(cur), "across the whole sampled corpus", anchortext.StopAtParagraph); lerr == nil {
				return "across the whole sampled corpus", false
			}
		}
	}
	return r.reportQuote(fuzzQuote)
}

// fuzzQuote is the seeded sentence's words an anchoring act of the drive quotes while the report holds
// them once (reportQuote).
const fuzzQuote = "§ fuzz sentence"

// reportQuote is what an anchoring act quotes in place of want: want while the report as it renders
// now places it once, else the first sentence of that report that places once (reportPlaces), and
// moved whether it is that other sentence. Draws nothing. The act's call site tallies a moved quote by
// what the act got (noteMovedQuote).
//
// THE SEEDED SENTENCE DOES NOT LAST THE RUN: a raiser's text the bench applies, or blue accepts, can
// replace the whole of it, and on seed 40 at R19 every later act quoting "§ fuzz sentence" was
// refused as a quote the report does not hold — a drawn citation first, then every owed answer — each
// counted as the drive's own error. Where the report places no sentence once, or cannot be rendered,
// want is kept and the act's refusal names it.
func (r *runner) reportQuote(want string) (quote string, moved bool) {
	cur, err := record.RenderRun(r.run())
	if err != nil || placedOnce(cur, want) {
		return want, false
	}
	places := reportPlaces(cur, "")
	if len(places) == 0 {
		return want, false
	}
	return places[0], true
}

// noteMovedQuote tallies an act of verb whose quote reportQuote moved off the seeded sentence, by what
// the act got: admitted, or refused — a refusal the drive drives included.
func noteMovedQuote(verb string, moved, admitted bool) {
	if moved {
		noteEither([]string{verb}, "an act's quote of the seeded fuzz sentence the report no longer holds, placed on another sentence", admitted)
	}
}

// placedOnce is whether report cur places quote once, as an anchoring act's --quote is placed.
func placedOnce(cur, quote string) bool {
	_, _, err := anchortext.LocateOnce(cur, quote, anchortext.StopAtParagraph)
	return err == nil
}

// reportPlaces is where an anchoring act may stand in report cur, in the order tried: the fuzz
// sentence while cur places it once, then first (a gap's own marked sentence, "" for none), then each
// other sentence of cur — each a quote cur places once, none repeated, no heading.
func reportPlaces(cur, first string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(q string) {
		q = strings.TrimSpace(q)
		if q == "" || seen[q] || strings.HasPrefix(q, "#") {
			return
		}
		seen[q] = true
		if placedOnce(cur, q) {
			out = append(out, q)
		}
	}
	add(fuzzQuote)
	add(first)
	for _, sp := range anchor.Sentences(cur) {
		add(plainText(cur[sp[0]:sp[1]]))
	}
	return out
}

// noteInquiry remembers a tool-assigned inquiry id so the --about drive can name a real one.
func (r *runner) noteInquiry(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inquiryIDs = append(r.inquiryIDs, id)
}

// noteInquiryIDErr keeps the first propose result no inquiry id could be read from.
func (r *runner) noteInquiryIDErr(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inquiryIDErr == "" {
		r.inquiryIDErr = msg
	}
}

// orderRefused drives an edit that would put a section out of the order the report ships in — one
// written after the section that closes the text, or a TL;DR after text of the report's own — and
// holds the tool to refusing it with the order named and the report as it stood.
func (r *runner) orderRefused(seatID string) {
	before, err := record.RenderRun(r.run())
	if err != nil || !strings.Contains(before, "Whether the trend outlasts the sample") {
		return
	}
	text := "Whether the trend outlasts the sample.\n\n## Appendix\n\nA section after the last one"
	if r.coin(50) {
		text = "Whether the trend outlasts the sample.\n\n## TL;DR\n\nA summary at the end"
	}
	// WHETHER THE REFUSED EDIT WAS RECORDED IS READ OFF THE RECORD: seats sit at once, so the report can
	// move under the edit by another seat's act (editsRecorded).
	prior := r.editsRecorded(seatID, text)
	out, err := r.exec("edit", "--seat-id", seatID, "--quote", "Whether the trend outlasts the sample", "--new", text, "--reason", "fuzz: a section out of order")
	recorded := r.editsRecorded(seatID, text) > prior
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil || recorded:
		if r.orderAdmittedErr == "" {
			r.orderAdmittedErr = seatID + " put a section out of order and the edit was recorded: " + firstLine(out)
		}
	case !strings.Contains(out, reportdoc.TextOrder):
		if r.orderAdmittedErr == "" {
			r.orderAdmittedErr = seatID + "'s edit was refused without naming the order the text stands in (" + reportdoc.TextOrder + "): " + firstLine(out)
		}
	default:
		r.ordersRefused++
	}
}

// bogusSpan is which span a cite typed to be refused types.
type bogusSpan int

const (
	spanAbsent    bogusSpan = iota // words the source does not hold
	spanFragment                   // starts inside its clause (sourceFragment)
	spanTruncated                  // ends inside its clause (sourceTruncation)
)

// byLine reports whether the next cite of a held span names its words by line: every second one,
// drawing nothing from the run's RNG.
func (r *runner) byLine() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.heldCites++
	return r.heldCites%2 == 0
}

// locatorRefusal is which ill-formed locator a cite typed to be refused types.
type locatorRefusal int

const (
	locatorBoth     locatorRefusal = iota // a quoted span and lines at once
	locatorNeither                        // no locator, on a source whose text the tool holds
	locatorPastText                       // lines past the text's last line
)

// nextLocatorRefusal rotates the locator refusals, drawing nothing from the run's RNG, and counts
// each.
func (r *runner) nextLocatorRefusal() locatorRefusal {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := locatorRefusal((r.locatorRefusals[0] + r.locatorRefusals[1] + r.locatorRefusals[2]) % 3)
	r.locatorRefusals[k]++
	return k
}

// sourceLine fetches the source at path as seatID and searches it for its body, as a seat finds the
// line it cites by: the text_sha and line of the one hit. The body is one line, and the hit is held
// to it.
func (r *runner) sourceLine(seatID, path string) (textSha string, line int, ok bool) {
	out, ok := r.admit("fetch", "--seat-id", seatID, "--url", sourceURL(path), "--json")
	if !ok {
		return "", 0, false
	}
	var sum struct {
		Sha256 string `json:"sha256"`
	}
	if json.Unmarshal([]byte(out), &sum) != nil || sum.Sha256 == "" {
		r.noteSourceSearch("fetch --json of " + path + " names no sha256: " + firstLine(out))
		return "", 0, false
	}
	out, ok = r.admit("show", "source", "--seat-id", seatID, "--sha", sum.Sha256, "--quote", sourceBody(path))
	if !ok {
		return "", 0, false
	}
	var s struct {
		Hits []struct {
			TextSha  string `json:"text_sha"`
			Line     int    `json:"line"`
			LastLine int    `json:"last_line"`
		} `json:"hits"`
	}
	if err := json.Unmarshal([]byte(out), &s); err != nil || len(s.Hits) != 1 || s.Hits[0].Line != 1 || s.Hits[0].LastLine != 1 || s.Hits[0].TextSha == "" {
		r.noteSourceSearch(fmt.Sprintf("%s's search of %s for its one-line body printed %v (%v), want one hit on line 1 of a named text: %s", seatID, path, s.Hits, err, firstLine(out)))
		return "", 0, false
	}
	return s.Hits[0].TextSha, s.Hits[0].Line, true
}

// citedWords holds a cite's --json result to echoing the words it cites.
func (r *runner) citedWords(seatID, out, span string) {
	var env struct {
		Result struct {
			Matched string `json:"source_matched"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &env) != nil || env.Result.Matched != span {
		r.noteSourceSearch(fmt.Sprintf("%s's cite echoed the words %q, and the words it named are %q: %s", seatID, env.Result.Matched, span, firstLine(out)))
	}
}

// nextBogusSpan rotates the cites that type a span to be refused through a mid-clause start, a
// mid-clause end and words the source does not hold, drawing nothing from the run's RNG, and
// counts the fragments and truncations.
func (r *runner) nextBogusSpan() bogusSpan {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bogusSpans++
	switch r.bogusSpans % 3 {
	case 1:
		r.fragmentsDriven++
		return spanFragment
	case 2:
		r.truncationsDriven++
		return spanTruncated
	}
	return spanAbsent
}

// citeSpanRefused holds the tool to refusing a cite whose source span the source's text does not
// hold: an admitted one would put blue's own words on the record as the source's. A keyed retry
// that differs from its first cite is refused for the key before the span is read, and counts as
// neither.
func (r *runner) citeSpanRefused(seatID, out string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		if r.spanAdmittedErr == "" {
			r.spanAdmittedErr = seatID + " cited a span its source does not hold and the cite was recorded: " + firstLine(out)
		}
	case strings.Contains(out, "already names citation"):
	case !strings.Contains(out, "not in the text at"):
		if r.spanAdmittedErr == "" {
			r.spanAdmittedErr = seatID + "'s cite of a span its source does not hold was refused without saying so: " + firstLine(out)
		}
	default:
		r.spansRefused++
	}
}

// sourceSearchCited searches the source blue just cited, as blue and as a lens, and holds every hit
// to the citation: each hit's source_span is the span cite took, and its matched bytes are the
// source's at its offsets. The source is one sentence (sourceBody), so a hit's sentence is the whole
// of it, and a hit printing any other span is one cite would place elsewhere or refuse.
//
// EACH ROLE NAMES THE SOURCE BOTH WAYS ACROSS A RUN: one seat by the citation's anchor, the other by
// its sha256, and which is which turns on the citation's id — so blue and the lens each pass --anchor
// and --sha, and the two reads of one source must print the same answer.
//
// IT DRAWS NOTHING FROM THE RUN'S RNG: the pattern and the split turn on the citation's id, so the
// drive draws what it drew before. One search in two is the keyword-in-context shape m36's seats
// could not run in their shell; the other is a literal.
func (r *runner) sourceSearchCited(seatID, citeOut, span string) {
	// THE LABEL AND THE SHA ARE THE ENVELOPE'S RESULT FIELDS: --json wraps a verb's result as `result`.
	var env struct {
		Result struct {
			Label  string `json:"label"`
			Sha256 string `json:"sha256"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(citeOut), &env); err != nil || env.Result.Label == "" || env.Result.Sha256 == "" {
		r.noteSourceSearch(fmt.Sprintf("%s's cite printed no result.label and result.sha256 to search its source by (%v): %s", seatID, err, truncate(citeOut)))
		return
	}
	label, sha := env.Result.Label, env.Result.Sha256
	pattern := []string{"--quote", "source body for"}
	if label[len(label)-1]%2 == 0 {
		pattern = []string{"--match", `.{0,20}source body.{0,40}`}
	}
	byAnchor, bySha := []string{"--anchor", label}, []string{"--sha", sha}
	blueBy, lensBy := byAnchor, bySha
	if label[len(label)-2]%2 == 0 {
		blueBy, lensBy = bySha, byAnchor
	}
	first := ""
	for _, read := range []struct {
		seat string
		by   []string
	}{{seatID, blueBy}, {seatOfRole("lens"), lensBy}, {seatOfRole("lane"), blueBy}} {
		out, ok := r.searchCitedSource(read.seat, label, span, append(append([]string{}, read.by...), pattern...))
		if !ok {
			return
		}
		// A RANKED SEARCH IS NOT A SELECTOR, from each seat that reads the source. The sweep has no
		// embedding helper to admit --search with, so it drives the refusal beside --quote.
		r.refuse(feov.Validation, append(append([]string{"show", "source", "--seat-id", read.seat}, read.by...),
			"--search", "source body", "--quote", "source body for")...)
		if first == "" {
			first = out
		} else if out != first {
			r.noteSourceSearch(fmt.Sprintf("%s's search of %s %v read another answer than %s's:\n%s\n%s", read.seat, label, read.by, seatID, out, first))
			return
		}
	}
	markViewDriven("source")
	r.mu.Lock()
	r.sourceSearches++
	r.mu.Unlock()
}

// searchCitedSource runs one search of the source citation label cites and holds its hits to span,
// the span cite took. ok is false when it recorded a failure.
func (r *runner) searchCitedSource(seatID, label, span string, args []string) (string, bool) {
	out, err := r.exec(append([]string{"show", "source", "--seat-id", seatID}, args...)...)
	if err != nil {
		r.noteSourceSearch(fmt.Sprintf("%s's search of the source %s cites %v was refused: %s", seatID, label, args, firstLine(out)))
		return "", false
	}
	var s struct {
		Hits []struct {
			Start      int    `json:"start"`
			End        int    `json:"end"`
			Matched    string `json:"matched"`
			SourceSpan string `json:"source_span"`
			Why        string `json:"not_citeable"`
			Line       int    `json:"line"`
			LastLine   int    `json:"last_line"`
		} `json:"hits"`
	}
	if err := json.Unmarshal([]byte(out), &s); err != nil || len(s.Hits) == 0 {
		r.noteSourceSearch(fmt.Sprintf("%s's search %v found nothing in the source %s cites (%v): %s", seatID, args, label, err, firstLine(out)))
		return "", false
	}
	for _, h := range s.Hits {
		switch {
		case h.SourceSpan != span:
			r.noteSourceSearch(fmt.Sprintf("%s's search %v of %s printed source_span %q (%s), and cite took %q", seatID, args, label, h.SourceSpan, h.Why, span))
			return "", false
		case h.Start < 0 || h.End <= h.Start || h.End > len(span) || span[h.Start:h.End] != h.Matched:
			r.noteSourceSearch(fmt.Sprintf("%s's search %v of %s printed offsets [%d,%d) that do not hold its matched %q", seatID, args, label, h.Start, h.End, h.Matched))
			return "", false
		case h.Line != 1 || h.LastLine != 1:
			// The source's text is its one-line body: every match is on line 1.
			r.noteSourceSearch(fmt.Sprintf("%s's search %v of %s printed lines %d-%d of a one-line text", seatID, args, label, h.Line, h.LastLine))
			return "", false
		}
	}
	return out, true
}

// noteSourceSearch records the first source-search failure.
func (r *runner) noteSourceSearch(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sourceSearchErr == "" {
		r.sourceSearchErr = msg
	}
}

// sourceQuoteRefused drives a lens reading a source it found with the SOURCE's sentence as the
// claim, under any outcome, and holds the tool to refusing it: the quote is the report's sentence
// whatever the source did for it, and a gap minted on the reading quotes it, so a quote the report
// does not hold places nothing. A reading of a citation takes no quote — its claim is the sentence
// its anchor marks — so it has no such case.
//
// IT DRAWS NOTHING FROM THE RUN'S RNG. Every seventh lens drive fires, and the outcome turns with
// that count: a draw here would move every later draw of the run, and the forced
// UNVERIFIED seed ends elsewhere when one does.
func (r *runner) sourceQuoteRefused(seatID string) {
	r.mu.Lock()
	n := r.quoteDrives
	r.quoteDrives++
	r.mu.Unlock()
	if n%7 != 0 {
		return
	}
	n /= 7
	outcome := verifyOutcomes[n%len(verifyOutcomes)]
	args := []string{"verify", "--seat-id", seatID, "--url", "https://fuzz.invalid/quoted/" + seatID, "--title", "fuzz source quoted for " + seatID,
		"--quote", "The fuzz source states this in its own words, and the report does not.",
		"--as", outcome, "--confidence", "high", "--reason", "fuzz: the source's sentence, quoted as the claim"}
	args = append(args, bridgeFor(outcome, n)...)
	out, err := r.exec(args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		if r.quoteAdmittedErr == "" {
			r.quoteAdmittedErr = seatID + " quoted the source's sentence under --as " + outcome + " and `verify --url` recorded it: " + firstLine(out)
		}
	case !strings.Contains(out, "REPORT's sentence"):
		if r.quoteAdmittedErr == "" {
			r.quoteAdmittedErr = seatID + "'s `verify --url --as " + outcome + "` was refused without saying the quote is the report's sentence: " + firstLine(out)
		}
	default:
		r.quotesRefused++
	}
}

// closingsOwedBy is the gaps seatID owes a closing on as its work list names them when it sits: the
// record's closing_owed blockers it owns (record/closingowed.go). The dispatch names none — the plan
// is read at the epoch's start, and a lens that closes a gap before blue sits ends the duty.
func (r *runner) closingsOwedBy(seatID string) []string {
	var out []string
	bs, err := record.PassBlockers(r.runHandle)
	if err != nil {
		return out
	}
	for _, b := range bs {
		if b.Kind == record.BlockerClosingOwed && b.Owner == seatID {
			out = append(out, b.Subject)
		}
	}
	return out
}

// fileClosings files the party's closing on each docketed gap its plan says it owes — the write path
// must admit each — and one time in ten first tries to end with it unfiled, which the record refuses.
// The forced-verified run files every one. Unique prose per act, so the report oracle can prove each
// rendered.
func (r *runner) fileClosings(seatID string) {
	for _, id := range r.closingsOwedBy(seatID) {
		// ONE IN TEN, THE SEAT TRIES TO END WITH THE CLOSING UNFILED, and the record refuses its
		// envelope naming it: a party's sitting cannot end while its closing is owed.
		if !r.forceVerified && r.coin(10) && r.closingOwed(seatID, id) {
			r.envelopeRefusedEarly(seatID, "the closing argument of "+seatID+" on it")
			r.mu.Lock()
			r.closingsRefused++
			r.mu.Unlock()
		}
		if !r.fileClosing(seatID, id) {
			continue
		}
		r.noteClosed(seatID, id)
		r.mu.Lock()
		r.closingsFiled++
		r.mu.Unlock()
		// A SEAT THAT GOT ITS CLOSING WRONG TYPES IT AGAIN. The sitting holds one per gap, so the
		// second is refused and the refusal names the act that answers the first.
		r.maybe(10, func() {
			r.repeatRefused(seatID, append([]string{"closing", "--id", id, "--reason", "fuzz: the closing again, restated"}, r.statesNoText(seatID, id)...)...)
		})
	}
}

// fileClosing files seatID's closing on gap id, and reports whether the record admitted it. RED STATES
// ITS TEXT where the gap's question takes it (record.ClosingTakesText), as a road: the pair its mint
// prescribed, where the record verified one (proposalFor), or else the sentence the report marks for the
// gap, as the report holds it, ending at the gap's marker, and what it becomes. Where the record refuses
// every road — an anchor stands inside the span, or the gap marks no sentence — the closing says it
// states no text (`--no-text`), and the bench then sides with blue or remands. Blue's closing states no
// word of its own here.
func (r *runner) fileClosing(seatID, id string) bool {
	args := []string{"closing", "--seat-id", seatID, "--id", id, "--reason", "closing-for-" + id + "-by-" + seatID}
	if states, ok := r.partyClosing(seatID, id); ok {
		_, ok := r.admitFresh(id, append(args, states...)...)
		return ok
	}
	if seatclass.RoleOfSeat(seatID) != "lens" {
		_, ok := r.admitFresh(id, append(args, r.blueClosingWord(seatID, id)...)...)
		return ok
	}
	// ON A GAP ABOUT A GAP the raiser states that gap's wording and grades, and the author lens its word.
	if subject, author := r.subjectOfGapOnGap(id); subject != "" {
		return r.fileGapOnGapClosing(seatID, id, author, args)
	}
	takes, err := record.ClosingTakesText(r.runHandle, id)
	if err != nil {
		r.noteActErr("whether " + id + "'s closing takes text could not be read: " + err.Error())
		return false
	}
	if !takes {
		_, ok := r.admitFresh(id, args...)
		return ok
	}
	var roads [][]string
	// ON A GAP ABOUT A CITATION OR A COMPUTATION, THE RAISER'S TEXT MAY BE THE ANCHOR'S RETIRE, its sentence
	// kept word for word.
	if fam, err := record.FamilyOf(r.run()); err == nil {
		if g := fam.Gap(id); g != nil && g.Mint.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_ANCHOR && r.coin(50) {
			roads = append(roads, []string{"--retire"})
		}
	}
	if cur, err := record.RenderRun(r.run()); err == nil {
		if _, fo, fn := r.proposalFor(id, cur); fo != "" {
			roads = append(roads, []string{"--quote", fo, "--new", fn})
		}
		// THE WORDS ENDING AT THE GAP'S MARKER, WITH THE ANCHOR RUN THEY END IN CARRIED: a citation or a
		// computation on the sentence never stands bare, so a pair that drops its token is refused, and
		// a run whose every road quoted the bare sentence stated --no-text at every impasse — the bench
		// then had no text of red's to side with.
		if words := wordsBefore(cur, id); words != "" {
			run := abuttingRun(cur, words)
			roads = append(roads, []string{"--quote", words + run, "--new", raiserRoadText(id, words) + run})
		}
	}
	if sentence := r.markedSentence(id); sentence != "" {
		roads = append(roads, []string{"--quote", sentence, "--new", raiserRoadText(id, sentence) + "."})
	}
	for _, road := range roads {
		if _, err := r.exec(withJSON(append(slices.Clone(args), road...))...); err == nil {
			return true
		}
	}
	_, ok := r.admitFresh(id, append(args, "--no-text")...)
	if ok {
		r.countGate("closing_no_text")
	}
	return ok
}

// amendFixTurn alternates the minter's amend between its acceptance check and its prescription across
// the sweep, where the gap holds a prescription: a coin on a branch this rare can leave --fix-new
// unpassed on an honest sweep.
var amendFixTurn atomic.Int64

// raiserRoadText is the replacement the raiser's closing on gap id states for words: its own text, keeping the
// phrasing of the cost sentence the edit drives swap where words hold one. A ruling for red applies the
// text over the sentence, and a sentence that lost both phrasings leaves every later gap's proposal and
// counter-edit nothing to quote for the rest of the run: an APPLY gap minted with no proposal then has no
// edit of blue's answering it (seed 21, after the bench applied the raiser's text on a disputed gap).
func raiserRoadText(id, words string) string {
	text := "fuzz: the raiser's text for " + id
	shown := plainText(words)
	for _, phrase := range []string{"rising over time", "climbing sharply"} {
		if strings.Contains(shown, phrase) {
			return text + ", the cost " + phrase
		}
	}
	return text
}

// authorClosingWords is each closing word blue's closing may state at an impasse docketing; blueRefusedWords
// the one it may not, a word that closes nothing, driven to its refusal.
var (
	authorClosingWords = []string{"repaired", "not_a_defect", "defect_accepted", "defect_owed_elsewhere", "moot"}
	blueRefusedWords   = []string{"remanded"}
)

// blueClosingWord is the --as blue's closing on gap id states, by a draw: at a gap docketed at impasse, a
// word a ruling for blue writes, or none (that ruling writes not_a_defect); first, on a coin, a word the
// record refuses there — one of blueRefusedWords, or any word on a gap docketed for a proposal or at
// grade movement, where blue's statement is its proposal or the record's grades.
func (r *runner) blueClosingWord(seatID, id string) []string {
	impasse := false
	for _, d := range r.standingDocketings(id) {
		impasse = d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
	}
	if r.coin(20) {
		word := pick(r.rng, blueRefusedWords)
		if !impasse {
			word = pick(r.rng, authorClosingWords)
		}
		out, err := r.exec("--json", "closing", "--seat-id", seatID, "--id", id, "--as", word,
			"--reason", "fuzz: blue's closing stating a word the record refuses here")
		if err == nil {
			r.noteActErr(fmt.Sprintf("blue's closing on %s stating --as %s (impasse %t) was admitted: %s", id, word, impasse, firstLine(out)))
			return nil
		}
		r.countGate("blue_closing_word_refused")
	}
	if impasse && r.coin(50) {
		return []string{"--as", pick(r.rng, authorClosingWords)}
	}
	return nil
}

// statesNoText is the flag a closing of seatID's on gap id states no text with — `--no-text` where the
// closing is red's and the gap's question takes text, none otherwise.
func (r *runner) statesNoText(seatID, id string) []string {
	if seatclass.RoleOfSeat(seatID) != "lens" {
		return nil
	}
	// THE AUTHOR LENS OF A GAP ABOUT ITS GAP states its word or none, never --no-text.
	if _, author := r.subjectOfGapOnGap(id); author == seatID {
		return nil
	}
	if takes, err := record.ClosingTakesText(r.runHandle, id); err == nil && takes {
		return []string{"--no-text"}
	}
	return nil
}

// markedSentence is the sentence of the report as it stands that holds gap id's marker, "" where the
// report marks none for it.
func (r *runner) markedSentence(id string) string {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		return ""
	}
	for _, g := range bj.Open {
		if g.ID == id && g.LocationState == record.LocationMarked {
			return g.Location
		}
	}
	return ""
}

// closingOwed reports whether the record holds seatID's closing on gapID as owed (a closing_owed
// blocker), read when the drive is about to end with it standing.
func (r *runner) closingOwed(seatID, gapID string) bool {
	bs, err := record.PassBlockers(r.runHandle)
	if err != nil {
		return false
	}
	for _, b := range bs {
		if b.Kind == record.BlockerClosingOwed && b.Owner == seatID && b.Subject == gapID {
			return true
		}
	}
	return false
}

// noteClosed marks gapID as closed on by seatID in its sitting in progress.
func (r *runner) noteClosed(seatID, gapID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closedNow == nil {
		r.closedNow = map[string]map[string]bool{}
	}
	if r.closedNow[seatID] == nil {
		r.closedNow[seatID] = map[string]bool{}
	}
	r.closedNow[seatID][gapID] = true
}

// closedThisSitting reports whether seatID filed its closing on gapID in its sitting in progress.
func (r *runner) closedThisSitting(seatID, gapID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closedNow[seatID][gapID]
}

// dischargeOwed clears what the seat's sitting still owes before its envelope, by the acts that
// clear each (record.EnvelopeRefusal refuses an envelope while one stands): its closing on each
// docketed gap, and for blue-respond the anchor each `source` or `computation` gap its sitting is
// engaged on is owed (a citation or a computation placed as its answer) while nothing meets its demand, and the remedy of each failed check (fixFailed); for the anchor's owner each
// citation or computation the record holds unchecked; and the gap about each check of its that failed
// (answerFailed, in the lens branch).
func (r *runner) dischargeOwed(seatID string) {
	if bs, err := record.PassBlockers(r.runHandle); err == nil {
		for _, b := range bs {
			if b.Kind == record.BlockerClosingOwed && b.Owner == seatID {
				if r.fileClosing(seatID, b.Subject) {
					r.noteClosed(seatID, b.Subject)
				}
			}
		}
	}
	// A REMAND'S ITEM HOLDS BLUE AND THE MINTER UNTIL EACH ACTS ON THE GAP (answerRemands).
	if seatID == "blue-respond" || strings.HasPrefix(seatID, "red-lens-") {
		r.answerRemands(seatID)
	}
	if seatID == "blue-respond" {
		r.fixFailed(seatID)
		w, err := record.WorkOfSeat(r.run(), "blue", seatID)
		if err != nil || w.Engaged == nil {
			return
		}
		for _, g := range w.Open {
			if !g.AwaitingEvidence || g.AnswerKind == "" || !slices.Contains(w.Engaged.GapIDs, g.ID) {
				continue
			}
			r.placeAnswer(seatID, g.ID, g.AnswerKind, "fuzz-owed-"+g.ID+".js", "fuzz: the "+g.AnswerKind+" its sitting owes")
			if g.AnswerKind == "computation" {
				r.proveExpectedError(seatID, g.ID)
			}
		}
		return
	}
	// THE READING DEBTS THE SITTING OWES are cleared by the lens's mint on each reading or its
	// re-read — unless the sitting leaves them (answerReadingDebt).
	if strings.HasPrefix(seatID, "red-lens-") {
		r.answerReadingDebt(seatID)
	}
	if seatID != "red-lens-evidence" && seatID != computationOwner {
		return
	}
	// AN ANCHOR THE DRIVE ALREADY TOUCHED THIS SITTING IS TRIED AGAIN, its refusal not expected either
	// way: the touch may have been a verify the drive meant to be refused (a --page on a pageless
	// source), which recorded nothing and left the item standing; one that was recorded makes this
	// second act a refused repeat, and the item cleared or not this sitting's to clear. The envelope
	// check after the drive is what says the item is gone, and what the re-check got back is kept for
	// it (owedRecheck), so an envelope refused over the item says why the drive did not clear it.
	if _, ok := r.board(); !ok {
		r.noteOwedRecheck(seatID, "the board did not read, so no unchecked anchor was re-checked")
	}
	for _, it := range r.unchecked() {
		if !(it.Sha != "" && seatID == computationOwner || it.Sha == "" && seatID == "red-lens-evidence") {
			continue
		}
		var a *cmd
		if it.Sha != "" {
			a = r.do("reproduce", seatID).set("--anchor", it.Anchor).set("--as", "sound").
				set("--reason", "fuzz: read the script against the sentence as it now stands")
		} else {
			a = r.do("verify", seatID).set("--anchor", it.Anchor).set("--as", "supports").set("--confidence", pick(r.rng, verifyConfidence)).
				set("--reason", "fuzz: read the sentence as it now stands against its source")
		}
		if r.firstThisSitting(seatID, it.Anchor) {
			a.admit()
		} else {
			out, err := a.result()
			noteEither(a.args, "a reopened anchor the drive touched earlier in the sitting", err == nil)
			if err != nil {
				r.noteOwedRecheck(seatID, it.Anchor+", touched earlier this sitting, re-checked and refused: "+firstLine(out+" "+err.Error()))
			}
		}
	}
}

// noteOwedRecheck keeps the latest word on why dischargeOwed left an owed anchor standing for seatID,
// which envelopeEnds names beside a refused envelope.
func (r *runner) noteOwedRecheck(seatID, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owedRecheck == nil {
		r.owedRecheck = map[string]string{}
	}
	r.owedRecheck[seatID] = why
}

// fixFailed is blue's half of a failed check (record.BlockerFailedCheck), chosen by the check's state
// (record.CheckState), never by what the blocker's other fields happen to hold: for every computation a
// lens's standing judgement calls unsound, it rewrites the sentence the computation backs, prefacing its
// words and keeping the anchor — the fix the work list names, which leaves the computation unchecked for
// a fresh judgement; for every citation whose source no check could read, it retires the citation and
// keeps its sentence (`retire --anchor`), the remedy the ruling names; for every citation a lens's
// reading finds against, by coin it rewrites the sentence (the edit reopens the citation) or retires
// the citation answering the gap that carries the check. A state it does not know fails the run.
func (r *runner) fixFailed(seatID string) {
	// ONE COMPUTATION AT A TIME, FROM THE BLOCKERS AS THEY STAND AFTER THE LAST FIX: an edit of a sentence
	// reopens every computation on it, so a computation read before it may stand no longer.
	fixed := map[string]bool{}
	for {
		bs, err := record.PassBlockers(r.runHandle)
		if err != nil {
			r.noteActErr("the blockers could not be read to say which failed checks " + seatID + " owes a remedy: " + err.Error())
			return
		}
		var b record.Blocker
		for _, x := range bs {
			if x.Kind == record.BlockerFailedCheck && !fixed[x.Subject] {
				b = x
				break
			}
		}
		if b.Subject == "" {
			return
		}
		fixed[b.Subject] = true
		switch b.CheckState() {
		case record.CheckUnread:
		case record.CheckUnsound:
		default:
			r.noteActErr(fmt.Sprintf("failed check of %s stands in state %q, which blue's remedy drive does not know", b.Subject, b.CheckState()))
			continue
		}
		if b.CheckState() == record.CheckUnread {
			// ONE TIME IN TEN, BLUE TRIES TO END WITH THE CITATION STANDING, and the record refuses its
			// envelope naming it.
			if r.coin(10) {
				r.envelopeRefusedEarly(seatID, "check of citation "+b.Subject)
			}
			// THE RETIRE NAMES THE GAP IT ANSWERS, the gap the unread reading's lens minted about the
			// citation, so `show changes --id` joins it to that gap as an edit would be.
			if !r.retireCitingFirst(seatID, b.Subject) {
				continue
			}
			rt := r.do("retire", seatID).set("--anchor", b.Subject).
				set("--reason", "fuzz: no lens could read the source of "+b.Subject+", so the sentence stands without it")
			g := r.openGapAboutAnchor(b.Subject)
			if g != "" {
				rt = rt.set("--answers", g)
			}
			out, rerr := rt.result()
			landed := rerr == nil
			switch {
			case landed:
			case heldUntilItsRuling(rt.all(), out+rerr.Error()):
				// THE FREEZE HOLDS THE SENTENCE for a statement before the bench, and the item stands: kept,
				// so an envelope refused over it names why.
				r.noteOwedRecheck(seatID, "blue's retire of "+b.Subject+" was held by the freeze: "+firstLine(out))
			default:
				r.noteActErr("refused, and the drive expects it admitted: " + rerr.Error())
			}
			joined := landed && g != "" && r.changeLogJoins(g, b.Subject)
			r.mu.Lock()
			r.unreadRetires++
			if joined {
				r.unreadRetiresJoined++
			}
			r.mu.Unlock()
			continue
		}
		cur, err := record.RenderRun(r.run())
		if err != nil {
			r.noteActErr("the report could not be rendered to fix computation " + b.Subject + ": " + err.Error())
			return
		}
		// ONE TIME IN TEN, BLUE TRIES TO END WITH THE COMPUTATION UNFIXED, and the record refuses its envelope
		// naming it.
		if r.coin(10) {
			r.envelopeRefusedEarly(seatID, "judged the sentence computation "+b.Subject+" backs unsound")
		}
		words := wordsBefore(cur, b.Subject)
		if words == "" {
			r.noteActErr("computation " + b.Subject + " is judged unsound and no prose standing once in the report precedes its anchor, so the drive has no span to fix")
			continue
		}
		// PREPENDED, so every span the drive quotes from this prose still stands in it: the seeded
		// anchor sentence carries the drive's readings and gaps.
		r.do("edit", seatID).set("--quote", words).set("--new", "Recomputed, "+words).
			set("--reason", "fuzz: the sentence now says what the script behind "+b.Subject+" shows").admit()
	}
}

// wordsBefore is the run of prose standing right before the anchor run that holds id's token in cur
// — back to the previous anchor token, line break or the start of the token's sentence — when it is
// non-blank and occurs once in cur; "" otherwise. An edit of it rewrites the sentence id backs and no
// other: a line holds more than one sentence (lanePartText), and words reaching into the one before
// would leave id's own sentence as it stood, which the record rightly does not list reopened.
func wordsBefore(cur, id string) string {
	at := strings.Index(cur, anchor.Token(id))
	if at < 0 {
		return ""
	}
	sentenceStart := 0
	for _, sp := range anchor.Sentences(cur) {
		if sp[0] <= at && at < sp[1] {
			sentenceStart = sp[0]
			break
		}
	}
	// THE RUN THE TOKEN STANDS IN: anchors abut (anchor.SkipRun), so the prose ends where the first
	// token of the run begins.
	ends := map[int]int{}
	var last []int
	anchor.Each(cur[:at], func(start, end int, _ string) {
		ends[end] = start
		last = append(last, end)
	})
	for {
		start, abuts := ends[at]
		if !abuts {
			break
		}
		at = start
	}
	start := 0
	for _, e := range last {
		if e <= at {
			start = e
		}
	}
	if nl := strings.LastIndexByte(cur[:at], '\n'); nl+1 > start {
		start = nl + 1
	}
	start = max(start, sentenceStart)
	words := strings.TrimSpace(cur[start:at])
	if words == "" || strings.Count(cur, words) != 1 {
		return ""
	}
	return words
}

// chairPosition files the chair's position: owed where its sitting withheld a PASS the plan
// permitted, and at any other sitting the chair's to file — so it is filed there on a coin, and a
// drawn run's chair files its first positionClassQuota whatever the coin says.
func (r *runner) chairPosition(seatID string, owed bool) {
	drawn := r.forcePosition == "" && !r.forcedVerdict()
	r.mu.Lock()
	quotaOwed := drawn && r.positionsClassed < positionClassQuota
	r.mu.Unlock()
	if !owed && !r.coin(30) && !quotaOwed {
		return
	}
	// A DRAWN RUN'S POSITION NAMES THE DEFECT'S CLASS, which binds the bench's hearing of an owed one
	// (gblock, 2026-11-05): a forced run's ruling is the seed's, so its chair names none. The class
	// is the run's next in its rotation (positionClassOf), not a draw: one random pick per position
	// left the sweep's coverage of the class enum to chance, and 40 runs once passed --class zero
	// times.
	args := []string{"--json", "position", "--seat-id", seatID, "--reason", "narrative from " + seatID}
	class := ""
	if drawn {
		r.mu.Lock()
		class = positionClassOf(r.positionClassFrom, r.positionsClassed)
		r.positionsClassed++
		r.mu.Unlock()
		args = append(args, "--class", class)
	}
	out, err := r.exec(args...)
	if err != nil {
		return
	}
	if owed {
		// THE BENCH HEARS IT (gblock, 2026-10-30): the plan the chair asks for next convenes it.
		id := positionIDOf(out)
		r.mu.Lock()
		r.positionsWithheld++
		r.positionsHeard = append(r.positionsHeard, id)
		r.positionFiled = true
		if class != "" {
			if r.positionClass == nil {
				r.positionClass = map[string]string{}
			}
			r.positionClass[id] = class
		}
		r.mu.Unlock()
	}
	// A SEAT THAT GOT ITS POSITION WRONG TYPES IT AGAIN. The sitting holds one, so the second is
	// refused and the refusal names the act that answers the first.
	r.maybe(20, func() {
		r.repeatRefused(seatID, "position", "--reason", "fuzz: the position again, restated")
	})
}

// outOfScopeClass is the gap class of an inquiry that asks a question this run was not asked: always
// material, and minted only about an inquiry.
var outOfScopeClass = recordpb.Word(recordpb.GapClass_GAP_CLASS_OUT_OF_SCOPE)

// someInquiry is one inquiry this run proposed, "" where it has proposed none.
func (r *runner) someInquiry() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.inquiryIDs) == 0 {
		return ""
	}
	return r.inquiryIDs[r.rng.Intn(len(r.inquiryIDs))]
}

// noteInquiryRecord counts a fate the tool accepted on an id read from a propose result.
func (r *runner) noteInquiryRecord() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inquiryRecords++
}

// aboutAnchor picks one --about-kind/--about pair, or ("","") when nothing on the record can be
// named yet. It is the anchor for a defect that is NOT report text (#787, #742).
//
// EVERY REFERENCE IS REAL, and for two of the three kinds it has to be: ResolveAbout checks an
// inquiry ref against the inquiries this run proposed and an anchor against the record, so a
// composed id would drive the refusal forever and the success path would read as covered. `section`
// is deliberately unchecked by the tool — blue may rename a heading mid-run, and refusing on a stale
// one would refuse the gap rather than the staleness — so the seeded heading is honest there. A gap
// is no kind here: a gap on a gap is the release drive's to add (§III.B10).
func (r *runner) aboutAnchor() (kind, ref string) {
	r.mu.Lock()
	inq := append([]string{}, r.inquiryIDs...)
	r.mu.Unlock()
	kinds := []string{"section"}
	if len(inq) > 0 {
		kinds = append(kinds, "inquiry")
	}
	// A CITATION OR COMPUTATION BY ITS ANCHOR: the subject a failed check's answering gap names
	// (answerFailed), and one any gap may name, which answers no failed check.
	var anchors []string
	if b, ok := r.board(); ok {
		ev := record.EvidenceJSONOf(b.Events, b.At, "", nil)
		for _, c := range ev.Sources {
			if !r.forcedChainCitation(c.Anchor) {
				anchors = append(anchors, c.Anchor)
			}
		}
		for _, p := range ev.Computations {
			anchors = append(anchors, p.Anchor)
		}
	}
	if len(anchors) > 0 {
		kinds = append(kinds, "anchor")
	}
	switch pick(r.rng, kinds) {
	case "anchor":
		return "anchor", anchors[r.rng.Intn(len(anchors))]
	case "inquiry":
		return "inquiry", inq[r.rng.Intn(len(inq))]
	default:
		// A SECTION THE TOOL COMPOSES FROM FATES, once there are inquiries, half the time: a fate blue
		// changes is its act on a gap about the section that prints it (ruled by gblock 2026-11-05),
		// which the lens-turn oracle counts as a fate turn.
		if len(inq) > 0 && r.coin(50) {
			return "section", reportheading.InquirySections[r.rng.Intn(len(reportheading.InquirySections))].Heading
		}
		// The seeded report's own heading. Unchecked by the tool, so it stays honest even after
		// blue's edits move the prose underneath it.
		return "section", "§ fuzz"
	}
}

// noteInquiry and aboutAnchor sit beside noteVerbatimGap

// noteVerbatimGap remembers a gap whose prescribed text blue has just applied VERBATIM, and the
// text itself. That pair is the estoppel precondition: red minting a fresh gap whose --quote
// overlaps this text is red attacking its own prescription, and the tool refuses it.
//
// It is carried here rather than re-derived because the fuzz's red drive has to choose the quote
// BEFORE it can know whether one applies, and EstoppelConflict is not exported to this package.
func (r *runner) noteVerbatimGap(gapID, fixNew string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.verbatimGaps == nil {
		r.verbatimGaps = map[string]string{}
	}
	r.verbatimGaps[gapID] = fixNew
}

// aVerbatimGap returns one gap/text pair blue applied verbatim, of a gap seatID minted, whose
// prescription STILL ESTOPS its lens (stillEstops) and whose applied text is ON THE PAGE, or "" with why
// none is — none of seatID's has landed yet, every one was since reworded, or every one that still
// estops has lost its words. Estoppel binds only the prescribing lens (record.EstoppelConflict, X11), so
// another lens's prescription is no probe of this one's.
//
// THE WORDS, NOT ONLY THE STANDING. A gap whose token a retire took out is never reopened, so it
// estops as long as the run lasts (a cut ends no tombstone) while blue's edits of the
// sentence, which can no longer name it, swap its words away; taken first by id, it held the drive
// on one gap whose text was gone for 36 sittings of the estoppel seed's run (CI run 42935559070), the
// run's four later verbatim applications behind it, and the seed drove no estoppel at all.
func (r *runner) aVerbatimGap(seatID string) (gapID, fixNew, miss string) {
	r.mu.Lock()
	all := slices.Sorted(maps.Keys(r.verbatimGaps))
	r.mu.Unlock()
	if len(all) == 0 {
		return "", "", "nothing applied verbatim yet when the drive fired"
	}
	var ids []string
	for _, id := range all {
		if r.minterOf(id) == seatID {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", "", "nothing this lens prescribed was applied verbatim yet when the drive fired"
	}
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return "", "", "could not render the report to find the applied text"
	}
	visible := anchortext.Visible(cur)
	estopping := 0
	for _, id := range ids {
		if !r.stillEstops(id) {
			continue
		}
		estopping++
		r.mu.Lock()
		fn := r.verbatimGaps[id]
		r.mu.Unlock()
		if strings.Contains(visible, anchortext.Visible(fn)) {
			return id, fn, ""
		}
	}
	if estopping == 0 {
		return "", "", "every prescription blue applied verbatim was since reworded by blue, which ends its estoppel (F12)"
	}
	return "", "", "every prescription that still estops has lost its words: its gap's token left with a retire, so no edit of the sentence names it reopened, and an edit since swapped the applied text away"
}

// verbatimLast is open with one gap moved to the end — the last of them blue's sitting can apply
// verbatim, a gap of the APPLY scenario whose mint prescribes a pair — and that gap, or "" for none.
//
// THE ESTOPPEL RUN'S VERBATIM APPLY IS ITS SITTING'S LAST CHANGE TO THE SENTENCE. Every gap of that run
// prescribes a swap of the one cost sentence, and any later edit of it lists the applied gap reopened,
// which ends its estoppel (F12) before the prescribing lens sits: the next gap's apply, or its
// counter-edit where the swap took its span. The estoppel binds that lens alone (X11), so whether the
// sweep drove an estoppel turned on which edit the sitting made last (CI run 46094143286: seed 2,
// estoppels=0). Every gap is still answered in the sitting: one the drive left for a later sitting is
// one its lens can close on another gap's edit before blue answers it, which the APPLY oracle fails.
func (r *runner) verbatimLast(open []string) ([]string, string) {
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return open, ""
	}
	last := ""
	for _, id := range open {
		if r.scenarioOf(id) == dirApply {
			if gid, _, _ := r.proposalFor(id, cur); gid != "" {
				last = id
			}
		}
	}
	if last == "" {
		return open, ""
	}
	out := slices.DeleteFunc(slices.Clone(open), func(id string) bool { return id == last })
	return append(out, last), last
}

// swapToProposal is blue's edit of the cost sentence to the phrasing gapID's prescription quotes, where
// the sitting's earlier edits swapped it away: an edit answering no gap, as the drawn edit makes one, so
// the verbatim apply that follows stands as the sitting's last change (verbatimLast).
func (r *runner) swapToProposal(seatID, gapID string) {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		return
	}
	g := fam.Gap(gapID)
	cur, err := record.RenderRun(r.run())
	if err != nil || g == nil || g.Mint == nil {
		return
	}
	want := plainText(g.Mint.GetLocation())
	for _, pair := range [][2]string{{"rising over time", "climbing sharply"}, {"climbing sharply", "rising over time"}} {
		if strings.Contains(want, pair[1]) && !strings.Contains(string(cur), pair[1]) && strings.Contains(string(cur), pair[0]) {
			r.do("edit", seatID).set("--quote", pair[0]).set("--new", pair[1]).
				set("--reason", "fuzz: the cost sentence back to the phrasing a prescription quotes").admit()
			return
		}
	}
}

// isVerbatimGap reports whether blue applied gapID's prescription verbatim in this run.
func (r *runner) isVerbatimGap(gapID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.verbatimGaps[gapID]
	return ok
}

// stillEstops reports whether gapID's applied prescription still estops red, by the rule the record's
// estoppel tombstone rows follow (record.tombstoneArms), folded here from the edits alone: the latest
// blue edit naming gapID — in `answers` with applied_verbatim, or in `reopened` or `removed_anchors` — is a verbatim
// application of gapID. A later edit that rewords the sentence the fix placed the gap's token in lists
// the gap reopened and ends the bar, a verbatim application answering another gap included (L24),
// whether or not the prescribed words survive in it; a later verbatim apply binds red again. The drive asks this
// before it expects an estoppel refusal, since blue's ordinary edits of the fixture sentence reword
// it under the sweep.
func (r *runner) stillEstops(gapID string) bool {
	b, ok := r.board()
	if !ok {
		return false
	}
	estops := false
	for i := range b.Events {
		ed, isE := recordpb.BodyAs[*recordpb.BlueEdit](b.Events[i])
		// THE BENCH'S APPLICATION places no estoppel and ends none: only the author's change of the
		// subject ends a tombstone (record.tombstoneArms).
		if !isE || seatclass.RoleOfSeat(b.Events[i].GetSeatId()) == "bench" {
			continue
		}
		if ed.GetAppliedVerbatim() && ed.GetAnswers() == gapID {
			estops = true
			continue
		}
		if slices.Contains(ed.GetReopened(), gapID) || slices.Contains(ed.GetRemovedAnchors(), gapID) {
			estops = false
		}
	}
	return estops
}

// noteApplyMiss records WHY the verbatim-apply branch declined, so the estoppel precondition's
// count of zero arrives with a cause rather than inviting the reader to guess one.
func (r *runner) noteApplyMiss(why string) {
	if r.applyMisses == nil {
		r.applyMisses = map[string]int{}
	}
	r.applyMisses[why]++
}

// rulerFilingRefused files a motion as the seat that rules its subject, and holds the tool to
// refusing it for that reason (record's rulerfiles.go, through the surface's refusal).
func (r *runner) rulerFilingRefused(seatID string, args ...string) {
	out, err := r.exec(append(args, "--seat-id", seatID)...)
	r.mu.Lock()
	defer r.mu.Unlock()
	what := seatID + "'s `" + strings.Join(args[:3], " ") + "`"
	switch {
	case err == nil:
		if r.rulerFilingErr == "" {
			r.rulerFilingErr = what + " was admitted, and that seat rules the subject: " + firstLine(out)
		}
	case !strings.Contains(out, "so `file` is not on your surface") || !strings.Contains(out, "is one no other seat can rule"):
		if r.rulerFilingErr == "" {
			r.rulerFilingErr = what + " was refused without saying that its ruler files nothing on the subject: " + firstLine(out)
		}
	default:
		r.rulerFilingsRefused++
	}
}

// noteEstoppelMiss records WHY the estoppel drive declined, so `estoppels=0` names its reason.
func (r *runner) noteEstoppelMiss(why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.estoppelMisses == nil {
		r.estoppelMisses = map[string]int{}
	}
	r.estoppelMisses[why]++
}

// firstLine keeps a refusal's diagnosis and drops the help cobra staples to it — the tally is a
// histogram, and a full help page per key makes it unreadable.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// repeatRefused files an act a second time in a sitting that holds one of it, and holds the tool to
// refusing it with the act that answers the first (record's superseders, through its refusal). It
// is driven only after the first was admitted: a second act after a refused first is a first.
func (r *runner) repeatRefused(seatID string, args ...string) {
	out, err := r.exec(append([]string{args[0], "--seat-id", seatID}, args[1:]...)...)
	if err != nil && args[0] == "closing" && strings.Contains(out, notBeforeTheBenchWords) && r.closingDocketEnded(args[1:]) {
		noteEither([]string{args[0]}, "a closing restated after another seat's concession ended the docketing", false)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	what := seatID + "'s second `" + args[0] + "` in one sitting"
	switch {
	case err == nil:
		if r.repeatErr == "" {
			r.repeatErr = what + " was admitted: " + firstLine(out)
		}
	case !strings.Contains(out, "The first stands. If it was wrong, say so in "):
		if r.repeatErr == "" {
			r.repeatErr = what + " was refused without naming the act that answers the first: " + firstLine(out)
		}
	default:
		r.repeatsRefused++
	}
}

// notBeforeTheBenchWords is the refusal of a closing on a gap nothing docketed or proposed stands on.
const notBeforeTheBenchWords = "is not before the bench: no docketing and no proposal stands on it"

// closingDocketEnded reports whether the gap a closing's args name (--id) has had a docketing and holds
// none now, nor a proposal, by a party's act and not a ruling: a seat sitting alongside conceded it
// between the closing and its restatement, and the record asks what the closing answers before it asks
// whether the sitting holds one. A docketing standing, or one the bench ruled, is no such end: no seat of
// the docket sits with the bench.
func (r *runner) closingDocketEnded(args []string) bool {
	i := slices.Index(args, "--id")
	if i < 0 || i+1 >= len(args) || r.beforeTheBench(args[i+1]) {
		return false
	}
	var last *record.Docketing
	for _, d := range r.docketings() {
		if d.GapID == args[i+1] {
			last = d
		}
	}
	return last != nil && !last.Ruled()
}

// filedPetition is one petition the fuzz filed: its motion id, its filer, and the chair sitting it
// was filed in — a petition filed before the last chair plan is one that plan must convene the
// bench for.
type filedPetition struct {
	id, filer    string
	chairSitting int
}

// maybePetition sometimes files a petition (W2c) ON THE RECORD — the only channel a petition has —
// tracking {who,class,motion} so the petition sitting the engine convenes for it can rule on it.
// Every party seat is eligible, the lenses included: a lens's envelope carries nothing, and the
// record is how its petition reaches the bench. The random path never returns a HALT ruling, so the run
// continues. It files nothing most of the time — a petition detours the run through a bench
// sitting, so it stays occasional.
func (r *runner) maybePetition(seatID string) {
	// forceHalt guarantees a petition so the halt sitting fires; a petition seed's seat files its one.
	if !r.forcesPetition(seatID) && !r.forceHalt && !r.coin(20) {
		return
	}
	r.filePetition(seatID)
}

// forcesPetition is whether seatID files the one petition its run's seed forces (petitionSeatOf).
func (r *runner) forcesPetition(seatID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.petitionForced || r.forcePetitionSeat == "" || partyOfBarrier(seatID) != r.forcePetitionSeat {
		return false
	}
	r.petitionForced = true
	return true
}

// filePetition files one petition as seatID, and tracks it for the bench.
func (r *runner) filePetition(seatID string) {
	class := pick(r.rng, petitionClasses)
	basis := "fuzz petition basis from " + seatID
	out, err := r.exec("--json", "motion", "petition", "file", "--seat-id", seatID,
		"--class", class, "--relief", "fuzz relief", "--reason", basis)
	if err != nil {
		return
	}
	id := motionIDOf(out)
	if id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.petitioned = append(r.petitioned, map[string]any{"who": seatID, "class": class, "motion": id})
	r.petitionsFiled = append(r.petitionsFiled, filedPetition{id: id, filer: seatID, chairSitting: r.chairRegisters})
}

// petitionsFiledN is how many petitions the run has filed, read under the lock the concurrent
// lenses append under.
func (r *runner) petitionsFiledN() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.petitionsFiled)
}

// rulePetitions is the petition sitting: it rules on every pending petition, and its envelope carries
// nothing. petition-rule takes only granted|denied (a halt is its OWN verb), so a forceHalt run also
// records `halt`, which the engine learns of from the read on this envelope — the dedicated
// halt-path test; the random path rules granted/denied and the run continues.
func (r *runner) rulePetitions(seatID string) map[string]any {
	r.rulePending(seatID, "petition")
	if r.forceHalt {
		r.admit("halt", "--seat-id", seatID, "--reason", "fuzz judicial halt — safety boundary")
	}
	return map[string]any{}
}

// rulePending rules every pending petition at the bench sitting of the given occasion — the
// petition sitting the engine convened, the terminal sitting, or the assembly that holds the gavel for
// one filed after the last plan. A grant states its order and whom it binds, and every seat's work
// list then carries it from the record.
func (r *runner) rulePending(seatID, occasion string) {
	if r.petitionRuledAt == nil {
		r.petitionRuledAt = map[string]string{}
	}
	// Taken under the lock the filing lenses append under; one filed while these are ruled waits
	// for the next sitting.
	r.mu.Lock()
	pending := r.petitioned
	r.petitioned = nil
	r.mu.Unlock()
	for _, p := range pending {
		who, _ := p["who"].(string)
		opinion := "fuzz ruling opinion for " + who
		ruling := "granted"
		if r.coin(50) {
			ruling = "denied"
		}
		// THE PETITION IS ALWAYS RULED ON ITS MERITS. A halt is a separate decision about the
		// RUN, on its own channel (#329) — both can be true, and the petition does not stop
		// being answered because the bench also ended the run.
		id, _ := p["motion"].(string)
		// A GRANT STATES ITS ORDER AND WHOM IT BINDS, on the ruling: the record refuses a grant
		// without either, and a denial with either.
		binds := pick(r.rng, []string{"blue", "red", "both"})
		relief := "fuzz: the order granting " + id + " — " + who + "'s objection is honoured in every act it reaches"
		args := []string{"motion", "petition", "rule", "--seat-id", seatID, "--id", id,
			"--as", ruling, "--reason", opinion}
		if ruling == "granted" {
			args = append(args, "--relief", relief, "--binds", binds)
		}
		if _, err := r.exec(args...); err == nil {
			r.petitionRuledAt[id] = occasion
			if ruling == "granted" {
				r.reliefReachesEverySeat(id, relief, binds)
			}
		}
	}
}

// reliefReachesEverySeat holds every role's work list to carrying the order the bench just granted on
// petition id, as the ruling recorded it.
func (r *runner) reliefReachesEverySeat(id, relief, binds string) {
	for _, s := range [][2]string{{"lens", "red-lens-evidence"}, {"chair", "red-chair"}, {"blue", "blue-respond"}, {"bench", "judge"}} {
		w, err := record.WorkOfSeat(r.run(), s[0], s[1])
		if err != nil {
			r.noteActErr(s[1] + "'s work list could not be read for the relief granted on " + id + ": " + err.Error())
			return
		}
		if !slices.ContainsFunc(w.Relief, func(o record.ReliefJSON) bool {
			return o.Motion == id && o.Relief == relief && o.Binds == binds
		}) {
			r.noteActErr(fmt.Sprintf("the bench granted petition %s ordering %q, binding %s, and %s's work list carries %+v", id, relief, binds, s[1], w.Relief))
			return
		}
	}
}

// petitionOracle holds every petition the run filed to its route: each is ruled, and one filed
// before the last chair sitting is ruled at the sitting the engine convened for it — a petition
// sitting, or the terminal sitting at the exit — never left to the assembly's backstop. A halted run is
// exempt: the bench stopped it, and the outcome refusal exempts a halt too. "" when it holds.
func (r *runner) petitionOracle(halted bool) string {
	if halted {
		return ""
	}
	for _, p := range r.petitionsFiled {
		at, ruled := r.petitionRuledAt[p.id]
		switch {
		case !ruled:
			return fmt.Sprintf("petition oracle: %s, filed by %s in chair sitting %d, was never ruled", p.id, p.filer, p.chairSitting)
		case at != "petition" && at != "terminal" && p.chairSitting < r.chairRegisters:
			return fmt.Sprintf("petition oracle: %s, filed by %s in chair sitting %d of %d, was ruled at the %s sitting — the engine hears one as soon as nothing is running", p.id, p.filer, p.chairSitting, r.chairRegisters, at)
		}
	}
	return ""
}

// exec runs one seat command. THE ERROR CARRIES WHAT THE TOOL SAID.
//
// It returned exec.ExitError verbatim — `exit status 2` — so every caller that kept its error
// still learned nothing. The dispute oracle was instrumented to print the refusal and printed
// "exit status 2"; the refusal itself was in the output the error did not mention. Six defects
// this session were a discarded refusal, and the cost was always the distance between the
// refusal and the symptom. Attaching it here shortens that distance for every call site at once.
// dispatchNext is the chair's first act (plans/roundless.md §III.B.1): the record computes who is
// ready and RECORDS it; the driver relays the verb's JSON into the chair's envelope exactly as a
// live chair does. A refusal is the run's — reported, never papered over with a plan of the
// driver's own.
func (r *runner) dispatchNext(seatID string) map[string]any {
	out, err := r.exec("--json", "dispatch", "next", "--seat-id", seatID)
	if err != nil {
		r.noteEstoppelMiss("dispatch next refused: " + err.Error())
		return debatejs.WithKey(map[string]any{"head": 0, "parties": []any{}, "docket": []any{}, "remand_owed": []any{}, "exchanges": []any{}, "pass_permitted": false, "ceiling": false, "why": []any{"dispatch refused: " + err.Error()}, "max_epochs": 0, "epoch": 0, "final_sitting": false, "epoch_limit_reached": false, "stale_areas": []any{}, "blockers": []any{}})
	}
	// THE MACHINE FORM IS THE PLAN ALONE, copied whole into the envelope as a live chair copies it.
	var plan map[string]any
	if err := json.Unmarshal([]byte(out), &plan); err != nil || plan == nil {
		return debatejs.WithKey(map[string]any{"head": 0, "parties": []any{}, "docket": []any{}, "remand_owed": []any{}, "exchanges": []any{}, "pass_permitted": false, "ceiling": false, "why": []any{"dispatch output unreadable"}, "max_epochs": 0, "epoch": 0, "final_sitting": false, "epoch_limit_reached": false, "stale_areas": []any{}, "blockers": []any{}})
	}
	r.staleAreasAgree(plan)
	// RELAYED EXACTLY AS PRINTED. The verb emits every array as an array, never null, and the
	// engine refuses a plan missing one — so a patch here would hide the defect the relay check
	// exists to catch.
	return plan
}

// holdsBlueOut is whether plan was asked in the epoch that holds blue out — the last that dispatches a
// lens — read off the plan's own max_epochs and epoch by the record's one definition (Plan.BlueHeldOut).
func holdsBlueOut(plan map[string]any) bool {
	maxEpochs, _ := plan["max_epochs"].(float64)
	epoch, _ := plan["epoch"].(float64)
	return record.Plan{MaxEpochs: int(maxEpochs), Epoch: int(epoch)}.BlueHeldOut()
}

// auditRead is a lens sitting's read of the report through the selector reads, beside the report text
// the writer hands it. The read records nothing and moves no pin: the lens's pin is the head of the
// delivery the writer completed (readDelivery). Most sittings read the report whole, in either form;
// the rest read a selection. The call is a call to the record, so the writer hands the lens its next
// item after it.
func (r *runner) auditRead(seatID string) {
	switch n := r.rng.Intn(10); {
	case r.forcedVerdict() || n < 5:
		r.readOnly("show", seatID, "report")
	case n < 9:
		r.readOnly("show", seatID, "report", "--json")
	default:
		r.readOnly("show", seatID, "report", "--json", "--match", "§")
	}
}

// planReadies is whether the current plan names seatID among its parties.
func (r *runner) planReadies(seatID string) bool {
	parties, _ := r.planThisSitting["parties"].([]any)
	for _, p := range parties {
		if m, _ := p.(map[string]any); m != nil && m["seat_id"] == seatID {
			return true
		}
	}
	return false
}

// engaged is the gap ids the current plan dispatched seatID on — the party's gap_ids, or none
// when the plan does not name the seat (a fresh lens sitting, or a seat outside this epoch).
func (r *runner) engaged(seatID string) []string {
	var out []string
	if r.planThisSitting == nil {
		return out
	}
	parties, _ := r.planThisSitting["parties"].([]any)
	for _, p := range parties {
		m, _ := p.(map[string]any)
		if m == nil || m["seat_id"] != seatID {
			continue
		}
		ids, _ := m["gap_ids"].([]any)
		for _, id := range ids {
			if sid, ok := id.(string); ok {
				out = append(out, sid)
			}
		}
	}
	return out
}

// chairHoldsDelivery is whether seatID's current sitting holds a delivery of report text
// (record.DeliveryThisSitting); a record that does not read is noted, and reads as none.
func (r *runner) chairHoldsDelivery(seatID string) bool {
	db, err := recordsql.Open(filepath.Join(r.run().Records(), "record.db"))
	if err != nil {
		r.noteActErr("the record does not open to ask " + seatID + "'s delivery: " + err.Error())
		return false
	}
	_, held, err := record.DeliveryThisSitting(db, seatID)
	if err != nil {
		r.noteActErr("whether " + seatID + "'s sitting holds a delivery does not read: " + err.Error())
		return false
	}
	return held
}

// staleAreasAgree holds a plan's stale_areas to its own blockers: each stale_area blocker names an
// area the list carries, and each area the list carries is a stale_area blocker. The chair's spot-check
// is driven off the list and its standing reads the blockers, so a plan that disagrees with itself
// sends the chair into a sitting whose owed changes it never reads.
func (r *runner) staleAreasAgree(plan map[string]any) {
	listed := map[string]bool{}
	for _, a := range r.staleAreasOf(plan) {
		listed[a] = true
	}
	blocked := map[string]bool{}
	bs, _ := plan["blockers"].([]any)
	for _, b := range bs {
		m, _ := b.(map[string]any)
		if m["kind"] == string(record.BlockerStaleArea) {
			if s, _ := m["subject"].(string); s != "" {
				blocked[s] = true
			}
		}
	}
	if !maps.Equal(listed, blocked) {
		r.noteActErr(fmt.Sprintf("the plan's stale_areas %v disagree with its stale_area blockers %v", slices.Sorted(maps.Keys(listed)), slices.Sorted(maps.Keys(blocked))))
	}
}

// staleAreas is the current plan's stale areas — each retired lens whose pin the head moved
// past, by seat — which the chair's spot-check names before a PASS.
func (r *runner) staleAreas() []string { return r.staleAreasOf(r.planThisSitting) }

// staleAreasOf is plan's stale areas, by seat.
func (r *runner) staleAreasOf(plan map[string]any) []string {
	var out []string
	if plan == nil {
		return out
	}
	areas, _ := plan["stale_areas"].([]any)
	for _, a := range areas {
		m, _ := a.(map[string]any)
		if sid, ok := m["seat_id"].(string); ok {
			out = append(out, sid)
		}
	}
	return out
}

// chairEnvelope is what the chair returns: the plan it relayed — whose blockers are what the
// terminal bench sitting fires on — and the verdict it recorded this sitting, if any. Gaps,
// closures, dispute responses and petitions are the record's.
func (r *runner) chairEnvelope(seatID string, passed bool, printed string, responses []map[string]any) map[string]any {
	_ = responses // every ruling is on the record; the envelope restates none
	r.mu.Lock()
	filed := len(r.petitionsFiled)
	r.mu.Unlock()
	// A FORCED RUN'S CHAIR FILES NO PETITION. A petition readies the bench, so a chair sitting whose
	// plan readied nobody re-arms the run with one, one coin per sitting: the forced run would end
	// when the coin first misses rather than one march after its first sitting (findsFresh).
	if !r.forcedVerdict() {
		r.maybePetition(seatID)
	}
	r.mu.Lock()
	petitioned := len(r.petitionsFiled) > filed
	r.mu.Unlock()
	// THE PLAN RELAYED IS THE ONE PRINTED LAST. A PASS prints the plan carrying it, and the
	// chair relays that; a petition or a heard position filed after it, or a sitting that recorded
	// no PASS, asks the dispatch again — the workflow reads what still stands at the end of the
	// sitting off the relayed plan, and capture holds every relayed plan to the record there.
	r.mu.Lock()
	positioned := r.positionFiled
	r.positionFiled = false
	r.mu.Unlock()
	if !passed || petitioned || positioned {
		r.planThisSitting = r.dispatchNext(seatID)
	} else {
		var plan map[string]any
		if err := json.Unmarshal([]byte(printed), &plan); err != nil || plan == nil {
			r.noteActErr(fmt.Sprintf("the PASS's machine form is not the plan: %q", firstLine(printed)))
			plan = map[string]any{}
		}
		r.planThisSitting = plan
	}
	// THE ENVELOPE IS THE PLAN, AND THE PASS IS ITS FIELD: the engine ends the debate on it. A
	// relayed plan that does not carry the PASS this sitting recorded is the record losing it on
	// the way to the engine.
	if got, _ := r.planThisSitting["passed"].(bool); got != passed {
		r.noteActErr(fmt.Sprintf("the plan relayed after a sitting that recorded passed=%v carries passed=%v — the plan carries the PASS its sitting recorded", passed, got))
	}
	r.partyPlanHolds()
	return r.chairCall(seatID)
}

// chairCall is the envelope the chair's call ends up carrying, as a live chair's does: what it states
// goes to the record, which writes in the plan it stored last in the sitting (record.ChairEnvelope).
//
// A CHAIR THAT COPIES THE PLAN IS REFUSED, trimmed as m37's epoch 4 trimmed it, or whole. Neither is
// logged here as a live refusal is, because each sitting drives both and the record would gain two
// entries no seat's act caused.
func (r *runner) chairCall(seatID string) map[string]any {
	trimmed := maps.Clone(r.planThisSitting)
	if bs, _ := trimmed["blockers"].([]any); len(bs) > 1 {
		trimmed["blockers"] = bs[:1]
	}
	for shape, copied := range map[string]map[string]any{"trimmed": trimmed, "whole": r.planThisSitting} {
		raw, err := json.Marshal(copied)
		if err != nil {
			r.noteActErr("the plan does not marshal: " + err.Error())
			continue
		}
		filled, refusal, err := record.ChairEnvelope(r.run(), raw)
		if err != nil || filled != nil || !strings.Contains(refusal, "`blockers`") {
			r.noteActErr(fmt.Sprintf("a chair's %s copy of the plan was not refused naming what it carries (%v): filled %s, refusal %q", shape, err, filled, refusal))
			continue
		}
		noteEnvelope(seatID, "its copy of the plan refused")
	}
	filled, refusal, err := record.ChairEnvelope(r.run(), []byte(`{}`))
	if err != nil || refusal != "" {
		r.noteActErr(fmt.Sprintf("the chair's envelope was not written from the stored plan (%v): %q", err, refusal))
		return maps.Clone(r.planThisSitting)
	}
	var env map[string]any
	if err := json.Unmarshal(filled, &env); err != nil {
		r.noteActErr("the envelope the record wrote is not an object: " + err.Error())
		return maps.Clone(r.planThisSitting)
	}
	if !reflect.DeepEqual(env, r.planThisSitting) {
		r.noteActErr(fmt.Sprintf("the envelope the record wrote is not the plan the chair was last printed:\n got %s\nwant %v", filled, r.planThisSitting))
	}
	return env
}

func (r *runner) exec(args ...string) (string, error) { return r.execAs("", args...) }

// execAs is exec under a harness agent id, as the PreToolUse hook exports one into a dispatched
// seat's shell; "" is exec's own environment, which carries none.
func (r *runner) execAs(agent string, args ...string) (string, error) {
	return r.execCall(agent, false, args...)
}

// isCompute is whether args is a `compute` call: the verb among the arguments before a `--`, after
// which a computation's own command runs.
func isCompute(args []string) bool {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	return slices.Contains(args, "compute")
}

// execCall runs a call of the binary. owed marks computeOwed's computation: IN OWEDCOMPUTATIONSEED'S
// RUN IT IS THE ONLY ONE (computeOwed), because every computation is one its owner reproduces, a
// productive sitting, and a run whose owner never sits barren to its limit never holds it kept by an
// unjudged one. Any other `compute` of blue-respond's there — the one seat whose computation the
// record admits — is the drive's defect, refused before it runs and failing the run by name; a lane's
// `compute`, driven to its refusal (laneActsOnItsPart), records nothing and runs.
func (r *runner) execCall(agent string, owed bool, args ...string) (string, error) {
	if r.forceOwedComputation && !owed && isCompute(args) && seatOfCall(args) == "blue-respond" {
		err := fmt.Errorf("%s: owedComputationSeed's run records no computation but computeOwed's, and the drive issued another", strings.Join(args, " "))
		r.noteActErr("drive defect: " + err.Error())
		return "", err
	}
	// --run goes before a `--`: what follows it is a computation's command, and the verb would run
	// --run as two more of its arguments.
	seat := seatOfCall(args)
	full := append([]string{}, args...)
	if i := slices.Index(full, "--"); i >= 0 {
		full = slices.Insert(full, i, "--run", r.runDir)
	} else {
		full = append(full, "--run", r.runDir)
	}
	cmd := exec.Command(r.bin, full...)
	if agent != "" {
		cmd.Env = append(os.Environ(), seatenv.AgentVar+"="+agent)
	}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	spent(spendRecord, time.Since(start))
	r.progress.Store(time.Now().UnixNano())
	noteExec(args, err, out)
	if err != nil {
		err = fmt.Errorf("%s: %w\n  %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		return string(out), err
	}
	// A GAP IS IN THE DRIVE'S MODEL FROM THE MINT THE RECORD ADMITTED, with its minter (mintAdmitted):
	// every mint passes here.
	r.mintAdmitted(args, string(out))
	// THE WRITER HANDS THE SEAT ITS NEXT ITEM AFTER A CALL THAT SUCCEEDED, as the PostToolUse hook does;
	// a refused call reaches PostToolUseFailure, which hands nothing.
	if seat != "" {
		r.handNext(seat, agent)
	}
	// THE ANCHOR ORACLES JUDGE THE RECORD AFTER EVERY ACT IT ADMITTED (anchororacle_test.go).
	oracles := time.Now()
	r.anchorOracles()
	spent(spendAnchor, time.Since(oracles))
	if r.forceOwedComputation && seat == computationOwner {
		r.countOwnerAct(args)
	}
	return string(out), nil
}

// ownerActVerbs are the verbs whose admitted call makes a lens's sitting productive (record.lensStates):
// a mint, a close, a verify, a reproduce, an inquiry's check.
var ownerActVerbs = []string{"mint", "close", "verify", "reproduce", "check"}

// countOwnerAct tallies, in owedComputationSeed's run, an admitted call of the computation owner's by its
// productive verb, so a run that never held it at its barren limit says what kept it productive.
func (r *runner) countOwnerAct(args []string) {
	for _, a := range args {
		if slices.Contains(ownerActVerbs, a) {
			r.mu.Lock()
			if r.ownerActs == nil {
				r.ownerActs = map[string]int{}
			}
			r.ownerActs[a]++
			r.mu.Unlock()
			return
		}
	}
}

// sit is the register a DISPATCH makes: every time debate.js hands a seat a prompt, that seat sits
// again, and with no hook bracket in this driver its register opens that sitting
// (plans/roundless.md §III.A.0 — the sitting ordinal and the chair's epoch rank those stored
// sittings). `register` below is once-per-run, and the seat id is stable: a chair that registered
// once would sit forty times at sitting #1, every singleton act after the first would be refused as
// a duplicate, the epoch would never advance, `dispatch next` would never see a lens sit against a
// moved head, and the loop would run until the ten-minute budget killed it.
// sit registers a seat for a sitting. occasion is the BENCH's — what this sitting was convened to
// do — and is variadic because only the bench has one; every other caller passes nothing.
func (r *runner) sit(role, seatID string, occasion ...string) {
	occ := ""
	if len(occasion) > 0 {
		occ = occasion[0]
	}
	r.mu.Lock()
	if done, seen := r.registering[seatID]; seen {
		select {
		case <-done:
		default:
			// A register of this seat is still in flight from another goroutine — a lens that
			// closeGap or minterOf registered mid-sitting. Wait for it outside the lock, then sit.
			r.mu.Unlock()
			<-done
			r.mu.Lock()
		}
	}
	if r.registering == nil {
		r.registering = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	r.registering[seatID] = done
	r.registered[seatID] = true
	delete(r.judged, seatID)
	delete(r.debtLeft, seatID)
	delete(r.closedNow, seatID)
	if strings.HasPrefix(seatID, "red-lens-") {
		if r.lensSittings == nil {
			r.lensSittings = map[string]int{}
		}
		r.lensSittings[seatID]++
	}
	if seatID == "blue-respond" {
		r.blueSittings++
	}
	if seatID == "red-chair" {
		r.chairRegisters++
	}
	r.mu.Unlock()
	// Both drawn openings register under an agent id, and an opening that carries an agent is sat
	// through once its agent's sitting_close lands (record.satThroughOf), which dispatchReturns
	// writes when the dispatch returns.
	agent := ""
	switch {
	// OWEDPROOFSEED'S COMPUTATION OWNER OPENS BY A PLAIN REGISTER, sat through at its next opening. A drawn
	// opening's sitting is sat through only once dispatchReturns closes it, and a drawn run leaves
	// some open (neverClosedPct): such a sitting counts nothing toward the owner's three barren
	// sittings, and the fold this run exists to reach — an unchecked computation keeping a barren owner
	// from retiring — needs all three.
	case r.forceOwedComputation && seatID == computationOwner:
		r.admit(registerArgs(seatID, occ)...)
	case r.openUnderAgent || r.party != 0 || r.blueFails() && seatID == "blue-respond" || r.coin(25):
		agent = r.registerTwice(seatID, occ)
	case strings.HasPrefix(seatID, "red-lens-") && r.coin(33):
		agent = r.lookThenRegister(seatID)
	default:
		r.admit(registerArgs(seatID, occ)...)
	}
	if agent != "" {
		r.mu.Lock()
		if r.sittingAgent == nil {
			r.sittingAgent = map[string]string{}
		}
		r.sittingAgent[seatID] = agent
		r.mu.Unlock()
	}
	// THE SEAT READS WHAT ITS SITTING IS OWED BEFORE IT ACTS: the writer handed the first item after
	// its register, and hands the rest one per call.
	r.readDelivery(seatID, agent)
	close(done)
}

// neverClosedPct is the chance a drawn run's agent-bearing sitting is left open at its return, as a
// live subagent's is when it dies before SubagentStop fires: the sitting reads never closed once the
// seat sits again (record.satThroughOf), and moves no pin and counts nothing toward retirement.
const neverClosedPct = 5

// diedAfterAdmissionPct is the chance a drawn run's sitting whose envelope was admitted is left open
// after the admission. Live, this shape exists only as a HOST CRASH between the envelope call's
// PostToolUse and SubagentStop: the record holds the admission and no close, so the sitting reads
// never closed, and not failed (record.FailedSittings reads closed sittings only).
//
// THE RESIDUE, ACCEPTED: a crash kills the engine and every concurrent lane with it, and the resumed
// engine replans without that envelope. This draw keeps the engine running and hands it the envelope,
// so the sweep drives the record's side of a crash and not the engine's.
const diedAfterAdmissionPct = 3

// endedWithoutEnvelopePct is the chance a drawn run's agent-bearing sitting, whose envelope the record
// and the schema would accept, ends WITHOUT it: the seat ends with text and the Workflow harness gives
// up on the envelope call. Live, agent() then throws (debate.js's sit() and the harness's parallel()
// read the throw as a null sitting), the PostToolUse hook writes no admission, and SubagentStop still
// closes the sitting, so the record reads it as failed (record.FailedSittings). The binding rejects
// the dispatch's promise and puts nothing from the envelope on the record (envelopeOutcome). No
// seat's envelope is refused in a green sweep, so without this draw runOne's failed-sitting check
// would compare zero with zero on every run.
const endedWithoutEnvelopePct = 3

// sittingsClosed counts the closes dispatchReturns wrote; sittingsLeftOpen the sittings it left open
// by the neverClosedPct draw; admittedNeverClosed those it left open after their admission by the
// diedAfterAdmissionPct draw; and failedSittingsClosed the closes it wrote with no admission, for a
// seat whose work arrives as items. The sweep can then say when any of them stopped being reached.
var sittingsClosed, sittingsLeftOpen, admittedNeverClosed, failedSittingsClosed atomic.Int64

// dispatchOpens counts a dispatch of seatID as opened, at the agent() call that makes it: the open
// dispatchReturns pairs with (unreturnedDispatches).
func (r *runner) dispatchOpens(seatID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.unreturned == nil {
		r.unreturned = map[string]int{}
	}
	r.unreturned[seatID]++
}

// unreturnedDispatches is "" when every dispatch opened has returned, and otherwise names each seat
// whose dispatches have not.
func (r *runner) unreturnedDispatches() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for seat, n := range r.unreturned {
		if n != 0 {
			out = append(out, fmt.Sprintf("%d dispatch(es) of %s opened and never returned through dispatchReturns", n, seat))
		}
	}
	sort.Strings(out)
	if r.returnsUnopened > 0 {
		out = append(out, fmt.Sprintf("%d dispatch(es) returned with none open", r.returnsUnopened))
	}
	return strings.Join(out, "; ")
}

// endsWithoutEnvelope reports whether seatID's dispatch, whose envelope the record and the schema
// would accept, ends without it (endedWithoutEnvelopePct): drawn only for a sitting whose opening
// carried an agent, whose close the record can read as failed, and never in a run forced to a verdict or
// a party seed's, whose plays wait on the sitting.
func (r *runner) endsWithoutEnvelope(seatID string) bool {
	r.mu.Lock()
	agent := r.sittingAgent[seatID]
	forced := agent != "" && r.blueFails() && seatID == "blue-respond"
	arranged := agent != "" && r.endWithoutEnvelope > 0
	if arranged {
		r.endWithoutEnvelope--
	}
	r.mu.Unlock()
	if forced {
		return true
	}
	if agent == "" {
		return false
	}
	return arranged || !r.forcedVerdict() && r.party == 0 && r.coin(endedWithoutEnvelopePct)
}

// envelopeOutcome is how a dispatch carrying a schema ends: admitted, when the record and the schema
// accept its envelope and the seat returns it; and otherwise gaveUp, the Workflow harness giving up
// on the envelope call. A schema-refused envelope never reaches the engine live (the tool enforces the
// schema, and the seat retries until it ends without one), and neither does one the record refuses
// (the PreToolUse hook denies the call) or one the seat never returns (endsWithoutEnvelope). No
// admission of a given-up envelope reaches the record (dispatchReturns).
//
// THE HOOK ANSWERS BEFORE THE HARNESS GIVES UP, so an envelope the record accepted and the harness then
// gave up on has had its call: in blue's last epoch the row engaging its next sitting stands, admitted
// by nothing and sat by nobody. The draw does not drive the other live shape, a seat that ends with no
// call at all, which leaves no row.
func (r *runner) envelopeOutcome(seatID string, schema any, env map[string]any) (admitted, gaveUp bool) {
	if env == nil || schema == nil {
		return false, false
	}
	accepted := r.envelopeEnds(seatID)
	// WHAT THE PRETOOLUSE HOOK WRITES on the call the record accepted, before the harness holds it to
	// the schema, and read through the fold the hook prints.
	if accepted {
		r.writeRecordRead(seatID, env)
	}
	if why := r.schemas.refusal(schema, env); why != "" {
		r.noteSchemaRefusal(seatID, why)
		accepted = false
	}
	if accepted && r.endsWithoutEnvelope(seatID) {
		noteEnvelope(seatID, "accepted, and the seat ended without returning it")
		accepted = false
	}
	return accepted, !accepted
}

// endedWithoutEnvelope is the rejection the binding settles a given-up dispatch with: the Workflow
// harness throws when a seat dispatched with a schema ends without a valid envelope.
func endedWithoutEnvelope(seatID string) string {
	return "seat " + seatID + " ended without a valid envelope: the harness gave up on its envelope call"
}

// dispatchReturns is what the hooks write when a dispatched seat returns, for a sitting whose
// opening carried an agent: the PostToolUse hook's admission of its envelope, when the envelope was
// put to the record and admitted, and then the SubagentStop hook's sitting_close, naming the agent's
// transcript as the hook's spawn does. Each is the shipped hook's own call on the writer it spawns
// (sittinghook.Admission, sittinghook's spawn), so the record holds what a live return leaves on it.
// A sitting whose opening carried no agent has no stop to join; it is sat through at its opening.
//
// A FORCED RUN CLOSES EVERY SITTING, because its bound (findsFresh) is counted in sittings: one left
// open moves no pin, so its lens sits again at the same head and draws again from the shared
// stream, and the run's tail becomes a geometric draw that outruns the epoch limit.
func (r *runner) dispatchReturns(seatID string, admitted bool) {
	r.mu.Lock()
	agent := r.sittingAgent[seatID]
	delete(r.sittingAgent, seatID)
	opened := r.unreturned[seatID] > 0
	if opened {
		r.unreturned[seatID]--
	} else {
		r.returnsUnopened++
	}
	r.mu.Unlock()
	if !opened {
		r.noteActErr(seatID + "'s dispatch returned with no dispatch of it open: a return the harness made without its dispatchOpens")
	}
	if agent == "" {
		return
	}
	drawn := !r.forcedVerdict() && r.party == 0
	if drawn && r.coin(neverClosedPct) {
		sittingsLeftOpen.Add(1)
		return
	}
	if admitted {
		admitted = r.hookWrites("-phase", "admission", "-agent-id", agent)
		if admitted && drawn && r.coin(diedAfterAdmissionPct) {
			admittedNeverClosed.Add(1)
			return
		}
	}
	transcript, ok := r.transcriptOf(agent)
	if !ok {
		return
	}
	if !r.hookWrites("-phase", "close", "-agent-id", agent, "-agent-type", agentTypeOf(seatID), "-transcript", transcript) {
		return
	}
	sittingsClosed.Add(1)
	if !admitted && record.WorkArrivesAsItems(seatclass.RoleOfSeat(seatID), seatID) {
		failedSittingsClosed.Add(1)
		r.mu.Lock()
		r.failedSittings++
		r.mu.Unlock()
	}
}

// transcriptOf is the transcript the close names for agent, as SubagentStop names the subagent's
// own. The harness's seats take no model turn, so the file it writes is EMPTY: the record names a
// readable transcript, and servedmodel reads it NOT MEASURED because it carries no assistant turn
// naming a model, which is what happened. A missing file would read as a transcript left on another
// box, and a parseable turn would claim a model nothing served.
func (r *runner) transcriptOf(agent string) (string, bool) {
	path := filepath.Join(r.runDir, "transcripts", "agent-"+agent+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.noteActErr("the transcript the close names: " + err.Error())
		return "", false
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		r.noteActErr("the transcript the close names: " + err.Error())
		return "", false
	}
	return path, true
}

// hookWrites runs the sitting writer as the hooks spawn it, against this run, and says whether the
// write succeeded.
func (r *runner) hookWrites(args ...string) bool {
	out, err := exec.Command(r.writer, append([]string{"-run", r.runDir}, args...)...).CombinedOutput()
	r.progress.Store(time.Now().UnixNano())
	if err != nil {
		r.noteActErr(fmt.Sprintf("%s %s: %v: %s", sittingWriterName, strings.Join(args, " "), err, strings.TrimSpace(string(out))))
		return false
	}
	return true
}

// requireEveryDispatchReturned fails t when a dispatch opened has not returned through
// dispatchReturns, or one returned with none open: a dispatch that skips its return leaves its
// agent's sitting never closed.
func requireEveryDispatchReturned(t *testing.T, r *runner) {
	t.Helper()
	if why := r.unreturnedDispatches(); why != "" {
		t.Error(why)
	}
}

// agentTypeOf is the agent configuration the engine dispatches seatID under, as SubagentStop
// delivers it: the roster's, and the lanes' for a lane seat.
func agentTypeOf(seatID string) string {
	if s, ok := seatclass.Seats[seatID]; ok {
		return s.AgentType
	}
	return seatclass.Lane.AgentType
}

// dispatchAgents numbers the agent ids registerTwice gives the dispatches it drives.
var dispatchAgents atomic.Int64

// registeredTwice counts the sittings registerTwice opened, so the sweep can say when the drive
// stopped being reached.
var registeredTwice atomic.Int64

// registerTwice is a dispatch whose seat registers twice under one agent id — its first act
// registered it, then it ran `register` itself, as four m31 sittings did. The repeat is refused as a
// conflict, under the same occasion or another, and writes no second register. It returns the agent
// id of the sitting it opened, or "" when the register was refused.
func (r *runner) registerTwice(seatID, occ string) string {
	agent := fmt.Sprintf("agent_fuzz_%d", dispatchAgents.Add(1))
	if _, ok := r.admitAs(agent, registerArgs(seatID, occ)...); !ok {
		return ""
	}
	registeredTwice.Add(1)
	again := occ
	if occ != "" && r.coin(50) {
		again = "petition"
		if occ == again {
			again = "docket"
		}
	}
	r.refuseAs(agent, feov.Conflict, registerArgs(seatID, again)...)
	if fam, ok := r.board(); ok {
		n := 0
		for _, e := range fam.Events {
			if reg, ok := recordpb.BodyAs[*recordpb.Register](e); ok && reg.GetAgentId() == agent {
				n++
			}
		}
		if n != 1 {
			r.noteActErr(fmt.Sprintf("%s registered under one agent id holds %d registers; a repeat writes none", seatID, n))
		}
	}
	return agent
}

// lookedFirst counts the lens sittings lookThenRegister drove to the end, so the sweep can say
// when the drive stopped reaching it.
var lookedFirst atomic.Int64

// lookThenRegister is a lens dispatch whose first act is a look: under a fresh agent id it reads the
// board, which records nothing and so registers no one, and then runs `register` itself, which is
// admitted. A repeat is still refused. universe-m33's voice lens had
// its own register refused because the look had registered it. It returns the agent id of the
// sitting its register opened, or "" when nothing opened one.
func (r *runner) lookThenRegister(seatID string) string {
	agent := fmt.Sprintf("agent_fuzz_%d", dispatchAgents.Add(1))
	if _, ok := r.admitAs(agent, "show", "board", "--seat-id", seatID); !ok {
		return ""
	}
	if _, ok := r.admitAs(agent, registerArgs(seatID, "")...); !ok {
		return ""
	}
	r.refuseAs(agent, feov.Conflict, registerArgs(seatID, "")...)
	lookedFirst.Add(1)
	return agent
}

// register is the ONCE-PER-RUN register a helper makes for a seat it needs on the record before
// acting as it — blue-respond proving a computation from inside closeGap, the minter a lookup
// falls back to. A dispatched seat sits through sit(); this is for the seats a drive reaches for
// between dispatches, and it is idempotent so the reach never double-registers a seat mid-sitting.
func (r *runner) register(role, seatID string) {
	// A SEAT'S OWN REGISTER MUST LAND BEFORE ITS OWN APPENDS, and the flag alone did not say so.
	//
	// This set `registered[seatID] = true`, released the lock, and THEN ran the register. A second
	// goroutine reaching the same seat in that window saw the flag, returned immediately, and
	// appended — while the register was still in flight. `verify` then refused the run with
	// `register-before-append: a seat emitted an event before registering`, on about one seed in
	// forty, attributed to whatever drive happened to be second.
	//
	// The flag answered "has someone started registering this seat", and every caller read it as
	// "is this seat registered". Two questions, one bool.
	//
	// The waiter keeps the contention the comment below was protecting: seats still race each
	// other, three lanes still hit a run directory whose database may not exist. What is
	// serialized is one seat against ITSELF, which was never concurrency — it was a missing
	// happens-before.
	r.mu.Lock()
	if done, seen := r.registering[seatID]; seen {
		r.mu.Unlock()
		<-done // another goroutine is registering this seat; its register must land first
		return
	}
	done := make(chan struct{})
	if r.registering == nil {
		r.registering = map[string]chan struct{}{}
	}
	r.registering[seatID] = done
	r.registered[seatID] = true
	if seatID == "red-chair" {
		r.chairRegisters++
	}
	r.mu.Unlock()
	// OUTSIDE THE LOCK, deliberately: this is the invocation three concurrent lanes make against
	// a run directory whose database may not exist yet, and holding the lock across it would
	// serialize exactly the contention phase 3 exists to produce.
	//
	// No occasion: this path registers the concurrent LANES, whose seat ids already say what
	// their sittings are for.
	r.admit(registerArgs(seatID, "")...)
	close(done)
}

// fuzzLensSeats are the lens seats this driver mints from — the default cast's lenses, every area,
// read off record.CastFor so the driver and setup cannot disagree about who sits.
var fuzzLensSeats = func() []string {
	var out []string
	seats, _ := record.CastFor(1)
	for _, s := range seats {
		if strings.HasPrefix(s, "red-lens-") {
			out = append(out, s)
		}
	}
	return out
}()

// computationOwner is the lens that owns every computation, and citationOwner the lens that owns every citation
// (anchorOwnerOf).
const (
	computationOwner = "red-lens-computation"
	citationOwner    = "red-lens-evidence"
)

// minterOf is the seat that may close or regrade gapID: the lens whose mint created it. Every gap
// this driver puts on the board is noted with its minter at the mint the record admitted
// (mintAdmitted), so a miss here is a gap the driver did not mint — it falls back to the first lens
// and the record's originator refusal says so in the tally rather than the driver guessing silently.
func (r *runner) minterOf(gapID string) string {
	r.mu.Lock()
	m, ok := r.minter[gapID]
	r.mu.Unlock()
	if !ok {
		m = fuzzLensSeats[0]
	}
	r.register("lens", m)
	return m
}

// fuzzLensStock is the defects one lens finds in a run: past it, its sittings draw no fresh mint.
const fuzzLensStock = 2

// fuzzLensReadings is the sources one lens reads in a run beyond what it owes: past it, its sittings
// draw no reading. A verify is a productive act (record.lensStates: a sitting that records a close, a
// verify, a reproduce or an inquiry check, or mints fresh material, resets the barren count), so a
// lens drawing a reading at every sitting never retires: the sweep drew none in 40 runs, no area went
// stale, the chair's spot-check was never owed, and every spot-check it filed was refused.
const fuzzLensReadings = 3

// drawsReading is whether seatID's sitting draws a reading of a source, counting it against the lens's
// stock (fuzzLensReadings). The readings it owes — an unchecked citation or computation, a reading
// debt — are not drawn, and every one is made whatever the stock.
func (r *runner) drawsReading(seatID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lensReadings == nil {
		r.lensReadings = map[string]int{}
	}
	// OWEDCOMPUTATIONSEED'S COMPUTATION OWNER DRAWS NONE: each would be a productive sitting before it can sit
	// barren to its limit, and the run has twelve epochs to hold it kept by an unjudged computation.
	if r.lensReadings[seatID] >= fuzzLensReadings || r.heldBarren(seatID) {
		return false
	}
	r.lensReadings[seatID]++
	return true
}

// findsFresh reports whether a lens sitting now may put a fresh gap on the board: always in a drawn
// run, and only at the first chair sitting in a run forced to a verdict.
//
// A FORCED VERDICT IS REACHED INSIDE THE EPOCH LIMIT BY CONSTRUCTION, NOT BY THE DRAW. Both forced
// verdicts need a board nobody is ready for, and a fresh material gap readies its exchange, blue's
// edit moves the head, the moved head readies the lenses, and a lens sitting may mint again — each
// late mint buys the run another march to the docket. When those mints land is not a function of
// the seed: the seats of an epoch run on their own goroutines and draw from one shared stream in
// the order the scheduler runs them (lockedRand says why). MEASURED on one binary and one seed, 48 forced-UNVERIFIED
// runs: 1 to 7 gaps landed at the first sitting and the run took 2 to 12 chair sittings. The
// length follows the LAST mint: the seven whose mints all landed at the first sitting ended in 2
// to 5, and the four that ended CEILING at the limit of twelve last minted at their sixth or
// eighth. Load widens the spread; it does not cause it.
//
// PER-SEAT STREAMS WOULD NOT REMOVE IT. A stream per (seed, seat, sitting) fixes what each seat
// draws, not what its draw meets: which gaps openGaps lists,
// and whether a lens's stock has landed are the order the writes land in, and the seats contend
// on one run directory on purpose. A forced run needs a BOUND, and the bound is structural.
//
// Minted at the first sitting only — where every lens sits, never having sat — the forced run's
// gaps all start their march together, and no late mint buys the run another. The march is still
// not one exchange long on every interleaving: a gap blue counters reaches the bench at the fuzz's
// kMax and comes back on remand (positionEpochLimit has the measured spread). A drawn run mints at
// every sitting.
func (r *runner) findsFresh() bool {
	if !r.forceUnverified && !r.forceVerified {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chairRegisters <= 1
}

// heldBarren is whether this run keeps seatID's sittings barren: owedComputationSeed's computation owner,
// which must sit three times running with no productive act before an unchecked computation can keep it
// from retiring. EVERY DRAWN DRIVE THAT READS OR MINTS AS A LENS ASKS IT, because one that does not resets
// the count: the cross-arm and one-url drives did, on a coin, and a run whose owner drew both retired it
// only at the last plan, with no blue sitting left to prove the computation.
func (r *runner) heldBarren(seatID string) bool {
	return r.forceOwedComputation && seatID == computationOwner
}

// mintsFresh is whether seatID mints a fresh gap at this sitting: findsFresh, except that
// owedComputationSeed's run keeps its computation owner barren. A gap the owner mints fresh — a find, the gap
// carrying an unsound judgement, the gap a reading that finds against mints — resets its count of barren
// sittings, and only a lens barren three sittings running is kept from retiring by the unchecked
// computation each blue sitting leaves it: in the sweep where the owner minted as any lens does, the forced
// run kept it that way zero times, and the one fold the sweep counted was another run's draw.
func (r *runner) mintsFresh(seatID string) bool {
	return r.findsFresh() && !r.heldBarren(seatID) &&
		(!r.forceReadingDebt || seatID != citationOwner || r.debtChainMintedYet())
}

// forcedVerdict is whether this run is forced to a terminal verdict, UNVERIFIED or VERIFIED: the
// runs findsFresh bounds, and whose every sitting counts (dispatchReturns, and the lens's whole read).
func (r *runner) forcedVerdict() bool { return r.forceUnverified || r.forceVerified }

// chainWantsBlueAbsent is whether this run forces a chain whose owner acts only in a sitting whose plan
// does not ready blue-respond: the unsound chain's judgement (judgeUnsound) and the reading-debt
// chain's reading (forcedDebtChain). Blue's sitting remedies either before the next plan is read.
func (r *runner) chainWantsBlueAbsent() bool {
	return r.forceUnsoundComputation || r.forceReadingDebt
}

// landedMints is the mints of seatID that landed in this run.
func (r *runner) landedMints(seatID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lensMints[seatID]
}

// noteMinter records seatID as gapID's originator, and counts nothing.
func (r *runner) noteMinter(seatID, gapID string) {
	if seatID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.minter == nil {
		r.minter = map[string]string{}
		r.lensMints = map[string]int{}
	}
	r.minter[gapID] = seatID
}

// noteMint records that seatID's mint of gapID landed — the originator, and the count its stock
// of defects is read against.
func (r *runner) noteMint(seatID, gapID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.minter == nil {
		r.minter = map[string]string{}
		r.lensMints = map[string]int{}
	}
	r.minter[gapID] = seatID
	r.lensMints[seatID]++
}

// UNDERSCORES, because that is what the grade enum spells. This was `low-medium` and
// `medium-high`: two of five values refused at every site that generates a grade, which is
// every axis of a regrade and of a proposed one. Measured — `merge regrade=8(7
// refused)`, and a scenario oracle three layers away reporting
// `G1 has no dispute event` for a contest whose drive was fine.

var grades = []string{"low", "low_medium", "medium", "medium_high", "high"}

func (r *runner) g() string { return grades[r.rng.Intn(len(grades))] }

// materialGrades are the severities at which a gap of a `by_grade` class — every class of the mint
// pool — is material: medium and above (recordsql's materialSQL, the record's one materiality rule).
// TestTheMaterialGradesAreTheRecordsMaterialGrades holds this list to the record.
var materialGrades = grades[slices.Index(grades, "medium"):]

// A FORCED-UNVERIFIED RUN'S GAPS HOLD THE PASS BY CONSTRUCTION. Its exit is blue's proposed regrades on
// gaps it disputes, which their minter leaves for the bench, and blue is engaged only on a material gap: a run
// whose gaps all drew a grade below material permitted a PASS at its third epoch and ended VERIFIED.
// So every severity a drive types in that run — at a mint, and at any regrade — is a material one,
// and every other run draws exactly as before.
//
// severityGrade is the severity a drawn mint types.
func (r *runner) severityGrade() string {
	if r.forceUnverified {
		return pick(r.rng, materialGrades)
	}
	return r.g()
}

// severityOr is the severity a mint that types a fixed grade types: that grade, except in a
// forced-UNVERIFIED run, where it is a material one.
func (r *runner) severityOr(fixed string) string {
	if r.forceUnverified {
		return pick(r.rng, materialGrades)
	}
	return fixed
}

// gradeOn is the grade a drawn regrade moves dim to: any grade on another axis, and on severity in a
// forced-UNVERIFIED run a material one.
func (r *runner) gradeOn(dim string) string {
	if r.forceUnverified && dim == "severity" {
		return pick(r.rng, materialGrades)
	}
	return r.g()
}

// gradeOnOtherThan is gradeOn, never cur: a regrade that moves the axis.
func (r *runner) gradeOnOtherThan(dim, cur string) string {
	if !r.forceUnverified || dim != "severity" {
		return r.gradeOtherThan(cur)
	}
	others := slices.DeleteFunc(slices.Clone(materialGrades), func(g string) bool { return g == cur })
	return pick(r.rng, others)
}

// currentGrade reads the gap's grade at one axis, in the words a seat types. Empty when the board
// cannot be read or the axis is unknown — the caller treats that as "no constraint".
func (r *runner) currentGrade(gapID, dim string) string {
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return ""
	}
	g := b.Gap(gapID)
	if g == nil {
		return ""
	}
	d, ok := record.GradeDimensionOf(dim)
	if !ok {
		return ""
	}
	cur, known := g.GradeAt(d)
	if !known {
		return ""
	}
	return recordpb.Word(cur)
}

// gradeOtherThan picks a grade that is not the one given, so a dispute always asks for a change.
func (r *runner) gradeOtherThan(cur string) string {
	for i := 0; i < len(grades)*4; i++ {
		if g := r.g(); g != cur {
			return g
		}
	}
	return grades[0] // unreachable while len(grades) > 1; a stated fallback beats a silent loop
}

// verifyOutcomes is the value space of `lens verify --as` — what a source DID for the claim.
//
// It was `--trust high|medium|low`, all three of which mean the source SUPPORTS the claim. The
// negative half is what this list exists to drive: `refutes` and `absent` are the outcomes that
// make the assembly screen fire, and a fuzz that only ever generated supporting verdicts would
// leave that whole path unexercised while the coverage gate read green.
var verifyOutcomes = []string{"supports", "supports_with_bridge", "weak", "refutes", "absent", "unreachable"}

// bridgeKinds is the value space of `--bridge`: what a supports_with_bridge reading bridged.
var bridgeKinds = []string{"summary", "secondary_citation", "near_restatement"}

// bridgeFor is the --bridge a supports_with_bridge drive names, drawn from n so the drive takes
// nothing from the run's RNG; every other outcome names none.
func bridgeFor(outcome string, n int) []string {
	if outcome != "supports_with_bridge" {
		return nil
	}
	return []string{"--bridge", bridgeKinds[n%len(bridgeKinds)]}
}

// noteBridge records what the write did with a supports_with_bridge reading: a kindless one must be
// refused for naming no bridge, and one naming a kind that the record took counts as named.
func (r *runner) noteBridge(seatID, outcome string, kindless bool, out string, err error) {
	if outcome != "supports_with_bridge" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case kindless && err == nil:
		if r.bridgeAdmittedErr == "" {
			r.bridgeAdmittedErr = seatID + " recorded supports_with_bridge with no --bridge: " + firstLine(out)
		}
	case kindless && strings.Contains(out, "requires --bridge"):
		r.bridgesRefused++
	case !kindless && err == nil:
		r.bridgesNamed++
	}
}

// bridgeRefusalOwed reports whether this run has yet to see a kindless supports_with_bridge reading
// refused.
func (r *runner) bridgeRefusalOwed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bridgesRefused == 0
}

// bridgeDrive numbers the lens readings that name a --bridge, across every run of this process: the
// kind a reading names is the next in bridgeKinds after the one before it, whichever run took it.
//
// THE CYCLE IS THE PROCESS'S, NOT THE RUN'S. A run's own count began every run at `summary`, so a kind
// third in the cycle was driven only by a run naming three bridges, and a sweep whose runs name at
// most two drove `near_restatement` nowhere (#1943). Numbered across the process, any three readings
// in one part name every kind, and the first reading of each of three parts does too. The kind a
// reading names then depends on the order the process's runs reached it, not on its seed alone.
var bridgeDrive atomic.Int64

// resetBridgeDrive starts the cycle at part's index, so a split sweep's parts open on different kinds.
func resetBridgeDrive(part sweepPart) { bridgeDrive.Store(int64(part.K)) }

// nextBridgeKind is the kind the next bridge-naming reading of this process names.
func nextBridgeKind() string {
	return bridgeKinds[int((bridgeDrive.Add(1)-1)%int64(len(bridgeKinds)))]
}

// verifyConfidence is the ORTHOGONAL axis: how sure red is of the outcome it just recorded.
// Driven independently of the outcome, because the pairs that matter most — `refutes` at low
// confidence, `supports` at low confidence — only exist if the two are drawn apart.
var verifyConfidence = []string{"high", "medium", "low"}

// someCitation returns a citation anchor on the record, or "" if blue has cited nothing yet —
// a REAL tool-assigned citation id. `lens verify --anchor`
// refuses an id that names no citation, so a fabricated one would drive only the reject path.
func (r *runner) someCitation() string {
	// A SEAT ID, because `show` only exists inside a seat's tree. Any seat reads the same
	// projection; the lens is the one that acts on citations.
	b, ok := r.board()
	if !ok {
		return ""
	}
	live := r.liveCitations(b)
	if len(live) == 0 {
		return ""
	}
	return live[r.rng.Intn(len(live))]
}

// liveCitations is the citations on board b a lens may verify, in the record's order: none retired —
// a retired citation is not in the report, and verify refuses it by design (it holds no sentence to
// read the source against) — and none a forced chain's (forcedChainCitation). It draws nothing.
func (r *runner) liveCitations(b record.Family) []string {
	var live []string
	for _, src := range record.EvidenceJSONOf(b.Events, b.At, "", nil).Sources {
		if r.forcedChainCitation(src.Anchor) {
			continue
		}
		if _, retired, err := record.AnchorRemovedAt(r.run(), src.Anchor); err == nil && !retired {
			live = append(live, src.Anchor)
		}
	}
	return live
}

// pagelessPageRefused drives the citation owner's `verify --page` on a citation with no pages, once a
// run, and holds the tool to refusing it as a validation: --page names a page image, and no citation
// this sweep writes has pages.
//
// IT IS FORCED AND DRAWS NOTHING. readCitation's one-in-ten --page sits behind drawsReading,
// citationToVerify, a 70% coin and firstThisSitting, and an ordinary change to the drive's draws left
// `lens verify --page` unpassed across a whole 40-run sweep. This arm needs only an evidence-lens
// sitting while a live citation stands — every run's lens sittings reach it with no coin — and takes
// the record's first live citation, so it moves no later draw of the run. It is retried each sitting
// until the refusal lands, so a citation retired between the board read and the verify costs a sitting,
// not the run's drive.
func (r *runner) pagelessPageRefused(seatID string) {
	if seatID != citationOwner {
		return
	}
	r.mu.Lock()
	done := r.pagelessPageDriven
	r.mu.Unlock()
	if done {
		return
	}
	b, ok := r.board()
	if !ok {
		return
	}
	live := r.liveCitations(b)
	if len(live) == 0 {
		return
	}
	anchorID := live[0]
	out, err := r.do("verify", seatID).set("--anchor", anchorID).set("--as", "supports").
		set("--confidence", "high").set("--reason", "fuzz: the page image of a citation with no pages").
		set("--page", "1").bare("--json").result()
	switch env, enveloped := refusalEnvelopeIn(out); {
	case err == nil:
		r.noteActErr("verify --page on a source with no pages was admitted: " + firstLine(out))
	case r.retiredUnderTheDraw(anchorID, out):
		// BLUE RETIRED THE CITATION BETWEEN THE BOARD READ AND THE VERIFY: the next sitting tries again.
	case !enveloped || env.Code != string(feov.Validation):
		r.noteActErr("verify --page on a source with no pages refused without a validation envelope: " + firstLine(out))
	default:
		r.mu.Lock()
		r.pagelessPageDriven = true
		r.mu.Unlock()
	}
}

// citationToVerify is the citation seatID's reading drive verifies, or "" where it verifies none: the
// citation owner alone verifies (anchorOwnerOf), and every other lens reads a source it found instead.
// On a coin the owner takes a citation its work list offers; otherwise any citation on the record.
func (r *runner) citationToVerify(seatID string) string {
	if seatID != citationOwner {
		return ""
	}
	anchor := r.someCitation()
	if offered, err := anchorItemsOn(r.run(), seatID, "citation"); err == nil && len(offered) > 0 && r.coin(50) {
		anchor = pick(r.rng, offered)
	}
	// A FORCED CHAIN'S CITATION IS THE CHAIN'S TO READ (forcedChainCitation), and the limit seed's
	// citation is left on its debt (reservedDebtSubject).
	if r.forcedChainCitation(anchor) || r.reservedDebtSubject(anchor) {
		return ""
	}
	return anchor
}

// forcedComputations is the anchors of the computations on the record of the reopened computation's bundle.
func (r *runner) forcedComputations() []string {
	return r.computationsOfBundle(reopenedComputationName, reopenedComputationScript)
}

// computationsOfBundle is the anchors of the computations on the record of the bundle writeBundle
// writes for name and body, read by its identity on the record (EvidenceComputationJSON.Sha256), never
// recovered from report text.
func (r *runner) computationsOfBundle(name, body string) []string {
	b, ok := r.board()
	if !ok {
		return nil
	}
	sha := bundleSha(name, body)
	var out []string
	for _, p := range record.EvidenceJSONOf(b.Events, b.At, "", nil).Computations {
		if p.Sha256 == sha {
			out = append(out, p.Anchor)
		}
	}
	return out
}

// reopenReadied is whether a plan of this run has readied the computation owner for a reopened computation,
// which ends the forced chain.
func (r *runner) reopenReadied() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.computationReopenedReadied[computationOwner] > 0
}

func (r *runner) reachedStage(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reopenStage = s
}

// computeToReopen is blue's half of the forced chain: it proves the sentence the edit drive rewrites
// while no forced computation stands, and rewrites that sentence once the owner has judged one — a
// forced computation its owner is no longer offered and that is not already reopened.
func (r *runner) computeToReopen(seatID string) {
	if !r.forceReopenedComputation || r.reopenReadied() {
		return
	}
	anchors := r.forcedComputations()
	if len(anchors) == 0 {
		dir, argv, err := r.writeBundle(reopenedComputationName, reopenedComputationScript)
		if err != nil {
			r.reachedStage("could not write the bundle: " + err.Error())
			return
		}
		if _, err := r.exec(append([]string{"compute", "--seat-id", seatID, "--quote", "across the whole sampled corpus",
			"--dir", dir, "--reason", "fuzz: the computation a later edit reopens", "--"}, argv...)...); err != nil {
			r.reachedStage("compute refused: " + firstLine(err.Error()))
			return
		}
		r.reachedStage("proved")
		return
	}
	offered, err := anchorItemsOn(r.run(), computationOwner, "computation")
	if err != nil {
		return
	}
	reopened := map[string]bool{}
	for _, it := range r.unchecked() {
		reopened[it.Anchor] = true
	}
	for _, a := range anchors {
		if slices.Contains(offered, a) || reopened[a] {
			continue
		}
		cur, err := record.RenderRun(r.run())
		if err != nil {
			return
		}
		oldSpan, newSpan := "rising over time", "climbing sharply"
		if !strings.Contains(cur, oldSpan) {
			oldSpan, newSpan = newSpan, oldSpan
		}
		if !strings.Contains(cur, oldSpan) {
			r.reachedStage("judged, and neither phrasing of the edit target is on the page")
			return
		}
		run := r.edgeRun(cur, oldSpan)
		if _, err := r.do("edit", seatID).set("--quote", oldSpan+run).set("--new", newSpan+run).
			set("--reason", "fuzz: rewording the sentence a judged computation backs").result(); err != nil {
			r.reachedStage("edit refused: " + firstLine(err.Error()))
			return
		}
		r.reachedStage("judged and edited")
		return
	}
}

// forcedChainComputation is whether anchor is the computation a forced chain judges (judgeToReopen, judgeUnsound).
func (r *runner) forcedChainComputation(anchor string) bool {
	return r.forceReopenedComputation && slices.Contains(r.forcedComputations(), anchor) ||
		r.forceUnsoundComputation && slices.Contains(r.computationsOfBundle(unsoundComputationName, unsoundComputationScript), anchor)
}

// forcedChainCitation is whether anchor is a citation a forced chain placed and still acts on by its id
// at a later sitting: the reading-debt chain's (chainCitation), and readingRemovalSeed's five until its
// lens's driven sitting (driveRemovalMints) — or within the sitting that placed it, while other lenses
// sit alongside: sourceDemandSeed's, held by heldForTheSourceDemand. The drawn drives leave such a citation alone — no drawn
// reading or `--cites` takes it (someCitation, citationToVerify), no drawn gap names it (aboutAnchor),
// no drawn retire names it (drawnRetireAnchor), and its owed check reads it `supports`, never
// `unreachable` — since each of those can end with blue retiring it or a gap standing about it, and
// the chain's act on it is then refused or finds no sentence to read. CI runs 42987990503 and
// 42986903879 (seed 25): the anchor arm found its citation retired before the lens's driven sitting.
func (r *runner) forcedChainCitation(anchor string) bool {
	if anchor == "" {
		return false
	}
	if anchor == r.chainCitation() || slices.ContainsFunc([]string{"cite", "arm0", "arm1", "arm2"}, func(k string) bool { return r.partyID(k) == anchor }) {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.heldForTheSourceDemand(anchor) {
		return true
	}
	if !r.forceReadingRemoval || r.removal.stage == removalDriven {
		return false
	}
	m := r.removal
	return slices.Contains([]string{m.retiredCite, m.rereadCite, m.absentCite, m.anchoredCite, m.quoted}, anchor)
}

// judgeToReopen is the owner's half of the forced chain: it judges every forced computation its work list
// offers.
func (r *runner) judgeToReopen(seatID string) {
	if !r.forceReopenedComputation || seatID != computationOwner || r.reopenReadied() {
		return
	}
	offered, err := anchorItemsOn(r.run(), seatID, "computation")
	if err != nil {
		return
	}
	for _, a := range r.forcedComputations() {
		if !slices.Contains(offered, a) {
			continue
		}
		if !r.firstThisSitting(seatID, a) {
			continue
		}
		if _, err := r.do("reproduce", seatID).set("--anchor", a).set("--as", "sound").
			set("--reason", "fuzz: read the script against the sentence it backs").result(); err != nil {
			r.reachedStage("reproduce refused: " + firstLine(err.Error()))
			return
		}
		r.reachedStage("judged")
	}
}

// computeOwed is blue-respond's act in owedComputationSeed's run: a fresh computation of the seeded sentence, which
// the computation lens owes a check of until it sits, once the owner has retired; and an edit of the edit
// target. It draws nothing.
//
// THE COMPUTATION WAITS FOR THE OWNER'S BARREN LIMIT. The owner's check of it is a reproduce, which
// makes its sitting productive (record.lensStates), so a computation every blue sitting kept the owner's
// barren count at zero and no plan kept it from retiring by one: 0 in the sweep. Blue proves it once the
// plan of this epoch reads the owner retired, or at its barren limit (ownerAtBarrenLimit), or names it a
// stale area. It is the run's only computation (computesOwed): every other computation of the run would
// be one more the owner reproduces, a productive sitting. The edit below lands in the same sitting, so
// the head is past the owner's pin and the next plan holds the owner past its barren limit, behind the
// head, kept from retiring by a computation nobody has judged.
func (r *runner) computeOwed(seatID string) {
	if !r.forceOwedComputation || seatID != "blue-respond" {
		return
	}
	if slices.Contains(r.staleAreas(), computationOwner) || r.ownerAtBarrenLimitNow() {
		r.mu.Lock()
		r.owedComputations++
		n := r.owedComputations
		r.mu.Unlock()
		if dir, argv, err := r.writeBundle(fmt.Sprintf("fuzz-owed-computation-%d.js", n), fmt.Sprintf("console.log('fuzz: owed computation %d');", n)); err == nil {
			quote, moved := r.reportQuote(fuzzQuote)
			_, err := r.execCall("", true, append([]string{"compute", "--seat-id", seatID, "--quote", quote, "--dir", dir,
				"--reason", "fuzz: a computation its owner has not yet checked", "--"}, argv...)...)
			noteMovedQuote("compute", moved, err == nil)
			if err != nil && !heldUntilItsRuling([]string{"compute", "--seat-id", seatID}, err.Error()) {
				r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
			}
		}
	}
	// AND THE HEAD MOVES PAST THE OWNER'S PIN. A computation moves no head, and a fold names a debt that
	// keeps a lens from retiring in the clause keptByDebt reads only while the lens is behind the
	// head; at its pin the clause is another. Left to blue's drawn edits, the forced run kept the
	// owner by an unchecked computation 2 times in 12 epochs. The edit rewrites the edit target, not the
	// sentence the computation backs, so the computation stays unchecked rather than reopened.
	cur, err := record.RenderRun(r.run())
	if err != nil {
		r.noteActErr("the report could not be rendered for owedComputationSeed's edit: " + err.Error())
		return
	}
	oldSpan, newSpan := "rising over time", "climbing sharply"
	if !strings.Contains(string(cur), oldSpan) {
		oldSpan, newSpan = newSpan, oldSpan
	}
	if !strings.Contains(string(cur), oldSpan) {
		r.noteActErr("owedComputationSeed's edit target is in neither phrasing: the report no longer holds the sentence the edit drives rewrite")
		return
	}
	run := r.edgeRun(cur, oldSpan)
	r.do("edit", seatID).set("--quote", oldSpan+run).set("--new", newSpan+run).
		set("--reason", "fuzz: blue sharpens its prose after a computation, moving the head past the owner's pin").admit()
}

// unsoundFed is whether a plan of this run has readied the judge or blue for every unsound computation it
// held, which ends the forced unsound chain.
func (r *runner) unsoundFed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unsoundReadied > 0
}

func (r *runner) reachedUnsoundStage(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unsoundStage = s
}

// computeToJudgeUnsound is blue's half of the forced unsound chain: while no computation of
// unsoundComputationScript stands, it proves the seeded sentence no edit rewrites, so the judgement the
// owner records stands until blue's fix (fixUnsound).
func (r *runner) computeToJudgeUnsound(seatID string) {
	if !r.forceUnsoundComputation || r.unsoundFed() || len(r.computationsOfBundle(unsoundComputationName, unsoundComputationScript)) > 0 {
		return
	}
	dir, argv, err := r.writeBundle(unsoundComputationName, unsoundComputationScript)
	if err != nil {
		r.reachedUnsoundStage("could not write the bundle: " + err.Error())
		return
	}
	quote, moved := r.reportQuote(fuzzQuote)
	_, err = r.exec(append([]string{"compute", "--seat-id", seatID, "--quote", quote,
		"--dir", dir, "--reason", "fuzz: the computation its owner judges unsound", "--"}, argv...)...)
	noteMovedQuote("compute", moved, err == nil)
	if err != nil {
		r.reachedUnsoundStage("compute refused: " + firstLine(err.Error()))
		return
	}
	r.reachedUnsoundStage("proved")
}

// judgeUnsound is the owner's half of the forced unsound chain: in a sitting whose plan does not ready
// blue-respond, it judges every forced computation its work list offers unsound. answerUnsound, after the
// sitting's last judgement, mints the gap carrying it, and the next plan holds the blocker and
// readies the judge or blue (tallyUnsound).
//
// ONLY WHERE BLUE IS NOT READIED, because blue's sitting fixes every unsound computation before its envelope
// (fixUnsound): a judgement in an epoch blue-respond sits in is fixed before the next plan is read,
// and no plan holds it. The first plan readies the lenses and not blue — blue-synthesize's sitting
// settles every inquiry left open (chainWantsBlueAbsent) — and that sitting has proved the forced
// computation before it.
func (r *runner) judgeUnsound(seatID string) {
	if !r.forceUnsoundComputation || seatID != computationOwner || r.unsoundFed() {
		return
	}
	forced := r.computationsOfBundle(unsoundComputationName, unsoundComputationScript)
	if len(forced) == 0 {
		return
	}
	if r.planReadies("blue-respond") {
		r.reachedUnsoundStage("proved, and every owner sitting since was in a plan that readies blue-respond")
		return
	}
	offered, err := anchorItemsOn(r.run(), seatID, "computation")
	if err != nil {
		return
	}
	for _, a := range forced {
		if !slices.Contains(offered, a) || !r.firstThisSitting(seatID, a) {
			continue
		}
		if _, err := r.do("reproduce", seatID).set("--anchor", a).set("--as", "unsound").
			set("--reason", "fuzz: the script does not establish the sentence it backs").result(); err != nil {
			r.reachedUnsoundStage("reproduce refused: " + firstLine(err.Error()))
			return
		}
		r.reachedUnsoundStage("judged unsound")
	}
}

// citeAbsentSpan is the forced drive of absentSpanSeed's run: blue's first sitting cites words its
// source does not hold, and the tool must refuse it (citeSpanRefused). It draws nothing from the
// run's RNG and leaves the bogus-span rotation where it was, so the drawn cites rotate as before.
func (r *runner) citeAbsentSpan(seatID string) {
	r.mu.Lock()
	due := r.forceAbsentSpan && !r.absentSpanDriven
	r.absentSpanDriven = true
	r.mu.Unlock()
	if !due {
		return
	}
	quote, moved := r.reportQuote(fuzzQuote)
	out, err := r.do("cite", seatID).set("--quote", quote).set("--url", sourceURL("/blue-shared")).
		set("--title", sourceTitle).set("--source-span", "fuzz words the source does not hold").result()
	noteMovedQuote("cite", moved, err == nil)
	r.citeSpanRefused(seatID, out, err)
	// THE OTHER TWO SPANS THE ROTATION DRAWS, a span stopped inside its clause and one that starts inside it.
	for _, cut := range []struct {
		n    *int
		span string
	}{{&r.truncationsDriven, sourceTruncation("/blue-shared")}, {&r.fragmentsDriven, sourceFragment("/blue-shared")}} {
		quote, moved := r.reportQuote(fuzzQuote)
		noteMovedQuote("cite", moved, r.do("cite", seatID).set("--quote", quote).set("--url", sourceURL("/blue-shared")).
			set("--title", sourceTitle).set("--source-span", cut.span).refuse(feov.Validation))
		r.mu.Lock()
		*cut.n++
		r.mu.Unlock()
	}
}

// cutEvidencedClaim is the forced drive of evidencedCutSeed's run, one evidenced claim out of the
// report as a seat takes it: blue adds a sentence and computes it. A rewrite of the sentence that drops
// the computation's anchor, and one that leaves it on no words, are each refused naming it and change
// nothing (proseDropRefused); a pure cut of the whole sentence lands, records the anchor in its
// removed_anchors, and leaves no token of it in the report (pureCutsRemoved). No computation outside the
// cut applies anything the cut takes, so L6 has nothing to refuse (cutCitingFirst is the drawn twin).
// It draws nothing from the run's RNG.
func (r *runner) cutEvidencedClaim(seatID string) {
	r.mu.Lock()
	due := r.forceEvidencedCut && !r.evidencedCutDriven && seatID == "blue-respond"
	if due {
		r.evidencedCutDriven = true
	}
	r.mu.Unlock()
	if !due {
		return
	}
	const open, claim = "Whether the trend outlasts the sample", "Whether the forced claim stands"
	r.do("edit", seatID).set("--quote", open).set("--new", open+". "+claim).
		set("--reason", "fuzz: a claim added to be taken out").admit()
	dir, argv, err := r.writeBundle("fuzz-evidenced-cut.js", "console.log('fuzz: the claim that leaves');")
	if err != nil {
		return
	}
	if _, ok := r.do("compute", seatID).set("--quote", claim).set("--dir", dir).
		set("--reason", "fuzz: the anchor that leaves with its sentence").runs(argv).admit(); !ok {
		return
	}
	k := lastComputationOn(r.run(), claim)
	fail := func(why string) {
		r.mu.Lock()
		if r.evidencedCutErr == "" {
			r.evidencedCutErr = why
		}
		r.mu.Unlock()
	}
	before, err := record.RenderRun(r.run())
	if err != nil {
		r.noteActErr("the report could not be rendered for evidencedCutSeed's cut: " + err.Error())
		return
	}
	run := abuttingRun(before, claim)
	if k == "" || !strings.Contains(run, anchor.Token(k)) {
		fail(seatID + "'s computation of the forced claim does not stand at its end: " + run)
		return
	}
	for _, drop := range []*cmd{
		r.do("edit", seatID).set("--quote", claim+run+".").set("--new", "Whether the forced claim holds."),
		r.do("edit", seatID).set("--quote", claim+run+".").set("--new", run),
	} {
		dropped := drop.args[slices.Index(drop.args, "--new")+1]
		prior := r.editsRecorded(seatID, dropped)
		out, err := drop.set("--reason", "fuzz: the claim is reworded").result()
		switch {
		case err == nil || r.editsRecorded(seatID, dropped) > prior:
			fail(seatID + " dropped computation " + k + "'s anchor from its sentence, or left it on no words, and the edit was recorded: " + firstLine(out))
		case !strings.Contains(out, k):
			fail(seatID + "'s rewrite dropping computation " + k + " was refused without naming it: " + firstLine(out))
		default:
			r.mu.Lock()
			r.proseDropRefused++
			r.mu.Unlock()
		}
	}
	if _, ok := r.do("edit", seatID).set("--quote", claim+run+".").set("--new", "").
		set("--reason", "fuzz: the claim cannot stand").admit(); !ok {
		return
	}
	after, err := record.RenderRun(r.run())
	if err != nil {
		r.noteActErr("the report could not be rendered after evidencedCutSeed's cut: " + err.Error())
		return
	}
	if rm, found, err := record.AnchorRemovedAt(r.run(), k); err != nil || !found || rm.By != record.RemovedByEdit || strings.Contains(after, anchor.Token(k)) {
		fail(fmt.Sprintf("%s's pure cut of the forced claim did not take computation %s: anchor_removal %+v (found %v, %v)", seatID, k, rm, found, err))
		return
	}
	r.mu.Lock()
	r.pureCutsRemoved++
	r.mu.Unlock()
}

// computationsCiting are the computations still in the report that name citation as their method
// (--cites), in record order.
func computationsCiting(run record.Run, citation string) []string {
	b, err := record.FamilyOf(run)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range b.Events {
		c, ok := recordpb.BodyAs[*recordpb.Computation](e)
		if !ok || c.GetCites() != citation || slices.Contains(out, c.GetComputationId()) {
			continue
		}
		if _, retired, err := record.AnchorRemovedAt(run, c.GetComputationId()); err == nil && !retired {
			out = append(out, c.GetComputationId())
		}
	}
	return out
}

// retireCitingFirst is blue retiring the computations that apply citation's method before it retires
// the citation, as the record requires (L6): the citation's retire alone is refused while one stands,
// naming each, and is then admitted once each has been retired. It reports whether the citation's
// retire may now land.
func (r *runner) retireCitingFirst(seatID, citation string) bool {
	citing := computationsCiting(r.run(), citation)
	if len(citing) == 0 {
		return true
	}
	out, err := r.do("retire", seatID).set("--anchor", citation).
		set("--reason", "fuzz: the citation leaves while a computation still applies it").result()
	if err == nil {
		r.noteActErr("blue retired citation " + citation + " while computation " + citing[0] + " still applies it, and the retire was recorded")
		return false
	}
	for _, k := range citing {
		if !strings.Contains(out, k) {
			r.noteActErr("the retire of citation " + citation + " was refused without naming computation " + k + ", which applies it: " + firstLine(out))
			return false
		}
	}
	r.countLifecycle(func(c *lifecycleCounts) { c.citedRetiresRefused++ })
	for _, k := range citing {
		if _, ok := r.do("retire", seatID).set("--anchor", k).
			set("--reason", "fuzz: the method it applies leaves the report").admit(); !ok {
			return false
		}
		r.countLifecycle(func(c *lifecycleCounts) { c.computationRetires++ })
	}
	return true
}

// cutCitingFirst is blue's pure cut of the whole sentences quote reads off the report as it stands,
// answering gap where it is set: the cut's twin of retireCitingFirst (L6). While a computation outside
// the cut applies a citation the cut takes, the cut is refused naming each such computation and its
// sentences stay; blue then retires each by its anchor, and the same cut lands. A computation the cut
// takes with the citation is no bar (ruling Same-act L6). It returns the anchors the cut recorded as
// removed, or why it did not land; a refused cut that was recorded, or one refused without naming a
// computation that applies the citation, fails the run.
//
// THE QUOTE IS READ AGAIN BEFORE EACH CUT: seats sit concurrently, and a lens's marker can land on the
// sentence between the refused cut and the one that lands.
func (r *runner) cutCitingFirst(seatID string, quoteOf func() (string, string), gap string) (removed []string, why string) {
	quote, why := quoteOf()
	if quote == "" {
		return nil, why
	}
	var citing []string
	for _, c := range anchor.IDs(quote) {
		if anchor.Kind(c) != "citation" {
			continue
		}
		for _, k := range computationsCiting(r.run(), c) {
			if !strings.Contains(quote, anchor.Token(k)) && !slices.Contains(citing, k) {
				citing = append(citing, k)
			}
		}
	}
	cut := func(quote string) *cmd {
		c := r.do("edit", seatID).set("--quote", quote).set("--new", "").set("--reason", "fuzz: the claim cannot stand")
		if gap != "" {
			c.set("--answers", gap)
		}
		return c
	}
	if len(citing) > 0 {
		out, err := cut(quote).result()
		if err == nil {
			why := "blue's pure cut of " + quote + " took a citation computation " + citing[0] + " applies, and the cut was recorded"
			r.noteActErr(why)
			return nil, why
		}
		for _, k := range citing {
			if !strings.Contains(out, k) {
				why := "blue's pure cut of " + quote + " was refused without naming computation " + k + ", which applies a citation it takes: " + firstLine(out)
				r.noteActErr(why)
				return nil, why
			}
		}
		r.countLifecycle(func(c *lifecycleCounts) { c.citedCutsRefused++ })
		for _, k := range citing {
			if !r.lifecycleRetire(seatID, k, "") {
				return nil, "blue's retire of " + k + ", the computation applying a citation the cut takes, was refused"
			}
		}
		if quote, why = quoteOf(); quote == "" {
			return nil, why
		}
	}
	if out, ok := cut(quote).admit(); !ok {
		return nil, "blue's pure cut of " + quote + " was refused: " + firstLine(out)
	}
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return nil, "the record could not be read after the cut: " + err.Error()
	}
	for i := len(b.Events) - 1; i >= 0; i-- {
		if be, ok := recordpb.BodyAs[*recordpb.BlueEdit](b.Events[i]); ok {
			return be.GetRemovedAnchors(), ""
		}
	}
	return nil, "the record holds no edit after blue's cut of " + quote
}

// drawnCitedCut is blue's drawn pure cut of a cited sentence (citedCut), the citation applied by a
// computation on another sentence one time in two. OWEDCOMPUTATIONSEED'S BLUE PROVES ONLY computeOwed's
// (execCall refuses any other computation there), so its cut is never of an applied citation.
func (r *runner) drawnCitedCut(seatID string) {
	r.citedCut(seatID, !r.forceOwedComputation && r.coin(50))
}

// citedCut is a pure cut of a cited sentence, through cutCitingFirst: blue adds two sentences of its
// own after sourceDemandOpen and cites the first; where applied, it computes on the second applying
// that citation, so the cut of the first is refused naming the computation, which blue retires before
// the cut lands. The sentences are the draw's own, numbered, so no other drive quotes them and no
// seeded sentence another drive rests on is cut. The cut takes the citation (removed_anchors).
func (r *runner) citedCut(seatID string, applied bool) {
	r.mu.Lock()
	r.drawnCuts++
	n := r.drawnCuts
	r.mu.Unlock()
	claim, other := fmt.Sprintf("The drawn cut claim %d holds", n), fmt.Sprintf("The drawn method claim %d holds", n)
	if _, ok := r.do("edit", seatID).set("--quote", sourceDemandOpen).set("--new", sourceDemandOpen+". "+claim+". "+other).
		set("--reason", "fuzz: two claims added, the first to be cut").admit(); !ok {
		return
	}
	cite := r.lifecycleCite(seatID, claim, fmt.Sprintf("/drawn-cut-%d", n), "")
	if cite == "" {
		r.noteActErr("blue's citation of " + claim + " was refused")
		return
	}
	if applied {
		if k := r.lifecycleCompute(seatID, other, fmt.Sprintf("fuzz-drawn-method-%d.js", n), "", cite); k == "" {
			r.noteActErr("blue's computation on " + other + " applying " + cite + " was refused")
			return
		}
		r.mu.Lock()
		r.drawnAppliedCuts++
		r.mu.Unlock()
	}
	// A LENS'S MARKER MAY LAND ON THE SENTENCE MEANWHILE (seats sit concurrently), and the cut takes it
	// too: the drive asks only that the citation left with its sentence.
	removed, why := r.lifecycleCut(seatID, claim, "")
	switch {
	case why != "":
		r.noteActErr(why)
	case !slices.Contains(removed, cite):
		r.noteActErr(fmt.Sprintf("blue's pure cut of %s recorded removed_anchors %v, which do not hold %s", claim, removed, cite))
	}
}

// lastComputationOn is the computation last placed on claim, read off the record, or "".
func lastComputationOn(run record.Run, claim string) string {
	b, err := record.FamilyOf(run)
	if err != nil {
		return ""
	}
	for i := len(b.Events) - 1; i >= 0; i-- {
		if c, ok := recordpb.BodyAs[*recordpb.Computation](b.Events[i]); ok && c.GetLocation() == claim {
			return c.GetComputationId()
		}
	}
	return ""
}

// mintBareClaim is the sentence mintBareSeed's run adds for an anchor of kind, for a lens to prescribe
// away: one sentence per kind (anchor.Kinds), each carrying that kind's anchor alone.
func mintBareClaim(kind string) string { return "Whether the " + kind + " anchor's claim stands" }

// citeForBareMint is blue's half of mintBareSeed's forced run: blue-respond's first sitting adds a
// sentence per anchor kind and places blue's own kinds on theirs, a citation and a computation; the
// lens's half places the gap (mintBaringCitation). It draws nothing from the run's RNG.
func (r *runner) citeForBareMint(seatID string) {
	r.mu.Lock()
	due := r.forceMintBare && !r.mintBareCited && seatID == "blue-respond"
	if due {
		r.mintBareCited = true
	}
	r.mu.Unlock()
	if !due {
		return
	}
	const open = "Whether the trend outlasts the sample"
	var claims []string
	for _, kind := range anchor.Kinds() {
		claims = append(claims, mintBareClaim(kind))
	}
	if _, ok := r.do("edit", seatID).set("--quote", open).set("--new", open+". "+strings.Join(claims, ". ")).
		set("--reason", "fuzz: claims added to carry an anchor each").admit(); !ok {
		return
	}
	r.do("cite", seatID).set("--quote", mintBareClaim("citation")).set("--url", sourceURL("/blue-shared")).
		set("--title", sourceTitle).set("--source-span", sourceBody("/blue-shared")).admit()
	if dir, argv, err := r.writeBundle("fuzz-bare-mint.js", "console.log('fuzz: the computation a fix would leave bare');"); err == nil {
		r.do("compute", seatID).set("--quote", mintBareClaim("computation")).set("--dir", dir).
			set("--reason", "fuzz: the computation a fix would leave bare").runs(argv).admit()
	}
}

// mintBaringCitation is the lens's half of mintBareSeed's forced run, over every anchor kind: a lens
// sitting after blue's half places the kind a lens places (a gap of a class the
// prescription does not mint), then on each kind's sentence prescribes that anchor's token alone as the
// sentence's replacement. Blue's accept would leave the token on no words, so the mint must refuse it
// naming the token, with no mint of the lens's recorded (mintBareKinds, one per kind). A mint refused for anything
// else leaves the kind to the next lens sitting. It draws nothing from the run's RNG.
func (r *runner) mintBaringCitation(seatID string) {
	r.mu.Lock()
	due := r.forceMintBare && r.mintBareCited && !r.mintBareDriving && len(r.mintBareKinds) < len(anchor.Kinds()) && r.mintBareAdmittedErr == ""
	if due {
		r.mintBareDriving = true
	}
	r.mu.Unlock()
	if !due {
		return
	}
	defer func() {
		r.mu.Lock()
		r.mintBareDriving = false
		r.mu.Unlock()
	}()
	for _, kind := range anchor.Kinds() {
		r.mu.Lock()
		done := r.mintBareKinds[kind]
		r.mu.Unlock()
		if !done {
			r.mintBaringKind(seatID, kind)
		}
	}
}

// editsRecorded is how many edits of seatID the record holds that write newText.
func (r *runner) editsRecorded(seatID, newText string) int {
	b, ok := r.board()
	if !ok {
		return 0
	}
	n := 0
	for _, e := range b.Events {
		if ed, isE := recordpb.BodyAs[*recordpb.BlueEdit](e); isE && e.GetSeatId() == seatID && ed.GetNew() == newText {
			n++
		}
	}
	return n
}

// mintBareAnchor is the anchor of kind standing at the end of its mintBareClaim sentence, or "".
func mintBareAnchor(md, kind string) string {
	for _, id := range anchor.IDs(abuttingRun(md, mintBareClaim(kind))) {
		if anchor.Kind(id) == kind {
			return id
		}
	}
	return ""
}

// mintsRecordedBy is how many mints the record holds from seatID: the count a refused mint of that
// seat's leaves as it stood, whatever the other seats record meanwhile.
func (r *runner) mintsRecordedBy(seatID string) (int, error) {
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range b.Events {
		if e.GetSeatId() == seatID && e.GetType() == recordpb.EventType_EVENT_TYPE_MINT {
			n++
		}
	}
	return n, nil
}

// mintBaringKind is mintBaringCitation's drive of one kind: the lens places a gap where
// the sentence holds none, then prescribes the kind's token alone.
func (r *runner) mintBaringKind(seatID, kind string) {
	claim := mintBareClaim(kind)
	md, err := record.RenderRun(r.run())
	if err != nil {
		r.noteActErr("the report could not be rendered for mintBareSeed's mint: " + err.Error())
		return
	}
	id := mintBareAnchor(md, kind)
	if id == "" {
		switch kind {
		case "gap":
			// THE LENS KEEPS ITS GAP AS ITS OWN (noteMint), and closes it once its prescription is refused.
			if g, why := r.lifecycleMint(seatID, "document", claim, "", "low", "--class", mintPoolClasses[1]); g == "" {
				r.mu.Lock()
				if r.mintBareOther == "" {
					r.mintBareOther = seatID + " (gap): " + why
				}
				r.mu.Unlock()
				return
			}
		default:
			return // blue's half has not placed it
		}
		if md, err = record.RenderRun(r.run()); err != nil {
			r.noteActErr("the report could not be rendered for mintBareSeed's mint: " + err.Error())
			return
		}
		if id = mintBareAnchor(md, kind); id == "" {
			return
		}
	}
	// WHETHER THE MINT WAS RECORDED IS READ OFF THIS LENS'S OWN MINTS, counted on the record before and
	// after it (mintsRecordedBy), never off the rendered report. The lenses of an epoch sit at once, so
	// a sibling's mint, edit or close lands between any two reads of the report and changes it, and
	// the report as a whole says nothing of whose act that was. A sitting is one seat's, so nothing but
	// this mint adds to the count while the drive holds it.
	minted, err := r.mintsRecordedBy(seatID)
	if err != nil {
		r.noteActErr("the record could not be read for mintBareSeed's mint: " + err.Error())
		return
	}
	if r.betweenBareMintReadAndAct != nil {
		r.betweenBareMintReadAndAct(kind)
	}
	out, err := r.do("mint", seatID).set("--quote", claim).set("--new", anchor.Token(id)+".").
		set("--class", mintPoolClasses[0]).set("--problem", "fuzz problem").set("--check-kind", "document").
		set("--check", "acc").set("--fix", dirApply).set("--severity", "low").set("--likelihood", "low").
		set("--impact", "low").set("--reason", "fuzz: a prescription that would leave the "+kind+" anchor bare").result()
	mintedAfter, rerr := r.mintsRecordedBy(seatID)
	if rerr != nil {
		r.noteActErr("the record could not be read after mintBareSeed's mint: " + rerr.Error())
		return
	}
	refused := false
	r.mu.Lock()
	switch {
	case err == nil || mintedAfter != minted:
		r.mintBareAdmittedErr = seatID + " minted a prescription leaving " + kind + " anchor " + id + " bare: " + firstLine(out)
	case strings.Contains(out, "--new would leave anchor") && strings.Contains(out, anchor.Token(id)) && strings.Contains(out, "standing bare"):
		refused = true
		r.mintBareRefused++
		if r.mintBareKinds == nil {
			r.mintBareKinds = map[string]bool{}
		}
		r.mintBareKinds[kind] = true
	case r.mintBareOther == "":
		r.mintBareOther = seatID + " (" + kind + "): " + firstLine(out)
	}
	r.mu.Unlock()
	// THE LENS CLOSES THE GAP IT PLACED once its prescription is refused. A close another seat's
	// concurrent change refuses leaves the gap the lens's own (noteMint), for its later sittings.
	if refused && kind == "gap" {
		_, closed := r.lifecycleClose(seatID, id)
		noteEither([]string{"close"}, "the bare-prescription seed's gap, closed in its minting sitting", closed)
	}
}

// anchorRef is a citation or computation the record holds unchecked: its anchor, and a computation's script sha
// ("" for a citation).
type anchorRef struct{ Anchor, Sha string }

// unchecked is every citation and computation the record holds unchecked — nobody checked it, or an edit
// changed its sentence since — off `show evidence`'s `unchecked` rows.
func (r *runner) unchecked() []anchorRef {
	b, ok := r.board()
	if !ok {
		return nil
	}
	ev := record.EvidenceJSONOf(b.Events, b.At, "", nil)
	sha := map[string]string{}
	for _, p := range ev.Computations {
		sha[p.Anchor] = p.Sha256
	}
	var out []anchorRef
	for _, it := range ev.Unchecked {
		out = append(out, anchorRef{Anchor: it.Anchor, Sha: sha[it.Anchor]})
	}
	return out
}

// readiedForReopened reports whether plan holds a reopened blocker, and whether it readies the
// owner of every one it holds. Read off the plan's own fields.
func readiedForReopened(plan map[string]any) (held, readied bool) {
	party := map[any]bool{}
	parties, _ := plan["parties"].([]any)
	for _, p := range parties {
		m, _ := p.(map[string]any)
		party[m["seat_id"]] = true
	}
	readied = true
	blockers, _ := plan["blockers"].([]any)
	for _, b := range blockers {
		m, _ := b.(map[string]any)
		if record.BlockerKind(fmt.Sprint(m["kind"])) == record.BlockerUnchecked {
			held = true
			readied = readied && party[m["owner"]]
		}
	}
	return held, held && readied
}

// tallyUnsound counts the plan's failed-check blockers and whether it readied their lens or blue for
// each (record dispatch Source 4): blue is readied for every one, unless the plan says blue has sat
// since its cause, the plan is at the epoch limit, which dispatches nobody, or the plan holds blue out
// of the last epoch that dispatches a lens (holdsBlueOut). Called with r.mu held.
func (r *runner) tallyUnsound(plan map[string]any, party map[any]bool) {
	whys, _ := plan["why"].([]any)
	satSince := func(seat, anchor string) bool {
		for _, w := range whys {
			if s := fmt.Sprint(w); strings.HasPrefix(s, seat+" has sat since") && strings.Contains(s, " "+anchor+"'s check failed") {
				return true
			}
		}
		return false
	}
	limit, _ := plan["epoch_limit_reached"].(bool)
	blueOut := holdsBlueOut(plan)
	held, readied := false, true
	bs, _ := plan["blockers"].([]any)
	for _, b := range bs {
		m, _ := b.(map[string]any)
		if record.BlockerKind(fmt.Sprint(m["kind"])) != record.BlockerFailedCheck {
			continue
		}
		held = true
		owner, anchor := fmt.Sprint(m["owner"]), fmt.Sprint(m["subject"])
		ok := party[owner] || party["blue-respond"]
		readied = readied && ok
		if !ok && !limit && !blueOut && !satSince("blue-respond", anchor) && r.unsoundReadyErr == "" {
			r.unsoundReadyErr = fmt.Sprintf("a plan holds %s on a failed check by %s and readies neither it nor blue, with no reason saying either sat since: why %v", anchor, owner, whys)
		}
	}
	if held {
		r.unsoundPlans++
		if readied {
			r.unsoundReadied++
		}
	}
}

// judgement is a lens's verdict on a computation's sentence: drawn, except in a run forced to a verdict,
// whose drive is its verdict — a standing unsound holds the PASS (record.BlockerFailedCheck) and
// readies its judge and blue, which no forced run's march to its verdict accounts for — and in
// owedComputationSeed's run, whose computation owner mints nothing (mintsFresh): an unsound judgement obliges
// the judge's gap, which is a fresh mint.
func (r *runner) judgement() string {
	if r.forceVerified || r.forceUnverified || r.forceOwedComputation {
		return "sound"
	}
	return pick(r.rng, []string{"sound", "unsound"})
}

// answerFailed is the half of a failed check that is the lens's whose check failed: for every computation
// it judged unsound, and every citation whose source its check could not read, that no gap of its
// carries, it mints its gap about the anchor — and, on a coin, checks again an anchor whose gap it minted in an earlier sitting: a computation's
// judgement, which is what clears the blocker where blue has not retired or reopened it, or a
// citation read unreachable again. A drawn `unsound`, or the `unreachable`, while that gap is open,
// is driven to the record's refusal and tallied.
//
// THE GAPS ARE MINTED AFTER THE RE-JUDGEMENTS, from the blockers as they then stand: a computation judged
// unsound again in this sitting is owed a gap from this sitting on (the earlier one carried the
// earlier judgement), and the drive's last act on it is the one its envelope is checked against. The
// lens drive calls this again after its last judging act for the same reason.
func (r *runner) answerFailed(seatID string) {
	bs, err := record.PassBlockers(r.run())
	if err != nil {
		r.noteActErr("the blockers could not be read to say which unsound judgements " + seatID + " owes a gap: " + err.Error())
		return
	}
	open := map[string]bool{}
	for _, g := range r.openGaps() {
		open[g] = true
	}
	for _, b := range bs {
		// THE LIMIT SEED'S ANCHORS ARE JUDGED ONCE AND LEFT (limitArmAnchor): a drawn re-judgement of its
		// unsound computation `sound` ended seed 7's run on no unsound computation for the screen to fail.
		if r.limitArmAnchor(b.Subject) {
			continue
		}
		if b.Kind == record.BlockerFailedCheck && b.CheckState() == record.CheckUnread && b.Owner == seatID && carriedOpen(b, open) &&
			r.coin(50) && r.firstThisSitting(seatID, b.Subject) {
			// A READING THAT READS NOTHING AGAIN, while a gap carrying the first is open, is refused.
			r.do("verify", seatID).set("--anchor", b.Subject).set("--as", "unreachable").set("--confidence", pick(r.rng, verifyConfidence)).
				set("--reason", "fuzz: the source is still unreadable").refuse(feov.Conflict)
			r.mu.Lock()
			r.unreadRepeats++
			r.mu.Unlock()
			continue
		}
		if b.Kind == record.BlockerFailedCheck && b.CheckState() == record.CheckUnsound && b.Owner == seatID && b.AnsweredBy() != "" &&
			r.coin(50) && r.firstThisSitting(seatID, b.Subject) {
			as := r.judgement()
			a := r.do("reproduce", seatID).set("--anchor", b.Subject).set("--as", as).
				set("--reason", "fuzz: judged the sentence its gap carried again")
			// AN UNSOUND JUDGEMENT OF THE SAME SENTENCE, WHILE A GAP CARRYING IT IS OPEN, IS REFUSED: the
			// gap already carries it, and no second gap is owed.
			if as == "unsound" && carriedOpen(b, open) {
				a.refuse(feov.Conflict)
				r.mu.Lock()
				r.unsoundRepeats++
				r.mu.Unlock()
				continue
			}
			a.admit()
		}
	}
	if bs, err = record.PassBlockers(r.run()); err != nil {
		r.noteActErr("the blockers could not be read to say which unsound judgements " + seatID + " owes a gap: " + err.Error())
		return
	}
	for _, b := range bs {
		if b.Kind != record.BlockerFailedCheck || b.Owner != seatID || b.AnsweredBy() != "" {
			continue
		}
		// ONLY AN UNREAD OR AN UNSOUND CHECK IS OWED ITS GAP: a reading that finds against is its lens's
		// debt, cleared by the mint on it or a re-read (answerReadingDebt), and is on no failed check.
		switch b.CheckState() {
		case record.CheckUnread, record.CheckUnsound:
		default:
			r.noteActErr(fmt.Sprintf("failed check of %s stands in state %q, which the owed-gap drive does not know", b.Subject, b.CheckState()))
			continue
		}
		citation := b.CheckState() == record.CheckUnread
		// ONE TIME IN TEN, THE LENS TRIES TO END WITH ITS GAP UNMINTED, and the record refuses its
		// envelope naming the failed check.
		if r.coin(10) {
			if citation {
				r.envelopeRefusedEarly(seatID, "check of citation "+b.Subject)
			} else {
				r.envelopeRefusedEarly(seatID, "judged the sentence computation "+b.Subject+" backs unsound")
			}
		}
		problem, check := "fuzz: the script behind "+b.Subject+" does not establish the sentence it backs", "the sentence says what the script shows"
		if citation {
			problem, check = "fuzz: no lens could read the source "+b.Subject+" cites, and the report still cites it", "the citation is retired or cites a source a lens can read"
		}
		args := []string{"--json", "mint", "--seat-id", seatID,
			"--problem", problem,
			"--check-kind", "document", "--check", check, "--fix", pick(r.rng, []string{dirApply, dirCounter}),
			"--severity", r.severityGrade(), "--likelihood", r.g(), "--impact", r.g(), "--class", pick(r.rng, mintPoolClasses),
			"--about-kind", "anchor", "--about", b.Subject, "--reason", "fuzz: carrying a failed check to blue"}
		overOpen := r.ownOpenGapAbout(seatID, b.Subject)
		out, err := r.exec(args...)
		if err != nil {
			continue
		}
		var env struct {
			Result struct {
				GapID string `json:"gap_id"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) != nil || env.Result.GapID == "" {
			r.noteActErr("an admitted mint's --json result names no gap_id: " + firstLine(out))
			continue
		}
		// THE MINTER IS RECORDED, so the drive's closes and regrades of the gap go to its originator;
		// the lens's stock of fresh defects is not spent — this gap carries a judgement, not a find.
		r.mu.Lock()
		if r.minter == nil {
			r.minter = map[string]string{}
			r.lensMints = map[string]int{}
		}
		r.minter[env.Result.GapID] = seatID
		if citation {
			r.unreadAnswers++
		} else {
			r.unsoundAnswers++
		}
		if overOpen {
			r.unsoundOverOpen++
		}
		driven := r.unsoundClosesRefused > 0
		if citation {
			driven = r.unreadClosesRefused > 0
		}
		r.mu.Unlock()
		// THE GAP IT HAS JUST MINTED DOES NOT CLOSE WHILE THE CHECK IT CARRIES STANDS, driven once a run
		// for each kind of failed check, at the one moment the check is sure to stand: the mint that
		// answers it. Left to closeGap, the close comes only after blue has sat on the gap — and blue's
		// sitting retires the citation or rewrites the sentence first (fixFailed), so the refusal was
		// reached zero times in a sweep of 40.
		if !driven {
			r.refuseStandingClose(seatID, env.Result.GapID, pick(r.rng, []string{"repaired", "not_a_defect", "defect_accepted", "defect_owed_elsewhere"}), b)
		}
	}
}

// ownOpenGapAbout reports whether the board holds an open gap seatID minted about computation anchor
// since the sentence last changed (an edit reopening the anchor) and since seatID last judged it
// sound: a gap carrying an unsound judgement of the sentence as it stands. A gap about the sentence
// before an edit, or before the judge's own sound, carried a judgement since answered.
func (r *runner) ownOpenGapAbout(seatID, anchor string) bool {
	fam, err := record.FamilyOf(r.runHandle)
	if err != nil {
		return false
	}
	open := map[string]bool{}
	for _, g := range r.openGaps() {
		open[g] = true
	}
	ids := fam.At.IDs(fam.Events)
	var since int64
	minted := map[string]int64{}
	for i, e := range fam.Events {
		body, _ := recordpb.Body(e)
		switch b := body.(type) {
		case *recordpb.BlueEdit:
			if slices.Contains(b.GetReopened(), anchor) {
				since = ids[i]
			}
		case *recordpb.Reproduce:
			if e.GetSeatId() == seatID && b.GetComputationId() == anchor && b.GetSoundness() == recordpb.Soundness_SOUNDNESS_SOUND {
				since = ids[i]
			}
		case *recordpb.Mint:
			if e.GetSeatId() == seatID && b.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_ANCHOR && b.GetAboutRef() == anchor {
				minted[b.GetGapId()] = ids[i]
			}
		}
	}
	for g, at := range minted {
		if open[g] && at > since {
			return true
		}
	}
	return false
}

// keptByDebt reads one reason of a plan's lens fold: a lens readied with retiresAfter or more barren
// sittings because it owes, and what it owes. The reason's wording is the fold's
// (record.lensStates); a fold that stops saying it leaves owedKept at zero, which the sweep gates.
var keptByDebt = regexp.MustCompile(`^red-lens-[a-z-]+: (?:its latest complete delivery of report text was cut at its pin \d+|no sitting it sat through holds a complete delivery of report text), behind head \d+ — audits the report \((\d+) sitting\(s\) in a row with no fresh material mint, close, reading, computation check or inquiry check; it does not retire while it owes (.*)\)$`)

// barrenSittings reads a plan's lens fold line for the sittings in a row with no productive act, in the
// fold's words (record.lensStates), as keptByDebt does; TestKeptByDebtReadsThePlansLine holds both to the
// line a plan prints.
var barrenSittings = regexp.MustCompile(`^red-lens-[a-z-]+: .* \((\d+) sitting\(s\) in a row with no fresh material mint, close, reading, computation check or inquiry check;`)

// retiresAfterSittings is the fold's barren limit (record's retiresAfter): a lens that many sittings in a
// row barren, owing nothing, is retired.
const retiresAfterSittings = 3

// ownerAtBarrenLimit is whether line, the computation owner's line of a plan, reads it retired or at its
// barren limit: retired, or retiresAfterSittings or more sittings in a row with no productive act.
// TestKeptByDebtReadsThePlansLine holds it to the lines a plan prints for both.
func ownerAtBarrenLimit(line string) bool {
	if strings.HasPrefix(line, computationOwner+": retired (pin ") {
		return true
	}
	g := barrenSittings.FindStringSubmatch(line)
	if g == nil {
		return false
	}
	k, _ := strconv.Atoi(g[1])
	return k >= retiresAfterSittings
}

// ownerAtBarrenLimitNow is ownerAtBarrenLimit of the owner's line of the latest plan.
func (r *runner) ownerAtBarrenLimitNow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ownerWhys) > 0 && ownerAtBarrenLimit(r.ownerWhys[len(r.ownerWhys)-1])
}

// tallyOwed counts what this chair sitting's plan readies its lenses for: the owner of each
// reopened blocker, by owner for a reopened computation, and each lens kept from retiring by a debt. A
// reopened computation's owner is the run's computation owner (anchorOwnerOf), or the run fails.
func (r *runner) tallyOwed(plan map[string]any) {
	held, readied := readiedForReopened(plan)
	computations := map[string]bool{}
	if b, ok := r.board(); ok {
		for _, p := range record.EvidenceJSONOf(b.Events, b.At, "", nil).Computations {
			computations[p.Anchor] = true
		}
	}
	party := map[any]bool{}
	parties, _ := plan["parties"].([]any)
	for _, p := range parties {
		m, _ := p.(map[string]any)
		party[m["seat_id"]] = true
	}
	// THE BENCH WAITS: a closing owed on a gap, and no bench convened on it this plan.
	benched := map[string]bool{}
	for _, p := range parties {
		m, _ := p.(map[string]any)
		if m["seat_id"] == "judge" {
			gs, _ := m["gap_ids"].([]any)
			for _, g := range gs {
				benched[fmt.Sprint(g)] = true
			}
		}
	}
	waits := 0
	if bs, _ := plan["blockers"].([]any); len(bs) > 0 {
		for _, b := range bs {
			m, _ := b.(map[string]any)
			if record.BlockerKind(fmt.Sprint(m["kind"])) == record.BlockerClosingOwed && !benched[fmt.Sprint(m["subject"])] {
				waits = 1
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closingWaits += waits
	r.tallyUnsound(plan, party)
	if held {
		r.reopenedPlans++
		if readied {
			r.reopenedReadied++
		}
	}
	blockers, _ := plan["blockers"].([]any)
	for _, b := range blockers {
		m, _ := b.(map[string]any)
		if record.BlockerKind(fmt.Sprint(m["kind"])) != record.BlockerUnchecked || !computations[fmt.Sprint(m["subject"])] {
			continue
		}
		owner := fmt.Sprint(m["owner"])
		if owner != computationOwner && r.reopenedOwnerErr == "" {
			r.reopenedOwnerErr = fmt.Sprintf("unchecked computation %v is owned by %s, and the computations are %s's", m["subject"], owner, computationOwner)
		}
		if party[owner] {
			if r.computationReopenedReadied == nil {
				r.computationReopenedReadied = map[string]int{}
			}
			r.computationReopenedReadied[owner]++
		}
	}
	whys, _ := plan["why"].([]any)
	if r.forceOwedComputation {
		line := computationOwner + ": not in the plan's why"
		for _, w := range whys {
			if s := fmt.Sprint(w); strings.HasPrefix(s, computationOwner+": ") {
				line = s
			}
		}
		r.ownerWhys = append(r.ownerWhys, line)
	}
	for _, w := range whys {
		g := keptByDebt.FindStringSubmatch(fmt.Sprint(w))
		if g == nil {
			continue
		}
		if n, _ := strconv.Atoi(g[1]); n >= 3 {
			r.owedKept++
			if owesAComputation(g[2], computations) {
				r.computationOwedKept++
			}
			if r.owedKeptBy == nil {
				r.owedKeptBy = map[string]int{}
			}
			for k := range owedKinds(g[2]) {
				r.owedKeptBy[k]++
			}
		}
	}
}

// owesAComputation is whether a fold's "it owes" clause holds an unchecked item whose subject the
// record holds as a computation — the id read against the record's computations, never by the shape
// of its prefix, which the id kind's letter changed under once.
func owesAComputation(clause string, computations map[string]bool) bool {
	for _, item := range strings.Split(clause, ", ") {
		if id, ok := strings.CutPrefix(item, string(record.BlockerUnchecked)+" "); ok && computations[strings.TrimSpace(id)] {
			return true
		}
	}
	return false
}

// owedAreaChange and owedReReady are owedKinds' names for the two debts a report change makes: one in the
// lens's own area, and one the chair's spot-check bore re_ready (record.areaDebtsOf).
const (
	owedAreaChange = "a change in its area"
	owedReReady    = "the chair's re_ready"
)

// owedKinds is the kinds of debt a fold's "it owes" clause names, each once: the fold names each item
// by its kind's words (record.lensOwesOf). An item no kind matches is "unnamed", so a reworded debt
// shows up in the tally rather than vanishing from it. A blocker the lens owns is named by its kind
// and subject (record.owedBlocker), so its rows are every kind of the blocker table
// (record.BlockerKinds): a new kind is named without a row here.
func owedKinds(clause string) map[string]bool {
	words := []struct{ word, kind string }{
		{"blue's answer to ", "blue's answer"},
		{"the bench's remand of ", "remand"},
		{" change(s) in its own area since its pin", owedAreaChange},
		{" change(s) since its pin that the chair's spot-check bore re_ready", owedReReady},
	}
	out := map[string]bool{}
	for _, item := range strings.Split(clause, ", ") {
		kind := "unnamed"
		for _, k := range words {
			if strings.Contains(item, k.word) {
				kind = k.kind
				break
			}
		}
		for _, k := range record.BlockerKinds() {
			if kind == "unnamed" && strings.HasPrefix(item, string(k)+" ") {
				kind = string(k)
			}
		}
		out[kind] = true
	}
	return out
}

// anchorPrefix is the id prefix of each anchor kind a work list offers for its first check.
var anchorPrefix = map[string]string{"computation": "K-", "citation": "C-"}

// anchorItemsOn is the anchors of one kind ("computation" or "citation") seatID's work list offers for
// their first check ("computation K-…", "citation C-…"). A reopened anchor is not among them: it is its
// owner's reopened blocker (anchorOwnerOf).
func anchorItemsOn(run record.Run, seatID, kind string) ([]string, error) {
	w, err := record.WorkOfSeat(run, "lens", seatID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, it := range w.Sitting.Open {
		what, offered := strings.CutPrefix(it.What, kind+" ")
		if !offered || !strings.HasPrefix(what, anchorPrefix[kind]) {
			continue
		}
		if i := strings.IndexAny(what, "' "); i > 0 {
			out = append(out, what[:i])
		}
	}
	return out, nil
}

// ownerOf is the lens that owns this kind of anchor.
func (r *runner) ownerOf(kind string) string {
	if kind == "computation" {
		return computationOwner
	}
	return citationOwner
}

// checkAnchorOffers records, once, a lens sitting whose work list offers a citation or computation it does
// not own, and counts each owner sitting offered one for its first check.
//
// THE OWNER'S OFFER IS COUNTED AT ITS SITTING, NOT ONLY AT THE RUN'S END. An unchecked anchor's item
// blocks its owner's envelope, so the owner checks every one it is offered before its sitting ends,
// and a run ends with one offered only when the run stops inside that sitting: read at the end alone,
// the routing would almost never be exercised.
func (r *runner) checkAnchorOffers(seatID string) {
	for _, kind := range []string{"computation", "citation"} {
		owner := r.ownerOf(kind)
		got, err := anchorItemsOn(r.run(), seatID, kind)
		if err != nil || len(got) == 0 {
			continue
		}
		if seatID == owner {
			r.mu.Lock()
			if r.offeredToOwner == nil {
				r.offeredToOwner = map[string]int{}
			}
			r.offeredToOwner[kind]++
			r.mu.Unlock()
			continue
		}
		r.mu.Lock()
		if r.anchorOfferErr == "" {
			r.anchorOfferErr = fmt.Sprintf("anchor owner: %s's work list offers %s %q, and they are %q's", seatID, kind, got, owner)
		}
		r.mu.Unlock()
	}
}

// anchorOffersAgree is "" when, at the run's end, the record's own answer and the work lists agree:
// each kind's owner's list offers for a first check exactly the anchors of that kind the record holds
// unchecked with no edit since they were placed (`show evidence`'s `unchecked` rows with edit 0), and
// every other cast lens's list offers none; and every citation on a failed check is on blue's list,
// with the remedy it owes. Otherwise what disagreed. computations and citations are how many the owners
// were offered.
func (r *runner) anchorOffersAgree(run record.Run) (msg string, computations, citations int) {
	fam, err := record.FamilyOf(run)
	if err != nil {
		return "anchor owner: the record does not read: " + err.Error(), 0, 0
	}
	ev := record.EvidenceJSONOf(fam.Events, fam.At, "", nil)
	isComputation := map[string]bool{}
	for _, p := range ev.Computations {
		isComputation[p.Anchor] = true
	}
	want := map[string][]string{}
	for _, u := range ev.Unchecked {
		if u.Edit != 0 {
			continue
		}
		kind := "citation"
		if isComputation[u.Anchor] {
			kind = "computation"
		}
		want[kind] = append(want[kind], u.Anchor)
	}
	cast, err := record.CastOf(run)
	if err != nil {
		return "anchor owner: the cast does not read: " + err.Error(), 0, 0
	}
	for _, kind := range []string{"computation", "citation"} {
		owner := r.ownerOf(kind)
		for _, seat := range cast {
			if !strings.HasPrefix(seat, "red-lens-") {
				continue
			}
			got, err := anchorItemsOn(run, seat, kind)
			if err != nil {
				return "anchor owner: " + seat + "'s work list does not read: " + err.Error(), 0, 0
			}
			if seat != owner {
				if len(got) > 0 {
					return fmt.Sprintf("anchor owner: %s's work list offers %s %q at the run's end, and they are %q's", seat, kind, got, owner), 0, 0
				}
				continue
			}
			if !slices.Equal(got, want[kind]) {
				return fmt.Sprintf("anchor owner: %s's work list offers %s %q at the run's end; the record holds %q unchecked since it was placed", seat, kind, got, want[kind]), 0, 0
			}
		}
	}
	bs, err := record.PassBlockers(run)
	if err != nil {
		return "anchor owner: the blockers do not read: " + err.Error(), 0, 0
	}
	blue, err := record.WorkOfSeat(run, "blue", "blue-respond")
	if err != nil {
		return "anchor owner: blue's work list does not read: " + err.Error(), 0, 0
	}
	for _, b := range bs {
		if b.Kind != record.BlockerFailedCheck {
			continue
		}
		// BLUE'S ITEM NAMES THE REMEDY OF THE CHECK'S STATE: retire an unread citation; edit the sentence,
		// or retire or replace a citation a reading finds against.
		var names func(record.Item) bool
		switch b.CheckState() {
		case record.CheckUnsound:
			continue
		case record.CheckUnread:
			names = func(it record.Item) bool {
				return strings.Contains(it.What, "check of citation "+b.Subject+" ") && strings.Contains(it.What, "Retire the citation")
			}
		default:
			return fmt.Sprintf("anchor owner: citation %s stands on a failed check in state %q, which the oracle does not know", b.Subject, b.CheckState()), 0, 0
		}
		if !slices.ContainsFunc(blue.Sitting.Open, names) {
			return fmt.Sprintf("anchor owner: citation %s is on a %s failed check at the run's end and blue's work list does not name its remedy", b.Subject, b.CheckState()), 0, 0
		}
	}
	return "", len(want["computation"]), len(want["citation"])
}

// mint records a gap as LENS seatID and returns the tool-assigned id. The first mint of a
// run introduces the class; the rest reuse it. seatID is the lens that is sitting: the chair
// has no mint verb (roundless §III.B.3), and the record remembers the minter — the gap's minter where it succeeds
// no other lens's gap — as the one seat that may later close or regrade it, which is why every landed mint is noted on r.minter.
func (r *runner) mint(seatID string) string { return r.mintWith(seatID, "") }

// mintWith mints as mint does, under the gap class class where it is set and the drawn class where
// it is "".
func (r *runner) mintWith(seatID, class string) string {
	// #277: the KIND is randomised, not pinned. Pinning it to `document` would leave the
	// computation branch — a gap that CANNOT be closed without a computation answering it — driven by
	// nothing, which is the dead-drive class #276 measured (183/183 refusals on a verb that did
	// not exist, behind a green sweep). Both the refusal and the satisfied path run across a
	// sweep, because the compute drive below answers a computation gap when one is open.
	// THE SCENARIO IS DRAWN HERE, ONCE, and travels in required_fix.
	//
	// The fake used to decide everything downstream by coin flip, and nothing read
	// acceptance_check or required_fix — `grep -c` returned 0 — so the one question that
	// matters, DID THE RESPONSE SATISFY WHAT WAS ASKED, was never posed, because nothing knew
	// what had been asked. A directive fixes that without modelling a seat's judgement: red
	// draws the outcome at mint and every later seat READS IT BACK FROM THE BOARD. We model
	// COMMAND CHAINS, not minds — the seat boundary is only where the JS happens to cut. And
	// because the outcome is chosen rather than emergent, it is ASSERTABLE.
	directive := directives[r.rng.Intn(len(directives))]
	// A FORCED-UNVERIFIED RUN MINTS ONLY CONTESTED GAPS: each stays open whatever blue would do, so
	// nothing but blue's failed sittings (blueFails) ends the run, and no PASS lands before them.
	if r.forceUnverified {
		directive = dirDisputeLost
	}
	// The estoppel run mints only gaps blue will APPLY, because applied_verbatim is the only
	// state the guard keys on and dirApply is the only branch that sets it.
	if r.forceEstoppel {
		directive = dirApply
	}
	// The verified run mints only gaps blue repairs and the lens closes: an applied or a countered
	// edit is movement, so neither reaches impasse before the lens's closing sitting.
	if r.forceVerified {
		directive = pick(r.rng, []string{dirApply, dirCounter})
	}
	// OWEDCOMPUTATIONSEED'S RUN MINTS NO GAP A COMPUTATION SETTLES (computesOwed): blue's answer to one is a
	// computation its owner reproduces. The draw is the run's RNG all the same, so the run's other
	// draws stay where they were.
	kind := checkKinds[r.rng.Intn(len(checkKinds))]
	if r.forceOwedComputation {
		if directive == dirCompute || directive == dirComputeDrifts {
			directive = dirApply
		}
		if kind == "computation" {
			kind = "document"
		}
	}
	if directive == dirCompute || directive == dirComputeDrifts {
		// The demand and the answer must agree: a gap settled by computing is minted as a
		// COMPUTATION check, so the tool's own close guard is in force alongside the scenario.
		kind = "computation"
	}
	args := []string{"--json", "mint", "--seat-id", seatID, "--problem", "fuzz problem", "--check-kind", kind,
		"--check", "acc", "--fix", directive, "--severity", r.severityGrade(), "--likelihood", r.g(), "--impact", r.g(),
		// --quote is the anchor ESTOPPEL keys on and the sweep never passed it; --key is
		// mint's crash-retry idempotency
		// handle; --reason is the prose channel. Four fields on the most consequential verb in
		// the tool, none of them ever exercised by a run.
		// A QUOTE FROM THE SEEDED REPORT, not a composed label. Since 0.63.0 a mint's --location
		// is matched against blue/report.md — the rule every quote is held to — so `"§ fuzz — " + directive[:12]` is refused. The sweep went to ZERO gaps the
		// moment the check landed, and every gap-dependent verb (close, regrade, opinion,
		// closing, reproduce) followed it to zero. The coverage gate caught that;
		// the mint refusal alone would have looked like a quieter run.
		//
		// It quotes the ANCHOR sentence, not the cost sentence: the blue-edit drive swaps the
		// cost sentence between two phrasings, so a mint quoting it fails once an edit has run —
		// which is correct behaviour (red must quote text that is actually there) and useless as
		// a fixture. The anchor sentence is stable, and the invisible anchor layer spliced into
		// it is ignored by the match.
		"--reason", "fuzz: the argument for raising this"}
	// ONE SUBJECT: --quote OR --about, and `lens mint` refuses both together. The about arm is
	// how a gap names a defect that is not report text at all, which is the anchor #742 added
	// and #787 shipped — and which no drive reached, so the whole pair read as covered because
	// the mint verb itself (then `merge mint`) ran 115 times.
	//
	// THE CONCRETE-PROPOSAL ARM BELOW APPENDS ITS OWN --quote, so the choice has to be made ONCE,
	// here, for the whole call. It was made twice: this block took the about arm on a 25% coin
	// and the proposal block then appended --quote on a 40% coin, and the mint refused the
	// pair exactly as it is supposed to — silently, because r.mint discards the error and returns
	// "". About one mint in ten never reached the board, which thins every gap-dependent drive
	// downstream of it and is invisible in a passing sweep.
	// A gap with no concrete proposal has nothing for blue to apply verbatim, so the estoppel run
	// always prescribes one.
	proposing := r.forceEstoppel || r.coin(40)
	aboutKind, aboutRef := r.aboutAnchor()
	about := aboutKind != "" && !proposing && r.coin(25)
	// THE CLASS IS A WORD OF THE CLOSED SET, and the pool is `by_grade` on purpose: an `always` or
	// `never` class in the pool would move a share of every run's gaps out of grade, and with them
	// the boards, the epochs and the terminal verdicts the sweep's other gates count on — a
	// coverage drive that displaces the sweep's other coverage is a trade (see closeGap's `moot`).
	// So each `always`/`never` class is minted ONCE per sweep, deliberately, outside the forced
	// runs, whose verdicts are their drive. ONE MINT IN TEN takes the catch-all `unclassified` (also
	// `by_grade`), and half of those first try it without --reason, which the record refuses.
	unclassified := r.coin(10) && class == ""
	driven := ""
	if !unclassified && class == "" && !r.forceUnverified && !r.forceEstoppel && !r.forceVerified {
		driven, _ = takeClassDrive()
	}
	// OUT OF SCOPE IS A CLASS OF A GAP ABOUT AN INQUIRY, and the record refuses it on any other
	// subject: its mint names a proposed inquiry and no quote, and it waits for a run that has one.
	inquiry := ""
	if driven == outOfScopeClass || class == outOfScopeClass {
		inquiry = r.someInquiry()
	}
	if driven == outOfScopeClass && inquiry == "" {
		settleClassDrive(driven, false)
		driven = ""
	}
	// COVERAGE MISSTATED IS A CLASS OF A GAP ABOUT THE QUESTION: about a part, or, one time in four,
	// about the question as a whole for a part nobody split out.
	part, whole := "", false
	if driven == coverageMisstatedClass || class == coverageMisstatedClass {
		part = r.someQuestionPart()
		whole = r.coin(25)
	}
	if driven == coverageMisstatedClass && part == "" && !whole {
		settleClassDrive(driven, false)
		driven = ""
	}
	chosen := class
	quoteMoved := false // the anchor reportQuote moved off the seeded sentence, tallied by the mint's outcome
	switch {
	case class != "":
	case unclassified:
		chosen = "unclassified"
	case driven != "":
		chosen = driven
	default:
		chosen = pick(r.rng, mintPoolClasses)
	}
	args = append(args, "--class", chosen)
	switch {
	case chosen == outOfScopeClass:
		proposing = false
		args = append(args, "--about-kind", "inquiry", "--about", inquiry)
	case chosen == coverageMisstatedClass && whole:
		proposing = false
		args = append(args, "--about-kind", "question")
	case chosen == coverageMisstatedClass:
		proposing = false
		args = append(args, "--about-kind", "question", "--about", part)
	case about:
		args = append(args, "--about-kind", aboutKind, "--about", aboutRef)
	case !proposing:
		quote, moved := r.reportQuote("A § fuzz sentence to anchor findings.")
		quoteMoved = moved
		args = append(args, "--quote", quote)
	}
	// A CHECK NO ANSWER TO THE SUBJECT CAN MEET IS REFUSED, and the gap is minted with the check the
	// subject takes. A scenario settled by computing is settled by the subject's own act there.
	if kind != "document" && !evidenceSubject(args) {
		r.unanswerableMint(args)
		setArg(args, "--check-kind", "document")
		if directive == dirCompute || directive == dirComputeDrifts {
			setArg(args, "--fix", dirApply)
		}
	}
	landed := false
	defer func() { noteMovedQuote("mint", quoteMoved, landed) }()
	if driven != "" {
		defer func() { settleClassDrive(driven, landed) }()
	}
	// --key is mint's crash-retry idempotency handle, keyed on the gap it names (contentKey) once
	// every flag is drawn: a key is one gap's name, and a repeat stating another gap is refused.
	keyed := r.coin(40)
	// optional grade flags — exercised so mint's full flag surface runs, not the minimum.
	if r.coin(50) {
		args = append(args, "--complexity", r.g())
	}
	// #267 stage 3: a CONCRETE proposed fix, which the tool validates against the live report
	// and which DERIVES fix_basis: verified. It swaps the seeded edit-target sentence, exactly
	// as blue's own edit drive does, so a legal pair exists whichever way the last edit left
	// the file — and both branches (proposal present / prose only) run across the sweep.
	if proposing {
		anchored := false
		if cur, err := record.RenderRun(r.run()); err == nil {
			fixOld, fixNew := "rising over time", "climbing sharply"
			if !strings.Contains(string(cur), fixOld) {
				fixOld, fixNew = fixNew, fixOld
			}
			if strings.Contains(string(cur), fixOld) {
				run := r.edgeRun(cur, fixOld)
				args = append(args, "--quote", fixOld+run, "--new", fixNew+run)
				anchored = true
			}
		}
		// The proposal's span was not on the page, so this mint still needs an anchor of its own.
		if !anchored {
			quote, moved := r.reportQuote("A § fuzz sentence to anchor findings.")
			quoteMoved = moved
			args = append(args, "--quote", quote)
		}
	}
	// A FORCED RUN'S GAPS ARE ITS VERDICT'S DRIVE, so its lens takes a pool class no open gap holds on
	// the subject: a mint the one-gap rule refuses is a gap the forced verdict does not get, and the
	// rule is driven by every other run.
	if (r.forceUnverified || r.forceVerified || r.forceEstoppel) && !unclassified && class == "" {
		r.freeClass(args)
	}
	if keyed {
		args = append(args, "--key", contentKey("K", args))
	}
	// A GAP NO CLASS FITS SAYS WHY. Tried without --reason, the catch-all is refused by the record's
	// own check, naming the duty; the refusal is counted only when it says so.
	if unclassified && r.coin(50) {
		var bare []string
		for k := 0; k < len(args); k++ {
			if args[k] == "--reason" {
				k++
				continue
			}
			bare = append(bare, args[k])
		}
		if out, err := r.exec(bare...); err != nil && strings.Contains(out, "a gap no class fits says why") {
			r.mu.Lock()
			r.unclassifiedRefused++
			r.mu.Unlock()
		} else if err == nil {
			r.noteApplyMiss("an unclassified mint without --reason landed")
		}
	}
	out, err := r.exec(args...)
	if err != nil {
		r.mu.Lock()
		if r.mintRefusal == nil {
			r.mintRefusal = map[string]string{}
		}
		r.mintRefusal[seatID] = firstLine(out)
		r.mu.Unlock()
	}
	if err != nil && strings.Contains(out, oneGapWords) {
		r.oneGapAnswered(seatID, out, args)
		return ""
	}
	if err != nil {
		return ""
	}
	var env struct {
		Result struct {
			GapID string `json:"gap_id"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) != nil {
		return ""
	}
	if env.Result.GapID != "" && keyed && r.coin(30) {
		r.retryKeyed(args, "--check", "acc, restated")
	}
	if env.Result.GapID != "" {
		landed = true
		r.noteMint(seatID, env.Result.GapID)
		r.checkOneGap(env.Result.GapID, args)
		if unclassified {
			r.mu.Lock()
			r.unclassifiedMinted++
			r.mu.Unlock()
		}
	}
	return env.Result.GapID
}

// collapseWS collapses runs of whitespace: the guard measures its threshold on
// whitespace-collapsed text, so a length taken any other way would pick a different sentence.
func collapseWS(s string) string { return strings.Join(strings.Fields(s), " ") }

// oneGapWords is the one-gap refusal's own sentence (record.oneGapRefusal), which tells it from the
// other conflicts a mint meets — an estoppel, say.
const oneGapWords = "Two defects of one class on one subject are one gap"

// firstEpoch is whether the chair has opened no epoch past the first: the wave of lenses that sit in
// parallel on the report before any of them has read another's gap.
func (r *runner) firstEpoch() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chairRegisters <= 1
}

// changeLogJoins is whether gap's change log (`show changes --id`, record.ChangesOf) lists the
// citation retire of anchor that answered it. A retire that landed answering the gap and is missing
// from the log is the join #1601's smoke found broken (G-3d5b2ee1), and fails the run.
func (r *runner) changeLogJoins(gap, anchor string) bool {
	sel, err := record.ChangesOf(r.runHandle, gap)
	if err != nil {
		r.noteActErr("the change log of " + gap + " could not be read after the retire of " + anchor + " answering it: " + err.Error())
		return false
	}
	for _, e := range sel.Edits {
		if e.Retired == anchor && e.Answers == gap {
			return true
		}
	}
	r.noteActErr("blue retired citation " + anchor + " answering " + gap + ", and the gap's change log lists no such retire")
	return false
}

// carriedOpen reports whether a gap that carries failed check b is open: the state in which the record
// refuses the check's seat the same failed check again. EVERY CARRIER, as the record ranges them
// (record.requireNotARepeatFailedCheck): the seat's first gap about the anchor answers the check, and
// a later one of its own about the same anchor carries it too, so a first carrier closed before the
// check landed leaves the refusal standing over the second.
func carriedOpen(b record.Blocker, open map[string]bool) bool {
	return slices.ContainsFunc(b.Carriers(), func(g string) bool { return open[g] })
}

// ownUnreadGapOpen is whether citation anchor stands on a failed check seatID's reading left — no
// reading of the work since its sentence last changed — carried by a gap seatID minted about it,
// still open (carriedOpen): the state in which a second unreadable reading of seatID's is refused.
func (r *runner) ownUnreadGapOpen(seatID, anchor string) bool {
	bs, err := record.PassBlockers(r.run())
	if err != nil {
		r.noteActErr("the blockers could not be read to say whether " + anchor + " stands unread: " + err.Error())
		return false
	}
	open := map[string]bool{}
	for _, g := range r.openGaps() {
		open[g] = true
	}
	for _, b := range bs {
		if b.Kind == record.BlockerFailedCheck && b.CheckState() == record.CheckUnread && b.Subject == anchor && b.Owner == seatID && carriedOpen(b, open) {
			return true
		}
	}
	return false
}

// openGapAboutAnchor is the open gap on the board about anchor (about_kind anchor), or "" when none
// stands: the gap a failed check's lens minted to carry it to blue.
func (r *runner) openGapAboutAnchor(anchor string) string {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		r.noteActErr("the board could not be read to find the gap about " + anchor + ": " + err.Error())
		return ""
	}
	for _, g := range bj.Open {
		if g.AboutKind == "anchor" && g.AboutRef == anchor {
			return g.ID
		}
	}
	return ""
}

// argOf is the value args give flag, or "".
func argOf(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// sameClassAndSubject is the gaps on the board, open and closed, of class on the subject a mint's
// args name, as the record's one-gap rule reads the subject: the inquiry or question part it is about; the sentence
// the board marks holding its quote, or — the cross-arm (F9) — a citation that sentence holds; the
// citation it is about, or — the other cross-arm — the sentence holding that citation's token. A mint
// about anything else names no such subject, and has none.
func (r *runner) sameClassAndSubject(class string, args []string) (open, all []record.GapJSON) {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		return nil, nil
	}
	quote, kind, ref := argOf(args, "--quote"), argOf(args, "--about-kind"), argOf(args, "--about")
	// THE CROSS-ARMS READ THE REPORT: the citations the quoted sentence holds, or the words of the
	// sentence holding the cited token. A report that does not render leaves both empty, and the
	// arm folds over the gap's own columns alone.
	var cites []string
	sentence := ""
	if quote != "" || kind == "anchor" && anchor.Kind(ref) == "citation" {
		if cur, rerr := record.RenderRun(r.run()); rerr == nil {
			if quote != "" {
				cites = citationsInSentence(cur, quote)
			} else {
				sentence = sentenceHoldingAnchor(cur, ref)
			}
		}
	}
	on := func(g record.GapJSON) bool {
		switch {
		case g.Class != class:
			return false
		case kind == "inquiry":
			return g.AboutKind == "inquiry" && g.AboutRef == ref
		case kind == "question":
			return g.AboutKind == "question" && g.AboutRef == ref
		case kind == "anchor":
			if g.AboutKind == "anchor" && g.AboutRef == ref {
				return true
			}
			return sentence != "" && g.LocationState == record.LocationMarked && plainText(g.Location) == sentence
		case quote != "":
			if g.LocationState == record.LocationMarked && strings.Contains(collapseWS(g.Location), collapseWS(anchortext.Visible(quote))) {
				return true
			}
			return g.AboutKind == "anchor" && slices.Contains(cites, g.AboutRef)
		}
		return false
	}
	for _, g := range bj.Open {
		if on(g) {
			open, all = append(open, g), append(all, g)
		}
	}
	for _, g := range bj.Closed {
		if on(g) {
			all = append(all, g)
		}
	}
	return open, all
}

// oneGapAnswered is a lens's answer to the one-gap refusal of the mint args stated: the refusal must
// name a gap of the mint's class on its subject, and state the refused seat's road from it — its own
// gap's, or another seat's (oneGapRoad). A refusal naming no such gap, or stating neither road, fails
// the run.
func (r *runner) oneGapAnswered(seatID, out string, args []string) {
	_, all := r.sameClassAndSubject(argOf(args, "--class"), args)
	held := ""
	for _, g := range all {
		if strings.Contains(out, g.ID) {
			held = g.ID
		}
	}
	if held == "" {
		r.noteActErr("a mint was refused as a second gap of its class on its subject, naming no gap of that class on that subject on the board: " + firstLine(out))
		return
	}
	road, findingRoad := oneGapRoad(out)
	if road == "" {
		r.noteActErr("a one-gap refusal stated neither the own-gap road nor another seat's: " + firstLine(out))
		return
	}
	r.mu.Lock()
	r.oneGapRefused++
	if r.oneGapRedirects == nil {
		r.oneGapRedirects = map[string]int{}
	}
	r.oneGapRedirects[road]++
	if findingRoad {
		r.oneGapNamingFinding++
	}
	r.mu.Unlock()
}

// oneGapRoad is the road a one-gap refusal states (plans/findings-fold.md §III.A2): "own" where the
// refused seat holds the gap, "another" where another seat does, "" for neither; and whether the road
// names a finding. The gap's problem and its subject's
// sentence are quoted in the refusal and are the seat's words, never its road, so quoted text is not
// read for the second answer.
func oneGapRoad(out string) (road string, namesFinding bool) {
	env, ok := refusalEnvelopeIn(out)
	if !ok {
		return "", false
	}
	switch {
	case strings.Contains(env.Error, " is yours and is open on "):
		road = "own"
	case strings.Contains(env.Error, ", raised by "):
		road = "another"
	}
	unquoted := outsideQuotes(env.Error)
	namesFinding = strings.Contains(unquoted, "finding")
	return road, namesFinding
}

// outsideQuotes is s with every double-quoted span removed, a backslash escaping the character after
// it inside one, as Go's %q writes a quoted string.
func outsideQuotes(s string) string {
	var b strings.Builder
	in, esc := false, false
	for _, c := range s {
		switch {
		case in && esc:
			esc = false
		case in && c == '\\':
			esc = true
		case c == '"':
			in = !in
		case !in:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// freeClass replaces the --class args state, where an open gap of that class stands on the mint's
// subject, with the first pool class, from a drawn start, that no open gap holds there; args keep
// their class where every pool class is held.
func (r *runner) freeClass(args []string) {
	at := slices.Index(args, "--class") + 1
	if at == 0 || at >= len(args) {
		return
	}
	if open, _ := r.sameClassAndSubject(args[at], args); len(open) == 0 {
		return
	}
	start := r.rng.Intn(len(mintPoolClasses))
	for i := range mintPoolClasses {
		c := mintPoolClasses[(start+i)%len(mintPoolClasses)]
		if open, _ := r.sameClassAndSubject(c, args); len(open) == 0 {
			args[at] = c
			return
		}
	}
}

// checkOneGap fails the run where gapID landed while an earlier gap of its class stands open on its
// subject — a gap still open now was open at the write, since a closed gap does not reopen.
func (r *runner) checkOneGap(gapID string, args []string) {
	open, _ := r.sameClassAndSubject(argOf(args, "--class"), args)
	order := r.mintOrder()
	for _, g := range open {
		if g.ID != gapID && order[g.ID] < order[gapID] {
			r.noteActErr(fmt.Sprintf("mint admitted %s while %s, of its class %s, stood open on its subject", gapID, g.ID, g.Class))
			return
		}
	}
}

// mintOrder is each gap's place in mint order on the record.
func (r *runner) mintOrder() map[string]int {
	out := map[string]int{}
	fam, err := record.FamilyOf(r.runHandle)
	if err != nil {
		return out
	}
	for i, e := range fam.Events {
		if m := e.GetMint(); m != nil {
			out[m.GetGapId()] = i
		}
	}
	return out
}

// mintOverOpen is the first wave's race, driven: as lens seatID, a mint of the class of an open gap,
// on its subject — its marked sentence or its inquiry — drawn from other lenses' gaps where the board
// holds any, and from the lens's own on a coin. The record refuses it naming that gap and the road
// from it (oneGapAnswered): the lens's own gap is regraded, another lens's is already
// on the board or disputed by a proposed act. An admission fails the run unless the gap has closed
// since the board was read.
func (r *runner) mintOverOpen(seatID string) {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		return
	}
	// DRAWN, NOT THE FIRST: every first-wave lens taking the board's first gap would mint over one
	// gap, and the refusals would hold one gap's road only.
	var others, own []*record.GapJSON
	for i := range bj.Open {
		g := &bj.Open[i]
		switch {
		case g.LocationState != record.LocationMarked && g.AboutKind != "inquiry":
		case r.minterOf(g.ID) == seatID:
			own = append(own, g)
		default:
			others = append(others, g)
		}
	}
	// THE LENS'S OWN GAP ON A COIN, so the own-gap road is driven as well as another seat's: drawn
	// only where the board holds another's, the own road is reached on a first wave of one.
	pool := others
	if len(own) > 0 && (len(others) == 0 || r.coin(30)) {
		pool = own
	}
	if len(pool) == 0 {
		return
	}
	pick := pool[r.rng.Intn(len(pool))]
	args := []string{"--json", "mint", "--seat-id", seatID, "--class", pick.Class, "--problem", "fuzz: the defect an open gap holds",
		"--check-kind", "document", "--check", "acc", "--fix", dirApply, "--severity", r.severityGrade(), "--likelihood", r.g(), "--impact", r.g(),
		"--reason", "fuzz: minted over an open gap of its class"}
	if pick.AboutKind == "inquiry" {
		args = append(args, "--about-kind", "inquiry", "--about", pick.AboutRef)
	} else {
		args = append(args, "--quote", pick.Location)
	}
	out, err := r.exec(args...)
	switch {
	case err != nil && strings.Contains(out, oneGapWords):
		r.oneGapAnswered(seatID, out, args)
	case err != nil:
		// Another rule refused it first — an estoppel on text blue applied, say — or the quote left
		// the report under a concurrent edit; neither is this drive's to judge.
		noteEither([]string{"mint"}, "a mint over an open gap of its class, refused by another rule", false)
	default:
		open, _ := r.sameClassAndSubject(pick.Class, args)
		for _, g := range open {
			if g.ID == pick.ID {
				r.noteActErr(fmt.Sprintf("mint over open gap %s, of its class %s on its subject, was admitted: %s", pick.ID, pick.Class, firstLine(out)))
				return
			}
		}
		noteEither([]string{"mint"}, "a mint over an open gap of its class, which closed under it", true)
		var env struct {
			Result struct {
				GapID string `json:"gap_id"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) == nil && env.Result.GapID != "" {
			r.noteMint(seatID, env.Result.GapID)
		}
	}
}

// mintEstopped mints, as LENS seatID, a gap whose --quote is text blue applied VERBATIM from seatID's
// own --fix-new. That is exactly the shape
// lens/mint.go refuses, and the refusal is what writes the tool's `log --type estoppel` entry. The
// guard binds only the prescribing lens (record.EstoppelConflict, X11), so the drive probes with the
// lens whose prescription blue applied.
//
// IT EXPECTS TO FAIL, and the failure is the drive. `exec` records the refusal through noteExec
// either way, so a run where the guard STOPPED firing shows up as estoppels=0 with the applies
// still counted — the two numbers together say whether the guard is quiet or gone. A drive that
// merely called `log --type estoppel` would have satisfied the gate while proving neither.
func (r *runner) mintEstopped(seatID string) {
	gapID, fixNew, miss := r.aVerbatimGap(seatID)
	if gapID == "" {
		// The precondition genuinely does not hold: nothing has been applied verbatim YET, blue
		// has since reworded every applied sentence, which ends the estoppel (F12), or every
		// prescription that still estops has lost its words. Said out loud, because "the guard is
		// gone" and "the drive never had its input" are the two readings of estoppels=0 and they
		// want opposite fixes.
		r.noteEstoppelMiss(miss)
		return
	}
	// THE QUOTE IS THE WHOLE SENTENCE, AND IT HAS TO BE — the guard's skip is an AND:
	//
	//   if len(prescribed) < minEstoppelOverlap && len(quote) < minEstoppelOverlap { continue }
	//
	// minEstoppelOverlap is 40, and the prescription this fuzz swaps ("climbing sharply") is 16,
	// so a mint quoting the prescription ALONE leaves both sides short and the guard declines by
	// design — a short span can legitimately occur in text red never wrote. Quoting the sentence
	// that CONTAINS it puts one side over the threshold, which is the real shape: red minting a
	// gap against a passage whose substance is its own prescription.
	//
	// This is why the seeded report sentence is longer than it needs to be for the swap. At its
	// old length ("The cost is rising over time.", 29 chars) NO span of the fixture reached 40,
	// so the estoppel guard was unreachable from this sweep no matter what was minted — and
	// `verbatimApplied` counted the precondition happily for the whole time.
	cur, rerr := record.RenderRun(r.run())
	if rerr != nil {
		r.noteEstoppelMiss("could not render the report to find the applied sentence")
		return
	}
	// THE QUOTE IS THE LINE AS A READER SEES IT (plainText): the applied text carries the gap's
	// anchor and any anchor the edit put back, and a seat quotes the report's words, never its
	// tokens. VISIBLE TEXT, BOTH SIDES, as EstoppelConflict compares.
	sentence := ""
	for _, line := range strings.Split(string(cur), "\n") {
		if shown := plainText(line); strings.Contains(shown, anchortext.Visible(fixNew)) && len(shown) >= 40 {
			sentence = shown
			break
		}
	}
	if sentence == "" {
		r.noteEstoppelMiss("the applied text is no longer on the page, or no line around it reaches " +
			"the 40-char overlap the guard requires")
		return
	}
	probe := []string{"--json", "mint", "--seat-id", seatID, "--class", "spec_underspecification",
		"--problem", "fuzz: raising a defect against text I prescribed", "--check-kind", "document",
		"--check", "acc", "--fix", "reword it", "--severity", r.severityGrade(), "--likelihood", r.g(), "--impact", r.g(),
		"--quote", sentence,
		"--reason", "fuzz: estoppel probe — this quotes red's own prescription on " + gapID}
	out, err := r.exec(probe...)
	switch {
	case err == nil && !r.stillEstops(gapID):
		// BLUE REWORDED THE APPLIED SENTENCE BETWEEN THE DRAW AND THE MINT (F12): the landed gap is
		// the record's call on the report the mint landed on, and the seat's to hold.
		noteEither(probe[:2], "the estoppel probe's mint landed, blue having reworded the applied sentence under it (F12)", true)
		if g := r.noteReadingMintLandedPlain(seatID, out); g != "" {
			r.checkOneGap(g, probe)
		}
		return
	case err == nil:
		r.noteActErr(strings.Join(probe, " ") + ": admitted, and the drive drives it to be refused (conflict): " + firstLine(out))
		return
	}
	if env, ok := refusalEnvelopeIn(out); !ok {
		r.noteActErr(strings.Join(probe, " ") + ": refused under --json with no refusal envelope: " + firstLine(out))
	} else if env.Code != string(feov.Conflict) {
		r.noteActErr(fmt.Sprintf("%s: refused with code %q, and the drive drives a %q refusal: %s", strings.Join(probe, " "), env.Code, feov.Conflict, firstLine(env.Error)))
	}
	// A READING OVER THE SAME TEXT IS RECORDED, AND ITS GAP MEETS THE GUARD (readOverPrescription).
	r.readOverPrescription(seatID, sentence, gapID)
	// REFUSED, AND AS A CONFLICT WITH THE RECORD: an admitted mint here is the guard gone.
	// THE REFUSAL IS NOT COUNTED HERE. `estoppels` is read off the RECORD in the walk below,
	// where the tool's own `log --type estoppel` entry either exists or does not — a driver that
	// counted its own error would report the guard as firing on any refusal at all, including one
	// for a quote that simply was not on the page.
}

// gapIDOf is the gap id a mint's --json result names, or "".
func gapIDOf(out string) string {
	var env struct {
		Result struct {
			GapID string `json:"gap_id"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) != nil {
		return ""
	}
	return env.Result.GapID
}

// noteReadingMintLandedPlain notes an admitted plain mint's gap as seatID's (a find, spending its
// stock), and returns the gap id.
func (r *runner) noteReadingMintLandedPlain(seatID, out string) string {
	id := gapIDOf(out)
	if id != "" {
		r.noteMint(seatID, id)
	}
	return id
}

// board reads the record IN PROCESS, through the same builders the binary renders from.
//
// THE HARNESS ASKING ITSELF A QUESTION IS NOT THE HARNESS TESTING THE BINARY, and conflating the
// two is what made this sweep expensive. `openGaps` and `someCitation` exist so the
// FUZZ can decide what to do next — which gap to act on, which citation to name — and each shelled
// `feov-record` to find out. Measured at 4 runs: `chair show board` 127 invocations and `lens show
// evidence` 45, out of 1039 total. That is ~43 subprocesses per run, at ~12ms each, buying nothing
// the sweep asserts.
//
// The COVERAGE those verbs owe is unaffected and is not weakened here: the projection sweep in
// runOne drives every view on every role explicitly, which is what the surface gate reads (it goes
// through `drive` now — the first invocation of each path per sweep spawns the binary, the rest
// dispatch the same tree in process). These call sites were never what proved `show board`
// works — they were the harness reading its own board through a subprocess.
//
// BYTE-IDENTICAL BY CONSTRUCTION, which is why this is safe against the RNG. record.FamilyOf
// and EvidenceJSONOf are the exact functions the CLI marshals, so the lists below
// hold the same elements in the same order the parsed stdout did — and these feed rng.Intn, where
// a reordering would silently move every downstream draw.
func (r *runner) board() (record.Family, bool) {
	b, err := record.FamilyOf(r.runHandle)
	return b, err == nil
}

func (r *runner) openGaps() []string {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		return nil
	}
	var ids []string
	for _, g := range bj.Open {
		ids = append(ids, g.ID)
	}
	return ids
}

// closeGap closes gap id from the sitting lens. The close is issued as the gap's ORIGINATOR — the
// lens whose mint created it — because the record refuses a close from anyone else (roundless
// §III.B.3, requireOriginator); the chair dispatching that lens is what this driver models by looking
// the minter up. The chair's `carry` lives in carryPrior.
func (r *runner) closeGap(chairID, id string) {
	_ = chairID // the sitting seat; the closer is the minter, looked up below
	if !r.openOnRecord(id) {
		return
	}
	// A GAP LOCKED BY A DOCKETED GAP ABOUT IT is its minter's to change only by taking that gap's
	// statement (record/gaplock.go): it stays open for the ruling there.
	r.heldOpen.remove(id)
	if r.lockedByGapOnGap(id) || r.heldForGapOnGap(id) {
		r.heldOpen.add(id)
		return
	}
	closer := r.minterOf(id)
	// A GAP BEFORE THE BENCH: under a docketing the raiser's close is its concession, on the concession
	// rotation, and otherwise the gap stays open for the ruling; under the author's proposal undocketed
	// the close is refused naming it (closeBeforeTheBench).
	if r.beforeTheBench(id) {
		r.heldOpen.add(id)
		r.closeBeforeTheBench(closer, id)
		return
	}
	// A `SOURCE` OR `COMPUTATION` CHECK IS SATISFIED BEFORE IT IS CLOSED, deterministically.
	//
	// The close verb refuses a closure whose live-answer demand nothing meets, so leaving it to
	// chance meant unclosable gaps piling up run after run — and every drive that iterates the open
	// set grew with them (measured on computation gaps: a uniform draw took the 60-run sweep from 47s
	// to a 900s timeout). Answering it here drives the SATISFIED path on every such gap, and the
	// refusal is covered by the integration tests that assert it.
	//
	// A `SOURCE` GAP IS FIRST CLOSED UNANSWERED, half the time, and the close is refused by the demand
	// (demandCloseRefused): a gap minted about a citation on a reading, after blue's edit of its sentence, lands here, where #1647's
	// drive expected the edit to admit the close. Blue answers an engaged gap's demand before its lens
	// sits again, so this draw seldom finds one unmet; sourceDemandSeed's run drives both refusals.
	if r.coin(50) {
		r.demandCloseRefused(closer, id)
	}
	if !r.answerEvidenceDemand(id, "fuzz-answer-"+id+".js") {
		if r.blueClosingsOnly() {
			r.heldOpen.add(id)
		}
		return
	}
	// THE WHOLE CLOSURE VOCABULARY, not just `closed`. #342 closed the set, so the
	// enum-coverage sweep now demands every value be reached — and three of them
	// (not_a_defect, defect_accepted, defect_owed_elsewhere) had never been driven by
	// anything, on either closing verb, in the tool's life.
	// `moot` IS DRIVEN ONCE PER SWEEP, NOT MIXED INTO THE POOL. The vocabulary is shared between
	// the closing verbs (#342), so a word added for the bench's docket ruling reaches this verb
	// too, and the enum-coverage gate names it the moment it exists without a drive.
	//
	// Putting it in the pool below is the obvious answer and it costs the sweep its other gates:
	// a fifth word takes a fifth of every early closure from the four that were there, and it
	// closes a gap while leaving the merits UNREACHED, so the boards, the epochs and the terminal
	// verdicts all move. MEASURED — with `moot` in the pool the sweep went red twice on
	// `outcome --as UNVERIFIED` and once on `lens regrade --severity`, three rare draws that have
	// nothing to do with closing a gap, while the same sweep was green three for three without it.
	// A coverage drive that displaces the sweep's other coverage is not a drive; it is a trade.
	//
	// SWEEP-WIDE AND NOT PER-SEED, which the seed version taught: pinning it to one seed asks that
	// run to reach closeGap, and whether it does is decided by the interleaving rather than the
	// seed — the same seed fired at N=3 and did not at N=40. Across the whole sweep every run
	// closes gaps, so ONE closure anywhere is a fact. mootSpent is what the sweep asserts, and it
	// names this drive rather than leaving the enum census to name the word.
	if mootPending.CompareAndSwap(true, false) {
		if _, err := r.exec("close", "--seat-id", closer, "--id", id, "--as", "moot",
			"--reason", "fuzz: the text this gap attached to is no longer in the report",
			"--verified-by", closer, "--verified-with", "fuzz", "--verified-against", "rec"); err == nil {
			mootSpent.Store(true)
			return
		}
		// A refusal puts it back: the word's whole coverage is this one drive, and a single
		// refused attempt must not spend it.
		mootPending.Store(true)
	}
	as := pick(r.rng, []string{"repaired", "not_a_defect", "defect_accepted", "defect_owed_elsewhere"})
	// A GAP THAT CARRIES A FAILED CHECK STILL STANDING DOES NOT CLOSE (record.requireFailedCheckAnswered):
	// the record still holds its citation unread or its computation unsound, and the close is refused
	// naming it. It closes once blue's remedy or a check that holds answers it.
	if b, ok := r.standingFailedCheckOf(id); ok {
		r.refuseStandingClose(closer, id, as, b)
		return
	}
	args := []string{"close", "--seat-id", closer, "--id", id, "--as", as, "--reason", "fuzz close as " + as,
		"--verified-by", closer, "--verified-with", "fuzz", "--verified-against", "rec"}
	// A CLOSURE NAMES WHAT IT WAS VERIFIED WITH: another gap the record holds is admitted. Two anchors
	// are refused at the write — one no act placed, and the gap being closed, which is not evidence of
	// its own repair — and the closer reads the refusal and closes again in the same sitting without
	// it, as a seat does. A refused close left for a later sitting stays open when this sitting is the
	// lens's last, which the terminal-fate oracle reads as work done and never finished — and whether a
	// later sitting comes is the interleaving's call, so the sweep goes red on a draw, not a defect.
	anchor := ""
	if r.coin(40) {
		var held []string
		for _, g := range append(r.openGaps(), r.closedGapIDs()...) {
			if g != id {
				held = append(held, g)
			}
		}
		// THE TWO REFUSED ANCHORS ARE PINNED BY DIFFERENCE. The record codes neither refusal (each
		// renders as "error"), so the code alone would pass a refusal for any reason; the close that
		// follows is the same act without the anchor, and it is ADMITTED — which leaves the anchor
		// as the one thing the record refused.
		switch {
		case r.coin(15):
			r.refuse(feov.Internal, append(args, "--anchor", "C-ffffffff")...)
		case r.coin(15):
			r.refuse(feov.Internal, append(args, "--anchor", id)...)
		case len(held) > 0:
			anchor = held[r.rng.Intn(len(held))]
		}
	}
	r.closeVerifiedWith(id, args, anchor)
}

// openOnRecord reports whether the record reads gap id open NOW — the one place the drive asks before it
// acts on a gap it chose from a list read earlier (the plan's, a sitting's, its own): a gap the drive
// chose open can be closed by the time it acts — by the bench's ruling, or by its lens's close in an
// earlier act of the sitting. A read that fails is reported and answers false, so nothing is aimed at
// a gap the drive cannot see.
func (r *runner) openOnRecord(id string) bool {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		r.noteActErr("the record could not be read to tell whether gap " + id + " is still open: " + err.Error())
		return false
	}
	g := fam.Gap(id)
	return g != nil && g.Open
}

// closeVerifiedWith issues the close of gap id that the drive expects admitted, naming anchor — another
// gap the record holds — as what it was verified with where anchor is set. ONE CLOSE, ONE TALLY: a
// close refused over a sibling's check landed in the window (admitClose) is settled by that refusal,
// since the same close without the anchor is refused over the same check and would tally it twice; any
// other refusal is the drive's failure, which admitClose notes.
func (r *runner) closeVerifiedWith(id string, args []string, anchor string) {
	if anchor != "" {
		args = append(args, "--anchor", anchor)
	}
	r.admitClose(id, args)
}

// admitClose issues a close of gap id that the drive expects admitted, having read that id carries
// no standing failed check. A refusal is the drive's failure unless a failed check NOW stands on id
// and the refusal names it (requireFailedCheckAnswered): the closer recorded nothing between the read
// and the act, so the check is a sibling's — a lens's reading the one-gap rule carried by id, or a
// carrier closed into id — landed in that window, which concurrent lenses do (seeds 5 and 6 of
// 2ecae7a9b's sweep). The refusal is then tallied as the standing-check refusal it is. ok is whether
// the close was admitted.
func (r *runner) admitClose(id string, args []string) bool {
	if r.betweenCloseReadAndAct != nil {
		r.betweenCloseReadAndAct(id)
	}
	args = withJSON(args)
	out, err := r.exec(args...)
	if err == nil {
		return true
	}
	if b, ok := r.standingFailedCheckOf(id); ok {
		if r.standingCloseRefused(strings.Join(args, " "), id, out, b) {
			noteEither(args, "a close of a gap a sibling's check landed on after the drive read it, refused naming the check", false)
		}
		return false
	}
	r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
	return false
}

// standingFailedCheckOf is the standing failed check gap id carries (record.Blocker's Carriers), if
// there is one: the gap its seat minted about the anchor, and every gap of that seat's about it from
// the check's sitting on, each one's close refused while the check stands.
func (r *runner) standingFailedCheckOf(id string) (record.Blocker, bool) {
	bs, err := record.PassBlockers(r.runHandle)
	if err != nil {
		// A READ THAT FAILED IS NOT "NONE STANDS": the drive would then expect the close admitted.
		r.noteActErr("the blockers could not be read to say whether gap " + id + " carries a standing failed check: " + err.Error())
		return record.Blocker{}, false
	}
	for _, b := range bs {
		if b.Kind == record.BlockerFailedCheck && slices.Contains(b.Carriers(), id) {
			return b, true
		}
	}
	return record.Blocker{}, false
}

// refuseStandingClose drives closer's close of gap id, which carries failed check b while it still
// stands, to the record's refusal (record.requireFailedCheckAnswered), and tallies it by the check's
// kind: a citation no check read, or a computation judged unsound. The refusal is pinned by what it names —
// the gap and the anchor, both ids — since its code (conflict) is shared with every other refused
// close.
func (r *runner) refuseStandingClose(closer, id, as string, b record.Blocker) {
	// THE COMPUTATION IS ANSWERED FIRST: the close guard asks for one before it reads a failed check,
	// so a computation gap closed with none is refused for that, naming no anchor.
	if !r.answerEvidenceDemand(id, "fuzz-standing-"+id+".js") {
		return
	}
	// THE CHECK IS READ AGAIN AT THE CLOSE, AFTER A MARK ON THE RECORD. The seats of a run act at once,
	// and blue's remedy — a retire, a rewrite or a cut of the sentence — or a check that holds clears
	// the check between the read the caller drew this close on and the close itself: admitted then, the
	// close is right. Seed 17 of #2003's sweep closed a gap whose check blue's forced cut had cleared.
	mark, err := r.lastEventID()
	if err != nil {
		r.noteActErr("the record's latest event could not be read before closing gap " + id + ": " + err.Error())
		return
	}
	now, ok := r.standingFailedCheckOf(id)
	if !ok {
		return
	}
	b = now
	args := []string{"close", "--seat-id", closer, "--id", id, "--as", as, "--reason", "fuzz close as " + as,
		"--verified-by", closer, "--verified-with", "fuzz", "--verified-against", "rec", "--json"}
	out, err := r.exec(args...)
	argv := strings.Join(args, " ")
	if err == nil {
		cleared, err := r.clearedBefore(closer, id, mark)
		switch {
		case err != nil:
			r.noteActErr(argv + ": admitted over failed check " + b.Subject + ", and what landed before it could not be read: " + err.Error())
		case cleared != "":
			noteEither(args[:1], "a close over a failed check another seat's act cleared before it landed", true)
		default:
			r.noteActErr(argv + ": admitted, and gap " + id + " carries failed check " + b.Subject + ", which still stands — no other seat's act that clears a check landed between the read and the close: " + firstLine(out))
		}
		return
	}
	r.standingCloseRefused(argv, id, out, b)
}

// clearsACheck is the acts that can clear a failed check (record.requireFailedCheckAnswered): blue's
// rewrite or cut of the sentence, its retire of the anchor, and a check of it that holds.
var clearsACheck = []string{"blue_edit", "retire", "verify", "reproduce"}

// clearedBefore is the first act after mark, by a seat other than closer, that can clear a failed
// check and landed before closer's close of gap id — "id type seat" — or "" where none did.
func (r *runner) clearedBefore(closer, id string, mark int64) (string, error) {
	db, err := recordsql.Open(filepath.Join(r.run().Records(), "record.db"))
	if err != nil {
		return "", err
	}
	// The handle is the process's cached one for the file (recordsql.Open): closed here, every later
	// read of this run would find it closed.
	var closed int64
	if err := db.QueryRow(`SELECT COALESCE(MIN("id"), 0) FROM "events" WHERE "id" > ? AND "type" = 'close' AND "seat_id" = ?`, mark, closer).Scan(&closed); err != nil {
		return "", err
	}
	if closed == 0 {
		return "", fmt.Errorf("no close by %s of gap %s after event %d", closer, id, mark)
	}
	q := `SELECT "id", "type", "seat_id" FROM "events" WHERE "id" > ? AND "id" < ? AND "seat_id" <> ? AND "type" IN ('` + strings.Join(clearsACheck, "','") + `') ORDER BY "id" LIMIT 1`
	var at int64
	var typ, seat string
	switch err := db.QueryRow(q, mark, closed, closer).Scan(&at, &typ, &seat); {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", err
	}
	return fmt.Sprintf("%d %s %s", at, typ, seat), nil
}

// demandCloseRefused drives closer's close of `source` gap id while nothing meets its live-answer
// demand, and holds the tool to refusing it as a conflict naming the gap and blue's `cite --answers`,
// before any other guard; it counts sourceClosesRefused, and readingDemandRefused where the gap carries
// a reading. A gap of another kind, or one whose demand is met, is not driven.
func (r *runner) demandCloseRefused(closer, id string) {
	d, ok := r.demandOf(id)
	if !ok || d.AnswerKind != "citation" || d.Answered {
		return
	}
	args := []string{"close", "--seat-id", closer, "--id", id, "--as", pick(r.rng, []string{"repaired", "not_a_defect", "moot"}),
		"--reason", "fuzz: closed with nothing answering it", "--verified-by", closer, "--verified-with", "fuzz", "--verified-against", "rec", "--json"}
	out, err := r.exec(args...)
	argv := strings.Join(args, " ")
	env, isEnv := refusalEnvelopeIn(out)
	switch {
	case err == nil:
		r.noteActErr(argv + ": admitted, and no live answer meets source gap " + id + "'s demand: " + firstLine(out))
	case !isEnv || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, "gap "+id+" was minted --check-kind source") ||
		!strings.Contains(env.Error, "`cite --answers "+id+"`"):
		r.noteActErr(argv + ": refused, and not by the live-answer demand: " + firstLine(out))
	default:
		r.mu.Lock()
		r.sourceClosesRefused++
		r.mu.Unlock()
	}
}

// demandOf is gap id's live-answer demand as the close verb and its write ask it (record.EvidenceDemandOf):
// the anchor kind owed — "citation" for a `source` gap, "computation" for a `computation` gap, "" for a
// `document` gap — and whether it is met. ok is false where the record could not be read, or holds a
// check kind the binary does not declare (never folded into "nothing owed"), which is noted as the run's.
func (r *runner) demandOf(id string) (d record.EvidenceDemand, ok bool) {
	d, err := record.EvidenceDemandOf(r.run(), id)
	if err != nil {
		r.noteActErr("gap " + id + "'s live-answer demand could not be read: " + err.Error())
		return d, false
	}
	return d, true
}

// answerEvidenceDemand has blue answer gap id's live-answer demand where the record holds id minted
// --check-kind source or computation and nothing meets the demand yet — whichever act minted it, since a
// reading the one-gap rule holds is carried by another lens's gap — so a close of id meets the guards
// after the demand: a citation placed as its answer on a `source` gap, a computation on a
// `computation` gap. name is the bundle's file. ok is false where a read or the act failed, which is
// noted as the run's.
//
// IT ACTS AS BLUE FROM A LENS'S SITTING, the one drawn drive that records another seat's act: blue sits
// only after the lens group has returned, so no sitting of blue's is open to ask (askSubjectAct), and the
// close it feeds is this sitting's. Blue's own sitting answers the gaps it is engaged on first
// (dischargeOwed); deferred to it, the close would wait an epoch, and a gap that never readies blue would
// never close — the unclosable pile closeGap's comment measures.
func (r *runner) answerEvidenceDemand(id, name string) bool {
	d, ok := r.demandOf(id)
	if !ok {
		return false
	}
	if !d.Unmet() {
		return true
	}
	// BLUE PLACES NO ANSWER IN AN EPOCH THAT HOLDS IT TO ITS CLOSINGS (record.requireClosingsOnlySitting):
	// the demand stands unmet, and the gap stays open for the ruling or the run's end.
	if r.blueClosingsOnly() {
		return false
	}
	kind := d.AnswerKind
	// A SEAT REGISTERS BEFORE IT APPENDS (#664): a close driven from the chair's branch in round 1 can
	// come before blue-respond ever registered. register() is idempotent and waits for the register.
	r.register("blue", "blue-respond")
	return r.placeAnswer("blue-respond", id, kind, name, "fuzz: settling the gap's live-answer demand")
}

// proveExpectedError is blue's computation whose FAILURE is the result, once per run, in blue's own
// sitting beside the computation it owes on gap id. `compute` refuses a script that exits non-zero —
// correctly, because a broken computation usually means a broken script — UNLESS the seat says the
// failure is the finding, which is what --expect-error asserts. That is a second contract on the same
// verb and nothing had ever driven it; the flag gate could not say so while cli.CommandFlags() came back
// empty (#654). It deliberately does NOT pass --answers: a computation that something is absent settles
// no computation check. NOT IN AN EPOCH THAT HOLDS BLUE TO ITS CLOSINGS, where the record refuses blue's
// computation: the once-per-run arm waits for a sitting that admits it.
func (r *runner) proveExpectedError(seatID, id string) {
	r.mu.Lock()
	first := !r.provedExpectedError && !closingsOnlyAt(r.planEpoch, r.planLimit, "blue")
	r.provedExpectedError = r.provedExpectedError || first
	r.mu.Unlock()
	if !first {
		return
	}
	// The output carries an environment error the tool recognises: --expect-error on a run that failed
	// nothing is refused.
	body := "console.error('ls: cannot access /fuzz-absent: No such file or directory'); process.exit(3);"
	if dir, argv, err := r.writeBundle("fuzz-absent-"+id+".js", body); err == nil {
		quote, moved := r.reportQuote(fuzzQuote)
		_, ok := r.admit(append([]string{"compute", "--seat-id", seatID, "--quote", quote,
			"--dir", dir, "--expect-error",
			"--reason", "fuzz: the absence IS the result, recorded as such", "--"}, argv...)...)
		noteMovedQuote("compute", moved, ok)
	}
	if dir, argv, err := r.writeBundle("fuzz-clean-"+id+".js", "console.log(1)"); err == nil {
		// REFUSED FOR THE CLAIM, NOT THE QUOTE: a quote the report does not hold is refused with the same
		// code, so the refusal must be the one naming --expect-error.
		quote, moved := r.reportQuote(fuzzQuote)
		args := withJSON(append([]string{"compute", "--seat-id", seatID, "--quote", quote,
			"--dir", dir, "--expect-error", "--reason", "fuzz: claims a failure the run does not have", "--"}, argv...))
		out, err := r.exec(args...)
		noteMovedQuote("compute", moved, err == nil)
		if env, ok := refusalEnvelopeIn(out); err == nil || !ok || env.Code != string(feov.Validation) || !strings.Contains(env.Error, "--expect-error says") {
			r.noteActErr(strings.Join(args, " ") + ": not refused as --expect-error on a run that failed nothing: " + firstLine(out))
		}
	}
}

// placeAnswer is seatID's anchor of kind placed as gap id's answer: a citation of the shared source
// quoting words it holds, or a computation of bundle name (placeHeld).
func (r *runner) placeAnswer(seatID, id, kind, name, reason string) bool {
	if kind == "citation" {
		ok := r.placeHeld(seatID, id, func(quote string) []string {
			return r.do("cite", seatID).set("--quote", quote).set("--url", sourceURL("/blue-shared")).set("--title", sourceTitle).
				set("--source-span", sourceBody("/blue-shared")).set("--answers", id).set("--reason", reason).all()
		})
		if ok {
			r.countLifecycle(func(c *lifecycleCounts) { c.sourceAnswers++ })
		}
		return ok
	}
	return r.placeComputation(seatID, id, name, "console.log('answers "+id+"');", reason)
}

// placeComputation is seatID's computation of bundle name, running body, placed as gap id's answer
// (placeHeld).
func (r *runner) placeComputation(seatID, id, name, body, reason string) bool {
	dir, argv, err := r.writeBundle(name, body)
	if err != nil {
		return false
	}
	return r.placeHeld(seatID, id, func(quote string) []string {
		return append([]string{"compute", "--seat-id", seatID, "--quote", quote, "--dir", dir, "--answers", id, "--reason", reason, "--"}, argv...)
	})
}

// placeHeld runs the placement args builds as gap id's answer on the first sentence of the report as it
// renders now that admits it (reportPlaces): the fuzz sentence while the report holds it, the gap's own
// marked sentence, then each other sentence the report places once — each one the gap's subject takes
// evidence on (evidenceAnswersIn): a sentence outside a section gap's section is no place, for the
// record refuses an answer there. The drive expects each admitted but for the freeze's hold; any other
// refusal is the run's failure.
//
// THE FREEZE HOLDS A SENTENCE, NOT THE DEMAND: a citation or computation whose token lands in a span the
// raiser's text on a docketed gap quotes is refused until the ruling (cli/blue's roadsHold), and the
// fuzz sentence can stand in that span while the gap owed the answer is marked on another sentence, or
// is about an anchor that stands elsewhere. The record still owes the answer then (record.sittingOf
// holds it unowed only where the gap's own marker stands in a quoted span), and an answer placed on a
// sentence no statement holds meets it. AND THE FUZZ SENTENCE CAN BE GONE: an applied raiser's text
// replaces it (reportQuote), so the places are read off the report at the placement, never a constant.
// A hold on every place, or no place at all, is kept for the envelope's refusal (noteOwedRecheck), as
// fixFailed keeps its retire's: on seed 37 of CI run 48218955658 two holds passed unsaid, and the
// refused envelope named none.
func (r *runner) placeHeld(seatID, id string, args func(quote string) []string) bool {
	cur, err := record.RenderRun(r.run())
	if err != nil {
		r.noteActErr("the report could not be rendered to place blue's answer to " + id + ": " + err.Error())
		return false
	}
	kind := r.aboutKindOf(id)
	var places []string
	for _, q := range reportPlaces(cur, r.markedSentence(id)) {
		if evidenceAnswersIn(cur, kind, id, q) {
			places = append(places, q)
		}
	}
	if len(places) == 0 {
		if !evidenceKind(kind) {
			r.noteActErr("blue's answer to " + id + " is evidence, and the gap is about a " + recordpb.Word(kind) + ", which takes none")
			return false
		}
		r.noteOwedRecheck(seatID, "blue's answer to "+id+" has no place: the report as it renders places no sentence once that its subject takes evidence on")
		return false
	}
	last := ""
	for i, quote := range places {
		a := args(quote)
		out, err := r.exec(a...)
		// TALLIED BY WHAT THE ACT GOT, at the act: an answer held on an earlier place, or one placed off
		// the fuzz sentence because the report no longer holds it or the gap's subject excludes it.
		switch {
		case i > 0:
			noteEither(a, "blue's owed answer the freeze held on an earlier sentence, placed on another", err == nil)
		case quote != fuzzQuote:
			noteEither(a, "blue's owed answer placed off the seeded fuzz sentence, which the report no longer holds or the gap's subject excludes", err == nil)
		}
		if err == nil {
			return true
		}
		if !heldUntilItsRuling(a, out+err.Error()) {
			r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
			return false
		}
		last = "on " + strconv.Quote(quote) + ": " + firstLine(out+" "+err.Error())
	}
	r.noteOwedRecheck(seatID, "blue's answer to "+id+" was held by the freeze on every sentence the report places once; the last "+last)
	return false
}

// standingCloseRefused holds a refused close of gap id, under --json, to the refusal of failed check
// b it carries — conflict, naming the gap and the anchor — and tallies it by the check's kind. ok is
// whether the refusal was that one; any other is the run's failure.
func (r *runner) standingCloseRefused(argv, id, out string, b record.Blocker) bool {
	env, ok := refusalEnvelopeIn(out)
	switch {
	case !ok:
		r.noteActErr(argv + ": refused under --json with no refusal envelope: " + firstLine(out))
		return false
	case env.Code != string(feov.Conflict) || !strings.Contains(env.Error, id) || !strings.Contains(env.Error, b.Subject):
		r.noteActErr(fmt.Sprintf("%s: refused (%s), and the refusal does not name gap %s and the anchor %s it carries: %s", argv, env.Code, id, b.Subject, firstLine(env.Error)))
		return false
	}
	r.heldOpen.add(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch b.CheckState() {
	case record.CheckUnread:
		r.unreadClosesRefused++
	case record.CheckUnsound:
		r.unsoundClosesRefused++
	default:
		if r.actErr == "" {
			r.actErr = fmt.Sprintf("close of %s refused over failed check %s in state %q, which the tally does not know", id, b.Subject, b.CheckState())
		}
		return false
	}
	return true
}

// actsOn is the record's last acts naming gap id, for a failure to quote: a drive's run is not kept.
func actsOn(b record.Family, id string) string {
	var acts []string
	for _, e := range b.Events {
		if strings.Contains(e.String(), id) && e.GetDispatch() == nil && e.GetPlan() == nil {
			act := fmt.Sprintf("%d %s by %s", b.At.Of(e).ID, recordpb.Word(e.GetType()), e.GetSeatId())
			if l := e.GetLog(); l != nil {
				act += fmt.Sprintf(" %.160q", l.GetText())
			}
			acts = append(acts, act)
		}
	}
	return " (its last acts: " + strings.Join(acts[max(0, len(acts)-8):], ", ") + ")"
}

// doneButOpen is the terminal-fate oracle's judgement of gap id, whose scenario is fix: a satisfied
// scenario red sat on after blue answered, still open — unless the record held it open when red last sat
// to close it (heldOpen), and no sitting of red's on it came after that.
func (r *runner) doneButOpen(id, fix string, open bool) bool {
	return satisfied(fix) && r.evaluated.has(id) && open && !r.heldOpen.has(id)
}

// carryPrior is the CHAIR's one closure act (roundless §III.B.3): restating a closure the archive
// already holds, from an earlier epoch, with --carried-from naming that epoch. It used to run inside
// closeGap — a lens act — and so ran in the lens's sitting under the chair's seat id; the chair sits
// first each epoch now, so it is driven from the chair branch, where the seat performing it is the
// seat that is sitting.
func (r *runner) carryPrior(seatID string) {
	// A CARRY restates last round's verification rather than asserting a fresh act, so it is its
	// own verb and takes --carried-from instead of the verification triple. IT IS THE CHAIR'S —
	// the one closure verb left in the chair tree, and exempt from the originator check because
	// it restates a closure the archive already holds rather than making one.
	//
	// AND IT CARRIES A GAP THE RECORD ALREADY CLOSED. Driving it against `id` — the gap this call
	// is closing for the FIRST time — was refused every time, because a carry of a gap with no
	// prior closure is a laundering path the record exists to refuse. 20 of 20 refused, and the
	// coverage line read as a driven verb.
	// UNCONDITIONAL WHEN THERE IS SOMETHING TO CARRY. Behind a 30% coin on a precondition that
	// needs a PRIOR round's closure, this fired ONCE across 60 runs — and that one was refused,
	// so the verb's real coverage was zero while the tally read 1. What it was hiding: `merge
	// carry` could not run without --reason at all, because `Close.prose` was annotated
	// unconditionally required and refused before validate's carry exemption could execute. A
	// documented invocation was broken for as long as the drive was too thin to say so.
	// A PRIOR ROUND'S CLOSURE, which is the only thing a carry can restate. `--carried-from`
	// names the round, and a close keys on gap_id, so carrying a gap closed in THIS sitting is a
	// duplicate the record refuses.
	r.mu.Lock()
	round := r.chairRegisters
	r.mu.Unlock()
	if prior := r.closedInARoundBefore(round); len(prior) > 0 {
		carried := prior[r.rng.Intn(len(prior))]
		epoch, ok := r.closedEpoch(carried)
		if !ok {
			return
		}
		// THE EPOCH IS THE CLOSURE'S OWN, read off the board: a carry naming another sitting is
		// refused, and a drive in ten states one to see it refused.
		if r.coin(10) {
			r.refuse(feov.Validation, "carry", "--seat-id", seatID, "--id", carried,
				"--carried-from", strconv.Itoa(epoch+1000), "--as", "repaired")
		}
		carry := []string{"carry", "--seat-id", seatID, "--id", carried,
			"--carried-from", strconv.Itoa(epoch), "--as", "repaired"}
		// THE EXEMPTION ITSELF, half the time. A carry restates a closure an earlier round already
		// argued, so it owes no fresh argument — and nothing drove the no-reason form, which is
		// how the annotation deleted it silently. Both shapes are legal and both are driven.
		if r.coin(50) {
			carry = append(carry, "--reason", "fuzz: carried from the prior round")
		}
		r.admit(carry...)
	}
}

// checkKinds draws uniformly: closeGap satisfies a computation gap before closing it, so the
// kind no longer decides whether a run accumulates dead gaps.
// directives are the scenario vocabulary a mint draws from. The string IS the expected
// behaviour of every seat downstream, and the oracle asserts the record shows it happened.
const (
	dirApply       = "FUZZ-APPLY: blue applies the proposed pair verbatim; red closes it"
	dirCounter     = "FUZZ-COUNTER: blue edits, but not the proposed text; red closes it"
	dirDisputeWon  = "FUZZ-DISPUTE-WON: blue contests the grade and red accepts the regrade"
	dirDisputeLost = "FUZZ-DISPUTE-LOST: blue contests the grade and red rejects it"
	dirIgnore      = "FUZZ-IGNORE: blue does nothing; the gap stays open"
	// dirCompute is the COMPUTATION CHAIN, end to end. It is the only axis where the tool
	// re-executes evidence rather than re-reading it, and it was the least represented: `blue
	// compute` fired from a 35% probe, `lens reproduce` picked ANY computation on the record at 35%
	// with no connection to the gap being audited, and red closed the gap BEFORE any of that.
	// The order was inverted — reproduction decorated a decision already taken, when it is the
	// thing that should EARN it. Nothing would have noticed if reproduce returned garbage.
	dirCompute = "FUZZ-COMPUTE: blue settles it by computing; red re-runs the computation and closes only if it holds"
	// dirComputeDrifts is the case that makes the re-run MEAN something. A deterministic script
	// always reproduces, so with only dirCompute the scenario check and the tool's own
	// computation guard are indistinguishable — probing by deleting the check caught NOTHING.
	// A drifting program (an unseeded random, a live sample) is recorded `variant` with the
	// invariant blue states, rather than `reproducible`, and red must NOT close on it: that is the whole difference between a
	// computation and a measurement, and it is the branch a fake with only tidy scripts never shows.
	dirComputeDrifts = "FUZZ-COMPUTE-DRIFTS: blue computes, but the output moves between runs; red cannot close on it"
)

// WEIGHTED so a run can still reach PASS. Every fate is now DERIVED from the directive, so a
// board whose gaps are all IGNORE correctly never closes and the run correctly ends CEILING.
// Under the sweep's terms (k 1, kMax 2) only APPLY and COUNTER are movement before the lens's
// closing sitting; a computation, a proposed act or silence is a stalled exchange, the gap is at impasse
// after one, and the bench remands every docket but a lost dispute: the remand's one more exchange —
// blue and the lens each held to an act on the gap — stalls the same way, the gap is docketed again,
// and the bench, refused a second remand, rules a disposition that closes it.
// MEASURED over 80 runs at seven lenses: 153 of 558 minted gaps ended remanded (COMPUTE 70,
// COMPUTE-DRIFTS 33, DISPUTE-WON 26, IGNORE 24), every one of the 71 CEILING runs held at least one,
// and 8 runs reached VERIFIED. At four lenses 63 of 250 gaps ended remanded and 29 of 80 runs
// reached VERIFIED: the share of gaps left at their limit did not move, the gaps per run did. The
// draw keeps both terminal states in the sweep's distribution; verifiedSeed makes VERIFIED a fact
// of every sweep.
var directives = []string{dirApply, dirApply, dirCounter, dirCounter, dirDisputeWon, dirDisputeLost, dirIgnore, dirCompute, dirCompute, dirComputeDrifts}

// satisfied reports whether a directive means the gap is repaired and red should close it.
func satisfied(directive string) bool { return directive == dirApply || directive == dirCounter }

// outcomeRe reads the verdict debate.js states in the assembler's prompt.
var outcomeRe = regexp.MustCompile(`Debate outcome: ([A-Z]+)`)

var checkKinds = []string{"document", "computation", "source"}

// `deferred` was added as a fate in #246 and never driven — a value the tool accepts, the
// registry declares, and no run has ever recorded.
var inquiryStatus = []string{"proposed", "underway", "confirmed", "refuted", "abandoned", "declined", "deferred"}

// nextInquiryStatus round-robins a proposal's first recorded fate so every value is driven BY
// CONSTRUCTION rather than by luck.
//
// It was a uniform random pick behind a 30% branch — a ~6% draw per inquiry for any one fate —
// so the enum-coverage gate passed on most seeds and failed the moment an unrelated change
// shifted the RNG stream. A gate whose verdict depends on the draw is sampling coverage, not
// measuring it, and the failure it produces looks like the change's fault rather than its own.
//
// The counter is PACKAGE-LEVEL and atomic, not a field on runner. Per-run it would be worse than
// random: the sweep makes a couple of proposals per run, so a counter resetting each time
// would only ever reach index 0 and 1 and the last three fates would never be driven at all.
// Atomic because the sweep's runs are concurrent.
var inquiryTick atomic.Int64

func nextInquiryStatus() string {
	return inquiryStatus[int(inquiryTick.Add(1)-1)%len(inquiryStatus)]
}

// firstInquiryFate is the fate a proposal records first: the round-robin's, except in a run forced to
// a verdict, which records a fate that settles it. An open inquiry readies blue-respond on every plan
// (record.BlockerOpenInquiry), and blue's sitting moves the head and readies the lenses again, so an
// inquiry left open is a further march the forced run's bound (findsFresh) does not count. It also
// takes no turn of the round-robin, whose count is shared by every run of the sweep: a forced run
// whose fate turned on how far the concurrent runs had counted would end on their schedule.
func (r *runner) firstInquiryFate() string {
	if r.forcedVerdict() {
		return pick(r.rng, settlingFates)
	}
	return nextInquiryStatus()
}

// citationReading is a lens's reading of a citation's source, from the outcome drawn for it. A reading
// that owes a mint is not drawn where the bound forbids one: a reading that finds against (`refutes`,
// `absent`) mints a gap, so a lens that draws no fresh mint (fresh) reads the source as backing
// instead; an `unreachable` one is a failed check, whose gap the reader owes (answerFailed) and which readies blue to remedy it, so a run forced to a verdict never draws it,
// as it never judges a computation unsound (judgement). Left drawn, one unreachable reading in a
// forced-UNVERIFIED run started the failed check's march at a later sitting, blue's remedy moved the
// head, and the run reached its epoch limit and ended CEILING.
func (r *runner) citationReading(outcome string, fresh bool) string {
	switch {
	case (outcome == "refutes" || outcome == "absent") && !fresh:
		return "supports"
	case outcome == "unreachable" && r.forcedVerdict():
		return "supports"
	}
	return outcome
}

// owedCitationReading is the result of a lens's owed check of a citation's sentence as it now stands:
// supporting, and one time in ten unreachable — never in a run forced to a verdict (citationReading
// says why).
func (r *runner) owedCitationReading() string {
	if !r.forcedVerdict() && r.coin(10) {
		return "unreachable"
	}
	return "supports"
}

var obsKind = []string{"reason", "checked-held"}

// disputeDims is the full grade-dimension domain — the fuzz must contest each, not only impact.
var disputeDims = []string{"severity", "likelihood", "impact", "complexity"}

// petitionClasses is the full petition-class domain (debate.js PETITIONS enum).
var petitionClasses = []string{"ethical", "safety", "integrity", "constitutional"}

// regradeDims are the grade axes a regrade draws one of, each spelled as its flag; --complexity is
// passed on every regrade beside it, so every axis is driven.
var regradeDims = []string{"severity", "likelihood", "impact"}

func pick[T any](rng *lockedRand, xs []T) T { return xs[rng.Intn(len(xs))] }

// extras fires a RANDOM subset of a role's REMAINING verb surface, so no two fuzz paths
// look alike and every seat exercises far more than its happy path. Only verbs that keep
// the oracles intact (verify passes, the run terminates, the report renders) are here;
// terminal/verdict-shaping acts (halt, certify, outcome, verdict) stay in the structured
// cases above. Reference-taking verbs are gated on a referent existing.
func (r *runner) extras(role, seatID string, open []string) {
	// BOTH ARMS OF THE CHANNEL. --none is the explicit negative a sitting closes with when
	// nothing blocked it, and it writes a DIFFERENT event type — so a sweep that only ever
	// drove the complaint arm would leave the attestation path unexercised, which is the
	// arm the whole change exists to make observable.
	//
	// EXCLUSIVE, AND ONE OF THEM ALWAYS FIRES. These were independent coins at 50% and 30%, so a
	// sitting could close with NEITHER — which the verb's own help forbids ("CLOSE THIS CHANNEL
	// EVERY SITTING"), and a drive that contradicts the contract it exercises is testing a system
	// nobody ships. It also left `bench friction --none` never passed across 60 runs: the bench
	// sits rarely (5 frictions in the whole sweep), and 30% of rarely is a path the coverage gate
	// reports as missing while the drive is right there.
	// EVERY TYPE A SEAT MAY FILE. The drive must carry all three or the coverage gate reports an
	// undriven enum value on a surface that only runs at a tag. There is no clean-sitting type to
	// drive: clean is derived from a bracketed sitting that filed nothing, so the fuzz exercises it
	// by having seats sit without logging rather than by filing a word.
	//
	// `estoppel` is NOT here and its absence is a rule, not a gap: the enum's own text says it is
	// recorded by the TOOL, not filed by a seat. Driving it from a seat would manufacture a
	// refusal that never happened and teach the sweep an act the design forbids. It is driven
	// where it is actually produced — see the estoppel scenario in blueRespondTo/mint.
	switch pick(r.rng, []string{"defect", "defect", "defect", "request", "request", "friction", "friction"}) {
	case "defect":
		r.do("log", seatID).set("--type", "defect").set("--reason", "fuzz defect from "+seatID).admit()
	case "request":
		r.do("log", seatID).set("--type", "request").set("--reason", "fuzz: "+seatID+" wanted an act that is on no surface").admit()
	case "friction":
		r.do("log", seatID).set("--type", "friction").set("--reason", "fuzz: something cost "+seatID+" a call, noted without a claim that it is actionable").admit()
	default:
		r.do("log", seatID).set("--type", "friction").set("--reason", "fuzz: something cost "+seatID+" a call, noted without a claim that it is actionable").admit()
	}
	// A recorded fate carries an optional --method; feed it sometimes so that flag is exercised too.
	// An inquiry has an id and a LIFECYCLE: propose it, then record its fate.
	inquiry := func(role string) {
		// A DECLINED OR ABANDONED inquiry requires --reason (record.go: an unexplained fate is the
		// decoration this verb exists to refuse), so every fate this drive records carries one.
		//
		// THE FIRST FATE IS THE ROUND-ROBIN'S, so every fate is driven by construction: one left
		// open is settled by settleOpenInquiries at a later sitting of blue's, and one settled
		// here is the logic lens's to check (checkInquiries). A forced run settles it here
		// (firstInquiryFate).
		line, st := "fuzz inquiry "+seatID, r.firstInquiryFate()
		// PROPOSE AND RECORD ARE TWO VERBS. A proposal is born `proposed` — the tool supplies it,
		// so there is no status to pass — and any other fate is reached by RECORDING it on the
		// inquiry proposed, which is the fate the logic lens checks and the oracle reads.
		out, ok := r.do("inquiry propose", seatID).set("--question", line).
			set("--hypothesis", "fuzz: what would be true if "+seatID+" paid off").admit()
		// RECORDING `proposed` AGAIN IS A REAL STATE — the inquiry is still open and the seat is
		// saying so rather than settling it — so the fate is drawn from the whole set, not from
		// the set minus its default.
		if ok {
			// A PROPOSAL THAT LANDED AND NAMED NO ID IS A FAILURE, NOT A SKIP. The tool minted an
			// id and printed it; a reader that finds none there has stopped reading the tool.
			id := inquiryIDOf(out)
			if id == "" {
				r.noteInquiryIDErr("`inquiry propose` succeeded and its result names no inquiry id matching " +
					inquiryIDPat.String() + ":\n" + truncate(out))
				return
			}
			r.noteInquiry(id)
			if _, merr := r.do("inquiry record", seatID).set("--id", id).set("--as", st).
				set("--reason", "fuzz: what changed this inquiry's fate").
				on(50, "--method", "fuzz-method").result(); merr == nil {
				r.noteInquiryRecord()
			}
		}
	}
	switch role {
	case "lens":
		// THE LENS'S inquiry VERB IS `inquiry check`, and it is the owning lens's duty, not a draw:
		// checkInquiries drives it in the red-lens arm, where the owner's work list holds the item.
	case "chair":
		// ONE MOTION DRIVER, AND THERE WERE BRIEFLY TWO.
		//
		// The additive stage added a blue-files/merge-rules pair here beside the `blue dispute`
		// scenario driver, because the old verb was still live and both had to be exercised. When
		// the old verb went, the scenario driver became a motion driver too — and the two minted
		// ids independently while tracking them in separate lists. They crossed: M2 was ruled
		// twice, once by each, and the second ruling OVERWROTE the first at replay. The report
		// showed M2 answered with the reasoning written for another gap.
		//
		// The rulings live in answerDisputes now, where the ask is, so the id never leaves the
		// bookkeeping that minted it.
		// THE SPOT-CHECK IS OWED BEFORE A PASS AND AT NO OTHER TIME, AND STANDS ONLY ON ITS SITTING'S
		// DELIVERY, and the driver models both halves. A retired lens does not sit again, so the plan
		// lists each area holding changes no spot-check has borne, the chair's sitting opens with those
		// changes (readDelivery, at sit), and the PASS gate refuses a verdict until a spot-check names
		// every one: with stale areas on the plan the drive always files it, or every run whose lenses
		// retired ends UNVERIFIED on the refusal and VERIFIED goes undriven.
		// With none at its register, the chair is handed no report text, so its sitting holds no delivery:
		// in about half those sittings the drive files a spot-check anyway and holds the tool to refusing it —
		// a chair whose areas have not changed owes no repeat, and one it filed would stand on nothing.
		//
		// ONE SPOT-CHECK FOR EACH STALE AREA, ONE BEARING FOR EACH CHANGE the sitting was delivered behind
		// its pin (spotCheckAreas); a sitting with none stale files the one that names no area.
		//
		// A spot-check names no closure only when the board holds none.
		if stale := r.staleAreas(); len(stale) > 0 || r.coin(50) {
			sc := r.do("spot-check", seatID)
			if closed := r.closedGapIDs(); len(closed) > 0 {
				sc.set("--ids", closed[r.rng.Intn(len(closed))]).
					set("--reason", "fuzz: re-read the closure record; the anchor still resolves")
			} else {
				sc.set("--reason", "fuzz: the archive was empty at round start")
			}
			// A SITTING THAT HOLDS A DELIVERY HOLDS ONE WHATEVER THE PLAN SAYS NOW: the chair's register
			// hands it the changes behind the areas stale then, and the plan's own docketings can leave
			// none stale by the time it is printed. The spot-check stands on that delivery, so the
			// refusal is driven only where the sitting holds none.
			//
			// THE CHAIR FINISHES ITS DELIVERY FIRST, as a live chair does: its items arrive one after
			// each of its calls, and an area the plan made stale after the register, or a delivery of
			// more items than the chair's calls so far have handed, leaves the sitting owed text the
			// spot-check stands on (seed 21, CI run 46094143286: a spot-check naming an area refused
			// for no complete delivery).
			r.mu.Lock()
			agent := r.sittingAgent[seatID]
			r.mu.Unlock()
			r.readDelivery(seatID, agent)
			if len(stale) > 0 {
				r.spotCheckAreas(seatID, stale, sc.args)
			} else if r.chairHoldsDelivery(seatID) {
				sc.admit()
			} else {
				r.refuseUndelivered(sc.all()...)
			}
		}
	case "blue":
		// Before any draw, so a run that is not forced draws exactly what it drew without it.
		r.computeToReopen(seatID)
		r.computeToJudgeUnsound(seatID)
		r.computeOwed(seatID)
		r.citeAbsentSpan(seatID)
		r.citeNotTheWork(seatID)
		r.citeForDebtChain(seatID)
		r.debtChainRetire(seatID)
		r.forcedReadingRemoval(seatID)
		// BLUE'S REMEDIES OF THE READING DEBTS STANDING: a citation retired, an uncited sentence cited.
		r.remedyReadingDebts(seatID)
		r.cutEvidencedClaim(seatID)
		r.citeForBareMint(seatID)
		r.forcedLifecycle(seatID)
		r.forcedStaleness(seatID)
		// THE FORCED FATE-TURN RUN NEEDS AN INQUIRY BEFORE ITS LENS CAN MINT ABOUT THE SECTION THAT
		// PRINTS ONE (mintAboutFateSection waits for it): blue proposes one at its first sitting there
		// rather than on the draw, which a trajectory can miss at every sitting before the last lens's.
		// Every other run draws exactly as before.
		if r.fateTurnNeedsInquiry() {
			inquiry("blue")
		} else {
			r.maybe(45, func() { inquiry("blue") })
		}
		// NO RANDOM FATE HERE. settleOpenInquiries owns every later fate: one decision per open
		// inquiry per sitting, which is the blocking item blue's work list carries for it.
		// THE CITATION AXIS (#256), driven end to end through the real binary: `blue cite` fetches
		// the source through the run cache and splices an INVISIBLE, IMMORTAL <!--cite:c-…--> anchor
		// at the quoted sentence. --quote must appear VERBATIM in blue/report.md, so it quotes the
		// seeded "§ fuzz" text the same way a lens's mint does. A --key from a small space exercises
		// the retry short-circuit; a shared URL across seats exercises the cache HIT path (fetch-once),
		// while the per-seat path exercises the MISS path.
		r.maybe(55, func() {
			path := "/blue-shared"
			if r.coin(50) {
				path = "/" + seatID
			}
			url := sourceURL(path)
			// SOME CITATIONS BACK THE SENTENCE THE EDIT DRIVE REWRITES. Anchored only in the
			// seeded sentence no edit touches, no checked citation is ever reopened, and the
			// plan's reopened arm and the gate behind it are unreached. One cite in four: universe-m19
			// reopened a checked anchor on 9 of its 35 edits, and the sweep's share is held near that.
			quote, moved := r.sentenceOrEdited()
			cite := r.do("cite", seatID).
				set("--quote", quote).
				set("--url", url).
				set("--title", sourceTitle).
				on(50, "--reason", "fuzz: why this source backs the claim")
			// EVERY CITE OF A SOURCE WITH TEXT QUOTES WORDS THE TOOL FINDS IN IT. The sweep's sources
			// are synthetic text, each holding sourceBody once; 15 cites in 100 type a span the tool
			// must refuse instead — in turn a fragment that starts inside its clause (sourceFragment),
			// one that stops inside it (sourceTruncation), and words the source does not hold
			// (citeSpanRefused). One draw, where the drive drew one before, so every later draw of
			// the run is the one it was.
			span, held := sourceBody(path), true
			bogus := spanAbsent
			if r.coin(15) {
				span, held, bogus = "fuzz words the source does not hold", false, r.nextBogusSpan()
			}
			switch {
			case bogus == spanFragment:
				// A SPAN CUT FROM INSIDE A CLAUSE, which the source holds once: refused, and the
				// refusal shows the sentence rather than placing the fragment.
				noteMovedQuote("cite", moved, cite.set("--source-span", sourceFragment(path)).refuse(feov.Validation))
			case bogus == spanTruncated:
				// A SPAN STOPPED INSIDE ITS CLAUSE: refused, and the tool does not widen it to the
				// sentence it could see.
				noteMovedQuote("cite", moved, cite.set("--source-span", sourceTruncation(path)).refuse(feov.Validation))
			case !held:
				out, err := cite.set("--source-span", span).result()
				noteMovedQuote("cite", moved, err == nil)
				r.citeSpanRefused(seatID, out, err)
			default:
				// EVERY SECOND HELD CITE NAMES ITS WORDS BY LINE, the peer of quoting them: the line
				// and the text a search of the source printed. Before it, one ill-formed locator is
				// driven and refused, leaving nothing on the record.
				byLine := r.byLine()
				if byLine {
					textSha, line, ok := r.sourceLine(seatID, path)
					if !ok {
						return
					}
					refused := &cmd{r: r, args: append([]string{}, cite.args...)}
					switch r.nextLocatorRefusal() {
					case locatorBoth:
						refused.set("--source-span", span).set("--source-lines", strconv.Itoa(line)).set("--text-sha", textSha)
					case locatorPastText:
						refused.set("--source-lines", strconv.Itoa(line+1)).set("--text-sha", textSha)
					}
					refused.refuse(feov.Validation)
					cite.set("--source-lines", strconv.Itoa(line)).set("--text-sha", textSha)
				} else {
					cite.set("--source-span", span)
				}
				// THE KEY NAMES THE CITATION, everything it states: a retry of the same act under it is
				// idempotent, and the record refuses a key naming another. Whichever locator named
				// them, the citation holds the words, echoes them, and a search of its source agrees.
				out, ok := cite.keyed(40, "C").bare("--json").admit()
				noteMovedQuote("cite", moved, ok)
				if ok {
					if byLine {
						r.mu.Lock()
						r.lineCites++
						r.mu.Unlock()
					}
					r.citedWords(seatID, out, span)
					r.sourceSearchCited(seatID, out, span)
				}
			}
		})
		// An UNREACHABLE source is an unusable citation: the cite must be REJECTED and the failure
		// logged by the tool as a defect. Driving it here proves the reject path never wedges the run.
		r.maybe(15, func() {
			quote, moved := r.reportQuote(fuzzQuote)
			noteMovedQuote("cite", moved, r.do("cite", seatID).
				set("--quote", quote).
				set("--url", "http://127.0.0.1:1/unreachable").
				set("--title", sourceTitle).
				refuse(feov.Internal))
		})
		// A SECTION OUT OF ORDER IS REFUSED: some sittings write one, and the tool refuses each.
		r.maybe(20, func() { r.orderRefused(seatID) })
		// THE ONLY WRITE PATH to blue/report.md, driven end to end through the real binary.
		// It swaps the seeded edit-target sentence between two phrasings, so a valid unique
		// --quote exists whichever way the previous edit left the file — no state to thread.
		//
		// --answers carries the PROVENANCE (#267): the gap this edit responds to. Sent when
		// the board has an open gap, omitted otherwise, so BOTH validation branches run —
		// the reference check and the legal no-gap edit. The --reason deliberately names no
		// gap: prose naming a real gap with --answers empty is REFUSED, and this drive must
		// exercise the path that is allowed to succeed.
		r.maybe(45, func() {
			cur, err := record.RenderRun(r.run())
			if err != nil {
				return
			}
			oldSpan, newSpan := "rising over time", "climbing sharply"
			if !strings.Contains(string(cur), oldSpan) {
				oldSpan, newSpan = newSpan, oldSpan
			}
			if !strings.Contains(string(cur), oldSpan) {
				return // an anchor landed mid-span; skip rather than force a mis-quote
			}
			// The anchors standing at the span's end are quoted and carried, or left out of both.
			run := r.edgeRun(cur, oldSpan)
			// THIS DRIVE NO LONGER CLAIMS TO ANSWER A GAP.
			//
			// It used to pick a random open gap for --answers, and the scenario oracle caught it
			// on its first run: 5 of 60 seeds attached provenance to a gap whose directive said
			// blue does nothing. Two writers disagreed about who had repaired what — which is
			// exactly the defect --answers exists to make impossible, reproduced inside the fake.
			//
			// Answering a gap is blueRespondTo's job, one decision per gap, from the directive.
			// What remains is an UNATTRIBUTED edit: blue sharpening its own prose, which is real
			// and must stay legal (--answers' own help says to omit it when no gap is answered).
			edit := r.do("edit", seatID).
				set("--quote", oldSpan+run).
				set("--new", newSpan+run).
				set("--reason", "fuzz edit: sharper phrasing, answering no gap")
			keyed := r.coin(40)
			if keyed {
				edit.set("--key", contentKey("E", []string{oldSpan + run, newSpan + run}))
			}
			if _, ok := edit.admit(); ok && keyed && r.coin(30) {
				r.retryKeyed(edit.args, "--new", newSpan+" again"+run)
			}
		})
		// #277: settle a claim by COMPUTING it. The program is written into a bundle of its own and
		// the tool runs it twice in fresh copies — so this drives the real interpreter, the store,
		// the anchor splice and the reproducible/variant grading, not a stub.
		// OWEDCOMPUTATIONSEED'S BLUE PROVES ONLY computeOwed's: a drawn computation the owner must check
		// makes its sitting productive, and the run needs it barren three sittings running.
		r.maybe(35, func() {
			if r.forceOwedComputation {
				return
			}
			body := "console.log('fuzz computation for " + seatID + "');"
			drifts := r.coin(25)
			if drifts {
				body = "console.log(Math.random());" // moves between the runs: `variant`, with its invariant
			}
			dir, argv, err := r.writeBundle("fuzz-computation-"+seatID+".js", body)
			if err != nil {
				return
			}
			// SOME COMPUTATIONS BACK THE SENTENCE THE EDIT DRIVE REWRITES, as some citations do: anchored
			// only in the sentence no edit touches, no judged computation is ever reopened, and the
			// routing of a reopened computation to its owner (anchorOwnerOf) is unreached.
			quote, moved := r.sentenceOrEdited()
			pv := r.do("compute", seatID).
				set("--quote", quote).
				set("--dir", dir).
				set("--reason", "fuzz: computing rather than arguing").
				runs(argv)
			// OUTPUT THAT MOVES IS REFUSED UNTIL THE SEAT STATES WHAT HOLDS ACROSS THE RUNS, and an
			// invariant over runs that agreed is refused: the drive states one exactly when it drifts.
			if drifts {
				pv.set("--variance", "every run prints one number in [0, 1)")
			}
			// ANSWER a real gap most of the time: a computation check closes only on a computation
			// that names it, so without this the guard would only ever be seen refusing.
			// Only of a gap whose subject the computation changes.
			if len(open) > 0 && r.coin(70) {
				if g := pick(r.rng, open); r.evidenceAnswers(g, quote) {
					pv = pv.set("--answers", g)
				}
			}
			// THE KEY NAMES THE COMPUTATION, everything it states with the program's body: a retry of the
			// same act under it is idempotent, and the record refuses a key naming another.
			if r.coin(40) {
				pv.set("--key", contentKey("P", append(slices.Clone(pv.args), body)))
			}
			_, ok := pv.admit()
			noteMovedQuote("compute", moved, ok)
		})
		r.maybe(30, func() { r.retireDrawnAnchor(seatID) })
		// BLUE'S DRAWN PURE CUT OF A CITED SENTENCE goes through cutCitingFirst (L6).
		r.maybe(10, func() { r.drawnCitedCut(seatID) })
	case "bench":
		// run-end certification statement — the bench's, additive (a recorded opinion).
		r.maybe(45, func() {
			r.do("certify", seatID).set("--reason", "fuzz certification statement from "+seatID).admit()
		})
		// A DECLARATION MOVES NO GAP, which is why the coverage walk would otherwise never reach it:
		// every other bench act names something. It is ABOUT an open gap most of the time, declared
		// with --ids — the gap's id bare, or as the report's anchor token in the holding's prose,
		// which is never read for one — so every later work list states that gap's board status
		// beside it as the gap moves, and the declarations oracle in runOne holds each list to the
		// board. Now and then it names a gap nobody minted, which the write refuses.
		r.maybe(35, func() {
			holding := "fuzz holding: a term is construed this way for the rest of the run"
			c := r.do("declare", seatID)
			if len(open) > 0 && r.coin(70) {
				id := pick(r.rng, open)
				named := id
				if r.coin(50) {
					named = anchor.Token(id)
				}
				holding = named + " remains open; " + holding
				about := id
				if r.coin(10) {
					about = "G-ffffffff"
				}
				c = c.set("--ids", about)
			}
			c = c.set("--reason", holding)
			if _, err := c.result(); err == nil {
				r.mu.Lock()
				r.declared++
				r.mu.Unlock()
			}
		})
	}
}

// envelopeFor performs the seat's tool acts and returns the envelope debate.js expects. The
// randomisation here is what drives debate.js's control flow: red's verdict and gap count
// decide whether the loop continues, deadlocks, or terminates.
func (r *runner) envelopeFor(seatID, prompt string) map[string]any {
	switch {
	case strings.HasPrefix(seatID, "blue-synthesize"):
		r.sit("blue", seatID)
		r.synthesize(seatID)
		// EVERY PART WITH NO COVERAGE IS COVERED: each is a blocking item on the synthesizer's work list.
		// A question the frontier left unsplit is split first, so a chain that wants blue absent finds
		// nothing of the question's to ready blue-respond on.
		r.splitQuestion(seatID)
		r.coverQuestionParts(seatID)
		// EVERY INQUIRY THE LANES LEFT OPEN gets a fate: each is a blocking item on the synthesizer's
		// work list.
		r.synthesizerSettlesLeftOpen(seatID)
		r.extras("blue", seatID, nil)
		// A FORCED CHAIN THAT WANTS BLUE ABSENT HAS ITS FIRST PLAN WITHOUT BLUE: an inquiry the
		// synthesis leaves open readies blue-respond on the first plan, and later plans ready it on the
		// gaps the first epoch mints, so the synthesizer settles every one (chainWantsBlueAbsent).
		if r.chainWantsBlueAbsent() {
			r.settleOpenInquiries(seatID)
		}
		// THE BASE PHASE ENDS with the inquiry every lane settled open or settled by the synthesizer,
		// and no lane's fate on it after the lanes disagreed.
		r.sharedInquiryEndsBase(seatID)
		// A forced run's seats file no petition: a petition readies the bench (see chairEnvelope).
		if !r.forcedVerdict() {
			r.maybePetition(seatID)
		}
		// THE ENVELOPE RELAYS NOTHING THE RECORD HOLDS: no claim count and no attestation of what the
		// sitting put on the record (TestNoEnvelopeRestatesARecordFact).
		return map[string]any{}

	case strings.HasPrefix(seatID, "red-chair"):
		// BLUE'S HALF OF THE SCREEN ARM LANDS BEFORE THE CHAIR'S REGISTER: the register opens epoch 1,
		// which under limitSeed's limit of 2 is the epoch that holds blue out.
		r.screenBeforeHeldOut()
		r.sit("chair", seatID)
		r.planThisSitting = r.dispatchNext(seatID)
		plan := r.planThisSitting
		standing := map[string]bool{}
		for _, d := range r.standingDocketings("") {
			standing[d.ID] = true
		}
		r.mu.Lock()
		r.planEpoch, r.planLimit = planEpochs(plan)
		r.standingAtPlan = standing
		r.mu.Unlock()
		r.tallyOwed(plan)
		r.tallyTrifleRoutes(plan)
		r.tallyLensTurns(plan)
		r.tallyReadingReadied(plan)
		r.mu.Lock()
		r.blueSatSincePlan = false
		r.mu.Unlock()
		// THE CHAIR RUNS THE DEBATE AND MINTS NOTHING (plans/roundless.md §III.B.3). Every act
		// this branch used to perform on the board — evaluating repairs, closing, minting fresh
		// gaps through a lens it picked — is the LENS's now and lives in the lens branch below,
		// where the seat that performs it is the seat that is sitting. What is left here is what
		// only the chair does: sample the archive, keep the inquiries
		// reviewed, record the verdict the board permits, and argue a PASS it withholds.
		//
		var responses []map[string]any
		r.extras("chair", seatID, r.openGaps())
		r.carryPrior(seatID)
		permitted, _ := plan["pass_permitted"].(bool)
		// THE BENCH OVERRULED THE CHAIR'S LAST POSITION: this sitting decides on the PASS. A position
		// here would withhold it on the same objection again and is refused; the verdict follows.
		overruled := r.takeOverruled()
		// A re_ready BEARING READIED A LENS: the plan before it stands no longer, so the chair asks again
		// (chairEnvelope) and this sitting decides nothing on the PASS.
		if r.takeReReadied() {
			return r.chairEnvelope(seatID, false, "", responses)
		}
		if overruled != "" && permitted && r.coin(50) {
			r.repeatedPositionRefused(seatID, overruled)
		}
		// A CHAIR MAY WITHHOLD A PASS THE BOARD PERMITS, and its position then says why — the one
		// sitting the position is owed at (record.PositionSittings). The bench hears it next. Drawn
		// rarely, never where an overruling decided the objection, and in a forced run only where it
		// is forced to a position and its ruling's route fits the epoch limit (withholds).
		if epoch, maxEpochs := planEpochs(plan); permitted && overruled == "" && r.withholds(epoch, maxEpochs) {
			r.chairPosition(seatID, true)
			return r.chairEnvelope(seatID, false, "", responses)
		}
		// A PASS A LENS'S READING DEBT HOLDS IS REFUSED NAMING THE READING (passRefusedOnReadingDebt).
		r.passRefusedOnReadingDebt(seatID, plan)
		if permitted {
			if out, err := r.exec("--json", "verdict", "--seat-id", seatID); err == nil {
				r.chairPosition(seatID, false)
				return r.chairEnvelope(seatID, true, out, responses)
			} else {
				// A PASS THE BOARD PERMITS AND THE GATE REFUSES is the chair's own duty undone —
				// an unruled motion, a spot-check owed — and
				// the run then ends UNVERIFIED with the plan saying nothing about why. Kept on
				// the outcome so the sweep's exit tally names it.
				// exec's error is "<args>: exit status N\n  <the tool's message>" — the message
				// is the second line.
				msg := err.Error()
				if i := strings.IndexByte(msg, '\n'); i >= 0 {
					msg = firstLine(strings.TrimSpace(msg[i+1:]))
				}
				over := ""
				bl, berr := record.PassBlockers(r.runHandle)
				for _, b := range bl {
					if !b.ChairOwned() {
						over = fmt.Sprintf("%s %q, owned by %q", b.Kind, b.Subject, b.Owner)
						break
					}
				}
				r.mu.Lock()
				r.lastPassRefusal = msg
				if over != "" && r.passOverAnotherSeat == "" {
					r.passOverAnotherSeat = over
				}
				if berr != nil && r.passBlockersErr == "" {
					r.passBlockersErr = berr.Error()
				}
				r.mu.Unlock()
			}
		}
		// THE VERDICT IS THE PASS ALONE: a sitting that records none relays no verdict. Where its
		// plan permitted the PASS and the gate refused it, the position is still owed.
		r.chairPosition(seatID, permitted)
		return r.chairEnvelope(seatID, false, "", responses)

	case strings.HasPrefix(seatID, "blue-respond") && strings.Contains(prompt, closingsOnlyClause),
		strings.HasPrefix(seatID, "red-lens") && strings.Contains(prompt, closingsOnlyClause):
		// A SITTING FOR THE PARTY'S CLOSINGS ALONE (record.requireClosingsOnlySitting): the final epoch's,
		// and blue's in the epoch that holds it out. No lens audits an act after it.
		return r.closingsOnlySitting(seatclass.RoleOfSeat(seatID), seatID)

	case strings.HasPrefix(seatID, "blue-respond"):
		r.remandHeldBeforeRegister()
		r.sit("blue", seatID)
		r.docketedOffTheList("blue", seatID)
		// BLUE ANSWERS WHAT THE PLAN ENGAGED IT ON, not every open gap: the record dispatched blue
		// for exactly these. Closings are owed on the docketed gaps, which the plan also names.
		// AND THE BOARD IS AUTHORITATIVE, as blue's prompt says: the plan engaged blue on a gap
		// as the epoch opened, and the lens sat first — so a gap the plan names may have been
		// closed by its originator before blue sits, and an act on it (a proposed regrade, an edit
		// answering it) is refused as an act on a closed gap. Blue works what is still open.
		engaged := r.engaged(seatID)
		r.mu.Lock()
		again := r.againOn
		r.againOn = nil
		r.mu.Unlock()
		if again != nil {
			engaged = again // the engine sits blue again on the gaps the tool engaged it on, not the plan's
			r.mu.Lock()
			r.blueAgain++
			r.mu.Unlock()
		}
		stillOpen := map[string]bool{}
		for _, id := range r.openGaps() {
			stillOpen[id] = true
		}
		var open []string
		for _, id := range engaged {
			if stillOpen[id] {
				open = append(open, id)
			}
		}
		r.queueHolds(seatID)
		r.fileClosings(seatID) // its closing on each docketed gap it owes one on
		// THE ESCALATION ROUTE IS A PARTY'S. The dispatch dockets a gap at impasse; a party may
		// file the docket motion itself, earlier, and the bench is readied for it. Driven here
		// so `motion docket file` — a verb the dispatch's own docketing left unreached — is a
		// path a seat actually takes.
		// A GAP ITS CLOSING WAS FILED ON THIS SITTING IS REFUSED: docketed again, it would owe a second
		// closing this sitting cannot file.
		// A FORCED RUN'S BLUE ESCALATES NOTHING BY HAND, here or in escalateTrifle: a hand-filed
		// motion dockets a gap no impasse sent to the bench, and the bench's remand of it readies its
		// lens and blue for one more exchange, whose edit moves the head and readies again every lens
		// that owes. Traced on the forced-VERIFIED test: every material gap closed by epoch 4, and blue
		// escalated two gaps that are not material, one after the other, each remanded — the run hit
		// the epoch limit on the second remand's exchange and ended CEILING.
		// NOT ON A GAP WHOSE SCENARIO IS A DISPUTE: a gap holds one proposal at a time, and blue's close
		// would stand where the scenario's proposed regrade goes.
		closable := slices.DeleteFunc(slices.Clone(open), func(id string) bool {
			d := r.scenarioOf(id)
			return d == dirDisputeWon || d == dirDisputeLost || d == dirParty
		})
		if len(closable) > 0 && !r.forcedVerdict() && r.coin(15) {
			id := closable[r.rng.Intn(len(closable))]
			// BLUE PROPOSES THE CLOSE IT ARGUES FOR. A gap holds one proposal at a time, and a proposal
			// waits for the gap's first counted exchange: each refusal is driven where it stands.
			args := proposeCloseArgs(seatID, id, "not_a_defect",
				"fuzz: "+id+" is not converging in the exchange and is the bench's to settle")
			// THE ANCHORS IT VERIFIED THE CLOSE WITH, on a coin: a citation on the record.
			if c := r.someCitation(); c != "" && r.coin(30) {
				args = append(args, "--anchor", c)
			}
			switch {
			case r.closedThisSitting(seatID, id), r.beforeTheBench(id):
				r.refuse(feov.Conflict, args...)
			case !r.exchanged(id):
				_, err := r.exec(withJSON(args)...)
				noteEither(args, "blue's proposal on a gap the record held unexchanged when read", err == nil)
			default:
				// A RULING THAT LEFT THE GAP OPEN (one on a grade) places its tombstone, which bars every
				// proposal on the gap until a reword ends it: that refusal is the record's answer, counted.
				out, err := r.exec(withJSON(args)...)
				if env, ok := refusalEnvelopeIn(out); err != nil && ok && env.Code == string(feov.Conflict) && strings.Contains(env.Error, tombstoneStands) {
					r.countGate("estopped_refused:close")
					break
				}
				if err != nil {
					r.admitFresh(id, args...)
				}
			}
		}
		r.partyBlue(seatID)
		if !r.forcedVerdict() {
			r.escalateTrifle(seatID)
			r.reconsider(seatID)
		}
		// THE AUTHOR'S OWN ACTS ON THE LENSES' GAPS: its proposal on one (proposeAsAuthor), its dispute
		// of one its raiser regraded while blue sat (disputeMovedGap), and its concession of a docketing
		// by taking the raiser's text (concedeByAccept).
		r.proposeAsAuthor(seatID)
		r.disputeMovedGap(seatID)
		r.concedeByAccept(seatID)
		r.extras("blue", seatID, open)
		// THE FORCED FATE TURN'S ANSWER comes before the sitting's other fates, so it is a fate of its own.
		r.changeFateForTurn(seatID)
		// THE VOICE LENS'S GAP ABOUT AN INQUIRY'S ACCOUNT is answered by recording the fate again.
		r.answerComposedGap(seatID)
		// EVERY OPEN INQUIRY GETS A FATE THIS SITTING: each is a blocking item on blue's work list.
		r.settleOpenInquiries(seatID)
		// SO DOES THE QUESTION: split where it has no part, and every part with no coverage covered.
		r.splitQuestion(seatID)
		r.coverQuestionParts(seatID)
		// ONE DECISION PER GAP, TAKEN FROM THE GAP. Each open gap carries the scenario it was
		// minted with; blue reads it back off the board and does what it says. This replaces a
		// blanket 40%-per-gap dispute roll plus a 50% verbatim-apply coin, neither of which
		// looked at what red had actually asked for.
		r.presented.add(open...)
		r.blueRespondTo(seatID, open)
		r.maybePetition(seatID)
		r.dischargeOwed(seatID)
		// AFTER ACTS, THE SAME SITTING: a gap blue answered is off its queue, and one it did not is on it.
		r.queueHolds(seatID)
		return map[string]any{}

	// THE BENCH IS ONE SEAT ASKED FOUR QUESTIONS, so `seatID` no longer discriminates its sittings:
	// every bench prompt renders `SEAT_ID: judge`. Routing on the id sent the petition sitting and
	// the assembly down the adjudication arm, which returns `{dispositions, log}` — `hearPetitions`
	// then iterated `sitting.rulings` and the engine died with "Cannot convert undefined or null to
	// object". 40 of 40 fuzzed runs failed, and a plain `go test` SKIPS this suite, so it read green
	// in PR CI and was red on a tag.
	//
	// THE QUESTION IS IN THE PROMPT, WHERE THE SEAT READS IT. It was recovered from the prompt's
	// opening WORDS through seatclass.ClassifySeat — which answered both "who sat" and "which
	// sitting" from one table. It no longer answers the second: the bench is one seat id and the
	// occasion is a field on its register (#1100), so ClassifySeat returns `judge` for all four
	// sittings by design. A backend that kept asking it got one envelope shape for every bench
	// sitting and reproduced this exact failure.
	//
	// This reads the OCCASION recordClause writes into the prompt — the same word a real bench seat
	// is told and types at `register` — so the fuzz stands in for the seat instead of guessing at it.
	case debatejs.OccasionOf(prompt) == "position":
		// THE CHAIR'S POSITION ON A PASS IT WITHHELD: the bench rules it, and its envelope carries
		// only a halt.
		r.sit("bench", seatID, debatejs.OccasionOf(prompt))
		r.rulePositions(seatID, "position")
		return map[string]any{}

	case debatejs.OccasionOf(prompt) == "petition":
		r.sit("bench", seatID, debatejs.OccasionOf(prompt))
		// THE FORCED-UNVERIFIED SHAPE TRIES TO END RULING NOTHING, and the record refuses its envelope
		// naming the petitions it was convened for: a petition sitting cannot end with one standing,
		// so it then rules them like any other. The run's UNVERIFIED exit is blue's failed sittings.
		if r.forceUnverified {
			r.envelopeRefusedEarly(seatID, "motion ")
		}
		return r.rulePetitions(seatID) // rule every pending petition (petition-rule events + envelope rulings)

	case strings.HasPrefix(seatID, "judge") && debatejs.OccasionOf(prompt) != "assemble": // adjudication + terminal
		r.sit("bench", seatID, debatejs.OccasionOf(prompt))
		r.mu.Lock()
		r.benchOccasion = debatejs.OccasionOf(prompt)
		r.mu.Unlock()
		// THE BOARD'S OPEN GAPS, for a declaration to name: the bench is engaged on no gap of its
		// own here, so this list is the only one that gives a fuzz holding a gap to write about.
		r.extras("bench", seatID, r.openGaps())
		// THE TERMINAL SITTING RULES WHAT STILL STANDS whose gavel is the bench's: the petitions,
		// and the docket motions — a gap docketed at the sitting that reached the epoch limit was
		// dispatched to nobody, and `bench outcome` refuses while its motion stands.
		if debatejs.OccasionOf(prompt) == "terminal" {
			r.rulePending(seatID, "terminal")
			r.rulePositions(seatID, "terminal")
			if r.forceBlueFails {
				// THE TERMINAL SITTING THAT FAILS LEAVES ITS DOCKET TO THE ASSEMBLY, whose register dockets
				// what stands and whose bench rules it: blueFailsSeed's, whether or not its last plan convened one.
				return nil
			}
			r.ruleStandingDockets(seatID)
		}
		// THE BENCH RULES ON WHAT HAPPENED, not on a coin. A gap reaches the docket because
		// its scenario left it open, and the scenario says why: a LOST dispute is a contest
		// red refused and the bench settles it; an IGNORE is blue owing work, which is what
		// `remanded` means — "the material needs another exchange", stated as a decision.
		// THE BENCH RULES THE DOCKET, which the plan names: a gap reaches it at impasse, once per
		// docketing. A remanded gap goes back for one more exchange and, still at impasse, is
		// docketed again; a second remand is refused, and the bench closes it; a disposed one leaves
		// the board. There is no run-level deadlock for the
		// bench to declare any more (plans/roundless.md §III.B.2): impasse is per gap and the
		// record counts it, so the envelope carries only the resolutions.
		// THE BENCH RULES WHAT IT WAS ENGAGED ON — the plan's fresh docket AND the gaps a party
		// escalated by hand, which stand docketed before impasse; iterating the fresh docket alone
		// left the hand-filed motions unruled, and a bench that sat and ruled nothing is not
		// re-readied for them.
		// THE BENCH'S ENVELOPE CARRIES NOTHING: every ruling is on the record, and each later seat
		// reads it there (its work list's estopped rows and the remand's items), never from the engine.
		r.benchRulesDocket(seatID)
		return map[string]any{}

	case debatejs.OccasionOf(prompt) == "assemble":
		r.sit("bench", seatID, debatejs.OccasionOf(prompt))
		r.mu.Lock()
		r.benchOccasion = "assemble"
		r.mu.Unlock()
		// THE VERDICT IS READ, NOT INVENTED. debate.js computes the terminal outcome and TELLS
		// the assembler ("Debate outcome: <verdict> after N round(s)") — exactly as a real seat
		// is told. The fake used to ignore that and draw from a hat, so `bench outcome --as`
		// could record a verdict contradicting the engine's own computation, and no oracle had
		// ever checked that a board with open gaps yields UNVERIFIED or a closed one VERIFIED.
		// The single most consequential value the engine emits was uncorrelated with everything
		// upstream of it.
		verd := "UNVERIFIED"
		if m := outcomeRe.FindStringSubmatch(prompt); m != nil {
			verd = m[1]
		}
		// AFTER A PASS THE PROMPT NAMES BOTH OUTCOMES A PASS DERIVES, and the record says which.
		if strings.Contains(prompt, "VERIFIED or QUALIFIED") {
			verd = r.stampWord()
		}
		if r.forceHalt {
			verd = "HALTED" // a halted run's terminal outcome is HALTED (debate.js computes this)
		}
		// --reason is REQUIRED on outcome (#375): it is the run's terminal act, and every claim
		// or judgment act on this record carries its reasoning. Driving it without one leaves
		// `bench outcome` refused on every seed, which this sweep reports as a false green.
		oargs := []string{"outcome", "--seat-id", seatID, "--as", verd,
			"--reason", "fuzz: the run reached " + verd + " and the bench recorded how it ended"}
		// HOW THE RUN ENDED IS THE VERDICT'S TO SAY. The `--ended` modifier that used to trail it
		// (two 40% coins once, then read off this prompt) is retired with the roundless record:
		// CEILING is derived from the board, deadlock is per gap, and the verdict read from the
		// prompt three lines up is the whole terminal fact.
		//
		// A PETITION FILED AFTER THE LAST PLAN has had no sitting, and `bench outcome` refuses while
		// it stands; the assembling bench holds the gavel, so it rules it first, as the refusal says.
		// So with a DOCKET MOTION FILED AFTER THE LAST PLAN: a stop that lands mid-turn (blue's failed
		// sittings in a row, debate.js seatStop) follows a seat that filed one after the plan whose
		// blockers convene the terminal sitting, so no sitting was convened for it.
		// A RESUMED ASSEMBLY SITTING FINDS THE OUTCOME ITS FAILED ONE STAMPED, and goes on to
		// assemble: the record is closed to seat acts once the outcome stands, so neither the ruling
		// nor the outcome is driven again.
		stamped, err := record.RecordedOutcome(r.run())
		if err != nil {
			r.noteActErr("the assembly could not read whether the outcome stands: " + err.Error())
		}
		if stamped == "" {
			if !r.forceHalt {
				r.rulePending(seatID, "assemble")
				if r.forceBlueFails {
					r.ruleStandingDockets(seatID)
				}
				for _, id := range r.docketingsHolding(r.docketsSinceTheLastPlan()) {
					r.ruleDocketAtExit(seatID, id)
				}
			}
			r.admit(oargs...)
		}
		// THE ASSEMBLY IS THE BENCH. `--seat-id assemble` was the seat that ran this verb; the bench
		// is one seat now and `assemble` is refused at the surface, so the call recorded nothing and
		// every fuzzed run failed on the missing assembly.
		r.admit("assemble", "--seat-id", "judge")
		open := len(r.openGaps())
		return map[string]any{"open_gaps": open}

	case strings.HasPrefix(seatID, "red-lens"):
		// A LENS FINDS AND MINTS; THE ORIGINATOR CLOSES (plans/roundless.md §III.B.3). The plan
		// dispatched this lens either ENGAGED — on gaps it minted that are open and below their
		// limits, which it now re-evaluates against blue's repair — or because it has never sat or
		// the head has moved since it sat. Either way it audits (the shared lens acts below the
		// fallthrough) and may put new gaps on the board.
		r.sit("lens", seatID)
		// THE LENSES' HALF OF THE SCREEN ARM LANDS IN EACH OWNER'S OWN SITTING under the plan that holds
		// blue out: an owner's sitting opened inside the chair's stands between the chair's dispatch and
		// the plan it asks for again at its envelope, which the record refuses as a sitting no register
		// opened, and one opened beside the owner's dispatched sitting races its register.
		r.screenAtLimit(seatID, r.planThisSitting)
		r.queueHolds(seatID)
		r.docketedOffTheList("lens", seatID)
		r.auditRead(seatID)
		r.checkAnchorOffers(seatID)
		r.mintBaringCitation(seatID)
		r.forcedSourceDemand(seatID)
		leftClosed := r.closeLifecycleLeftOpen(seatID)
		r.closeDocketed(seatID)
		// AFTER ACTS, THE SAME SITTING: what it was handed moves only where its acts discharged it.
		r.queueHolds(seatID)
		r.lensMovesBenchAxis(seatID)
		r.partyLens(seatID)
		engaged := slices.DeleteFunc(r.engaged(seatID), func(id string) bool { return id == leftClosed })
		for _, id := range engaged {
			// THE PLAN NAMED ITS GAPS OPEN, AND THE RECORD SAYS WHICH STILL ARE, read at each act
			// (openOnRecord).
			if !r.openOnRecord(id) {
				continue
			}
			// A GAP ABOUT THIS LENS'S GAP IS THIS LENS'S TO ANSWER AS ITS AUTHOR, by an act on its own gap
			// naming it, never by an act on the gap itself; and its own gap, while a gap about it is
			// docketed, is locked to every act but the take of that gap's statement (authorTakesGapOnGap).
			if _, author := r.subjectOfGapOnGap(id); author == seatID || r.lockedByGapOnGap(id) || r.playsParty(id) || r.playsGapOnGap(id) {
				continue
			}
			if r.closesOverClosedSubject(seatID, id) {
				continue
			}
			d := r.scenarioOf(id)
			if r.presented.has(id) {
				r.evaluated.add(id)
			}
			// BLUE SITS AFTER THE LENSES IN AN EPOCH, so a gap the plan engages both on has not
			// been answered yet the first time the lens sees it: closing it then is red closing
			// on nothing — which is exactly what left `--answers`, verbatim application and the
			// estoppel guard undriven across forty runs. A lens closes a gap blue has SAT on.
			switch {
			case satisfied(d) && r.presented.has(id):
				r.closeGap(seatID, id)
			case d == dirCompute && r.reproduced.has(id):
				r.closeGap(seatID, id)
			case d == dirDisputeWon && r.presented.has(id) && r.disputeFiled.has(id):
				// THE REGRADE BLUE PROPOSED IS DOCKETED AND THE BENCH SIDES WITH IT (docketAnswer): the
				// gap, no longer before the bench, is then its lens's to close.
				if !r.beforeTheBench(id) {
					r.closeGap(seatID, id)
				}
			default:
				// A GAP NEITHER MOVED NOR CLOSED IS A NULL TURN, which counts toward impasse; a
				// regrade is movement, so sample one — by the minter, which this seat is. EVERY
				// AXIS, not three of four: --complexity is spelled by its flag here.
				// An axis the bench holds locked is the lens's to keep, never to move (lensMovesBenchAxis
				// drives the move, to be refused).
				//
				// THE MINTER RESTATES ITS GAP'S WORDING NOW AND THEN (§III.B7): an amend of the acceptance
				// check, the field no voice check reads, on the gap's one id — the author's turn on the
				// amended demand.
				//
				// ON A GAP WHOSE PRESCRIPTION STANDS, every other amend restates the prescription instead
				// (amendFixTurn): verified against the report it lands on as the mint's --new is, over the
				// location the mint fixed. Its outcome is the draw's — an edit since the read may have taken
				// the location — and the tally counts both.
				r.maybe(8, func() {
					if cur, err := record.RenderRun(r.run()); err == nil {
						if gid, _, fn := r.proposalFor(id, cur); gid != "" && amendFixTurn.Add(1)%2 == 0 {
							args := []string{"amend", "--seat-id", seatID, "--id", id, "--fix-new", fn,
								"--reason", "amend-prescription-for-" + id}
							noteEither(args, "the minter's restated prescription, verified against the report it lands on", r.drawnFresh(id, args...))
							return
						}
					}
					r.admitFresh(id, "amend", "--seat-id", seatID, "--id", id, "--acceptance-check", "fuzz: the check for "+id+", restated",
						"--reason", "amend-basis-for-"+id)
				})
				r.maybe(30, func() {
					held := r.benchGrades(id)
					keep := func(dim string) string {
						if g, ok := held[dim]; ok {
							return g
						}
						return r.gradeOn(dim)
					}
					// A LOCKED AXIS THE GAP HOLDS NO GRADE ON is kept by not stating it: currentGrade
					// reads it "", which no grade flag takes.
					args := []string{"regrade", "--seat-id", seatID, "--id", id, "--reason", "regrade-basis-for-" + id}
					for _, d := range []string{pick(r.rng, regradeDims), "complexity"} {
						if g := keep(d); g != "" {
							args = append(args, "--"+d, g)
						}
					}
					if len(args) > 6 {
						r.admitFresh(id, args...)
					}
				})
			}
		}
		r.auditComposedSources(seatID)
		r.staleOnASubject(seatID)
		r.raiseGapOnGap(seatID)
		r.closeTakenGapOnGap(seatID)
		r.mintAboutFateSection(seatID)
		r.mintHeldTrifle(seatID)
		r.closeNamedOnTurn(seatID, engaged)
		fresh := r.rng.Intn(3)
		if len(engaged) > 0 {
			fresh = r.rng.Intn(2) // an engaged sitting mostly works its own gaps
		}
		// A FORCED-UNVERIFIED RUN'S FIRST-EPOCH LENSES EACH MINT, so its board holds a gap blue disputes
		// whatever the draw: a run that minted nothing would have nothing to hold the PASS.
		if r.forceUnverified {
			fresh = max(fresh, 1)
		}
		for range fresh {
			// A LENS RUNS OUT OF DEFECTS, AND THE DRIVER HAS TO SAY SO. A lens that draws fresh mints
			// at every sitting mints again after every close and the run never converges: measured on
			// this sweep, 35 of 40 runs ended CEILING, 27 at the epoch limit, and the forced-VERIFIED
			// run with them. fuzzLensStock bounds the mints that land.
			if r.landedMints(seatID) >= fuzzLensStock || !r.mintsFresh(seatID) {
				break
			}
			r.mint(seatID)
		}
		// THE FIRST WAVE'S RACE: parallel lenses each read the board before their siblings minted.
		// Half the first-epoch lens sittings mint a gap of a class already open on a subject.
		if !r.forceUnverified && !r.forceVerified && !r.forceEstoppel && r.mintsFresh(seatID) && r.firstEpoch() && r.coin(50) {
			r.mintOverOpen(seatID)
		}
		if r.forceEstoppel {
			r.mintEstopped(seatID)
		} else if r.mintsFresh(seatID) {
			r.maybe(35, func() { r.mintEstopped(seatID) })
		}
		fallthrough
	default: // frontier, blue lanes, red lenses — register, and lenses record onto the channel
		if seatID != "" {
			// THE DEFAULT IS lens, SO EVERY MAPPING MISS IS A SILENTLY UNREGISTERED SEAT.
			// `frontier` is a BLUE seat (roles.go: blue owns blue-*, frontier) and was mapped
			// to lens here, so its register was REFUSED once per run, in every run, and that
			// seat's whole path went unexercised behind a green sweep. Found by the execution
			// tally (lens register: exactly 60 refusals across 60 runs — one per run is a
			// pattern, not noise).
			// The role is the roster's answer now (a lane is its own role), never a prefix read.
			r.register(seatclass.RoleOfSeat(seatID), seatID)
			switch {
			case strings.HasPrefix(seatID, seatclass.LaneSeatPrefix):
				r.lanePart(seatID)
			case strings.HasPrefix(seatID, "frontier"):
				r.frontierReadsNoPart(seatID)
				// THE FRONTIER SPLITS THE QUESTION: the split is a blocking item on its work list.
				r.splitQuestion(seatID)
				// AND PROPOSES THE INQUIRY EVERY LANE SETTLES at a fate of its own (lanesdisagree_test.go).
				r.frontierProposesShared(seatID)
			}
			// The non-prose lens channel is the RECORD: every red lens records its readings and
			// mints its gaps there (ids TOOL-assigned). This is the ONLY harness that drives that
			// path end to end through the real debate.js + binary, so it must actually exercise it.
			// RED RE-RUNS a recorded computation (#277) — the one audit that does not end in believing
			// bytes someone else chose.
			// RED RE-RUNS THE COMPUTATION FOR THE GAP IT IS AUDITING, and the result is what red
			// closes on. It used to pick ANY computation on the record at 35% with no connection to
			// the gap, AFTER red had already closed it — reproduction decorating a decision
			// instead of earning it. Nothing would have noticed if reproduce returned garbage.
			r.recomputeOpenComputations(seatID)
			if strings.HasPrefix(seatID, "red-lens") {
				// READINGREMOVALSEED'S LENS LEAVES ITS DEBTS until blue remedies them (removalLensLeaves).
				if r.removalLensLeaves(seatID) {
					r.leaveDebt(seatID)
				}
				// AN UNCHECKED CITATION OR COMPUTATION IS CHECKED, EVERY ONE THE OWNER'S SITTING OWES: its
				// item blocks the owner's envelope. A citation is verified at its anchor — read, or
				// found `unreachable`, which leaves it on a failed check whose gap answerFailed
				// mints; a computation is judged, sound or unsound, and re-run by
				// the sha256 its row carries. The anchor's owner alone drives it, as the seat whose
				// work list holds the item — the evidence lens a citation, the run's computation owner a
				// computation: seven lenses each re-running a computation per sitting put the longest runs at
				// the sweep's ten-minute limit.
				//
				// THE FORCED-VERIFIED RUN CHECKS EVERY ONE, AND READS EACH. The owner is readied once
				// per head move, so an item its sitting leaves holds the PASS until the report moves
				// again, and the run that exists to write VERIFIED ends UNVERIFIED on a coin.
				// A COMPUTATION IT JUDGED UNSOUND IS CARRIED TO BLUE BY ITS GAP, and judged again once carried.
				r.answerFailed(seatID)
				// ITS CLOSING ON EACH GAP OF ITS OWN THAT IS DOCKETED: the lens is one of the gap's two parties.
				r.fileClosings(seatID)
				// AND, AS THE AUTHOR OF A GAP ABOUT ITS GAP, ITS TAKE OF THAT GAP'S STATEMENT, after its own
				// closing: it waits for the statement of a raiser sitting beside it (raiserStates).
				r.authorTakesGapOnGap(seatID)
				r.partyTakes(seatID)
				// EVERY SETTLED INQUIRY NO CHECK STANDS ON IS CHECKED BY ITS OWNER: its item blocks the
				// owner's envelope. Every other lens drives the owner's refusal.
				r.checkInquiries(seatID)
				// EVERY COVERED PART NO CHECK STANDS ON IS CHECKED BY ITS OWNER, as an inquiry is.
				r.checkQuestionParts(seatID)
				// A GAP BELOW MATERIAL ABOUT A CHECKED INQUIRY makes the owner's check owed again.
				r.unseatInquiryCheck(seatID)
				// FOUND-AGAINST SEED'S CHAIN, before the owed checks: its reading checks the citation it
				// reads, so the owed loop below finds it read this sitting.
				r.forcedDebtChain(seatID)
				if seatID == "red-lens-evidence" || seatID == computationOwner {
					var owed []anchorRef
					for _, it := range r.unchecked() {
						if it.Sha != "" && seatID == computationOwner || it.Sha == "" && seatID == "red-lens-evidence" {
							owed = append(owed, it)
						}
					}
					// EVERY ONE, because each is owed: an unchecked anchor's item blocks its owner's
					// envelope, so an item this sitting leaves refuses it. What is drawn is the result.
					//
					// A FAILED CHECK ONE TIME IN TEN. Each starts a chain — the reader's gap, blue's
					// remedy, a fresh check — and drawn at even odds over every owed anchor the chains
					// outran the sweep's time limit; the archive holds two unreachable readings in 31
					// runs. A run forced to a verdict reads every one, and judges no computation
					// unsound (owedCitationReading, judgement).
					for _, it := range owed {
						// A FORCED CHAIN'S COMPUTATION IS ITS OWN DRIVE'S: judgeToReopen and judgeUnsound judge
						// it below, and dischargeOwed clears any they leave before the envelope.
						if it.Sha != "" && r.forcedChainComputation(it.Anchor) {
							continue
						}
						if !r.firstThisSitting(seatID, it.Anchor) {
							continue
						}
						if it.Sha != "" {
							as := "sound"
							if r.judgement() == "unsound" && r.coin(20) {
								as = "unsound"
							}
							r.do("reproduce", seatID).set("--anchor", it.Anchor).set("--as", as).
								set("--reason", "fuzz: read the script against the sentence as it now stands").admit()
						} else if r.isNotTheWorkCite(it.Anchor) {
							// THE COPY THAT IS NOT THE WORK IS READ AND READS NOTHING (readNotTheWork).
							r.readNotTheWork(seatID, it.Anchor)
						} else {
							// A FORCED CHAIN'S CITATION IS READ AND STANDS (forcedChainCitation): an
							// `unreachable` reading leaves it on a failed check, and blue's remedy
							// (fixFailed) retires it under the chain.
							as := "supports"
							if !r.forcedChainCitation(it.Anchor) {
								as = r.owedCitationReading()
							}
							r.do("verify", seatID).set("--anchor", it.Anchor).
								set("--as", as).set("--confidence", pick(r.rng, verifyConfidence)).
								set("--reason", "fuzz: read the sentence as it now stands against its source").admit()
						}
					}
				}
				// THE COMPUTATION OWNER JUDGES ONE COMPUTATION IT IS OFFERED, ON A COIN — so a judged computation can be
				// reopened by a later edit of its sentence, and so a run still ends with computations it was
				// offered and left, which hold it from retiring while they stand. A reopenedComputationSeed
				// run judges its forced computation first, and draws nothing doing it; so does the
				// unsoundComputationSeed run, judging its forced computation unsound.
				r.judgeToReopen(seatID)
				r.judgeUnsound(seatID)
				if seatID == computationOwner && r.coin(35) {
					if offered, err := anchorItemsOn(r.run(), seatID, "computation"); err == nil {
						if a, ok := r.coinJudgeTarget(offered); ok && r.firstThisSitting(seatID, a) {
							r.do("reproduce", seatID).set("--anchor", a).set("--as", r.judgement()).
								set("--reason", "fuzz: read the script against the sentence it backs").admit()
						}
					}
				}
				// ONE VERB, BOTH SUBJECTS, and the citation is a REAL one off the record: a lens reads
				// a citation blue made (--anchor), or a source it found that blue never cited (--url,
				// --title and the report's sentence as --quote). Only the citation's owner reads a
				// citation (citationToVerify); every other lens reads a source it found, which keeps the
				// axis driven from round 0 rather than only after the first cite lands.
				// ONE PAGE OF A CACHED PDF, for a citation with pages: the lens caches the served scan
				// unread and draws page 1, or asks for a page the one-page document does not have and
				// is refused. It records nothing either way.
				r.maybe(10, func() {
					out, ok := r.admit("fetch", "--seat-id", seatID, "--url", sourceURL("/scan.pdf"), "--ocr=false", "--json")
					var sum struct {
						Sha256 string `json:"sha256"`
					}
					if !ok {
						return
					}
					if json.Unmarshal([]byte(out), &sum) != nil || sum.Sha256 == "" {
						r.noteActErr("fetch --json of the scan names no sha256: " + firstLine(out))
						return
					}
					// PAGE 2 OF A ONE-PAGE SCAN IS REFUSED, uncoded, so the refusal is pinned by
					// difference: the same render of page 1 follows it and is admitted.
					if r.coin(25) {
						r.do("render-page", seatID).set("--sha", sum.Sha256).set("--page", "2").refuse(feov.Internal)
					}
					r.do("render-page", seatID).set("--sha", sum.Sha256).set("--page", "1").admit()
				})
				r.sourceQuoteRefused(seatID)
				r.pagelessPageRefused(seatID)
				// A LENS RUNS OUT OF SOURCES TO READ, as it runs out of defects (drawsReading): past its
				// stock of drawn readings a sitting reads only what it owes, so it can be barren and retire.
				if r.drawsReading(seatID) {
					outcome := verifyOutcomes[r.rng.Intn(len(verifyOutcomes))]
					// A READING THAT MINTS IS A FRESH GAP. A forced run mints at its first sitting only
					// (findsFresh), which is its bound, and owedComputationSeed's computation owner mints
					// nothing (mintsFresh); past its stock a lens's sittings draw no fresh mint. A reading of a
					// citation that would find against reads the source as backing instead, and a reading of
					// a source the lens found reads it as absent, which mints nothing.
					fresh := r.mintsFresh(seatID) && r.landedMints(seatID) < fuzzLensStock
					// A BRIDGE IS NAMED, AND ONE READING IN TEN NAMES NONE: the refusal, driven. Until this
					// run has seen the refusal, every supports_with_bridge reading names none, so the
					// sweep's bridge gate never rests on the coin: at one in ten, 40 runs drew none often
					// enough to fail it by chance.
					kindless := outcome == "supports_with_bridge" && (r.coin(10) || r.bridgeRefusalOwed())
					// THE KIND CYCLES OVER THE PROCESS'S BRIDGE-NAMING READINGS (nextBridgeKind), taken where
					// the flag is set, so every kind taken is a kind passed; a drawn kind left `summary`
					// undriven across a whole sweep by chance.
					axes := func(outcome string, c *cmd) *cmd {
						if outcome == "supports_with_bridge" && !kindless {
							c = c.set("--bridge", nextBridgeKind())
						}
						return c.set("--as", outcome).
							set("--confidence", verifyConfidence[r.rng.Intn(len(verifyConfidence))]).
							set("--reason", "fuzz: what the source actually says")
					}
					if anchor := r.citationToVerify(seatID); anchor != "" && r.coin(70) && r.firstThisSitting(seatID, anchor) {
						r.readCitation(seatID, anchor, r.citationReading(outcome, fresh), kindless, fresh, axes)
					} else {
						if outcome != "absent" && outcome != "unreachable" && !fresh {
							outcome, kindless = "absent", false
						}
						r.readFoundSource(seatID, outcome, kindless, fresh, axes)
					}
				}
				// THE ONE-GAP RULE OVER A READING'S GAP, both arms (crossArmMints), and ONE URL READ AGAINST
				// TWO SENTENCES (oneURLTwoSentences): the subject of a found source's reading is the sentence.
				r.crossArmMints(seatID)
				r.oneURLTwoSentences(seatID)
				// Red verifies a cited source by reading the CACHED bytes (#256): the same
				// `fetch` any seat uses. Driving it here is what makes the cache path — miss,
				// store, hit — real in the fuzz rather than unit-tested only.
				//
				// --ocr=false ALWAYS, AND THAT IS NOT A COVERAGE DODGE. The reading is local now
				// (plans/local-ocr.md) — no model, no network — but this sweep runs with no feov-ocr
				// helper beside its binary, and its synthetic sources are not scanned PDFs, so "on"
				// would exercise nothing while making the sweep's output depend on whether a helper
				// happened to be installed. Passing the flag drives the stated-refusal path and
				// satisfies the gate that every flag be exercised; the default (on) belongs to a
				// seat reading one real document, not to a fuzzer.
				// --via live IS DRIVEN; THE OTHER FIVE ARE NOT, AND THAT IS THE HERMETIC LINE.
				//
				// `live` takes the ordinary Resolve path against this sweep's own test server, so
				// naming it explicitly is a real drive of a real branch (the near-miss refusal
				// above runs, and `live` is checked against Vias() before the equality test picks
				// the local path). Every other backend — archive, oa, metadata, arxiv, auto —
				// reaches an EXTERNAL service through Recover, and a sweep that called them would
				// make 40 runs' worth of network requests to third parties and gain a green that
				// depended on their uptime. The flag is exercised; the backends are not this
				// gate's to prove.
				fetchArgs := []string{"fetch", "--seat-id", seatID, "--url", sourceURL("/" + seatID), "--ocr=false"}
				if r.coin(40) {
					fetchArgs = append(fetchArgs, "--via", "live")
				}
				r.admit(fetchArgs...)
				// --at DRIVES ITS REFUSAL, which is the only honest way to drive it here: it is
				// read on the non-live path alone, so a hermetic sweep cannot reach its success
				// case at all. It used to be a SILENT NO-OP on a live fetch — the date dropped,
				// today's page returned, success reported — and that is now a refusal, so this
				// exercises a path a seat will actually hit rather than standing in for one.
				r.maybe(20, func() {
					r.refuse(feov.Validation, "fetch", "--seat-id", seatID, "--url", sourceURL("/"+seatID),
						"--ocr=false", "--at", "20190101")
				})
				r.extras("lens", seatID, nil)
			}
		}
		// The author's proposals on this lens's gaps are its to take (takeProposals) — before
		// dischargeOwed, which files the closings the sitting owes. A lens's acts: this tail is the frontier's and the lanes'
		// too.
		if strings.HasPrefix(seatID, "red-lens") {
			r.takeProposals(seatID)
			r.serveSubjectActs(seatID)
		}
		r.dischargeOwed(seatID)
		// A COMPUTATION JUDGED UNSOUND AFTER answerFailed RAN — a reopened computation re-run, one the owner was
		// offered — is carried by its gap here, after the drive's last judgement of the sitting.
		r.answerFailed(seatID)
		// A LENS PETITIONS ON THE RECORD — its envelope carries nothing, so the record is its only channel.
		// The forced-UNVERIFIED run guarantees one, which its petition sitting tries to end on
		// unruled and is refused (envelopeRefusedEarly).
		// Beyond that one, a forced run's lenses file none: a petition readies the bench for a sitting
		// of its own, which the forced run's bound (findsFresh) does not count.
		if r.forceUnverified && r.petitionsFiledN() == 0 {
			r.filePetition(seatID)
		} else if !r.forcedVerdict() {
			r.maybePetition(seatID)
		}
		// THE LENS'S ENVELOPE IS EMPTY (record.LensEnvelope); the frontier's and a lane's return
		// is read by nobody.
		return map[string]any{}
	}
}

// preamble stands in for the Workflow hooks debate.js calls. parallel is the Workflow's: a thunk that
// throws resolves to null and the call never rejects, so a lens or a lane whose dispatch the harness
// gave up on (endedWithoutEnvelope) is a null in its result, as debate.js reads it.
const preamble = `
globalThis.phase = function(){}; globalThis.log = function(){};
globalThis.budget = { total:null, spent:function(){return 0;}, remaining:function(){return Infinity;} };
globalThis.parallel = async function(t){ return Promise.all(t.map(function(x){ try { return Promise.resolve(x()).catch(function(){ return null; }); } catch(e) { return null; } })); };
globalThis.pipeline = async function(items){ var st=Array.prototype.slice.call(arguments,1);
  return Promise.all(items.map(async function(it,i){ var v=it; for(var s=0;s<st.length;s++){ try{v=await st[s](v,it,i);}catch(e){return null;} } return v; })); };
`

func debateWrapped(t *testing.T) string {
	t.Helper()
	p, err := repotree.DebateJS()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read debate.js: %v", err)
	}
	src := strings.Replace(string(b), "export const meta", "const meta", 1)
	return "globalThis.__result = (async () => {\n" + src + "\n})()"
}

type outcome struct {
	seed    int64
	err     string // non-empty = a finding
	runDir  string
	verdict string // the terminal verdict this run reached (coverage signal)
	epochs  int    // how many chair sittings it ran (coverage signal)
	why     string // the plan's first stated reason at exit — what UNVERIFIED and CEILING are made of
	// seatStop is the seat whose failed sittings in a row stopped the debate (debate.js seatStop), as
	// the settled return's termination names it, or "".
	seatStop  string
	dialectic map[string]int // dialectic events this run left on the record (coverage signal)

	// epochLimit is the debate ending at the run's epoch limit — the last plan's
	// epoch_limit_reached, as debate.js returns it — which is CEILING by the run's term.
	epochLimit bool
	// lensSittings is the runner's.
	lensSittings map[string]int
	// blueSittings and blueAgain are the runner's.
	blueSittings, blueAgain int

	// #256 citation axis: the fetch -> cache -> cite -> anchor chain leaves TWO artifacts a
	// `cite` event alone does not prove — a cached source file and an INVISIBLE anchor spliced
	// into blue/report.md. `cite` is already in verbsWithEvents but is satisfied by red's
	// `lens cite`, which touches neither, so a blue-cite regression would pass the verb gate
	// silently. These two counters are what actually pin the new path.
	citeAnchors int
	cacheFiles  int
	// #267 provenance: blue_edit events carrying --answers. The verb gate below is satisfied
	// by ANY blue_edit, so an edit drive that never sent the flag would pass it silently —
	// exactly the false green the citation counters exist to prevent for cite.
	editAnswers int
	// #267 stage 3: gaps whose fix_basis was EARNED by a validated concrete proposal. The
	// mint verb gate is satisfied by any mint, so a proposal path that stopped validating
	// would pass it while the axis quietly went all-prose.
	verifiedBasis int
	// #267 stage 4: edits that applied red's proposal EXACTLY. Without a counter, the fuzz
	// could counter-edit every time and the estoppel path would never be reached at all.
	verbatimApplied int
	// typedVerbatim is the verbatim applications blue TYPED rather than accepted: the pair the board
	// serves, compared with the one --accept would send (R-24). Counted apart, so a typed arm that
	// stops recording fails even while --accept records.
	typedVerbatim int
	// estoppelMisses is why the estoppel drive declined, carried out for the same reason.
	estoppelMisses map[string]int
	// applyMisses is why it did not, by cause — carried out of the run so a ZERO above arrives
	// with its explanation instead of inviting one.
	applyMisses map[string]int
	// estoppels is the TOOL's own `log --type estoppel` entries: a mint refused against text
	// blue had applied verbatim from red's prescription. Read off the record, never from the
	// driver, so it distinguishes "the guard never fired" from "the guard is gone".
	estoppels int
	// inquiryRecords is the fates the tool accepted on an id the harness read from a propose
	// result (runner.inquiryRecords). The `inquiry` verb gate is satisfied by a proposal alone, and
	// blue's settling fates record by an id read off the record, so neither notices the
	// propose-result reader going blind.
	inquiryRecords int
	// inquiryChecks and inquiryCheckRefused are the runner's: the owner's admitted checks, and each
	// refusal class of `inquiry check` driven and refused with its code. inquiryUnseats is the
	// runner's: the checks a gap below material made owed again.
	inquiryChecks       int
	inquiryCheckRefused map[string]int
	inquiryUnseats      int
	// closingsFiled, closingsRefused, closingWaits and positionsWithheld are the runner's, as are
	// positionsUpheldLens, positionsUpheldGaps and positionsOverruled, the bench's rulings on them.
	closingsFiled, closingsRefused, closingWaits, positionsWithheld int
	positionsUpheldLens, positionsUpheldGaps, positionsOverruled    int
	// ordersRefused is the edits the tool refused for a section out of order (runner.ordersRefused).
	ordersRefused int
	// spansRefused is the cites the tool refused for a span the source does not hold
	// (runner.spansRefused).
	spansRefused int
	// pureCutsRemoved, proseDropRefused, anchorRetiresKept and openMarkerRetiresRefused are the
	// runner's counts of the same names.
	pureCutsRemoved, proseDropRefused, anchorRetiresKept, openMarkerRetiresRefused int
	// mintBareRefused is the mints the tool refused for a prescription that would leave a citation
	// bare (runner.mintBareRefused).
	mintBareRefused int
	// sourceSearches is the source searches whose hits round-tripped through cite
	// (runner.sourceSearches).
	sourceSearches int
	// copiesRead is the copy words each reading verb named (runner.copiesRead).
	copiesRead map[string]map[string]int
	// fragmentsDriven and truncationsDriven are the cites driven to be refused for a span starting
	// and ending mid-clause (runner.fragmentsDriven, runner.truncationsDriven).
	fragmentsDriven, truncationsDriven int
	// lineCites are the cites named by line and admitted, and bothRefused, neitherRefused and
	// pastTextRefused the locator refusals driven of each kind (runner.lineCites, locatorRefusals).
	lineCites, bothRefused, neitherRefused, pastTextRefused int
	// quotesRefused is the found-source readings the tool refused for a quote the report does not hold
	// (runner.quotesRefused).
	quotesRefused int
	// bridgesRefused and bridgesNamed are runner's.
	bridgesRefused, bridgesNamed int
	// reopenedReadied is the plans that readied the owner of every reopened blocker they held
	// (runner.reopenedReadied), and reopenedPlans the plans that held one at all.
	// computationReopenedReadied, owedKept, computationOwedKept and owedKeptBy are the runner's.
	reopenedReadied, reopenedPlans int
	// unsoundReadied, unsoundPlans and unsoundAnswers are the runner's (runner.tallyUnsound,
	// runner.answerUnsound), and so are unsoundRepeats and unsoundOverOpen.
	unsoundReadied, unsoundPlans, unsoundAnswers int
	unsoundRepeats, unsoundOverOpen              int
	computationReopenedReadied                   map[string]int
	owedKept, computationOwedKept                int
	owedKeptBy                                   map[string]int
	ownerWhys                                    []string
	// unreadAnswers, unreadRepeats, unreadRetires, unreadClosesRefused and unsoundClosesRefused are
	// the runner's, and so is unreadRetiresJoined.
	unreadAnswers, unreadRepeats, unreadRetires int
	unreadRetiresJoined                         int
	unreadClosesRefused, unsoundClosesRefused   int
	// reading is the runner's: every count of the standing-reading mint, the reading debt and its
	// discharges (readingCounts). sourceClosesRefused, a close of a `source` gap nothing answers
	// refused by its live-answer demand (demandCloseRefused), notTheWorkReadingsUnread,
	// markedSentenceRefused and foundSourceRetriesRefused are the runner's too.
	reading             readingCounts
	sourceClosesRefused int
	// lifecycle is the anchor lifecycle's counts (runner.lifecycle).
	lifecycle                 lifecycleCounts
	notTheWorkReadingsUnread  int
	markedSentenceRefused     int
	foundSourceRetriesRefused int
	// maxOpenPerClassSentence is the most open gaps of one class standing in one sentence of the
	// report at the run's end, read off the stored record.
	maxOpenPerClassSentence int
	// oneGapBreach names the first pair of open gaps of one class in one sentence, where the run ended
	// holding one: the gaps, the class and the sentence.
	oneGapBreach string
	// WHAT HELD THE RUN OPEN, said by the run itself (PR #1642's four, F7): finalBlockers is the last
	// relayed plan's blockers by kind and finalParties the seats it readied; mintsByEpoch and
	// closesByEpoch are the gaps minted and closed in each epoch. A CEILING arrives with its cause
	// rather than inviting one.
	finalBlockers               map[string]int
	finalParties                []string
	mintsByEpoch, closesByEpoch map[int]int
	// nonMaterialMints is the gaps on the record minted in a by_grade class at a severity below
	// medium: a small defect, which a lens reports as a gap that does not hold the gate.
	nonMaterialMints int
	// reproduces is the reproduce events on the record, and reruns those that ran the script.
	reproduces, reruns int
	// reproducesWithClaim is the reproduces whose `claim` is the sentence they judged, and
	// anchorVerifies the verify readings of a citation, anchorVerifiesWithClaim those whose `claim` is
	// (checkSentences).
	reproducesWithClaim, anchorVerifies, anchorVerifiesWithClaim int
	// spotChecksNamed is the spot-checks naming a stale area, spotChecksStamped those whose stamp the
	// record agrees with, and spotChecksWithChanges those naming a change (checkSpotCheckStamps).
	spotChecksNamed, spotChecksStamped, spotChecksWithChanges int
	// spotChecksReReady is the spot-checks bearing a change re_ready, and reReadyAnswered those after
	// which the chair's next plan readied the area's lens, or ended the run at its epoch limit.
	spotChecksReReady, reReadyAnswered int
	// stalenessAnchor is the computation a stalenessSeeds run's arm left for the seam to forge;
	// stalenessForged is 1 where the seam forged it, and stalenessReported 1 where the consistency
	// oracle then reported it (forgeStaleness).
	stalenessAnchor                    string
	stalenessForged, stalenessReported int
	// ownerOffered is the computations nobody judged that the run ended with, each offered on its owner's
	// work list and on no other lens's (anchorOffersAgree), plus the owner sittings offered one for its
	// first check (checkAnchorOffers). citationsOffered is the same count of the citations nobody
	// verified, offered to the evidence lens.
	ownerOffered     int
	citationsOffered int
	// repeatsRefused is the second acts the tool refused in a sitting that holds one, each naming
	// the act that answers the first (runner.repeatsRefused).
	repeatsRefused int
	// oneGapRefused, oneGapRedirects, oneGapNamingFinding and movedDisputes are the runner's.
	oneGapRefused, oneGapNamingFinding, movedDisputes int
	oneGapRedirects                                   map[string]int
	// unclassifiedMinted and unclassifiedRefused are the catch-all's mints that landed and those
	// refused for want of a reason (runner.unclassifiedMinted, runner.unclassifiedRefused).
	unclassifiedMinted, unclassifiedRefused int
	// unanswerableMintsRefused is the runner's.
	unanswerableMintsRefused int
	// rulerFilingsRefused is the filings the tool refused the seat that rules their subject
	// (runner.rulerFilingsRefused).
	rulerFilingsRefused int
	// trifleRemandsRouted is runner's.
	trifleRemandsRouted int
	// blueRemandActs, pastLimitRemandsRefused, remandHolds, remandReleases, lensTurns and lensWaits
	// are runner's.
	blueRemandActs, pastLimitRemandsRefused, remandHolds, remandReleases, lensTurns, lensWaits, fateTurns int
	// composedHanded, composedGaps and composedAnswers are runner's.
	composedHanded, composedGaps, composedAnswers int
	// lensAlone, docketsAfterAudit, docketedClosesRefused and docketedOffList are runner's.
	lensAlone, docketsAfterAudit, docketedClosesRefused, docketedOffList int
	// hearingsAfter is runner's.
	hearingsAfter map[string]int
	// gradeRulings is the rulings on a grade that locked an axis (lockedAxes); lockRefused is runner's.
	gradeRulings, lockRefused int
	// proposalGates is runner's, joined by docketTally's counts off the stream.
	proposalGates map[string]int
	// partRefused and partsRecorded are runner's.
	partRefused   map[string]int
	partsRecorded int
}

// installAgent wires r as the seat backend on vm: it parses the seat id from each agent() prompt
// (falling back to the label), records the model tier the dispatch carried (#111 oracle), and
// resolves the promise with r's envelope for that seat.
func (r *runner) installAgent(loop *eventloop.EventLoop, vm *goja.Runtime) {
	vm.Set("agent", func(call goja.FunctionCall) goja.Value {
		prompt := ""
		if len(call.Arguments) > 0 {
			prompt = call.Argument(0).String()
		}
		seatID := ""
		if m := seatRe.FindStringSubmatch(prompt); m != nil {
			seatID = m[1]
		}
		var opts *goja.Object
		if len(call.Arguments) > 1 {
			opts = call.Argument(1).ToObject(vm)
		}
		if seatID == "" && opts != nil { // fall back to label
			if v := opts.Get("label"); v != nil {
				if fields := strings.Fields(v.String()); len(fields) > 0 {
					seatID = fields[0]
				}
			}
		}
		// #111 tier capture: record the model this dispatch carried ("unset" if absent).
		if opts != nil {
			mdl := "unset"
			if v := opts.Get("model"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
				mdl = v.String()
			}
			r.models = append(r.models, mdl)
		}
		// THE SCHEMA THE HARNESS HOLDS THIS SEAT'S ENVELOPE TO, read on the loop like every other
		// look at the VM; nil for a seat whose return is prose.
		var schema any
		if opts != nil {
			if v := opts.Get("schema"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
				schema = v.Export()
			}
		}
		// A SEAT WHOSE WORK ARRIVES AS ITEMS IS DISPATCHED WITH A SCHEMA, or it ends its sitting with
		// text and the record is never asked whether it refuses the envelope (record.EnvelopeRefusal,
		// which the PreToolUse hook asks on the call that returns one). A sweep that puts to the record
		// an envelope the engine never asks for reports green a gate no live sitting reaches.
		if schema == nil && record.WorkArrivesAsItems(seatclass.RoleOfSeat(seatID), seatID) {
			r.noteActErr(seatID + " was dispatched with no envelope schema, so its sitting ends with text and the record's refusal of its envelope is never asked")
		}
		// THE SEAT'S WORK LEAVES THE LOOP (#630 phase 3).
		//
		// This built the envelope INLINE and resolved an already-settled promise, so the
		// preamble's `parallel` — `Promise.all(t.map(x => x()))` — ran each thunk to completion
		// before starting the next. debate.js's lane and lens fan-outs were therefore serial in
		// the fuzz however wide they were configured, and the ~270 binary invocations of a run
		// went one at a time. Nothing ever contended for the record's locks, which is why #557's
		// window sat unreachable in the one harness that reaches a seat before the database
		// exists.
		//
		// Now the promise is returned PENDING and the work runs on a goroutine, so a thunk
		// returns immediately and its siblings start. Three lanes hit `register` on a fresh run
		// directory at once, which is the cross-process contention this exists for.
		//
		// goja is single-threaded and the Runtime must not be touched from here: the envelope is
		// built off-loop with no VM access, and vm.ToValue happens back ON the loop.
		p, resolve, reject := vm.NewPromise()
		r.hearingOpens(seatID, prompt)
		r.dispatchOpens(seatID)
		go func() {
			env := r.envelopeFor(seatID, prompt)
			// ONLY A DISPATCH CARRYING A SCHEMA ENDS THROUGH THE ENVELOPE CALL, so only its envelope
			// is put to the record — as the hook puts it in a live run — and only one the record and
			// the schema both accept, and the seat returns, is admitted. Any other reaches the engine
			// as live hands it one: the harness gave up, and agent() throws.
			admitted, gaveUp := r.envelopeOutcome(seatID, schema, env)
			r.dispatchReturns(seatID, admitted)
			r.partyReturned(seatID)
			if env != nil && !gaveUp {
				r.envelopeReceived(seatID, env)
			}
			loop.RunOnLoop(func(vm *goja.Runtime) {
				if env == nil {
					// A seat that produced nothing is a rejection, not a silent fulfilment with
					// an empty envelope — debate.js reads fields off it and would fail further
					// from the cause.
					_ = reject(vm.ToValue("seat " + seatID + " produced no envelope"))
					return
				}
				if gaveUp {
					_ = reject(vm.ToValue(endedWithoutEnvelope(seatID)))
					return
				}
				_ = resolve(vm.ToValue(env))
			})
		}()
		return vm.ToValue(p)
	})
}

// stallAfter is how long a run may go without one of its commands finishing before driveDebate
// calls it stuck. A command is one invocation of the binary — well under a second on a quiet box —
// and the seats of a run finish several a second between them, so three minutes of none is a
// stuck run at any load this box has been measured at.
const stallAfter = 3 * time.Minute

// driveDebate runs the wrapped debate.js once under goja with r as the seat backend. It returns the
// fulfilled result map (nil unless the debate settled fulfilled) and a non-empty settledErr for any
// preamble error, rejection, hang, or panic. Shared by the sweep (runOne) and the halt test — the
// one place the goja event loop and __result promise are driven.
func driveDebate(r *runner, wrapped string) (result map[string]any, settledErr string) {
	// THE ACT FIRST: an act answered otherwise than expected is the cause of whatever the run did
	// next, so it leads the failure and what followed from it trails.
	defer func() {
		// THE ANCHOR ORACLES JUDGE THE RECORD AS THE DEBATE LEFT IT: the engine's own writes after a
		// seat's last act reach no execCall, and the sitting oracle is asked whatever grew since its
		// last run.
		r.anchorOraclesAtTheEnd()
		r.mu.Lock()
		act, later := r.actErr, r.laterActErrs
		r.mu.Unlock()
		if act == "" {
			return
		}
		for _, l := range later {
			act += "\n  and then: " + l
		}
		if settledErr != "" {
			act += "\n  and then: " + settledErr
		}
		settledErr = "an act the drive issued: " + act
	}()
	defer func() {
		if p := recover(); p != nil {
			settledErr = fmt.Sprintf("panic: %v", p)
		}
	}()
	// The fuzz builds its run directly rather than through `setup`, so it must lay down the
	// same inputs/run-config.json setup writes — the run's TERMS (plans/roundless.md §III.B.2:
	// k, kMax, maxEpochs) are what `dispatch next` reads impasse from, and what
	// the CEILING verdict is DERIVED against (#308).
	//
	// TERMS TIGHTER THAN A SMOKE'S, NOT THE DEFAULTS. This sweep's job is to drive every branch of the engine
	// forty times inside a release gate, not to run forty production-length debates: under the
	// terms of production size (kMax 6, every lens area) a run is up to twenty gaps of six exchanges
	// each, and 29 of 40 blew the ten-minute per-run budget while every verb the sweep counts had
	// already been reached. Two exchanges per gap, and the driver's own stock of mints per lens
	// (fuzzLensStock), reach impasse, the docket, the ceiling and the pass in a few epochs.
	//
	// THE EPOCH LIMIT IS SETUP'S DEFAULT, READ FROM WHERE SETUP READS IT. Every run setup creates
	// carries one, and a config that states none is held to none (record.RunParams): without it
	// the computation lens carried some seeds to 21–28 chair sittings, past the per-run budget on a loaded box, and no run of the sweep ever
	// took the epoch-limit exit a real run can.
	maxEpochs := record.DefaultParams.MaxEpochs
	if r.maxEpochs > 0 {
		maxEpochs = r.maxEpochs
	}
	if err := writeSetup(filepath.Join(r.runDir, "inputs", "run-config.json"),
		fuzzRunConfig(3, 1, 2, maxEpochs)); err != nil {
		return nil, err.Error()
	}

	// STARTED, NOT Run(). `loop.Run` returns once the JS job queue drains, which was correct
	// while agent() resolved inline — the whole debate settled inside one call. Phase 3 (#630)
	// resolves a seat's promise from a goroutine, so the queue can be momentarily empty with
	// work still outstanding, and Run would return mid-debate leaving __result pending. The
	// fuzz would then report "never settled (hang)" for every run: a harness artefact wearing
	// the exact words of a real defect.
	//
	// So the loop runs until the debate SAYS it is done, through __settle below.
	loop := eventloop.NewEventLoop()
	loop.Start()
	defer loop.Stop()

	// Buffered: __settle may fire before the receive, and an unbuffered send on the loop
	// goroutine would deadlock against a loop.Stop() this function has not reached yet.
	done := make(chan string, 1)
	loop.RunOnLoop(func(vm *goja.Runtime) {
		// THE SHAPE PRODUCTION ACTUALLY RUNS (#630). This drove `lanes: 1` under a
		// laneFloorOverride — the --smoke shape, which debate.js:82 REFUSES by default and
		// which the floor exists to stop ("run 2 silently ran under-provisioned at lanes=2").
		// At width one the blue lane fan-out (debate.js:725), red's lens-pass fan-out (:824)
		// and the per-lane method diversity (:560) were all exercised at a width no keeper run
		// uses. Every committed run's inputs/run-config.json says lanes 3; so does this. There is
		// no round count to pass: the run ends when the record says nobody is ready, and
		// debate.js REFUSES a maxRounds argument. The override's own branch stays covered by
		// debate.test.mjs, which is where a JS-level guard belongs.
		vm.Set("args", map[string]any{
			"runDir": r.runDir, "binDir": binDir(r.bin),
			"lanes": 3,
			// #111, #1827: per-seat models are REQUIRED — nil refuses dispatch. All haiku so the tier oracle
			// expects every dispatched seat to carry exactly "haiku".
			"seats": fuzzJSSeats("haiku", "haiku"),
		})
		if _, err := vm.RunString(preamble); err != nil {
			settledErr = "preamble: " + err.Error()
			return
		}
		r.installAgent(loop, vm)
		// __settle is how the debate tells Go it is over, from inside JS. Polling the promise
		// state from outside cannot do it: with async seats there is no moment at which "the
		// queue is empty" means "the debate finished".
		vm.Set("__settle", func(call goja.FunctionCall) goja.Value {
			msg := ""
			if len(call.Arguments) > 0 {
				msg = call.Argument(0).String()
			}
			select {
			case done <- msg:
			default: // already settled; the first word wins
			}
			return goja.Undefined()
		})
		if _, err := vm.RunString(wrapped); err != nil {
			done <- "run: " + err.Error()
			return
		}
		// ATTACHED IN JS, because a rejection has to reach the same channel a fulfilment does.
		// "" is the fulfilled signal; every other string is the failure, so an empty rejection
		// reason cannot read as success.
		if _, err := vm.RunString(`globalThis.__result.then(
			function(){ __settle(""); },
			function(e){ __settle("debate rejected: " + String(e)); })`); err != nil {
			done <- "attaching the settle handler: " + err.Error()
		}
	})

	// THE HANG IS STILL DETECTED, and now it is the only thing this wait can mean. It is a
	// stuck-run tripwire, not a performance assertion, so it measures PROGRESS and not the clock:
	// a run is stuck when no command of its own has finished for stallAfter. A ten-minute budget
	// per run read a slow run as a stuck one — a 22-epoch run took 607s at a load of 25 on four
	// cores — and a run's wall clock is the box's load as much as the run's own work. A run that
	// keeps finishing commands without settling is bounded by its epoch limit, and past that by
	// the package's -timeout.
	r.progress.Store(time.Now().UnixNano())
	stalled := time.NewTicker(5 * time.Second)
	defer stalled.Stop()
	for settled := false; !settled; {
		select {
		case msg := <-done:
			if msg != "" {
				return nil, msg
			}
			settled = true
		case <-stalled.C:
			if idle := time.Since(time.Unix(0, r.progress.Load())); idle > stallAfter {
				return nil, fmt.Sprintf("debate never settled (hang): no command of the run finished for %s", idle.Round(time.Second))
			}
		}
	}

	// READ THE RESULT BACK ON THE LOOP. Touching the Runtime from this goroutine is the one
	// thing goja does not allow, and it is not diagnosable when it goes wrong.
	read := make(chan struct{})
	loop.RunOnLoop(func(vm *goja.Runtime) {
		defer close(read)
		v := vm.Get("__result")
		pr, ok := v.Export().(*goja.Promise)
		if v == nil || !ok {
			settledErr = "debate produced no __result promise"
			return
		}
		switch pr.State() {
		case goja.PromiseStateRejected:
			settledErr = "debate rejected: " + truncate(pr.Result().String())
		case goja.PromiseStatePending:
			settledErr = "debate never settled (hang)"
		case goja.PromiseStateFulfilled:
			m, ok := pr.Result().Export().(map[string]any)
			if !ok {
				// A FULFILLED PROMISE THAT IS NOT AN OBJECT IS NOT A SETTLED DEBATE. The old
				// form left `result` nil and `settledErr` empty, which every caller reads as
				// "the run succeeded" — and the verdict then goes missing downstream instead of
				// here, where the actual value is still in hand to name.
				settledErr = fmt.Sprintf("debate fulfilled with %T, not an object: %s",
					pr.Result().Export(), truncate(pr.Result().String()))
				return
			}
			result = m
		}
	})
	<-read
	return result, settledErr
}

// readVerdict pulls the terminal verdict out of debate.js's settled result, and REFUSES a
// result that does not carry one.
//
// THE ABSENCE OF A VERDICT IS A FAILURE, NEVER A CATEGORY (#637). debate.js computes
//
//	const verdict = halted ? 'HALTED' : redEnv && redEnv.verdict === 'PASS' ? 'VERIFIED'
//	              : ceilingUnaudited ? 'CEILING' : 'UNVERIFIED'
//
// and returns it on every path it can reach, so the value is always one of four non-empty
// strings. A missing or non-string verdict therefore means THIS side failed to read the
// result — it never means the debate reached a nameless outcome.
//
// Tolerated, that miss reached the sweep's tally as `verdicts[""]++`, which counts exactly
// like a real verdict and is not one: the run that opened #637 recorded
// `verdicts=map[:29 CEILING:8 VERIFIED:3]`, 29 of 40 runs settling into a key no reader can
// distinguish from an outcome. That is the plausible zero [[facts-are-fields]] clause 3
// forbids — and worse than a bare zero, because the sweep's own coverage gates then pass over
// a distribution whose largest bucket means "we did not look".
//
// The error names the value AND the keys that were present, because "no verdict" alone does
// not separate a result that arrived empty from one that arrived with a different shape.
// passOutcome is whether a run's outcome is one a PASS derives: VERIFIED, or QUALIFIED where a question
// part is not covered (record.DeriveVerdict). Every oracle that holds a PASS to the board holds both.
func passOutcome(word string) bool { return word == "VERIFIED" || word == "QUALIFIED" }

func readVerdict(result map[string]any) (string, error) {
	raw, present := result["verdict"]
	if !present {
		return "", fmt.Errorf("debate settled with no verdict: result has no %q key (keys present: %v)",
			"verdict", sortedKeys(result))
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("debate settled with a non-string verdict: %#v (%T)", raw, raw)
	}
	if s == "" {
		return "", fmt.Errorf("debate settled with an EMPTY verdict string (keys present: %v)", sortedKeys(result))
	}
	return s, nil
}

// sortedKeys renders a result's keys in a stable order, so two failures of the same shape
// produce the same message and can be told apart from two different shapes.
func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// unverifiedSeed is the one seed in the sweep whose run is FORCED to the UNVERIFIED terminal
// verdict rather than left to the draw.
//
// THE SWEEP WAS STILL HOPING. #630 built the machinery to drive this deterministically —
// `runner.forceUnverified`, and TestFuzzUnverifiedPath which sets it — and the comment at
// forceUnverified says exactly why it is needed: "Left to the draw, a run whose gaps all
// happened to be repairable never contested anything, the judge never sat, and the run reached
// the round ceiling." But `execValues` is in-memory package state and TestFuzzUnverifiedPath
// sits ~600 lines BELOW TestFuzzDebate's coverage assertion, with no t.Parallel() in the file.
// Go runs them in source order, so the deterministic driver could never contribute to the gate
// that needs it, and the gate went on asking the 40-run draw for a value that occurs about once
// in sixty.
//
// MEASURED on origin/main at 65b27a9d with no other diff: red 3 of 4 runs, failing on
// `outcome --as UNVERIFIED`. One forced run costs one seed's worth of natural variation and
// makes the value a fact rather than a coin flip (#637).

// estoppelSeed is the one seed whose run is FORCED to produce the estoppel conjunction rather
// than left to the draw. It is not unverifiedSeed: that run mints only dirDisputeLost gaps so its
// docket stays contested, and dirApply is the only scenario that applies anything verbatim, so
// one run cannot serve both.
//
// MEASURED on clean main across 13 uncached sweeps, in two worktrees at different times: 6 red,
// all on `ZERO tool estoppel refusals`, two of them also on `blue edit --accept` never passed.
// ~46% on a gate that a tag runs ONCE — and a green told you only that the draw went your way.

// verifiedSeed is the one seed whose run is FORCED to VERIFIED: it mints only APPLY and COUNTER
// gaps, which the lens closes once blue has sat. It is neither of the seeds above: a
// dispute-lost docket holds the PASS, and the estoppel run exists for its refused mint.
//
// MEASURED at seven lenses (plans/feov-lens-bar.md §V #9): sweeps reached VERIFIED on 2 of 40, 8 of
// 80 and 8 of 80 runs, the estoppel seed's all-APPLY run among them each time, carrying the word by
// accident of its drive. At that rate 38 drawn runs find none about once in fifty-five, and
// `outcome --as VERIFIED` then fails the enum census as a missing word.

// limitSeed is the one seed whose run is FORCED to the epoch-limit exit: its config states a limit
// of forcedEpochLimit where every other run states setup's default. Its first epoch is the last that
// dispatches a lens, so it holds blue out, and what readied blue there — an inquiry the synthesis left
// open, a gap the lenses minted — still readies it at the chair's second sitting, where the limit
// dispatches nobody and the run ends CEILING by its term — on every sweep, not on a draw.
//
// MEASURED under setup's default of 12: 5, 9, 3, 6, 1 and 2 runs in 40 ended at the limit across
// six sweeps, so a floor on the drawn runs alone finds none about once in fifty. Those drawn exits
// are the deep ones — a gap docketed at the last sitting, a petition standing — and the sweep
// prints their count; the gate holds the forced one.
//
// IT IS PAST THE SIX SEEDS THE RACE VARIANT RUNS (FUZZ_N=6). A run cut to two sittings drives a
// sixth less of everything else, and at six runs `blue retire` succeeds as few as once.

// forcedEpochLimit is the epoch limit limitSeed's run is set up with.
const forcedEpochLimit = 2

// runEpochLimit is the epoch limit seed's run is set up with: limitSeed's forcedEpochLimit, a
// position seed's positionEpochLimit, and setup's default (0) for every other run.
func runEpochLimit(seed int64) int {
	switch {
	case seed == limitSeed:
		return forcedEpochLimit
	case positionFormOf(seed) != "":
		return positionEpochLimit
	}
	return 0
}

// reopenedComputationSeed is the seed whose run is FORCED through a reopened computation; the sweep gates a plan
// readying the computation owner for one.
//
// Left to the draw it is a chain of coins: blue computes on the sentence the edit drive rewrites (35%,
// then 25%), the owner judges an offered computation (35%, picking one of several), blue rewrites that
// sentence (45%), and a plan follows. MEASURED on main 61107ba4 across five interleaved sweeps, an
// owner resting on eight runs was readied for a reopened computation 9, 0, 5, 6 and 11 times — red once —
// and seed 9 alone carried it in four. A branch that drew one or two fewer numbers per cite read
// 0, 0, 1, 0, 1, red three times; the same branch drawing those numbers and discarding them read 5,
// 9, 2, 2, 5. The path was intact throughout; the draw moved.

// reopenedComputationScript is the forced computation's script. Its sha256 is what identifies the forced computation
// on the record (EvidenceComputationJSON.Sha256), so the chain never recovers it from report text.
const reopenedComputationScript = "console.log('fuzz: the computation a later edit reopens');"

// reopenedComputationName is the file the reopened computation's bundle holds it as.
const reopenedComputationName = "fuzz-reopened-computation.js"

// unsoundComputationSeed is the seed whose run is FORCED to a standing unsound judgement that a plan
// readies the judge or blue for (forceUnsoundComputation). It is within the six seeds the race variant
// runs, whose sweep gates the arm as well, and casts every lens, so its computations fall to the
// computation lens.
//
// Left to the draw it is a race the judgement almost always loses. A plan holds an unsound blocker
// only if it still stands when the next chair sitting plans, and blue-respond's sitting fixes every
// unsound computation before its envelope (fixUnsound) — so a judgement made in an epoch whose plan readies
// blue is fixed before any plan reads it. Blue is readied in nearly every plan after the first, and
// the first plan's lens sittings can judge only a computation that stood before them. MEASURED on main
// b434cda0: one sweep minted 505 gaps carrying an unsound judgement and 2 plans held one; an
// eight-run sweep logging the blockers at every sitting minted 34 such gaps, saw blue-respond sit
// with up to 3 unsound computations standing and the plan after it with none, and 1 of its 59 plans held
// one.

// unsoundComputationScript is the forced unsound computation's program; its bundle's identity names the
// computation on the record (computationsOfBundle).
const unsoundComputationScript = "console.log('fuzz: the computation its owner judges unsound');"

// unsoundComputationName is the file the unsound computation's bundle holds it as.
const unsoundComputationName = "fuzz-unsound-computation.js"

// owedComputationSeed is the seed whose run is FORCED to put a computation nobody has checked before a plan
// each time its computation lens has retired (forceOwedComputation, computeOwed), and whose computation lens
// mints nothing, judges every computation sound (mintsFresh, judgement) and is handed no drawn computation
// to check, so after its drawn readings it sits barren, retires, and is then a lens the plan keeps from
// retiring by an unchecked computation (computationOwedKept). It is within the six seeds the race variant runs.
//
// Left to the draw, the arm needs blue's computation to land after the owner's last sitting of an epoch and
// before a plan, while the owner is barren: the owner checks every unchecked computation before its
// envelope (dischargeOwed), so only a computation blue records after it is still unchecked when the chair
// plans. One Relocations sweep counted it zero.

// absentSpanSeed is the seed whose run is FORCED to cite a span its source does not hold
// (forceAbsentSpan). Left to the draw, the absent span is the third arm of a rotation counted per
// run (nextBogusSpan): blue's cite drive fires 55 times in 100 and types a bogus span 15 times in
// 100 of those, and only every third bogus span of a run is the absent one. About eight blue sittings
// in a hundred draw a bogus span, so a run of fifteen draws three about one time in eight, and a
// sweep where no run does reads ZERO.

// evidencedCutSeed is the seed whose run is FORCED to take an evidenced claim out of the report
// (forceEvidencedCut): rewrites that drop its computation's anchor, refused, and the pure cut that takes
// it. No drawn edit cuts a whole evidenced sentence or drops an anchor from one, so neither has another
// reach. It is none of the other forced seeds.

// mintBareSeed is the seed whose run is FORCED to mint, for each anchor kind, a prescription that would
// leave an anchor of it bare (forceMintBare). The drawn prescriptions swap one phrasing for another and carry the run beside
// it, so none leaves an anchor bare, and the refusal has no other reach. It is none of the forced
// seeds before it.

func runOne(t *testing.T, wrapped, bin string, seed int64, forceUnverified, forceEstoppel, forceVerified bool) (res outcome) {
	runDir, err := os.MkdirTemp("", "fuzz-run-")
	if err != nil {
		// A FULL TMPDIR IS THE LIKELY CAUSE, AND IT HAS TO SAY SO. Discarded, this left runDir
		// empty — and every filepath.Join below then resolves RELATIVE TO THE PACKAGE
		// DIRECTORY, so the sweep seeds a blue/report.md inside the checkout and drives sixty
		// debates against it, failing with a message that names anything except the disk.
		// TMPDIR is a 2 GB tmpfs both in CI and in the record-run validation loop, so running
		// it out is the expected failure here rather than an exotic one.
		return outcome{seed: seed, err: "temp dir for the run: " + err.Error()}
	}
	// A lens's mint anchors into the report and is rejected unless its --quote is present. The
	// lanes' parts carry the fuzzer's quote ("§ fuzz") so mints are accepted and the coverage gate
	// sees them (lanePartText). The second lane's sentence is the EDIT TARGET: `blue edit` swaps it
	// between two fixed phrasings, so every round has a valid unique span to replace whichever way
	// the last edit left it, while the anchor quote stays untouched for mints and cites.
	// THE RUN DECLARES ITS CLASS VOCABULARY, because a real run does. The fuzz used to be exempt
	// by accident: no registry staged meant `validateClass` accepted every slug, so the fuzz drove
	// `mint` for its whole life without ever exercising the check the flag's help describes. When
	// the exemption went, the coverage gate here reported it in one line — ZERO mint events across
	// 60 runs — which is what that gate is for.
	stageRun, srErr := record.NewRun(runDir)
	if srErr != nil {
		return outcome{seed: seed, runDir: runDir, err: "resolve the run: " + srErr.Error()}
	}
	// THE CAST, as setup writes it (plans/roundless.md §III.B.1): every area — the lenses this
	// driver mints through — the chair, the lanes, the bookends. Every register and every
	// `dispatch next` is checked against it.
	// THREE LANES, because the run dispatches three (args.lanes above): a cast of one lane refused
	// blue-lane-2 and blue-lane-3 at register on every run — 80 refusals across 40 — and every act
	// of two of the three lanes ran unregistered behind a green sweep.
	fuzzCast, fuzzLanes := record.CastFor(3)
	if _, err := record.Append(record.Identity{Run: stageRun, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: fuzzCast, LaneSeatIds: fuzzLanes}); err != nil {
		return outcome{seed: seed, runDir: runDir, err: "write the cast: " + err.Error()}
	}
	r := newRunner(bin, runDir, newLockedRand(seed))
	r.forcePosition = positionFormOf(seed)
	r.positionClassFrom = seed
	r.forcePetitionSeat = petitionSeatOf(seed)
	r.forceUnverified = forceUnverified
	r.forceEstoppel = forceEstoppel
	r.forceVerified = forceVerified
	r.forceQualified = forceVerified && forcedPassSeeds[seed] == "QUALIFIED"
	r.forceReopenedComputation = seed == reopenedComputationSeed
	r.forceUnsoundComputation = seed == unsoundComputationSeed
	r.forceOwedComputation = seed == owedComputationSeed
	r.forceAbsentSpan = seed == absentSpanSeed
	r.forceReadingDebt = seed == readingDebtSeed
	r.forceReadingRemoval = seed == readingRemovalSeed
	r.forceEvidencedCut = seed == evidencedCutSeed
	r.forceFateTurn = seed == fateTurnSeed
	r.forceBlueFails = seed == blueFailsSeed
	r.forceMintBare = seed == mintBareSeed
	r.forceSourceDemand = seed == sourceDemandSeed
	r.forceLifecycle = seed == lifecycleSeed
	r.forceStaleness = slices.Contains(stalenessSeeds, seed)
	r.forceBenchOrders = seed == benchOrdersSeed
	r.forceAuthorProposal = seed == authorProposalSeed
	r.forceGapOnGap = seed == gapOnGapSeed
	if partyMust[seed] != nil {
		r.party = seed
	}
	r.forceParts = seed == partsSeed
	r.maxEpochs = runEpochLimit(seed)
	if seed == limitSeed {
		r.forceScreenUnsound = true
	}

	// THE REPORT IS THE LANES' PARTS: each lane debate.js dispatches records its own, and the
	// synthesizer frames them (parts_test.go). Every verb from there reads and mutates the report
	// through the record.

	res = outcome{seed: seed, runDir: runDir}
	// NAMED RETURN + defer, because this function returns from a dozen places — an oracle that
	// fires early would otherwise drop the run's apply-miss causes on the floor, which is the
	// same silent loss the causes exist to explain.
	defer func() { res.applyMisses, res.estoppelMisses = r.applyMisses, r.estoppelMisses }()
	result, settledErr := driveDebate(r, wrapped)
	if len(r.schemaRefusals) > 0 {
		res.err = fmt.Sprintf("the harness refuses %d envelope(s) under the schema their dispatch carried:\n  %s", len(r.schemaRefusals), strings.Join(r.distinctSchemaRefusals(), "\n  "))
		return res
	}
	if settledErr != "" {
		res.err = settledErr
		return res
	}
	// EVERY DISPATCH THE ENGINE MADE HAS RETURNED: debate.js awaits each agent() call, and the binding
	// returns a dispatch before it settles its promise, so a fulfilled debate leaves none open.
	if why := r.unreturnedDispatches(); why != "" {
		res.err = "dispatches: " + why
		return res
	}
	// THE RECORD READS AS FAILED EXACTLY THE SITTINGS THE HARNESS CLOSED UNADMITTED: every close
	// dispatchReturns wrote with no admission, for a seat whose work arrives as items, and no other.
	r.mu.Lock()
	closedUnadmitted := r.failedSittings
	r.mu.Unlock()
	failed, ferr := record.FailedSittings(r.run())
	if ferr != nil {
		res.err = "failed sittings: " + ferr.Error()
		return res
	}
	if len(failed) != closedUnadmitted {
		res.err = fmt.Sprintf("failed sittings: the record reads %d sitting(s) as failed, and the harness closed %d with no admission: %+v", len(failed), closedUnadmitted, failed)
		return res
	}
	verdict, verr := readVerdict(result)
	if verr != nil {
		res.err = verr.Error()
		return res
	}
	res.verdict = verdict
	// A SETTLED DEBATE HAS A CHAIR-SITTING COUNT (#649). This read used to be permissive — a
	// missing or differently-typed `epochs` left the count at 0 and went into the histogram as a
	// debate that ran no epochs — one field over from the verdict, which #639 made a refusal.
	// Same rule now: the result names the keys it did carry, so a renamed field reads as a
	// renamed field and not as a run that never sat.
	n, ok := result["epochs"].(int64)
	if !ok {
		res.err = fmt.Sprintf("the settled result carries no integer epochs (got %T) — a settled debate has a chair-sitting count; keys carried: %v", result["epochs"], sortedKeys(result))
		return res
	}
	res.epochs = int(n)
	if term, ok := result["termination"].(map[string]any); ok {
		res.epochLimit, _ = term["epoch_limit_reached"].(bool)
		if stop, ok := term["seat_stop"].(map[string]any); ok {
			res.seatStop, _ = stop["seat"].(string)
		}
	}
	if r.passBlockersErr != "" {
		res.err = "pass_permitted oracle: the gate refused a PASS the plan permitted, and the blocker list could not be read to say whose blocker held it: " + r.passBlockersErr
		return res
	}
	if r.inquiryReadErr != "" {
		res.err = "inquiry drive: the inquiries' judged states could not be read, so the drive could not tell an open or unchecked inquiry from a sound one: " + r.inquiryReadErr
		return res
	}
	if r.questionReadErr != "" {
		res.err = "question drive: the question parts could not be read, so the drive could not tell an unsplit question or an open or unchecked part from a sound one: " + r.questionReadErr
		return res
	}
	if r.inquiryIDErr != "" {
		res.err = "inquiry drive: " + r.inquiryIDErr
		return res
	}
	if r.quoteAdmittedErr != "" {
		res.err = "quote the report does not hold: " + r.quoteAdmittedErr
		return res
	}
	if r.bridgeAdmittedErr != "" {
		res.err = "bridge: " + r.bridgeAdmittedErr
		return res
	}
	if r.orderAdmittedErr != "" {
		res.err = "section order: " + r.orderAdmittedErr
		return res
	}
	if r.spanAdmittedErr != "" {
		res.err = "source span: " + r.spanAdmittedErr
		return res
	}
	if r.evidencedCutErr != "" {
		res.err = "evidenced cut: " + r.evidencedCutErr
		return res
	}
	if r.mintBareAdmittedErr != "" {
		res.err = "bare prescription: " + r.mintBareAdmittedErr
		return res
	}
	if r.sourceSearchErr != "" {
		res.err = "source search: " + r.sourceSearchErr
		return res
	}
	if r.repeatErr != "" {
		res.err = "a repeated act: " + r.repeatErr
		return res
	}
	if r.rulerFilingErr != "" {
		res.err = "a ruler's filing: " + r.rulerFilingErr
		return res
	}
	if r.passOverAnotherSeat != "" {
		res.err = "pass_permitted oracle: the plan permitted a PASS while " + r.passOverAnotherSeat + " stood, and the gate refused it: " + r.lastPassRefusal
		return res
	}
	halted, _ := result["halted"].(bool)
	if o := r.petitionOracle(halted); o != "" {
		res.err = o
		return res
	}
	if o := r.positionOracle(halted); o != "" {
		res.err = o
		return res
	}
	if o := r.forcedPositionOracle(); o != "" {
		res.err = o
		return res
	}
	if r.lastPassRefusal != "" && !passOutcome(res.verdict) {
		res.why = "PASS refused: " + r.lastPassRefusal
	}
	// Oracle #111 (map-free): both tiers were configured haiku, so every dispatched seat must have
	// carried model "haiku" — none unset, none on another tier. This needs no bulk-seat list; the
	// SEAT_CLASS<->dispatch binding is proved separately by debate-dispatch.test.mjs.
	if len(r.models) == 0 {
		res.err = "no agent() call carried a model — the resolver regressed to unset"
		return res
	}
	for _, mdl := range r.models {
		if mdl != "haiku" {
			res.err = "a seat dispatched on tier " + mdl + ", not the configured haiku"
			return res
		}
	}
	// Oracle 1: the record the run left must pass verify.
	if out, err := tracked(bin, "verify", "--seat-id", "operator", "--run", runDir); err != nil {
		res.err = "verify FAILED:\n" + truncate(string(out))
		return res
	}
	// Oracle 1b: the JSON views the operator side reads in json-mode must exit 0 and parse.
	// `board` is already exercised above; the operator's log read is JSON by name; `debate --json`
	// is the structured debate the capture audits count sections from. A broken view is what
	// would silently blank a dashboard tile or make an audit read an empty transcript.
	ids := mintedGapIDs(stageRun)
	// EVERY PROJECTION, ON EVERY ROLE. `show` became a GROUP (0.56.0), so each projection is its
	// own command path — and the coverage gate immediately reported 34 paths never invoked,
	// because the sweep had only ever driven the handful it asserted on. A view that only the
	// merge reads is a view nobody checks from the seat that actually reads it.
	// EVERY SEAT READS EVERY PROJECTION, and the seat id is what says which tree `show` is in.
	//
	// THROUGH `drive`, WHICH SPAWNS THE BINARY ONCE PER PATH AND THEN STOPS. What varies between
	// runs here is the RECORD each projection meets, never the argv — measured at N=4, every one
	// of these 48 paths fired at exactly 1-4 invocations per run, the same set on every seed. So
	// the shape variation these oracles are built on is kept in full and the 76 process spawns a
	// run paid for it are not; `drive`'s own comment carries the accounting.
	for role, sid := range map[string]string{
		"blue": "blue-respond", "lens": "red-lens-evidence", "chair": "red-chair", "bench": "judge", "lane": seatclass.LaneSeatPrefix + "1",
	} {
		// EACH VIEW UNDER ITS OWN GROUP, FOR THE ROLES THAT CARRY IT. This drove everything as
		// `show` for all four roles, and when the bench's raw-record projections moved to `inquest`
		// every role started failing on them — 40 of 40 runs, with the per-verb coverage gates
		// reporting ZERO events downstream because no run survived to be tallied. The group and the
		// membership are both ASKED rather than held: GroupOf reads the view table, and roleHasGroup
		// reads the real command tree, so neither can go stale the way a literal "show" did.
		for _, v := range viewNamesForFuzz {
			group := seat.GroupOf(v)
			if !roleHasView(role, group, v) {
				continue // this role does not carry this view, or the group it lives under
			}
			if v == "source" {
				// IT READS ONE CACHED SOURCE FOR A PATTERN, so it has no bare read: the cite drive
				// searches every source blue cites (sourceSearchCited), and marks it driven there.
				continue
			}
			markViewDriven(v)
			args := []string{group, v, "--run", runDir, "--seat-id", sid}
			if v == "changes" && len(ids) > 0 {
				args = append(args, "--id", ids[0])
			}
			if _, err := drive(bin, args...); err != nil {
				res.err = role + " " + group + " " + v + " failed: " + err.Error()
				return res
			}
			// AND BOTH OF ITS SELECTORS. Thirty-four flags reached the surface with no end-to-end
			// drive at all, which this sweep's own flag gate named: a flag no run ever passes is code
			// no run has executed. They are seat-facing, so an exemption would have been a claim that
			// nobody checks them.
			//
			// THE ASSERTION IS AN INVARIANT, NOT A FIXTURE, because the sweep reaches an arbitrary run
			// shape and there is no expected entry list to compare against. A regex of one dot matches
			// every character, so it must keep everything the unselected read had; a quote nothing can
			// contain must keep nothing. The counts come from the tool's own `selection` block rather
			// than from counting the output here, so this reads the answer the SEAT reads.
			//
			// ON THE --json FORM, WHICH IS WHAT THE PAIR SELECTS. A markdown form refuses it, and on a
			// view that is JSON by name the flag is the same bytes; so every view that carries the pair
			// answers with a selection block, and one that does not is a failure rather than a skip. A
			// view whose page carries no pair is not driven with one.
			// A RANKED SEARCH IS NOT A SELECTOR, on every role's view that takes one. The sweep has no
			// embedding helper to admit --search with, so it drives the refusal the view owes beside
			// --match, which returns every match where --search returns a cut list.
			if viewSearches(role, group, v) {
				sargs := []string{group, v, "--run", runDir, "--seat-id", sid, "--json", "--search", "source body", "--match", "."}
				out, err := drive(bin, sargs...)
				if env, ok := refusalEnvelopeIn(string(out)); err == nil || !ok || env.Code != string(feov.Validation) {
					res.err = fmt.Sprintf("%s %s %s --search beside --match was not refused as %s:\n%s",
						role, group, v, feov.Validation, truncate(string(out)))
					return res
				}
			}
			if !viewSelects(role, group, v) {
				continue
			}
			for _, sel := range [][]string{{"--match", "."}, {"--quote", impossibleQuote}} {
				sargs := append([]string{group, v, "--run", runDir, "--seat-id", sid, "--json"}, sel...)
				out, err := drive(bin, sargs...)
				if err != nil {
					res.err = role + " " + group + " " + v + " " + strings.Join(sel, " ") + " failed: " + err.Error()
					return res
				}
				var doc struct {
					Selection *struct {
						Matched int `json:"matched"`
						Of      int `json:"of"`
					} `json:"selection"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(string(out))), &doc) != nil || doc.Selection == nil {
					res.err = fmt.Sprintf("%s %s %s --json %s answered with no selection block — the pair it carries did not select:\n%s",
						role, group, v, strings.Join(sel, " "), out)
					return res
				}
				// THE REPORT'S `of` IS ITS LINE COUNT, blank lines included, and a selection never keeps a
				// blank line — so there everything means every line with text on it.
				want := doc.Selection.Of
				if v == "report" {
					n, err := reportTextLines(bin, group, runDir, sid)
					if err != nil {
						res.err = role + " " + group + " report --json failed: " + err.Error()
						return res
					}
					want = n
				}
				if sel[0] == "--match" && doc.Selection.Matched != want {
					res.err = fmt.Sprintf("%s %s %s --match . kept %d of %d — a pattern matching every character dropped entries",
						role, group, v, doc.Selection.Matched, want)
					return res
				}
				if sel[0] == "--quote" && doc.Selection.Matched != 0 {
					res.err = fmt.Sprintf("%s %s %s --quote %q kept %d of %d — a quote nothing contains matched something",
						role, group, v, impossibleQuote, doc.Selection.Matched, doc.Selection.Of)
					return res
				}
			}
		}
		if _, err := drive(bin, "show", "--run", runDir, "--seat-id", sid); err != nil {
			res.err = role + " show (bare, the seat's pending work) failed: " + err.Error()
			return res
		}
	}
	// A DECLARED GAP READS AS THE BOARD STATES IT, on every role's list. The fuzz bench writes
	// "remains open" whatever becomes of the gap, so a status read from the prose, or off a read the
	// board does not make, disagrees here on whatever shape the sweep reached.
	if msg := declarationsAgreeWithBoard(stageRun, r.declared); msg != "" {
		res.err = msg
		return res
	}
	// READING THE REPORT AT AN ANCHOR, over the anchors this run actually minted.
	//
	// The unit tests drive a fixture; this drives whatever shape the sweep reached — a report
	// whose anchors sit at the top, at the bottom, adjacent to each other, or inside a section
	// that a later edit rewrote around them. The window's line arithmetic is where an
	// off-by-one lives, and a fixture with the anchor comfortably in the middle never asks.
	if a := someReportAnchor(stageRun); a != "" {
		// EVERY ROLE, BOTH FLAGS. `show report` is defined once in internal/cli/seat, so a
		// window that worked on the chair and not on blue would mean the projection had grown
		// a per-role surface — and --window 0 is the degenerate size that must still resolve to
		// the anchored line rather than to nothing.
		// A SEAT ID PER ROLE, because the tree is scoped to the dispatched identity: without one
		// the binary builds the OPERATOR surface, where `show` does not exist at all.
		for _, sid := range map[string]string{
			"blue": "blue-respond", "lens": "red-lens-evidence", "chair": "red-chair", "bench": "judge", "lane": seatclass.LaneSeatPrefix + "1",
		} {
			for _, extra := range [][]string{nil, {"--window", "0"}} {
				args := append([]string{"show", "report", "--anchor", a, "--run", runDir, "--seat-id", sid}, extra...)
				out, err := drive(bin, args...)
				if err != nil {
					res.err = strings.Join(args, " ") + " failed:\n" + truncate(string(out))
					return res
				}
				// THE WINDOW MUST CONTAIN ITS OWN ANCHOR. An exit-0 window that does not is
				// the plausible zero: a read that reports success and shows the wrong place.
				if !strings.Contains(string(out), a) {
					res.err = strings.Join(args, " ") + " returned a window WITHOUT the anchor it was addressed by:\n" + truncate(string(out))
					return res
				}
			}
		}
	}
	// THE ASSEMBLED LAYOUT IS THE OPERATOR'S, in both forms and selected, over whatever record the
	// sweep reached. The layout assembles the set and slices it by the table's rows, so each claim it
	// makes is checked against the other: a section it says ships carries text, one it says does not
	// carries none, and the report's own text holds no section the tool composes — the write refuses
	// one, and a generator here that wrote one would have its ingest or edit refused.
	if out, err := drive(bin, "ops", "assembled", "--run", runDir, "--seat-id", "operator"); err != nil || !strings.Contains(string(out), "## Risk matrix") {
		res.err = "ops assembled failed, or lists no risk matrix:\n" + truncate(string(out))
		return res
	}
	{
		out, err := drive(bin, "ops", "assembled", "--json", "--run", runDir, "--seat-id", "operator")
		var layout reportdoc.LayoutJSON
		if err != nil || json.Unmarshal(out, &layout) != nil || len(layout.Sections) != len(reportdoc.Sections()) {
			res.err = "ops assembled --json is not the layout, a row for each section of the table:\n" + truncate(string(out))
			return res
		}
		for _, sec := range layout.Sections {
			if sec.Ships != (sec.Text != "") || sec.Path == "" || sec.From == "" {
				res.err = fmt.Sprintf("ops assembled --json: section %q ships=%v with %d byte(s) of text, from %q, path %q",
					sec.Heading, sec.Ships, len(sec.Text), sec.From, sec.Path)
				return res
			}
		}
		// A GAP ITS RAISER AMENDED IS MARKED ON ITS ROW of what the run ships, with its amends counted.
		var set strings.Builder
		for _, sec := range layout.Sections {
			set.WriteString(sec.Text)
		}
		// THE RISK MATRIX SHIPS WHILE A GAP IS OPEN AND NOT OTHERWISE, and its row says which: the
		// selections below find the row in both states, because a selection reads a row's heading too.
		matrix, open := false, len(r.openGaps()) > 0
		for _, sec := range layout.Sections {
			matrix = matrix || sec.Heading == "Risk matrix" && sec.Ships
		}
		if matrix != open {
			res.err = fmt.Sprintf("ops assembled --json: the Risk matrix ships=%v and the board holds an open gap=%v", matrix, open)
			return res
		}
		marked, why := r.amendedRowsMarked(set.String())
		for range marked {
			r.countGate("amended_row_marked")
		}
		if why != "" {
			res.err = why
			return res
		}
		for _, sel := range [][]string{{"--match", "risk matrix"}, {"--quote", "Risk matrix"}} {
			args := append([]string{"ops", "assembled"}, sel...)
			out, err := drive(bin, append(args, "--run", runDir, "--seat-id", "operator")...)
			if err != nil || !strings.Contains(string(out), `"Risk matrix"`) {
				res.err = strings.Join(args, " ") + " selected no Risk matrix section:\n" + truncate(string(out))
				return res
			}
		}
	}
	// NO SEAT READS IT: every role's `show report` refuses the assembled form, and nothing is served.
	for _, sid := range []string{"blue-respond", "red-lens-evidence", "red-chair", "judge", seatclass.LaneSeatPrefix + "1"} {
		if out, err := tracked(bin, "show", "report", "--assembled", "--run", runDir, "--seat-id", sid); err == nil {
			res.err = sid + " show report --assembled SUCCEEDED: the assembled set is the operator's read, refused to every seat:\n" + truncate(string(out))
			return res
		}
	}
	if out, err := drive(bin, "show", "report", "--run", runDir, "--seat-id", "blue-respond"); err == nil {
		none, text := reportdoc.ParseText(""), reportdoc.ParseText(string(out))
		if line, _, found := reportdoc.ComposedIn(none, text); found {
			res.err = "the report's text carries " + line + ", a section the tool composes, past the refusal at the write"
			return res
		}
		if label, _, found := reportdoc.WovenNoteIn(none, text); found {
			res.err = "the report's text carries the footnote label " + label + ", one the weave writes, past the refusal at the write"
			return res
		}
		if m, found := reportdoc.OutOfOrderIn(none, text); found {
			res.err = "the report's text carries " + m.Line + " out of the order it ships in, past the refusal at the write"
			return res
		}
	}
	// A COMPUTATION READ AT ITS ANCHOR CARRIES THE STORED BUNDLE AND ITS ACT'S OUTPUT — the read a lens
	// makes before it judges one. Every role, for the reason above: the projection is defined once.
	// Both are compared to the computation store's own bytes, because an exit-0 read with no files is
	// a lens judging a computation it was not shown.
	if anchor, sha := someComputation(stageRun); anchor != "" {
		files, ferr := compute.Bundle(runDir, sha)
		output, oerr := compute.ActOutput(runDir, sha, anchor)
		if ferr != nil || oerr != nil {
			res.err = fmt.Sprintf("computation %s is on the record and its store is not: %v / %v", anchor, ferr, oerr)
			return res
		}
		for _, sid := range []string{"blue-respond", "red-lens-evidence", "red-chair", "judge", seatclass.LaneSeatPrefix + "1"} {
			args := []string{"show", "evidence", "--anchor", anchor, "--run", runDir, "--seat-id", sid}
			out, err := drive(bin, args...)
			if err != nil {
				res.err = strings.Join(args, " ") + " failed:\n" + truncate(string(out))
				return res
			}
			var at record.EvidenceAtJSON
			if jerr := json.Unmarshal(out, &at); jerr != nil || at.Computation == nil {
				res.err = strings.Join(args, " ") + " did not return the computation at its anchor:\n" + truncate(string(out))
				return res
			}
			same := len(at.Computation.Files) == len(files) && at.Computation.Output == string(output)
			for i := 0; same && i < len(files); i++ {
				got := at.Computation.Files[i]
				same = got.Path == files[i].Path
				if files[i].IsText() {
					same = same && got.Withheld == nil && got.Body != nil && *got.Body == string(files[i].Body)
				} else {
					same = same && got.Body == nil && got.Withheld != nil && got.Withheld.Bytes == len(files[i].Body) && got.Withheld.Sha256 == files[i].Sum().Sha256
				}
			}
			if !same {
				res.err = fmt.Sprintf("%s returned a bundle or output that is not the computation store's:\n%s", strings.Join(args, " "), truncate(string(out)))
				return res
			}
		}
		if out, err := drive(bin, "show", "evidence", "--anchor", "K-ffffffff", "--run", runDir, "--seat-id", "red-lens-evidence"); err == nil {
			res.err = "show evidence --anchor K-ffffffff SUCCEEDED on an anchor nobody placed:\n" + truncate(string(out))
			return res
		}
	}
	// AN ANCHOR NOBODY MINTED IS REFUSED, NOT READ EMPTY — the read-side twin of `show changes
	// --id G1`. An empty window says "the report has nothing here", which is a different
	// fact from "that anchor is not in this report".
	if out, err := drive(bin, "show", "report", "--anchor", unmintedCitation, "--run", runDir, "--seat-id", "blue-respond"); err == nil {
		res.err = "show report --anchor " + unmintedCitation + " SUCCEEDED on an anchor nobody minted — a window over nothing:\n" + truncate(string(out))
		return res
	} else if refusedByShape(out, unmintedCitation) {
		res.err = "show report --anchor " + unmintedCitation + " was refused for its SHAPE, so the refusal of an anchor nobody minted was never reached:\n" + truncate(string(out))
		return res
	}
	// The OPERATOR's read of the log — seats write it, the human reads it back.
	//
	// UNDER `ops`, NOT `show`. The operator's reads moved into a group of their own, and this call
	// kept the old word — the same stale-caller shape as the inquest views above, from the same
	// reorganisation. `log` is not a seat projection, so GroupOf does not answer for it: the group
	// is spelled once, here, and the `operator log read` failure names it if it moves again.
	if _, err := tracked(bin, "ops", "log", "--run", runDir, "--seat-id", "operator"); err != nil {
		res.err = "operator log read failed: " + err.Error()
		return res
	}
	// THE WRONG-ADDRESS DRIVE IS GONE, because the address collision is. A seat's `friction
	// --reason` used to land on the OPERATOR's read, which takes no --reason, so it died in the
	// parser before any message could teach — and the channel it could not reach is the one for
	// reporting exactly that. The two frictions are on different trees now: a seat's carries its
	// write verb and not the read, the operator's the read and no seat verbs. There is nothing
	// left to land on by accident, so there is nothing here to drive.
	// `friction` left the SEAT menu (0.57.0) — it is the operator's read. The verb stays on
	// every role; only the view moved.
	{
		out, err := drive(bin, seat.GroupOf("debate"), "debate", "--json", "--run", runDir, "--seat-id", "red-chair")
		var parsed any
		if err != nil || json.Unmarshal([]byte(strings.TrimSpace(string(out))), &parsed) != nil {
			res.err = "show debate --json did not return valid JSON:\n" + truncate(string(out))
			return res
		}
	}
	// Oracle 1c: the markdown views now render in-memory (view.Markdown) with no render-shadow
	// round-trip. Each must exit 0 on whatever state the run reached — this restores the randomized
	// coverage the `render` verb + the difftest RENDERS section used to give the projection renderer,
	// which the render-shadow removal (#203) took away (view_test.go pins the bytes on fixed
	// fixtures; only the fuzz drives them across arbitrary run shapes).
	//
	// DRIVEN FROM cli.ViewNames(), not a list maintained here. A hand-kept roster of what
	// exists is how the coverage gap this oracle closes was created in the first place: a
	// view ships, nobody adds it to the list, and the sweep reports full coverage of a
	// surface it never drove. The JSON-by-name views take their own dispatch branches above.
	// EVERY ROLE'S show, not merge's alone. Each role has a different DEFAULT view and its own
	// role gate, so driving only `chair show --view` left the other three reachable but never
	// reached — and --id (the scoped form) never passed at all.
	for _, role := range []string{"blue", "lens", "bench", "chair"} {
		group := seat.GroupOf("debate")
		if !roleHasGroup(role, group) {
			continue
		}
		if out, err := drive(bin, group, "debate", "--run", runDir, "--seat-id", seatOfRole(role)); err != nil {
			res.err = role + " " + group + " debate failed:\n" + truncate(string(out))
			return res
		}
	}
	if ids := mintedGapIDs(stageRun); len(ids) > 0 {
		for _, role := range []string{"blue", "lens", "bench"} {
			if out, err := drive(bin, "show", "changes", "--id", ids[0], "--run", runDir, "--seat-id", seatOfRole(role)); err != nil {
				res.err = role + " show changes --id " + ids[0] + " failed:\n" + truncate(string(out))
				return res
			}
		}
	}
	// THE SET IS DERIVED, because this exclusion was four names written here by hand and two of
	// them were wrong in opposite directions: `friction` stopped being a view entirely (it is
	// the OPERATOR's read of the channel, never a projection), so the case excluded nothing;
	// and `motions`, `telemetry` and `evidence` are JSON by name and were NOT excluded, so this
	// loop drove three projections down "the markdown path" while the comment said their own
	// oracles had them. An exclusion list that names a view which does not exist, and misses
	// half the ones it is about, reads as a considered boundary and is neither.
	jsonByName := map[string]bool{}
	for _, v := range cli.JSONByNameViews() {
		jsonByName[v] = true
	}
	for _, v := range cli.ViewNames() {
		if jsonByName[v] {
			continue // JSON by name — driven by their own oracles, not the markdown path
		}
		if out, err := drive(bin, seat.GroupOf(v), v, "--run", runDir, "--seat-id", "red-chair"); err != nil {
			res.err = seat.GroupOf(v) + " " + v + " (projection) failed:\n" + truncate(string(out))
			return res
		}
	}
	// And the SCOPED form, over a gap the run actually minted: `--view changes --id <gap>`
	// takes a different path (it resolves the gap and renders the comparison), so the unscoped
	// render above proves nothing about it. A gap the board does not know must be REFUSED, not
	// rendered empty — the read-side twin of requireGap.
	if ids := mintedGapIDs(stageRun); len(ids) > 0 {
		if out, err := drive(bin, "show", "changes", "--id", ids[0], "--run", runDir, "--seat-id", "red-chair"); err != nil {
			res.err = "show changes --id " + ids[0] + " failed:\n" + truncate(string(out))
			return res
		}
		if out, err := drive(bin, "show", "changes", "--id", unmintedGap, "--run", runDir, "--seat-id", "red-chair"); err == nil {
			res.err = "show changes --id " + unmintedGap + " SUCCEEDED on a gap nobody minted — a view that invents a comparison:\n" + truncate(string(out))
			return res
		} else if refusedByShape(out, unmintedGap) {
			res.err = "show changes --id " + unmintedGap + " was refused for its SHAPE, so the refusal of a gap nobody minted was never reached:\n" + truncate(string(out))
			return res
		}
	}
	// Oracle 1d: THE READ-ONLY CENSUS. Every record-nothing surface must survive whatever
	// shape this run reached. These emit no events, so the verb-coverage gate below is blind
	// to them by construction — this is the only thing that exercises them at all.
	if msg := sweepReadOnly(bin, runDir); msg != "" {
		res.err = msg
		return res
	}
	// SCENARIO ORACLE: the record must SHOW the decision the scenario specified.
	//
	// This is what the directives buy. Every other oracle here asks "did anything break" —
	// verify passes, the views parse, prose renders. None can tell a chain that CARRIED a
	// decision from one that dropped it, because until now no decision was written down before
	// it was taken. Each gap is now minted with the outcome it should reach, so the terminal
	// record is checkable rather than merely well-formed.
	//
	// IGNORE is the sharpest: if --answers stopped recording provenance, an ignored gap and a
	// repaired one would look identical — and that join is what #267's whole measurement axis
	// is built on.
	// ONE READ OF THE RECORD SERVES EVERY ORACLE BELOW, AND A READ THAT FAILS FAILS THE RUN. Nothing
	// from here on writes, so the board each oracle judges is the same board. An oracle that runs
	// only when its own read succeeds reports a record it cannot read as a record with nothing
	// wrong in it.
	oracleRun := runtest.Open(t, runDir)
	// THE DOCUMENTS ARE RE-ASSEMBLED FROM THE RECORD AT THE CLOSE, as capture does. The probes above
	// read the run after its outcome, and a read the tool refuses then is logged — the record takes
	// friction after the outcome (record.requireOpenToSeats) — so the bench's documents predate
	// entries the documents that ship carry. The oracles judge those. Like capture, it re-assembles
	// only a run the bench assembled: the bench's act is what makes a run's documents exist.
	if written, werr := reportdoc.AssemblyWritten(oracleRun); werr != nil {
		res.err = "documents: whether the bench assembled them could not be read: " + werr.Error()
		return res
	} else if written {
		if _, aerr := reportdoc.Assemble(oracleRun); aerr != nil {
			res.err = "documents: re-assembling the run at its close failed: " + aerr.Error()
			return res
		}
	}
	board, berr := record.FamilyOf(oracleRun)
	if berr != nil {
		res.err = "board: the oracles could not read the record: " + berr.Error()
		return res
	}
	lastPlanWhy(&res, board)
	// A RUN THAT ENDS WITH A READING DEBT STANDING IS COUNTED, and its reason names the debt.
	r.tallyDebtsAtEnd(&res)
	if !passOutcome(res.verdict) {
		res.why += r.positionRouteClause()
	}
	{
		f := scenarioFactsOf(board.Events)
		for _, g := range board.Gaps {
			if msg := r.scenarioFault(board, f, g); msg != "" {
				res.err = msg
				return res
			}
		}
	}

	// NO PASS OVER AN INQUIRY THAT IS NOT SOUND: settled, checked since its latest fate and since
	// every gap minted about it, material or not, and no material gap about it open. Read off
	// the record's own tables, independently of the fold the gate reads.
	if msg := inquirySoundOracle(oracleRun, res.verdict); msg != "" {
		res.err = msg
		return res
	}

	// AN ASSERTED VERDICT IS EITHER UNVERIFIED OR A BROKEN DERIVATION, and this is the tripwire
	// that keeps the second from hiding behind the first.
	//
	// The tool refuses an --as that contradicts the record (#308), so a recorded verdict is
	// either DERIVED or came from the one case the record cannot decide: a run that stopped
	// before the record reached a terminal state, which is what UNVERIFIED names. The tool now
	// refuses any other word over such a record, so an asserted basis on any verdict but
	// UNVERIFIED means the derivation stopped working — or the refusal did.
	//
	// THIS USED TO TURN ON `ended: deadlock`, the bench's run-level judgement; deadlock is per
	// gap under the roundless record and the field is retired, so the sanctioned case is the
	// verdict word itself.
	{
		for _, e := range board.Events {
			o, ok := recordpb.BodyAs[*recordpb.Outcome](e)
			if !ok {
				continue
			}
			switch o.GetVerdictBasis() {
			case record.VerdictDerived:
			case "":
				res.err = "the outcome event carries no verdict_basis — the field that says whether the verdict was computed or claimed has gone missing"
				return res
			default:
				if o.GetVerdict() == recordpb.RunOutcome_RUN_OUTCOME_UNVERIFIED {
					continue
				}
				res.err = "the run recorded an ASSERTED verdict (" + recordpb.Word(o.GetVerdict()) + ") that is not UNVERIFIED — the only word the bench may assert is the one the record cannot derive a verdict for, and without it an asserted verdict means the derivation stopped working"
				return res
			}
		}
	}

	// VERDICT ORACLE: the recorded outcome must agree with the board it describes.
	//
	// The terminal verdict is the single most consequential value the engine emits, and until
	// now the fake DREW IT FROM A HAT — so `bench outcome --as` could record VERIFIED over a
	// board with open gaps and nothing anywhere would notice. The assembler is now told the
	// verdict the way a real seat is (debate.js states it in the prompt), which makes the
	// agreement between outcome and board checkable for the first time.
	{
		openCount := 0
		for _, gOrd := range board.Gaps {
			id := gOrd.ID
			if g := board.Gap(id); g != nil && g.Open {
				openCount++
			}
		}
		// A PASS HOLDS OVER WORK THAT IS NOT MATERIAL: a gap that is not material — by its class, or
		// graded below medium — does not hold the gate, so "any open gap" is the wrong count — the record's own dispatch
		// plan says whether the board permitted the PASS, and that is the oracle: a VERIFIED the
		// board does not permit means the refusal in `verdict` stopped firing.
		plan, perr := record.PlanDispatch(oracleRun)
		if perr != nil {
			res.err = "verdict oracle: the dispatch plan could not be read, so whether the board permits a PASS is unknown: " + perr.Error()
			return res
		}
		permitted := plan.PassPermitted
		recorded := ""
		for _, e := range board.Events {
			if o, ok := recordpb.BodyAs[*recordpb.Outcome](e); ok {
				// UPPERCASE, because that is the word this oracle compares against and the
				// schema's spelling is lowercase. The fold is stated here rather than left to
				// a reader to notice.
				recorded = strings.ToUpper(recordpb.Word(o.GetVerdict()))
			}
		}
		// EVERY RUN ENDS WITH AN OUTCOME ON THE RECORD, AND IT IS THE ENGINE'S WORD. The assembly's
		// `bench outcome` is refused when the record derives another verdict or a bench-owned
		// motion stands, and this driver discards that refusal: a run that ended with no outcome
		// event was reported only when a later oracle happened to trip over the unstamped report.
		if recorded != verdict {
			res.err = fmt.Sprintf("outcome oracle: debate.js ended the run %s and the record's outcome is %q — the assembly's `bench outcome` was refused, or recorded another word", verdict, recorded)
			return res
		}
		if passOutcome(recorded) && !permitted {
			res.err = fmt.Sprintf("verdict oracle: the run recorded %s over a board that does not permit a PASS (%d gap(s) open, material or not) — a pass over unfinished work", recorded, openCount)
			return res
		}
		// NO PASS OVER AN ANCHOR NOBODY CHECKED, OR ONE WHOSE CHECK FAILED — the record's own answer,
		// read at the run's end, not a hand copy of the rule.
		if passOutcome(recorded) {
			bs, berr := record.PassBlockers(oracleRun)
			if berr != nil {
				res.err = "anchor oracle: the PASS blockers could not be read at the run's end: " + berr.Error()
				return res
			}
			for _, b := range bs {
				if b.Kind == record.BlockerUnchecked || b.Kind == record.BlockerFailedCheck {
					res.err = fmt.Sprintf("anchor oracle: the run recorded %s while %s stands %s — a pass over a citation or computation no check has read", recorded, b.Subject, b.Kind)
					return res
				}
			}
		}
		if m := converseVerdictOracle(recorded, board); m != "" {
			res.err = m
			return res
		}
	}

	// Oracle 2: every dialectic event's prose must actually RENDER in the report — the A1-A3
	// class (prose written under one key, read under another) is invisible to verify but caught
	// here, on every run.
	if m := proseRenders(t, board, runDir); m != "" {
		res.err = m
	}
	if res.err == "" {
		if m := basisRenders(t, board, runDir); m != "" {
			res.err = m
		}
	}
	res.dialectic = tallyDialectic(board)
	// #256: count the citation axis's two real artifacts (see outcome). A cite that fetched and
	// anchored leaves BOTH; a cite event alone leaves neither. The report is the record projection
	// now (#709), so the anchors are counted in the render, not a file.
	md, mErr := record.RenderRun(oracleRun)
	if mErr != nil && res.err == "" {
		res.err = "citation axis: the report could not be rendered, so its cite anchors are uncounted: " + mErr.Error()
	}
	res.citeAnchors = strings.Count(md, "<!--cite:")
	if fam, err := record.FamilyOf(oracleRun); err == nil {
		for _, e := range fam.Events {
			if rp, ok := recordpb.BodyAs[*recordpb.Reproduce](e); ok {
				res.reproduces++
				if rp.GetRan() {
					res.reruns++
				}
			}
		}
		// EVERY JUDGEMENT RECORDS THE SENTENCE IT JUDGED (III.1″.6, recorded sentence).
		judged, msg := checkSentences(oracleRun, fam)
		res.reproducesWithClaim, res.anchorVerifies, res.anchorVerifiesWithClaim = judged.reproducesWithClaim, judged.anchorVerifies, judged.anchorVerifiesWithClaim
		if msg != "" && res.err == "" {
			res.err = msg
		}
		// EVERY RETIRE KEPT ITS SENTENCE, held at the retire's own event (retiresKeepSentences).
		if _, msg := retiresKeepSentences(oracleRun, fam); msg != "" && res.err == "" {
			res.err = msg
		}
		// THE TOOL STATES WHAT CHANGED BEHIND EACH SPOT-CHECKED PIN (checkSpotCheckStamps).
		stamps, msg := checkSpotCheckStamps(fam)
		res.spotChecksNamed, res.spotChecksStamped, res.spotChecksWithChanges = stamps.named, stamps.stamped, stamps.withChanges
		res.spotChecksReReady, res.reReadyAnswered = stamps.reReady, stamps.answered
		if msg != "" && res.err == "" {
			res.err = msg
		}
	}
	// A CITATION OR COMPUTATION IS OFFERED TO ITS OWNER ALONE, read at the run's end when no seat is writing.
	if msg, computations, citations := r.anchorOffersAgree(oracleRun); msg != "" && res.err == "" {
		res.err = msg
	} else {
		res.ownerOffered, res.citationsOffered = computations, citations
	}
	// A RUN THAT ENDS WITH A LIVE UNSOUND COMPUTATION FAILS ITS ASSEMBLY SCREEN, read at the run's end.
	screened, screenErr := r.screenUnsound()
	if screenErr != "" && res.err == "" {
		res.err = screenErr
	}
	r.mu.Lock()
	r.lifecycle.screenedUnsound += screened
	if r.forceScreenUnsound && r.lifecycle.screenedUnsound == 0 && res.err == "" {
		res.err = fmt.Sprintf("forced assembly screen: seed %d's run did not end with a live unsound computation the screen failed (blue's computation before the epoch that holds it out: %q, \"\" where no chair sitting reached it)", limitSeed, r.screenUnsoundComputation)
	}
	res.ownerOffered += r.offeredToOwner["computation"]
	res.citationsOffered += r.offeredToOwner["citation"]
	if r.anchorOfferErr != "" && res.err == "" {
		res.err = r.anchorOfferErr
	}
	res.inquiryRecords = r.inquiryRecords
	res.inquiryChecks = r.inquiryChecks
	res.inquiryCheckRefused = maps.Clone(r.inquiryCheckRefused)
	res.inquiryUnseats = r.inquiryUnseats
	res.closingsFiled, res.closingsRefused, res.closingWaits, res.positionsWithheld = r.closingsFiled, r.closingsRefused, r.closingWaits, r.positionsWithheld
	res.positionsUpheldLens, res.positionsUpheldGaps, res.positionsOverruled = r.positionsUpheldLens, r.positionsUpheldGaps, r.positionsOverruled
	res.ordersRefused = r.ordersRefused
	res.spansRefused = r.spansRefused
	res.pureCutsRemoved, res.proseDropRefused = r.pureCutsRemoved, r.proseDropRefused
	res.anchorRetiresKept, res.openMarkerRetiresRefused = r.anchorRetiresKept, r.openMarkerRetiresRefused
	res.mintBareRefused = r.mintBareRefused
	res.sourceSearches = r.sourceSearches
	res.copiesRead = r.copiesRead
	res.fragmentsDriven, res.truncationsDriven = r.fragmentsDriven, r.truncationsDriven
	res.lineCites = r.lineCites
	res.bothRefused, res.neitherRefused, res.pastTextRefused = r.locatorRefusals[locatorBoth], r.locatorRefusals[locatorNeither], r.locatorRefusals[locatorPastText]
	res.quotesRefused = r.quotesRefused
	res.bridgesRefused, res.bridgesNamed = r.bridgesRefused, r.bridgesNamed
	res.reopenedReadied, res.reopenedPlans = r.reopenedReadied, r.reopenedPlans
	res.computationReopenedReadied, res.owedKept, res.computationOwedKept, res.owedKeptBy = r.computationReopenedReadied, r.owedKept, r.computationOwedKept, r.owedKeptBy
	res.ownerWhys = r.ownerWhys
	res.unreadAnswers, res.unreadRepeats, res.unreadRetires = r.unreadAnswers, r.unreadRepeats, r.unreadRetires
	res.unreadRetiresJoined = r.unreadRetiresJoined
	res.unreadClosesRefused, res.unsoundClosesRefused = r.unreadClosesRefused, r.unsoundClosesRefused
	res.sourceClosesRefused = r.sourceClosesRefused
	res.lifecycle = r.lifecycle
	res.reading = r.reading
	res.notTheWorkReadingsUnread = r.notTheWorkReadingsUnread
	res.markedSentenceRefused = r.markedSentenceRefused
	res.foundSourceRetriesRefused = r.foundSourceRetriesRefused
	res.finalBlockers, res.finalParties = planBlockersAndParties(r.planThisSitting)
	if r.unsoundReadyErr != "" && res.err == "" {
		res.err = r.unsoundReadyErr
	}
	if r.reopenedOwnerErr != "" && res.err == "" {
		res.err = r.reopenedOwnerErr
	}
	// OWEDCOMPUTATIONSEED'S RUN THAT PROVED NO COMPUTATION FAILS BY NAME: its owner never read retired or at
	// its barren limit at a blue sitting, and the sweep's debt gate would read it as a draw that held none.
	if r.forceOwedComputation && r.owedComputations == 0 && res.err == "" {
		res.err = fmt.Sprintf("forced owed computation: no blue sitting found %s retired or at its barren limit, so computeOwed proved nothing; its productive calls %v; its line of each plan %q", computationOwner, r.ownerActs, r.ownerWhys)
	}
	if r.forceReopenedComputation && r.computationReopenedReadied[computationOwner] == 0 && res.err == "" {
		stage := r.reopenStage
		if stage == "" {
			stage = "nothing: no blue sitting reached the compute"
		}
		res.err = fmt.Sprintf("forced reopened computation: no plan readied %s for a reopened computation; the chain reached %s", computationOwner, stage)
	}
	if r.forceUnsoundComputation && r.unsoundReadied == 0 && res.err == "" {
		stage := r.unsoundStage
		if stage == "" {
			stage = "nothing: no blue sitting reached the compute"
		}
		res.err = fmt.Sprintf("forced unsound computation: no plan readied %s or blue for an unsound computation; the chain reached %s", computationOwner, stage)
	}
	if msg := r.debtChainForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if msg := r.readingRemovalForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if r.forceScreenUnsound && r.reading.debtsStandingAtEnd == 0 && res.err == "" {
		res.err = fmt.Sprintf("forced epoch limit: seed %d's run did not end with a reading debt standing (blue's citation the owner read in the epoch that holds blue out: %q)", limitSeed, r.limitDebtCite)
		if r.limitDebtRead != 0 {
			r.mu.Unlock()
			res.err += "; the record holds: " + r.limitDebtDischarge()
			r.mu.Lock()
		}
	}
	if msg := r.fateTurnForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if msg := r.blueFailsForcedErr(result); msg != "" && res.err == "" {
		res.err = msg
	}
	if r.forceAbsentSpan && r.spansRefused == 0 && res.err == "" {
		res.err = "forced absent span: no cite of a span its source does not hold was refused"
		if !r.absentSpanDriven {
			res.err += "; no blue sitting reached the cite"
		}
	}
	if r.forceEvidencedCut && (r.pureCutsRemoved == 0 || r.proseDropRefused == 0) && res.err == "" {
		res.err = fmt.Sprintf("forced evidenced cut: %d pure cut(s) took the claim's anchors and %d rewrite(s) dropping one were refused, want both", r.pureCutsRemoved, r.proseDropRefused)
		if !r.evidencedCutDriven {
			res.err += "; blue-respond never sat"
		}
	}
	if msg := r.sourceDemandForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if msg := r.lifecycleForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if msg := r.stalenessForcedErr(); msg != "" && res.err == "" {
		res.err = msg
	}
	if r.stalenessStage == stalenessDriven {
		res.stalenessAnchor = r.stalenessAnchor
	}
	if r.forceMintBare && len(r.mintBareKinds) < len(anchor.Kinds()) && res.err == "" {
		res.err = fmt.Sprintf("forced bare prescription: the mints prescribing an anchor bare were refused for kinds %v of %v", slices.Sorted(maps.Keys(r.mintBareKinds)), anchor.Kinds())
		switch {
		case !r.mintBareCited:
			res.err += "; blue-respond never sat"
		case r.mintBareOther != "":
			res.err += "; the drive was refused otherwise: " + r.mintBareOther
		default:
			res.err += "; no lens sat with the citation in the report"
		}
	}
	res.repeatsRefused = r.repeatsRefused
	res.lensSittings = r.lensSittings
	res.blueSittings, res.blueAgain = r.blueSittings, r.blueAgain
	res.oneGapRefused = r.oneGapRefused
	res.oneGapRedirects, res.oneGapNamingFinding = maps.Clone(r.oneGapRedirects), r.oneGapNamingFinding
	res.movedDisputes = r.movedDisputes
	res.unsoundReadied, res.unsoundPlans, res.unsoundAnswers = r.unsoundReadied, r.unsoundPlans, r.unsoundAnswers
	res.unsoundRepeats, res.unsoundOverOpen = r.unsoundRepeats, r.unsoundOverOpen
	res.unanswerableMintsRefused = r.unanswerableMintsRefused
	res.unclassifiedMinted, res.unclassifiedRefused = r.unclassifiedMinted, r.unclassifiedRefused
	res.rulerFilingsRefused = r.rulerFilingsRefused
	res.trifleRemandsRouted = r.trifleRemandsRouted
	res.blueRemandActs, res.pastLimitRemandsRefused = r.blueRemandActs, r.pastLimitRemandsRefused
	res.remandHolds, res.remandReleases, res.lensTurns, res.lensWaits = r.remandHolds, r.remandReleases, r.lensTurns, r.lensWaits
	res.fateTurns = r.fateTurns
	res.composedHanded, res.composedGaps, res.composedAnswers = r.composedHanded, r.composedGaps, r.composedAnswers
	res.lensAlone, res.docketsAfterAudit, res.docketedClosesRefused, res.docketedOffList = r.lensAlone, r.docketsAfterAudit, r.docketedClosesRefused, r.docketedOffList
	res.hearingsAfter = r.hearingsAfter
	res.lockRefused = r.lockRefused
	res.partRefused, res.partsRecorded = maps.Clone(r.partRefused), r.partsRecorded
	r.mu.Unlock()
	// THE STREAM'S TALLIES ARE READ WITH r.mu RELEASED: each takes it (docketTally to copy the drives'
	// counts, lockedAxes through noteActErr on an unreadable record), and sync.Mutex is not reentrant.
	_, res.gradeRulings = r.lockedAxes()
	res.proposalGates = r.docketTally()
	for _, o := range partyOracles {
		if n := res.proposalGates[o.key]; n > 0 && res.err == "" {
			res.err = fmt.Sprintf("the record holds %d of %s (%s)", n, o.what, o.key)
			if what := r.partyNamed[o.key]; what != "" {
				res.err += ": " + what
			}
		}
	}
	if msg := r.partyForcedErr(res.proposalGates); msg != "" && res.err == "" {
		res.err = msg
	}
	// PARTS SEED'S RUN DRIVES EVERY PART REFUSAL, and one it drove none of fails it here.
	if missed := r.partsMissed(); len(missed) > 0 && res.err == "" {
		res.err = "forced parts: the run drove no " + strings.Join(missed, ", ") + " refusal"
	}
	// NO POSITION ON THE RECORD IS FROM A SEAT BUT THE CHAIR, AND NO CLOSING FROM A SEAT THAT IS NO
	// PARTY — read off the record, so a refusal that logged and wrote the act anyway fails here.
	minter := map[string]string{}
	for _, e := range board.Events {
		if m := e.GetMint(); m != nil {
			minter[m.GetGapId()] = e.GetSeatId()
		}
	}
	gapTally(&res, board, oracleRun)
	for _, e := range board.Events {
		if e.GetType() == recordpb.EventType_EVENT_TYPE_POSITION && e.GetSeatId() != "red-chair" && res.err == "" {
			res.err = "position duty: the record holds a position by " + e.GetSeatId() + ", and the position is the chair's"
		}
		if c := e.GetClosing(); c != nil && res.err == "" {
			// THE GAP'S TWO PARTIES file its closings: its raiser, and its subject's author.
			author, aerr := record.AuthorOfGap(oracleRun, c.GetGapId())
			switch {
			case aerr != nil:
				res.err = "closing duty: the author of " + c.GetGapId() + " could not be read: " + aerr.Error()
			case !record.IsClosingParty(e.GetSeatId(), minter[c.GetGapId()], author):
				res.err = "closing duty: the record holds a closing on " + c.GetGapId() + " by " + e.GetSeatId() + ", party to no dispute on it"
			}
		}
	}
	for _, e := range board.Events {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch t := body.(type) {
		case *recordpb.BlueEdit:
			if t.GetAnswers() != "" {
				res.editAnswers++
			}
			if t.GetAppliedVerbatim() {
				res.verbatimApplied++
				if !t.GetAccepted() {
					res.typedVerbatim++
				}
			}
		case *recordpb.Mint:
			if t.GetFixBasis() == "verified" {
				res.verifiedBasis++
			}
		case *recordpb.Log:
			// SOURCE IS CHECKED, NOT JUST TYPE. An estoppel entry a SEAT filed is a seat claiming
			// the tool refused it; only the tool's own is evidence the guard ran.
			if t.GetType() == recordpb.LogType_LOG_TYPE_ESTOPPEL &&
				t.GetSource() == recordpb.LogSource_LOG_SOURCE_TOOL {
				res.estoppels++
			}
		}
	}
	// A run that fetched nothing has no cache directory, and that is the honest zero. Any other
	// failure to list it is not.
	ents, cerr := os.ReadDir(filepath.Join(runDir, "cache"))
	if cerr != nil && !os.IsNotExist(cerr) && res.err == "" {
		res.err = "citation axis: the source cache could not be listed, so its files are uncounted: " + cerr.Error()
	}
	for _, e := range ents {
		if !e.IsDir() && e.Name() != "index" {
			res.cacheFiles++
		}
	}
	return res
}

// inquirySoundOracle holds a VERIFIED run to every inquiry being sound, and returns the first breach
// or "". Sound is: its latest fate settles it (neither `proposed` nor `underway`), a check is
// recorded later than that fate and than every gap minted about it, whatever its materiality (ruled
// by gblock 2026-11-10), and no material gap about it is open.
//
// IT READS THE RECORD'S TABLES AND VIEWS, NOT THE FOLD THE GATE READS. inquiry_state gives the latest
// fate's place (status_seq) and the latest check's (check_seq); the gap view gives each gap about
// the inquiry, where it was minted, and whether it is open and material now.
// record.InquiryJudgements is the code under test, so an oracle
// that asked it would agree with whatever it got wrong.
//
// A RECORD IT CANNOT READ IS A BREACH: passing over it would report an unchecked inquiry as sound.
// Any other verdict holds no inquiry to anything — a run that could not get its inquiries sound ends
// CEILING, which the verdict oracle reads.
func inquirySoundOracle(run record.Run, verdict string) string {
	if !passOutcome(verdict) {
		return ""
	}
	db, err := recordsql.Open(filepath.Join(run.Records(), "record.db"))
	if err != nil {
		return "inquiry oracle: the record could not be opened, so whether every inquiry is sound is unchecked: " + err.Error()
	}
	rows, err := db.Query(`
SELECT s."inquiry_id", s."status", s."status_seq", s."check_seq",
       (SELECT MAX(g."minted_seq") FROM "gap" g
          WHERE g."about_kind" = 'inquiry' AND g."about_ref" = s."inquiry_id"),
       (SELECT count(*) FROM "gap" g
          WHERE g."about_kind" = 'inquiry' AND g."about_ref" = s."inquiry_id" AND g."open" AND g."material")
FROM "inquiry_state" s
ORDER BY s."proposed_seq"`)
	if err != nil {
		return "inquiry oracle: inquiry_state and the gaps about each inquiry could not be read, so whether every inquiry is sound is unchecked: " + err.Error()
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, status                   string
			statusSeq, checkSeq, gapMint sql.NullInt64
			wanting                      int
		)
		if err := rows.Scan(&id, &status, &statusSeq, &checkSeq, &gapMint, &wanting); err != nil {
			return "inquiry oracle: a row of inquiry_state could not be read: " + err.Error()
		}
		switch {
		case status == "proposed" || status == "underway":
			return fmt.Sprintf("inquiry oracle: the run recorded VERIFIED with inquiry %s %s — a fate that settles nothing", id, status)
		case wanting > 0:
			return fmt.Sprintf("inquiry oracle: the run recorded VERIFIED with %d material gap(s) about inquiry %s open", wanting, id)
		case !checkSeq.Valid:
			return fmt.Sprintf("inquiry oracle: the run recorded VERIFIED with inquiry %s settled at %q and never checked", id, status)
		case checkSeq.Int64 <= statusSeq.Int64:
			return fmt.Sprintf("inquiry oracle: the run recorded VERIFIED with inquiry %s's latest check (event %d) before its latest fate (event %d)", id, checkSeq.Int64, statusSeq.Int64)
		case gapMint.Valid && checkSeq.Int64 <= gapMint.Int64:
			return fmt.Sprintf("inquiry oracle: the run recorded VERIFIED with inquiry %s's latest check (event %d) before a gap minted about it (event %d)", id, checkSeq.Int64, gapMint.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		return "inquiry oracle: inquiry_state could not be read to its end: " + err.Error()
	}
	return ""
}

// #111: debate.js must REFUSE to dispatch when either model tier is unset — the engine never
// guesses or inherits a tier. The guard throws at the top of the async IIFE, so __result rejects
// with the flag-named message. No binary needed: the throw precedes any tool act.
func TestDispatchRefusesUnsetModel(t *testing.T) {
	wrapped := debateWrapped(t)
	missingSeat := fuzzJSSeats("haiku", "haiku")
	delete(missingSeat, "red-lens-dark-side")
	mixedSeats := fuzzJSSeats("haiku", "haiku")
	mixedSeats["red-lens-dark-side"] = map[string]any{"harness": "antigravity", "model": "gpt-oss-120b-medium"}
	cases := []struct {
		name, want string
		args       map[string]any
	}{
		{"seats unset", "refusing dispatch — seats unset", map[string]any{"runDir": "research/2026-01-01_t", "binDir": "/b", "lanes": 1, "laneFloorOverride": "t"}},
		{"seat model unset", `refusing dispatch — seats["red-lens-dark-side"].model unset`, map[string]any{"runDir": "research/2026-01-01_t", "binDir": "/b", "lanes": 1, "laneFloorOverride": "t", "seats": missingSeat}},
		{"antigravity harness refused", `refusing dispatch — seat red-lens-dark-side specifies harness "antigravity"`, map[string]any{"runDir": "research/2026-01-01_t", "binDir": "/b", "lanes": 1, "laneFloorOverride": "t", "seats": mixedSeats}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loop := eventloop.NewEventLoop()
			var got string
			loop.Run(func(vm *goja.Runtime) {
				vm.Set("args", c.args)
				vm.Set("agent", func(goja.FunctionCall) goja.Value { return goja.Undefined() })
				if _, err := vm.RunString(preamble); err != nil {
					t.Fatalf("preamble: %v", err)
				}
				if _, err := vm.RunString(wrapped); err != nil {
					got = "run: " + err.Error()
				}
			})
			loop.Run(func(vm *goja.Runtime) {
				if v := vm.Get("__result"); v != nil {
					if pr, ok := v.Export().(*goja.Promise); ok && pr.State() == goja.PromiseStateRejected {
						got = pr.Result().String()
					}
				}
			})
			if !strings.Contains(got, c.want) {
				t.Errorf("expected rejection containing %q, got %q", c.want, got)
			}
		})
	}
}

// verbsWithEvents are the record-event-emitting verbs the fuzz is meant to drive — the whole seat
// surface bar the read-only ones (register/show emit no board event). The coverage gate
// asserts each fired at least once across the run set, so a regression that silently STOPS
// emitting one fails loudly. `halt` terminates the run
// and is covered by TestFuzzHaltPath, not the random sweep — the gate skips it (see coverExempt).
var verbsWithEvents = []string{
	"closing", "position", "regrade", "amend", "mint", "close",
	"cite", "verify", "inquiry", "reproduce", "log", "retire",
	"verdict", "spot_check", "certify", "declare", "halt",
	// friction-none is the EXPLICIT NEGATIVE arm of the friction verb — a distinct event type,
	// so a gate listing only "friction" would report the channel covered while the arm that
	// makes an empty log meaningful went undriven.
	"log",
	// The motion collapse (#344): filed by any seat, ruled by one.
	"motion", "motion_rule",
	// Added 2026-08-04 by a census of every type record.Append can write: these two were
	// APPENDABLE BUT UNGATED, so a regression that stopped emitting either would have left the
	// sweep green. `anchor` is a marker's own record (the immortal-marker detector's
	// EXPECTED set is exactly these), `outcome` is the bench's.
	"blue_edit", "anchor", "outcome", "computation",
	// report_part is a lane's part of the report, written by `ingest` in every lane's sitting
	// (parts_test.go) and so REQUIRED by the coverage gate like any other event-emitting verb.
	"report_part",
	// The sitting span (#265), and the first types here that NO VERB WRITES: feov-sitting-write
	// appends them, about a seat, spawned by the SubagentStart/SubagentStop hooks. The sweep writes
	// the close through the same writer at a dispatch's return (dispatchReturns); the opening is
	// exempted below, because the drive opens a sitting by register.
	"sitting_open", "sitting_close",
	// The envelope's admission: written by feov-sitting-write when the PostToolUse hook sees the
	// call returning a seat's envelope succeed, and by the sweep at a dispatch's return.
	"envelope_admitted",
	// The remaining schema types, named so the census below has a complete list to check against.
	"closing", "inquiry_check", "register",
	// The question's parts and their checks (record/questionparts_test.go drives split, cover and check).
	"question_part", "question_part_check",
	// The cast and the dispatch (plans/roundless.md §III.B.1). `cast` is written by setup, before
	// any seat sits; `dispatch` by the chair's `dispatch next`, and by the tool as blue's close is let
	// through, for blue's next sitting (record.ReadAtClose). Exempted below until the workflow
	// the fuzz drives runs the dispatch loop (roundless B-iii), when `dispatch` joins the sweep. `plan`
	// is the plan `dispatch next` stores beside its rows.
	"cast", "dispatch", "plan",
	// The tool's refusal of an act on a gap that moved after the seat's sitting opened, recorded as
	// the seat's read point. Lenses sit concurrently in the sweep, so a seed reaches it.
	"stale",
	// The whole report served to a lens: its pin. A lens sitting reads the report whole most of the
	// time (the red-lens arm of the dispatch), so every seed reaches it.
	"report_read",
	// The tool's tombstone row — a bench ruling's or a verbatim application's bar, and the row that
	// ends one — written beside that act and never by a seat: the sweep's bench rulings and verbatim
	// edits write it.
	"tombstone",
	// The tool putting a gap before the bench — written by the dispatch, never by a seat. Exempted
	// below while no drive of the sweep writes one.
	"docketing",
}

// coverExempt names verbs tallied but NOT required in the random-sweep coverage gate.
var coverExempt = map[string]bool{
	"halt": true, // terminal — covered by TestFuzzHaltPath
	// THE SITTING'S OPENING IS THE SUBAGENTSTART HOOK'S. The drive opens a sitting by register, as
	// a seat no hook bracketed does, so no seed writes a bracket. Driven in
	// internal/hookcmd/sitting_test.go, which asserts both ends land, that a main-agent turn end
	// does not, and that neither hook writes to stdout. Named rather than dropped, so "the sweep
	// does not cover this" stays a line somebody reads.
	"sitting_open": true,
	// THE CAST IS SETUP'S, NOT A VERB'S: written once before the first seat sits, so no seed of
	// the random sweep can produce it. `dispatch` is driven: the chair's first act every sitting.
	"cast": true,
	// NO DRIVE OF THE SWEEP WRITES A DOCKETING YET: the dispatch writes it, and the sweep's dispatch
	// drive files the docket motion. The exemption goes when the dispatch writes docketings.
	"docketing": true,
}

// TestFuzzHaltPath drives the JUDICIAL HALT terminal path — kept OUT of the random sweep because a
// halt ends the run and reshapes every downstream oracle. blue-synthesize files a petition
// (forceHalt guarantees it); the judge-petition sitting rules HALT via the `halt` verb; debate.js
// sets halted, breaks the loop, and the run ends HALTED. Asserts: the run settles as HALTED, a
// halt event is on the record, and the halted run STILL passes verify (a safety exit is a valid
// record, not a broken one). This is the dedicated coverage for `halt`, which the sweep exempts.
func TestFuzzHaltPath(t *testing.T) {
	releaseGate(t)
	sweepPath(t)
	bin := buildBinary(t)
	wrapped := debateWrapped(t)
	runDir, err := os.MkdirTemp("", "fuzz-halt-")
	if err != nil {
		// Not swallowed: an empty runDir resolves every path below against the package
		// directory, which turns a full TMPDIR into a failure that names anything but the disk.
		t.Fatalf("temp dir for the run: %v", err)
	}
	// RELEASE, THEN REMOVE — in that order, and in one defer so the order is the order it reads
	// in. Two defers express it backwards (LIFO), which is the same "the two lines matter in the
	// opposite order to how they read" trap that has now been walked into eleven times. The sweep
	// in runOne releases; these dedicated-path tests copied its MkdirTemp/RemoveAll shape without
	// it, and on Linux the removal succeeds anyway so nothing said a word (#666).
	defer func() {
		_ = recordsql.CloseUnder(runDir)
		_ = os.RemoveAll(runDir)
	}()
	// THE PETITION REACHES THE BENCH THROUGH THE CHAIR'S PLAN, so this run needs what `dispatch
	// next` reads: the cast setup writes, and the report the lanes' parts make. Without them the
	// chair's dispatch is refused ("the record holds no cast"), the plan is empty, and the run ends
	// UNVERIFIED with the petition never heard.
	r := newRunner(bin, runDir, newLockedRand(1))
	haltCast, haltLanes := record.CastFor(3)
	if _, err := record.Append(record.Identity{Run: r.run(), SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: haltCast, LaneSeatIds: haltLanes}); err != nil {
		t.Fatalf("write the cast: %v", err)
	}
	r.forceHalt = true

	result, settledErr := driveDebate(r, wrapped)
	if settledErr != "" {
		t.Fatalf("halt run did not settle cleanly: %s", settledErr)
	}
	if v, _ := result["verdict"].(string); v != "HALTED" {
		t.Fatalf("expected verdict HALTED, got %q", v)
	}
	if h, _ := result["halted"].(bool); !h {
		t.Fatal("forceHalt run did not end halted — the judicial-halt terminal path is unexercised")
	}
	board, err := record.FamilyOf(runtest.Open(t, runDir))
	if err != nil {
		t.Fatalf("board: %v", err)
	}
	halts := 0
	for _, e := range board.Events {
		if e.GetType() == recordpb.EventType_EVENT_TYPE_HALT {
			halts++
		}
	}
	if halts == 0 {
		t.Fatal("no halt event on the record — the halt verb never ran")
	}
	if out, err := tracked(bin, "verify", "--seat-id", "operator", "--run", runDir); err != nil {
		t.Fatalf("verify FAILED on the halted run (a safety exit must still be a valid record):\n%s", truncate(string(out)))
	}
}

// tallyDialectic counts the events that prove the fuzz exercised the paths it claims to.
func tallyDialectic(board record.Family) map[string]int {
	want := map[string]bool{}
	for _, v := range verbsWithEvents {
		want[v] = true
	}
	m := map[string]int{}
	for _, e := range board.Events {
		// The type is an enum now; the tally is keyed on the WORD, which is what verbsWithEvents
		// carries and what the failure message names.
		w := recordpb.Word(e.GetType())
		if want[w] {
			m[w]++
		}
	}
	return m
}

// THIS MAP IS NOT AN ALLOWLIST. A type absent from an allowlist is not checked, and the absence
// is silent: every event type added later defaults to "the report need not render this".
//
// It is EXHAUSTIVE over the types a run actually produces: every event type seen on the
// record must appear here or in reportExemptions with a stated reason, and an unclassified type
// FAILS. A new verb cannot be added without deciding, in writing, what its reader gets.
var dialecticProseKey = map[string]string{
	// The debate proper.
	// THE FIELD NAMES, NOT THE FLAG NAMES. Every entry here said `reason` because that is what a
	// seat TYPES; the schema spells the prose field per verb — a closing stores `text`, an opinion
	// `rationale`, a regrade `basis`. Read against a payload map the wrong name simply never
	// matched, so this gate was inert for most of the types it claims to cover, reporting "the
	// report renders every recorded prose" over rules that could not fire. fieldStr makes the miss
	// loud, which is how these were found.
	"position": "text", "closing": "text",
	// Motions: the ASK and the ANSWER, on one id. `petition-rule` alone used to be the half-dialog — the
	// reader got the bench's ruling with no question attached.
	// The board.
	"mint": "problem", "regrade": "basis",
	// Inquiries: the question, and blue's reason for its fate.
	"inquiry": "question",

	// The lens's below-the-bar work and the fate the chair gave it.
	// Run-level voices.
	"halt": "opinion", "certify": "statement", "declare": "holding",
	// The log: what a seat told the operator. It renders in run.md, beside the seats that sat
	// and filed nothing.
	"log": "text",
	// The motion group. `basis` is the ASK, `opinion` the answer — both render in the report's
	// one Motions section, joined on the motion id (#344).
	"motion":      "basis",
	"motion_rule": "opinion",
	// Red re-reading its own closure archive. The prose is what the sample FOUND — the whole
	// point of sampling — and it reached no reader at all until the floor was enforced (#317).
	"spot_check": "reason",
}

// reportExemptions are event types whose prose is deliberately NOT expected in the report, each
// with its reason. Stated rather than omitted: an absence with no reason is indistinguishable
// from an oversight, which is precisely how this gate decayed.
var reportExemptions = map[string]string{
	"amend":       "a version of its gap's wording, by its minter or by the bench ruling for a gap-on-gap's raiser: the report renders the gap's current version on its row, marked [amended ×N] (plans/findings-fold.md §III.B7, picked 2026-11-26), and every version with its reason reaches the reader through `show changes`, never as an entry of its own",
	"retire":      "an anchor taken off a sentence that stays: an anchor change goes to the work lists, never a section of the set (RULINGS.md 11-20, ruling 1; plans/constitution-gaps.md §III.10c), and its claim is the tool's stamp of that sentence, which the report carries until an edit rewrites it and editHistory renders the edit — that the retire kept its sentence is held at its own event (retiresKeepSentences)",
	"register":    "a seat announcing itself to the run — attribution machinery, and the attribution reaches the reader on every act that seat records, never as an entry of its own",
	"anchor":      "an estoppel key spliced INTO blue/report.md — it is machinery for the edit path, and the text it anchors is the report's own",
	"blue_edit":   "mutates blue/report.md, which assembly ships as written; the edit's effect IS in the report, and rendering the old/new spans again would duplicate the document",
	"report_part": "a lane's part of the report — its text IS blue's report as the lanes recorded it, which every projection renders from and assembly ships as written; rendering it as an entry of its own would duplicate the document",
	// THE DISPATCH MACHINERY (plans/roundless.md §III.B.1). A cast names who may sit; a dispatch
	// records who the chair relayed for one epoch, or the tool's engagement of blue's next sitting. Both are attribution and routing, and both
	// reach the reader through what the dispatched seats then record — never as entries of
	// their own; capture's dispatch-parity audit is their reader.
	"cast":        "the run's roster of seats — routing, read by the register refusal and the dispatch plan, never rendered",
	"dispatch":    "who the chair relayed for one epoch, or whom the tool engaged again — routing, audited by capture against who sat, never rendered",
	"plan":        "the plan the chair's dispatch printed, stored whole — routing, the original capture compares each relay with, never rendered",
	"stale":       "the read point a refusal moved a seat to on a gap that changed under its sitting — the write path's own gate, carrying no prose; the act re-filed carries the seat's",
	"report_read": "the whole report the tool served a lens, at a head — the lens's pin, carrying no prose; the transcript renders it as a served line, and the reader gets the report itself",
	"tombstone":   "the tool's record of what ends a gap's standing — read by the tombstone_standing view, carrying no prose; the act it stands beside carries the seat's",
	"docketing":   "the tool putting a gap before the bench — read by gap_state's standing docketing and the docketings fold, carrying the tool's basis and no seat's prose; the bench's ruling of it carries the bench's",
	// THE HOOKS' FACTS ABOUT A SITTING'S END. Both are written by feov-sitting-write, about a seat
	// and not by it, and carry no prose; their readers are the record's own folds.
	"sitting_close":     "the SubagentStop hook's stop of an agent — read by record.satThroughOf (whether a seat sat through a sitting), record.sittingCloserOf (where a sitting ended), record.FailedSittings (whether it failed), record.registeredSitting (the repeat-register refusal), record.OneCloseASitting (its own write guard), record.TranscriptOf (behind record.SeatModels' served model and show diagnostics), record.TranscriptsOf (capture's transcript list), and migrate's replay (migrate/replay.go) and admissionBefore (migrate/admission.go: the sitting an older source's close ends, which it admits), carrying no prose, never rendered",
	"envelope_admitted": "the PostToolUse hook's admission of a seat's envelope — read by record.FailedSittings, which capture reports and the exchange fold reads (record.noTurnSittingsOf: a failed sitting is no turn), record.OneAdmissionASitting (its own write guard) and migrate's admissionBefore (migrate/admission.go: whether a sitting an older source closed is admitted already), carrying no prose, never rendered",
	// Red's independent re-run. The NOTE is its judgement; whether it reproduced is computed
	// by the tool and rendered beside the computation either way (#343).
	"reproduce":   "reason",
	"verify":      "red adjudicating ONE citation. It reaches the reader through the evidence view rather than the report body: the report carries BLUE's citations (woven into the bibliography), and red's verdict on them is audit provenance rather than a claim the reader acts on. It IS surfaced — attached to the source it names in `show evidence`, in the board's citations count, and a reading that finds against is red's debt until the gap on it stands, which the assembly screen fails the run on while it is open and material",
	"cite":        "resolved rather than rendered — the anchor becomes a visible [^N] with its note, and the source a ## Bibliography line (weaveCitations)",
	"computation": "resolved rather than rendered — weaveComputations splices the computation at its anchor",
	"close":       "the closure's prose is red's acceptance argument and reaches the reader only as an index row today; rendering it in full is tracked, not silently accepted",
	// The logic lens's judgement that a settled inquiry is sound. Its READER IS A GATE: the
	// unchecked_inquiry blocker holds the PASS until a check stands, and a check stands only while
	// no fate or material gap about the inquiry has moved since — so a check a later fate left stale
	// is on the record and printed nowhere. The standing check prints on the inquiry's row
	// (view.go); a shortfall reaches the reader as an ordinary gap about the inquiry.
	"inquiry_check": "read by record.InquiryJudgements as the unchecked_inquiry PASS gate; the standing check prints on the inquiry's row, a stale one nowhere, and a shortfall the lens finds is minted as an ordinary gap about the inquiry, which is what reaches the reader",
	// A question part's text reaches report.md only where the part is not covered, in the sentence the
	// tool composes; its coverage reason is printed in run.md's coverage table.
	"question_part": "text: composed into report.md's coverage line for a part not covered (report.coverageSentence); reason: run.md's coverage table",
	// The logic lens's check of a part's coverage, read as a gate as an inquiry's check is.
	"question_part_check": "read by the question_part_state view as the unchecked_part PASS gate; the standing check prints, its seat and its reason, on run.md's coverage table and in the question projection (`show question`), a stale one nowhere",
	"outcome":             "composed into the outcome stamp by outcomeStamp, from the payload's verdict/deadlocked/exhausted fields rather than a prose field",
	"verdict":             "the chair's PASS, consumed by DeriveVerdict into the terminal outcome and printed as each epoch's recorded verdict in the debate transcript's heading",
}

// basisFields are the DERIVED-NOT-ASSERTED fields, mapped to the event that carries each and a
// phrase the report must contain when that value is on the record.
//
// Every one of these exists because a seat asked to self-report reports the flattering value —
// so each is computed by the tool at the write. Each then gated something (estoppel, the outcome
// cross-check, the claim-loss detector) and reached the reader as NOTHING, which collapsed the
// distinction at the only point where a human could act on it: a verdict the record itself
// decided printed the same word as one the bench merely asserted.
//
// prose keys cannot cover this — a basis is a field on an event whose OTHER prose renders fine,
// so the prose gate is green while the qualifier is gone.
var basisFields = []struct{ evType, key, value, want string }{
	{"outcome", "verdict_basis", "derived", "derived from the record"},
	{"outcome", "verdict_basis", "asserted", "asserted by the bench"},
	{"mint", "fix_basis", "verified", "with the text in front of it"},
	{"mint", "fix_basis", "proposed", "nothing checked this demand"},
	// A computation's basis was already rendered before this gate existed (evidence.md prints it
	// with an explanation of reproducible vs variant). It is here so the coverage is stated rather
	// than assumed — the one that was fine is the easiest to break unnoticed.
	{"computation", "basis", "reproducible", "basis**: reproducible"},
	{"computation", "basis", "variant", "basis**: variant"},
}

func basisRenders(t *testing.T, board record.Family, runDir string) string {
	rpt, err := assembledSet(runDir)
	if err != nil {
		return err.Error()
	}
	var missing []string
	retired := record.RetiredAnchors(board.Events, board.At)
	for _, bf := range basisFields {
		present := false
		for _, e := range board.Events {
			// A CLOSED gap's mint is still on the record but its fix_basis is no longer shown —
			// the demand was met, and the report's closure index is a one-line index by design.
			// Only OPEN gaps are checked, which is where the qualifier changes what a reader does.
			// A RETIRED computation is in no document, so only live computations are checked.
			if recordpb.Word(e.GetType()) != bf.evType {
				continue
			}
			if fieldStr(t, e, bf.key) == bf.value {
				if bf.evType == "mint" {
					m, _ := recordpb.BodyAs[*recordpb.Mint](e)
					if !gapIsOpen(board, m.GetGapId()) {
						continue
					}
				}
				if c, ok := recordpb.BodyAs[*recordpb.Computation](e); ok && retired[c.GetComputationId()] {
					continue
				}
				present = true
				break
			}
		}
		if present && !strings.Contains(rpt, bf.want) {
			missing = append(missing, fmt.Sprintf("%s.%s=%s is on the record and the report never says so (looked for %q)", bf.evType, bf.key, bf.value, bf.want))
		}
	}
	if len(missing) > 0 {
		return "derived-basis absent from report — the qualifier the field exists to preserve:\n" + strings.Join(missing, "\n")
	}
	return ""
}

func gapIsOpen(board record.Family, id string) bool {
	g := board.Gap(id)
	return g != nil && g.Open
}

// flat is s with each run of whitespace one space.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// asRead is s as a markdown reader prints the two edits a shipped .md makes to a seat's text: a `<`
// outside code written `&lt;`, and a footnote opener written `\[^`. Both sides of a comparison are
// read so, so a seat's own `&lt;` reads the same on each.
func asRead(s string) string {
	return strings.NewReplacer("&lt;", "<", `\[^`, "[^").Replace(s)
}

// assembledSet is EVERY document the assembler wrote, concatenated.
//
// The deliverable is a set, and "did this prose reach the reader" is a question about the set:
// a log entry lands in run.md, a motion in judgments.md, a withdrawn claim in CHANGELOG.md.
// An oracle that reads report.md alone measures one document of the artifact and reports the
// others as clean — which is the exact failure shape these gates exist to catch, one level up.
func assembledSet(runDir string) (string, error) {
	var b strings.Builder
	for _, name := range reportdoc.Files() {
		body, err := os.ReadFile(filepath.Join(runDir, name))
		if err != nil {
			continue
		}
		b.Write(body)
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("no assembled document in %s", runDir)
	}
	return b.String(), nil
}

func proseRenders(t *testing.T, board record.Family, runDir string) string {
	rpt, err := assembledSet(runDir)
	if err != nil {
		return err.Error()
	}
	flatRpt := flat(asRead(rpt))
	var missing, unclassified []string
	seen := map[string]bool{}
	for _, e := range board.Events {
		w := recordpb.Word(e.GetType())
		key, ok := dialecticProseKey[w]
		if !ok {
			// An event type in neither table is a DECISION NOBODY MADE. Registering it here
			// costs one line; leaving it unclassified is how four exchanges reached the record
			// and never the reader.
			if reportExemptions[w] == "" && !seen[w] {
				seen[w] = true
				unclassified = append(unclassified, w)
			}
			continue
		}
		// The reader gets the prose as assembly ships it: its tokens taken out as assembly takes them
		// (reportdoc.StripTokens: a token in code stays, and a line left a husk goes with them) — a gap
		// anchor a prescription carried is not prose — and, where the
		// tool places it in a line, on one line; so both sides are read with their whitespace runs one
		// space, and as a reader reads them (asRead). A token the weave turns into a note is read as
		// the note reference it ships as (wovenAsNotes, shipsWoven).
		text := fieldStr(t, e, key)
		// A MINT'S WORDING IS THE GAP'S CURRENT VERSION: the report renders an amended gap's latest
		// wording on its row, and the versions before it reach the reader through `show changes`
		// (§III.B7), so a mint's own problem is owed only while no amend restated it.
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			if g := board.Gap(m.GetGapId()); g != nil {
				text = g.Current().GetProblem()
			}
		}
		prose := flat(asRead(reportdoc.StripTokens(wovenAsNotes(text))))
		if prose == "" || shipsWoven(flatRpt, prose) {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s/%s prose absent from report: %q", e.GetSeatId(), w, prose))
		if len(missing) >= 5 {
			break
		}
	}
	if len(unclassified) > 0 {
		sort.Strings(unclassified)
		return "event type(s) on the record with NO entry in dialecticProseKey and NO stated exemption: " + strings.Join(unclassified, ", ") +
			"\nDecide what the reader gets from each — render it (add the prose key) or say why not (add the exemption). Silence here is how the report loses a whole exchange."
	}
	if len(missing) > 0 {
		return "prose-not-rendered (A1-A3 class):\n" + strings.Join(missing, "\n")
	}
	return ""
}

// wovenNote stands in prose for a run of adjacent woven tokens, the place assembly writes a note
// reference; a byte no seat text and no flat() run holds.
const wovenNote = "\x00"

// wovenAsNotes is s with each run of adjacent tokens the weave turns into a note — a citation's, a
// computation's — replaced by wovenNote, so StripTokens takes out only the tokens assembly takes out.
// A prescription a reading carries holds its sentence's citation token, and an estoppel entry quotes
// that prescription: run.md ships the token as "[^1]", which the token stripped to nothing never matched.
func wovenAsNotes(s string) string {
	var b strings.Builder
	last, prevEnd := 0, -1
	anchor.Each(s, func(start, end int, id string) {
		if anchor.AssemblyOf(id) == anchor.Strip {
			return
		}
		b.WriteString(s[last:start])
		if start != prevEnd {
			b.WriteString(wovenNote)
		}
		last, prevEnd = end, end
	})
	b.WriteString(s[last:])
	return b.String()
}

// shipsWoven reports whether report holds prose, each wovenNote in it read as the note references
// the weave wrote there: one or more "[^N]" / "[^KN]" (adjacent cites of one source share a note).
func shipsWoven(report, prose string) bool {
	if !strings.Contains(prose, wovenNote) {
		return strings.Contains(report, prose)
	}
	parts := strings.Split(prose, wovenNote)
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile(strings.Join(parts, `(?:\[\^K?[0-9]+\])+`)).MatchString(report)
}

// motionIDOf pulls the tool-assigned motion id out of a filing's JSON envelope.
func motionIDOf(out string) string {
	var env struct {
		Result struct {
			MotionID string `json:"motion_id"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		return ""
	}
	return env.Result.MotionID
}

func binDir(bin string) string { return filepath.ToSlash(filepath.Dir(bin)) }

func truncate(s string) string {
	if len(s) > 600 {
		return s[:600] + "…"
	}
	return s
}

// viewNamesForFuzz is the projection set, taken from the command tree so a view added or removed
// is swept without anyone remembering to edit a list here.
var viewNamesForFuzz = seat.ViewNames()

// roleHasGroup asks the REAL command tree whether this role carries this command group.
//
// IT IS A QUERY AND NOT A COPY OF THE RULE. Which roles hold `inquest` is decided in
// seat.RoleVerbs — the seats that adjudicate, which is the chair as well as the bench — and a
// literal `role == "bench" || role == "chair"` here would be that rule written twice, going stale
// the next time it moves. The rule has already moved once, and a hardcoded "show" at the call sites
// is exactly what failed when it did.
// reportTextLines is how many of the report's lines carry text, read off its unselected --json form.
func reportTextLines(bin, group, runDir, sid string) (int, error) {
	out, err := drive(bin, group, "report", "--run", runDir, "--seat-id", sid, "--json")
	if err != nil {
		return 0, err
	}
	var doc struct {
		Lines []struct {
			Text string `json:"text"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return 0, err
	}
	n := 0
	for _, ln := range doc.Lines {
		if strings.TrimSpace(ln.Text) != "" {
			n++
		}
	}
	return n, nil
}

// viewSelects reports whether the view's page, in this role's tree, carries the selector pair.
func viewSelects(role, group, view string) bool { return viewTakes(role, group, view, "match") }

// viewSearches asks the real command tree whether this role's view takes --search.
func viewSearches(role, group, view string) bool { return viewTakes(role, group, view, "search") }

// viewTakes asks the real command tree whether this role's view under group takes flag.
func viewTakes(role, group, view, flag string) bool {
	for _, c := range seat.RoleVerbs(role) {
		if c.Name() != group {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() == view {
				return sub.Flags().Lookup(flag) != nil
			}
		}
	}
	return false
}

// roleHasView asks the real command tree whether this role carries this view under its group: a
// group a role carries can still leave a view off its tree, as `show source` is off the chair's.
func roleHasView(role, group, view string) bool {
	for _, c := range seat.RoleVerbs(role) {
		if c.Name() != group {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() == view {
				return true
			}
		}
	}
	return false
}

func roleHasGroup(role, group string) bool {
	for _, c := range seat.RoleVerbs(role) {
		if c.Name() == group {
			return true
		}
	}
	return false
}

// drivenView records which projections the per-role sweep actually drove.
//
// THE SKIP NEEDS A WITNESS. The sweep now skips a view whose group a role does not carry, and a
// skip is how this oracle's own comment says coverage gaps are born: "a view ships, nobody adds it
// to the list, and the sweep reports full coverage of a surface it never drove." So a view that NO
// role drove fails the sweep rather than passing quietly.
//
// IT IS WRITTEN FROM EVERY WORKER, so it is guarded. The sweep runs FUZZ_C runs at once and each
// one drives every view its roles carry, which made this the one piece of cross-run state on a hot
// path — and an unguarded map written by twelve goroutines is not a flake, it is a crash the
// runtime takes when it happens to notice: `fatal error: concurrent map writes`, killing the gate
// mid-sweep after 400 seconds with no failing assertion to read. Reproduce with
// `FEOV_RELEASE_GATE=1 FUZZ_N=6 FUZZ_C=6 go test -race -run TestFuzzDebate ./releasegate/fuzz/`.
//
// The READ is after wg.Wait, so only the writes ever contended.
var (
	drivenViewMu sync.Mutex
	drivenView   = map[string]bool{}
)

// markViewDriven records that some role drove this projection.
func markViewDriven(v string) {
	drivenViewMu.Lock()
	drivenView[v] = true
	drivenViewMu.Unlock()
}

// surfaceQuorum is the run count at or above which the coverage gates can hold the sweep to the
// FULL surface. Below it a low-frequency path can flake to zero and fail an honest run.
//
// MEASURED, not guessed: across a default 60-run sweep the scarcest path fired
// 9 times (0.15/run), which gives ~10% odds of never firing at N=15 against
// ~0.25% at N=40. The number is shape-dependent — lane-driven verbs scale with `lanes`, dispute-
// driven ones with `maxRounds` — so it is a floor for THIS shape, and a shape change re-tunes it.
// That is why the gates below assert the tally rather than trusting this constant to stand in
// for coverage (#630).
const surfaceQuorum = 40

func TestFuzzDebate(t *testing.T) {
	releaseGate(t)
	bin := buildBinary(t)
	wrapped := debateWrapped(t)

	part, err := parseSweepPart(os.Getenv("FUZZ_PART"))
	if err != nil {
		t.Fatal(err)
	}
	tallyPath := os.Getenv("FUZZ_TALLY")
	switch {
	case part.split() && tallyPath == "":
		t.Fatalf("FUZZ_PART=%d/%d runs one part of the sweep, and FUZZ_TALLY names no file for its tally: the sweep's gates would read nothing of it", part.K, part.Of)
	case !part.split() && tallyPath != "":
		t.Fatalf("FUZZ_TALLY=%s is set for a sweep run whole; a tally is a part's, written under FUZZ_PART=k/K", tallyPath)
	}
	armed := part.armsSweepDrives()
	mootPending.Store(armed)
	mootSpent.Store(false)
	resetClassDrive(armed)
	resetBridgeDrive(part)

	// The DEFAULT is a modest smoke that proves the harness and catches gross regressions in
	// ~15s on Linux — which is what the Linux legs, main pushes, tag builds and the nightly
	// all run. Windows PULL REQUESTS run -short (hooks.yml): each run shells the real binary
	// ~50-70 times, and Windows pays process-spawn cost on every one, which made this
	// package that leg's critical path (573s, measured 2026-08-25) after the RAM disk took
	// I/O out of the bill. What a run proves about the PLATFORM — the .exe build, the
	// spawns, the temp plumbing — run 15 proves as well as run 60; depth past that is
	// statistics on debate semantics, which are platform-independent and keep full depth on
	// Linux. The full 1000-run confidence sweep is on demand:
	// FUZZ_N=1000 go test ./releasegate/fuzz -run TestFuzzDebate -timeout 1200s.
	// THE DEFAULT IS THE QUORUM, so the default sweep is always one that can assert the surface.
	// 60 was a number the gates did not depend on; at production shape a run costs ~2.2x what the
	// smoke shape cost, and the sweep needs exactly enough runs for the coverage gates to hold.
	n := surfaceQuorum
	if testing.Short() {
		n = 15
	}
	if v := os.Getenv("FUZZ_N"); v != "" {
		if k, err := strconv.Atoi(v); err == nil && k > 0 {
			n = k
		}
	}
	// Each run is process-spawn-bound (it shells the real binary ~50-70 times), not CPU-bound,
	// so the goroutines mostly WAIT on subprocesses — oversubscribe past core count to keep every
	// core busy spawning. FUZZ_C overrides.
	concurrency := runtime.NumCPU() * 3
	if v := os.Getenv("FUZZ_C"); v != "" {
		if k, err := strconv.Atoi(v); err == nil && k > 0 {
			concurrency = k
		}
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []outcome
	var runs []runTally

	for i := 0; i < n; i++ {
		seed := int64(i) + 1
		if !part.owns(seed) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			began := time.Now()
			o := runOne(t, wrapped, bin, seed, seed == unverifiedSeed, seed == estoppelSeed, seed == verifiedSeed || positionFormOf(seed) != "")
			// ONE LINE PER RUN, so a slow or stuck seed is named with its length beside it.
			t.Logf("RUNSTAT seed=%d secs=%d epochs=%d verdict=%q limit=%t failed=%t reproduces=%d reruns=%d owedKept=%d lensSittings=%d maxLensSittings=%d bySeat=%v blueSittings=%d blueAgain=%d unsoundReadied=%d/%d spansRefused=%d trifleRemandsRouted=%d err=%q", seed, int(time.Since(began).Seconds()), o.epochs, o.verdict, o.epochLimit, o.err != "", o.reproduces, o.reruns, o.owedKept, sumSittings(o.lensSittings), maxSittings(o.lensSittings), o.lensSittings, o.blueSittings, o.blueAgain, o.unsoundReadied, o.unsoundPlans, o.spansRefused, o.trifleRemandsRouted, runstatErr(o.err))
			// THE ORACLE RUNS ON EVERY RECORD THE SWEEP PRODUCES. The drives above assert that
			// each command SUCCEEDED; the oracle asserts that the record those commands built is
			// one every projection agrees about — the cross-reader class the unit suites cannot
			// see, because each exercises one reader against its own fixture. A violation keeps
			// the run directory like any other failure, so the disagreement can be inspected.
			if o.err == "" {
				// THE FORGED STALENESS (III.1″.6): the seam takes the arm's computation out of its edit's
				// `reopened` now, where no seat writes, and the oracle owes this debate its report.
				forged, ferr := forgeStaleness(&o)
				if ferr != "" {
					o.err = ferr
				} else if forged {
					o.stalenessForged = 1
				}
				res, cerr := consistency.Check(runtest.Open(t, o.runDir))
				var stale, violations []string
				if cerr == nil {
					stale, violations = staleOf(res, o.stalenessAnchor)
				}
				if len(stale) > 0 {
					o.stalenessReported = 1
				}
				switch {
				case o.err != "":
				case cerr != nil:
					o.err = "consistency oracle: " + cerr.Error()
				case forged && len(stale) == 0:
					o.err = "consistency oracle: the seam took " + o.stalenessAnchor + " out of its edit's reopened, so " + stalenessJudge + "'s judgement of it stands on an earlier wording, and the oracle reported no staleness"
				case len(res.Unmeasured) > 0:
					// A RECORD THE DRIVE WROTE HOLDS EVERY FACT THE ORACLE ASKS OF IT: every check records
					// its sentence and the report renders. What it could not measure is not agreement.
					o.err = "consistency oracle: not measured:\n  " + strings.Join(res.Unmeasured, "\n  ")
				}
				if o.err == "" && len(violations) > 0 {
					// THE EVIDENCE TRAVELS WITH THE VIOLATION, because the run directory does
					// not. "A violation keeps the run directory so the disagreement can be
					// inspected" is true on a developer's machine and false everywhere this
					// actually fires: #645 was seen once in ~160 sweeps, inside a CI job, and by
					// the time anyone read the log the directory was gone with the container.
					// A rare violation whose evidence is unreachable can only ever be reported,
					// never diagnosed — so the anchor layer's two sides go into the failure text
					// itself, where the log keeps them.
					o.err = "consistency violations:\n  " + strings.Join(violations, "\n  ") + anchorEvidence(o.runDir)
				}
			}
			// The oracle opened this run's cached handle in-process; release it or the
			// RemoveAll below fails on Windows and the sweep leaks one handle per seed.
			_ = recordsql.CloseUnder(o.runDir)
			mu.Lock()
			runs = append(runs, tallyOf(o))
			if o.err != "" {
				failures = append(failures, o)
			} else {
				os.RemoveAll(o.runDir) // keep only failing runs, for inspection
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	sort.Slice(runs, func(a, b int) bool { return runs[a].Seed < runs[b].Seed })
	if part.split() {
		st := sweepTally{Part: part.K, Parts: part.Of, N: n, Runs: runs, Process: snapshotProcess()}
		if err := writeTally(tallyPath, st); err != nil {
			t.Fatal(err)
		}
		t.Logf("part %d of %d: %d run(s), %d failed; tally written to %s for TestFuzzSweepTally, which judges the sweep's gates",
			part.K, part.Of, len(runs), len(failures), tallyPath)
	} else {
		judgeSweep(t, foldRuns(runs), snapshotProcess())
	}
	if len(failures) > 0 {
		// EIGHT, AND IT SAYS SO WHEN IT TRUNCATES. Sixty seeds failing the same way is a wall of
		// identical text, so the cap is right — but "17/60 failed, see seeds above" over eight
		// printed seeds invites a reader to take the eight as the whole distribution and count
		// classes from them. A silent cap reads as full coverage; this one names what it dropped.
		show := failures
		if len(show) > 8 {
			show = show[:8]
		}
		for _, f := range show {
			t.Errorf("seed %d FAILED (runDir %s):\n%s", f.seed, f.runDir, f.err)
		}
		more := ""
		if len(failures) > len(show) {
			var rest []string
			for _, f := range failures[len(show):] {
				rest = append(rest, fmt.Sprintf("%d", f.seed))
			}
			more = fmt.Sprintf(" — %d of them NOT printed above (seeds %s); re-run one of those directly to see its failure",
				len(rest), strings.Join(rest, " "))
		}
		t.Fatalf("%d/%d fuzz runs failed — see seeds above (reproduce with that seed)%s", len(failures), len(runs), more)
	}
}

// buildBinary is testbuild.Binary: built once per test binary instead of once per call, and
// named by the platform convention rather than an unconditional ".exe".
func buildBinary(t *testing.T) string {
	t.Helper()
	// The sitting writer is built beside it: a dispatch's return writes through it (newRunner).
	testbuild.Binary(t, sittingWriterName)
	return testbuild.Binary(t, "feov-record")
}

// sittingWriterName is the binary the sitting hooks spawn to write a sitting's harness-observed facts.
const sittingWriterName = "feov-sitting-write"

// mintedGapIDs lists the gaps a run actually created, so a scoped-view oracle asks about
// something real rather than about a shape the fuzz happened not to produce this seed.
// someReportAnchor returns one anchor id this run actually put in the report, or "" before any
// marker has been recorded. Read from the RECORD (the ANCHOR events) rather than by scanning
// report.md for a token, so the oracle is not testing the reader with the reader. A gap about a
// section, an inquiry or an anchor names something that is not report text, so there is nothing to
// mark and `show report --anchor` on one correctly finds no window; the anchor events hold only
// what was marked.
// An anchor `retire` took out with its claim is not in the report, and `show report --anchor`
// refuses it by design; the oracle reads a window, so it skips those.
func someReportAnchor(run record.Run) string {
	b, err := record.FamilyOf(run)
	if err != nil {
		return ""
	}
	for _, e := range b.Events {
		if a, ok := recordpb.BodyAs[*recordpb.Anchor](e); ok && a.GetId() != "" {
			if _, retired, err := record.AnchorRemovedAt(run, a.GetId()); err != nil || retired {
				continue
			}
			return a.GetId()
		}
	}
	return ""
}

// someComputation is one recorded computation's anchor and sha256, or "" when the run recorded none.
func someComputation(run record.Run) (anchor, sha string) {
	b, err := record.FamilyOf(run)
	if err != nil {
		return "", ""
	}
	for _, e := range b.Events {
		if p, ok := recordpb.BodyAs[*recordpb.Computation](e); ok && p.GetComputationId() != "" && p.GetBundleSha() != "" {
			return p.GetComputationId(), p.GetBundleSha()
		}
	}
	return "", ""
}

func mintedGapIDs(run record.Run) []string {
	b, err := record.FamilyOf(run)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			out = append(out, m.GetGapId())
		}
	}
	return out
}

// scenarioOf reads a gap's directive BACK FROM THE BOARD, not from Go memory. The round trip
// is part of what is tested: if required_fix stopped surviving a mint, every seat would
// silently revert to coin-flip behaviour and the oracle would catch it.

// retireDrawnAnchor is blue's drawn retire: one anchor drawn from the report, of any kind, taken off a
// sentence that stays word for word. A retire takes one anchor and no text; a claim leaves only by a cut.
// An open gap's own marker is refused naming the gap (F14, openMarkerRetiresRefused). A citation a live
// computation applies goes after those computations (L6, retireCitingFirst). Any other lands, and the
// report after it is the report before it less that one token (anchorRetiresKept).
func (r *runner) retireDrawnAnchor(seatID string) {
	if id := r.drawnRetireAnchor(); id != "" {
		r.retireOneAnchor(seatID, id)
	}
}

// aboutKindOf is the subject kind gap id's mint names, unspecified where the record holds no such gap.
func (r *runner) aboutKindOf(id string) recordpb.AboutKind {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		return recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED
	}
	if g := fam.Gap(id); g != nil && g.Mint != nil {
		return g.Mint.GetAboutKind()
	}
	return recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED
}

// retireOneAnchor is retireDrawnAnchor's retire of id.
func (r *runner) retireOneAnchor(seatID, id string) {
	reason := "fuzz: the anchor cannot stand on its sentence"
	// A SECTION GAP'S TOKEN SITS ON ITS HEADING, on no sentence, and a retire takes an anchor off a
	// sentence: it is no anchor this drive can draw.
	if anchor.Kind(id) == "gap" && r.aboutKindOf(id) == recordpb.AboutKind_ABOUT_KIND_SECTION {
		return
	}
	if anchor.Kind(id) == "gap" && slices.Contains(r.openGaps(), id) {
		out, err := r.do("retire", seatID).set("--anchor", id).set("--reason", reason).result()
		if err == nil || !strings.Contains(out, id) {
			r.noteActErr("blue's retire of open gap " + id + "'s own marker was not refused naming it (F14): " + firstLine(out))
			return
		}
		r.mu.Lock()
		r.openMarkerRetiresRefused++
		r.mu.Unlock()
		return
	}
	if strings.HasPrefix(id, anchorPrefix["citation"]) && !r.retireCitingFirst(seatID, id) {
		return
	}
	before, err := record.RenderRun(r.run())
	if err != nil {
		return
	}
	if _, ok := r.do("retire", seatID).set("--anchor", id).set("--reason", reason).admit(); !ok {
		return
	}
	after, err := record.RenderRun(r.run())
	if err != nil {
		return
	}
	if want := strings.Replace(before, anchor.Token(id), "", 1); after != want {
		r.noteActErr("blue's retire of " + id + " changed the report beyond taking its token off its sentence")
		return
	}
	r.mu.Lock()
	r.anchorRetiresKept++
	r.mu.Unlock()
}

// drawnRetireAnchor names the anchor blue's drawn retire takes: any the report holds, so --anchor is
// driven through its validation on every retire the sweep makes.
//
// THE ESTOPPEL SEED KEEPS ITS APPLIED GAPS' TOKENS. A retire naming a gap's token takes it out of the
// report for good, and a gap with no token is never reopened: it estops to the run's end while blue's
// later edits of its sentence name nothing and swap its words away, so aVerbatimGap finds no applied
// text on the page and mintEstopped drives nothing (CI run 42935559070). The other runs drive the
// retire of a gap token; this one holds its precondition. NO FORCED ARM'S ANCHOR IS EVER THE DRAWN
// RETIRE'S (forcedArmAnchor).
func (r *runner) drawnRetireAnchor() string {
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return ""
	}
	var ids []string
	for _, id := range anchor.IDs(string(cur)) {
		if !(r.forceEstoppel && r.isVerbatimGap(id)) && !r.forcedArmAnchor(cur, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return ids[r.rng.Intn(len(ids))]
}

// coinJudgeTarget is the offered computation the owner's coin judges, drawn from offered less every
// limit seed's subject (limitArmAnchor): a coin's `sound` on the limit seed's unsound computation ends
// the run on no unsound computation for screenAtLimit to fail, as seed 7's drawn re-judgement did.
// false where none is left to draw.
func (r *runner) coinJudgeTarget(offered []string) (string, bool) {
	var drawable []string
	for _, a := range offered {
		if !r.limitArmAnchor(a) {
			drawable = append(drawable, a)
		}
	}
	if len(drawable) == 0 {
		return "", false
	}
	return pick(r.rng, drawable), true
}

// limitArmAnchor is whether id is one of the limit seed's subjects the run must end on as screenAtLimit
// judged them — blue's unsound computation, its refuted citation, or that citation's sentence — so no
// drawn drive judges, reads or mints on it. The seats run concurrently on one generator (lockedRand),
// so which drawn drive reaches one is the interleaving's: on seed 7 a drawn re-judgement of the
// computation `sound` (answerFailed) and another lens's cross-arm mint about the citation
// (crossArmMints) each ended a run on nothing for the screen to fail. limitAnchorLocked is it with r.mu
// held, the one definition reservedDebtSubject and forcedArmAnchor read too.
func (r *runner) limitArmAnchor(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.limitAnchorLocked(id)
}

func (r *runner) limitAnchorLocked(id string) bool {
	return r.forceScreenUnsound && id != "" &&
		(id == r.screenUnsoundComputation || id == r.limitDebtCite || id == r.limitDebtSentenceCited)
}

// forcedArmAnchor is whether id, an anchor of report cur, is one a forced arm placed and acts on, or
// needs standing, at a later sitting or at the run's end. NO DRAWN RETIRE TAKES ONE: it would leave
// the arm nothing to act on — a seam with nothing to forge, a chain with no computation to judge, a
// screen with no unsound computation to fail. Each arm and what it holds:
//   - a forced chain's citation (forcedChainCitation) and computation (forcedChainComputation);
//   - the staleness arm's computation, whose judgement the seam forges standing at the run's end
//     (stalenessAnchor; CI run 45967095843, seed 21);
//   - owedComputationSeed's computations, every one of the run's (computeOwed), owed until its owner sits;
//   - the limit seed's unsound computation and refuted citation, which the run must end on (screenAtLimit);
//   - mintBareSeed's anchors at the end of their sentences, which the lens's prescription then bares
//     (mintBaringKind).
func (r *runner) forcedArmAnchor(cur, id string) bool {
	if r.forcedChainCitation(id) || r.forcedChainComputation(id) {
		return true
	}
	r.mu.Lock()
	staleness, owed, limit := r.stalenessAnchor, r.forceOwedComputation, r.limitAnchorLocked(id)
	mintBare := r.forceMintBare
	r.mu.Unlock()
	switch {
	case id == staleness, limit:
		return true
	case owed && anchor.Kind(id) == "computation":
		return true
	}
	if mintBare {
		for _, kind := range anchor.Kinds() {
			if mintBareAnchor(cur, kind) == id {
				return true
			}
		}
	}
	return false
}

// settlingFates are the fates that settle an inquiry: an approach that ran and answered it, one
// that gave no answer, and one weighed and not run. `proposed` and `underway` settle nothing.
var settlingFates = []string{"confirmed", "refuted", "abandoned", "declined", "deferred"}

// inquiryJudgements is the drive's read of every inquiry's judged state: record.InquiryJudgements,
// with a read that fails kept on the runner so runOne fails the run on it. ok is false for that
// read, and the caller leaves every inquiry alone — it knows neither what is open nor what is owed.
func (r *runner) inquiryJudgements() ([]record.InquiryJudgement, bool) {
	js, err := record.InquiryJudgements(r.run())
	if err != nil {
		r.mu.Lock()
		if r.inquiryReadErr == "" {
			r.inquiryReadErr = err.Error()
		}
		r.mu.Unlock()
		return nil, false
	}
	return js, true
}

// settleOpenInquiries is blue's fate on every open inquiry, one per inquiry per sitting: each is a
// blocking item on its work list, and the PASS waits on a fate that settles it. One time in five
// the research goes on and `underway` is recorded again with what was learned; a forced run settles
// every one, since an inquiry left open holds the PASS its verdict drives.
//
// A SOUND INQUIRY IS SOMETIMES GIVEN A NEW FATE, which leaves its check stale: the logic lens owes
// it again, and the oracle's "check later than the latest fate" is then a claim a run can break.
func (r *runner) settleOpenInquiries(seatID string) {
	js, ok := r.inquiryJudgements()
	if !ok {
		return
	}
	// A FORCED CHAIN THAT WANTS BLUE ABSENT SETTLES EVERY ONE: its owner acts only in a sitting whose
	// plan does not ready blue-respond (chainWantsBlueAbsent), and an open inquiry readies blue-respond
	// on every plan. A reaffirmed `underway` there left every plan of seed 6 readying blue, and the chain
	// never reached its judgement.
	keepOpen := !r.forcedVerdict() && !r.chainWantsBlueAbsent()
	for _, j := range js {
		switch {
		case j.Open() && keepOpen && r.coin(20):
			r.do("inquiry record", seatID).set("--id", j.ID).set("--as", "underway").
				set("--reason", "fuzz: the research goes on; what this sitting learned narrows it").admit()
		case j.Open():
			r.do("inquiry record", seatID).set("--id", j.ID).set("--as", pick(r.rng, settlingFates)).
				set("--reason", "fuzz: what the approach found, or why it stops here").
				on(50, "--method", "fuzz-method").admit()
		case j.State() == record.InquirySound && !r.forcedVerdict() && r.coin(10):
			r.do("inquiry record", seatID).set("--id", j.ID).set("--as", pick(r.rng, settlingFates)).
				set("--reason", "fuzz: a later reading changes what the fate says").admit()
		}
	}
}

// The refusal classes of `inquiry check` the drive holds the tool to, each with the code its refusal
// carries. An empty reason is the schema's required-field refusal, coded missing_field.
const (
	checkNonOwner    = "non_owner"
	checkEmptyReason = "empty_reason"
	checkWanting     = "wanting"
	checkOpen        = "open"
	checkStands      = "already_stands"
)

// inquiryCheckClasses is every refusal class with its code, in the order the sweep reports them.
var inquiryCheckClasses = []struct {
	class string
	code  feov.Code
}{
	{checkNonOwner, feov.RoleViolation},
	{checkEmptyReason, feov.MissingField},
	{checkWanting, feov.Conflict},
	{checkOpen, feov.Conflict},
	{checkStands, feov.Conflict},
}

// inquiryCheckCode is the code a refusal class carries.
func inquiryCheckCode(class string) feov.Code {
	for _, c := range inquiryCheckClasses {
		if c.class == class {
			return c.code
		}
	}
	panic("inquiryCheckCode: no refusal class " + class)
}

// checkInquiries is a red lens's part in an inquiry's judgement. The OWNER (record.InquiryOwner)
// checks every settled inquiry no check stands on and no material gap is about — the blocking item
// its work list carries for each — and drives each refusal class once a run on the inquiry in that
// state. Any other lens drives the owner's refusal once a run: its gap about an inquiry
// is its say, and the check is not.
//
// AN INQUIRY WHOSE FATE, OR A GAP ABOUT IT, LANDED AFTER THE OWNER'S SITTING OPENED IS LEFT for the
// sitting the owner is readied for next: the check would judge the fate without what landed in hand,
// and the tool refuses it.
func (r *runner) checkInquiries(seatID string) {
	r.mu.Lock()
	composedBefore := r.composedGap
	r.mu.Unlock()
	js, ok := r.inquiryJudgements()
	if !ok || len(js) == 0 {
		return
	}
	if seatID != record.InquiryOwner() {
		r.checkRefused(checkNonOwner, seatID, js[r.rng.Intn(len(js))].ID, "fuzz: this lens reads the inquiry as sound")
		return
	}
	b, ok := r.board()
	if !ok {
		return
	}
	sitting := b.At.LatestSittingOf(seatID)
	for _, j := range js {
		switch j.State() {
		case record.InquiryOpen:
			r.checkRefused(checkOpen, seatID, j.ID, "fuzz: judged before blue settled it")
		case record.InquiryWanting:
			r.checkRefused(checkWanting, seatID, j.ID, "fuzz: judged while a material gap about it is open")
		case record.InquirySound:
			r.checkRefused(checkStands, seatID, j.ID, "fuzz: judged again, with another reason")
		case record.InquiryUnchecked:
			if j.Fate > sitting || j.GapMint > sitting {
				continue
			}
			r.checkRefused(checkEmptyReason, seatID, j.ID, "")
			args := []string{"inquiry", "check", "--seat-id", seatID, "--id", j.ID,
				"--reason", "fuzz: its fate is the report's account of the research it names"}
			out, err := r.exec(args...)
			if err == nil {
				r.mu.Lock()
				r.inquiryChecks++
				r.mu.Unlock()
				continue
			}
			// A FATE OR A MINT ABOUT IT LANDED BESIDE THE CHECK, from a seat sitting alongside: the
			// refusal is the record's answer to a judgement of what no longer stands. Any other
			// refusal fails the run.
			if now, ok := r.inquiryJudgement(j.ID); ok && (now.Fate != j.Fate || now.GapMint != j.GapMint || now.State() != record.InquiryUnchecked) {
				noteEither(args, "the inquiry moved under the owner's check", false)
				continue
			}
			// THE VOICE LENS'S GAP ABOUT IT LANDED BESIDE THE CHECK and closed again before the re-read, so the inquiry reads unchecked on both sides of a refusal that
			// named the gap (composedsource_test.go).
			r.mu.Lock()
			composedBeside := r.composedInquiry == j.ID && r.composedGap != composedBefore
			r.mu.Unlock()
			if composedBeside {
				noteEither(args, "the voice lens's gap about the inquiry landed beside the owner's check", false)
				continue
			}
			r.noteActErr("refused, and the drive expects it admitted: " + firstLine(out) + ": " + err.Error())
		}
	}
}

// inquiryJudgement is one inquiry's judgement as the record now reads it.
func (r *runner) inquiryJudgement(id string) (record.InquiryJudgement, bool) {
	js, ok := r.inquiryJudgements()
	if !ok {
		return record.InquiryJudgement{}, false
	}
	for _, j := range js {
		if j.ID == id {
			return j, true
		}
	}
	return record.InquiryJudgement{}, false
}

// checkRefused drives one refusal class of `inquiry check` on inquiry id, once a run, and holds the
// tool to refusing it with the class's code.
//
// AN ADMISSION IS A DEFECT unless the inquiry moved out of the class's state between the read and
// the check: blue settling an open one, or the minter closing the gap that made one wanting. The
// re-read tells the two apart — an admission the record still shows the inquiry open or wanting
// after is the tool admitting what it must refuse.
func (r *runner) checkRefused(class, seatID, id, reason string) {
	r.mu.Lock()
	driven := r.inquiryCheckRefused[class] > 0
	r.mu.Unlock()
	if driven {
		return
	}
	args := withJSON([]string{"inquiry", "check", "--seat-id", seatID, "--id", id, "--reason", reason})
	out, err := r.exec(args...)
	argv := strings.Join(args, " ")
	if err == nil {
		now, ok := r.inquiryJudgement(id)
		moved := ok && (class == checkOpen && !now.Open() || class == checkWanting && len(now.Wanting) == 0)
		if moved {
			noteEither(args, "the inquiry left the "+class+" state under the check", true)
			return
		}
		r.noteActErr(argv + ": admitted, and the drive drives it to be refused (" + class + "): " + firstLine(out))
		return
	}
	code := inquiryCheckCode(class)
	env, ok := refusalEnvelopeIn(out)
	switch {
	case !ok:
		r.noteActErr(argv + ": refused under --json with no refusal envelope: " + firstLine(out))
	case env.Code != string(code):
		r.noteActErr(fmt.Sprintf("%s: refused with code %q, and the %s check is refused as %q: %s", argv, env.Code, class, code, firstLine(env.Error)))
	default:
		r.mu.Lock()
		if r.inquiryCheckRefused == nil {
			r.inquiryCheckRefused = map[string]int{}
		}
		r.inquiryCheckRefused[class]++
		r.mu.Unlock()
	}
}

// recomputeOpenComputations audits the computation answering each open COMPUTE gap, and the gap's minter
// closes on that computation's own comparison rather than on its own say-so. The computation's OWNER
// reproduces it — executing the bundle where nobody has, else comparing against its standing re-run —
// and judges its sentence: the one audit that does not end in believing bytes somebody else chose.
// Every other lens reads the computation's comparison off `show evidence` and executes nothing: a
// computation's sentence is content to it.
func (r *runner) recomputeOpenComputations(seatID string) {
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return
	}
	computationFor := map[string]string{} // gap -> the anchor of the computation that answers it
	for _, e := range b.Events {
		if p, ok := recordpb.BodyAs[*recordpb.Computation](e); ok && p.GetAnswers() != "" && p.GetComputationId() != "" {
			computationFor[p.GetAnswers()] = p.GetComputationId()
		}
	}
	standing := map[string]bool{} // anchor -> its own comparison against its bundle's re-run reproduced
	for _, p := range record.EvidenceJSONOf(b.Events, b.At, "", nil).Computations {
		standing[p.Anchor] = p.Rerun == recordpb.Word(recordpb.Rerun_RERUN_REPRODUCED)
	}
	for _, id := range r.openGaps() {
		if d := r.scenarioOf(id); d != dirCompute && d != dirComputeDrifts {
			continue
		}
		at := computationFor[id]
		if at == "" {
			continue // blue has not answered it yet; red has nothing to re-run
		}
		if seatID != computationOwner {
			if standing[at] {
				r.reproduced.add(id)
			}
			continue
		}
		out, err := r.exec("--json", "reproduce", "--seat-id", seatID, "--anchor", at, "--as", r.judgement(), "--reason", "fuzz: read the script and re-ran it")
		if err != nil {
			continue
		}
		var env struct {
			Result struct {
				Reproduced bool `json:"reproduced"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) == nil && env.Result.Reproduced {
			r.reproduced.add(id)
		}
	}
}

func (r *runner) scenarioOf(gapID string) string {
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return ""
	}
	g := b.Gap(gapID)
	if g == nil || g.Mint == nil {
		return ""
	}
	return g.Mint.GetRequiredFix()
}

// blueRespondTo carries out the scenario each open gap was minted with — one decision per gap,
// taken from the gap rather than from a coin, which is what makes the terminal state assertable.
func (r *runner) blueRespondTo(seatID string, open []string) {
	last := ""
	if r.forceEstoppel {
		open, last = r.verbatimLast(open)
	}
	for _, id := range open {
		switch r.scenarioOf(id) {
		case dirApply:
			// The only branch that sets applied_verbatim, and so the only one that estops red.
			//
			// EVERY WAY IT CAN FAIL IS COUNTED, because the fallthrough below is silent and the
			// gate downstream reported "0 verbatim applications" across 60 runs without being
			// able to say whether the branch was never taken, took and found no proposal, took
			// and found the span already edited away, or ran and was REFUSED. Four causes, one
			// zero — the plausible-zero shape, in the instrument meant to detect it.
			if id == last {
				r.swapToProposal(seatID, id)
			}
			cur, err := record.RenderRun(r.run())
			gid, fo, fn := r.proposalFor(id, cur)
			switch {
			case gid == "":
				r.noteApplyMiss("no proposal on the gap (red minted prose-only)")
			default:
				switch {
				case err != nil:
					r.noteApplyMiss("report unreadable: " + err.Error())
				case !strings.Contains(string(cur), fo):
					r.noteApplyMiss("the proposed span is no longer in the report (an earlier edit moved it)")
				default:
					// TWO WAYS TO APPLY THE SAME PROPOSAL, and the sweep only ever drove one.
					//
					// `--accept` is the whole point of the flag: the tool reads --quote and --new
					// off the gap's own mint, so blue accepts the raiser's text WITHOUT retyping it.
					// Retyping is the path that can silently diverge — a seat that mistypes one
					// character has authored an edit while claiming to have accepted one — which
					// is why the flag exists and why leaving it undriven mattered.
					//
					// Both arms stay. They are different write paths: `--accept` is refused when
					// red prescribed no concrete text, and the explicit arm is what a seat uses
					// when it is applying something red did NOT prescribe verbatim.
					// ALTERNATING, NOT A COIN — and the difference is a gate that flakes.
					//
					// This was `r.coin(50)` on a branch that is itself rare: the apply path needs
					// a dirApply scenario, a gap carrying a concrete proposal, and the proposed
					// span still in the report. Measured across sweeps it reaches here 8-13 times
					// in 40 runs, so a 50% coin on top has a real chance of never choosing one
					// arm — and it did, reporting `blue edit --accept` as never passed on an
					// honest sweep. That is the surfaceQuorum problem one layer down: the gate
					// asserts full coverage, so a low-frequency drive must not be probabilistic.
					//
					// ACROSS THE SWEEP, NOT WITHIN A RUN — and the first attempt got that wrong.
					// A per-runner counter alternates nothing when the branch fires about once
					// per run: every run took turn 1 and chose the same arm, so `--accept` was
					// still never passed. The coverage gate is a property of the SWEEP, so the
					// thing that guarantees both arms has to be too.
					useAccept := applyTurn.Add(1)%2 == 0
					// --accept NAMES THE GAP the edit answers, so it carries no --answers beside it.
					edit := r.do("edit", seatID)
					if useAccept {
						edit = edit.set("--accept", id).
							set("--reason", "fuzz: accepting red's prescribed fix on "+id+" exactly as recorded")
					} else {
						edit = edit.set("--answers", id).set("--quote", fo).set("--new", fn).
							set("--reason", "fuzz: applying red's proposed text verbatim")
					}
					if out, err := edit.result(); err != nil {
						r.noteApplyMiss("blue edit REFUSED: " + firstLine(err.Error()) + " — " + firstLine(out))
						r.noteUnanswered(id, "blue's apply refused: "+firstLine(out))
						break
					}
					r.noteVerbatimGap(id, fn)
					continue
				}
			}
			// No applicable pair — degrade to a counter-edit rather than fake one.
			fallthrough
		case dirCounter:
			r.counterEdit(seatID, id)
		case dirDisputeWon, dirDisputeLost:
			// AN AXIS A RULING LOCKED TAKES NO PROPOSED REGRADE: the dispute contests an axis that is
			// still the parties'.
			held := r.benchGrades(id)
			var free []string
			for _, d := range disputeDims {
				if _, set := held[d]; !set {
					free = append(free, d)
				}
			}
			if len(free) == 0 {
				continue
			}
			dim := pick(r.rng, free)
			// A DIFFERENT GRADE FROM THE ONE ON THE BOARD. A motion proposing the grade already
			// there is refused now (it asks for no change), and a drive that hits that 1 time in
			// 5 would report as a missing dispute event three layers away — which is exactly the
			// shape the hyphenated grade words produced.
			proposed := r.gradeOtherThan(r.currentGrade(id, dim))
			// THE CONTEST IS A PROPOSED REGRADE, filed once per gap: the gap holds one proposal at a
			// time, and the bench sides with it (dirDisputeWon) or rejects it (dirDisputeLost). It is refused before the gap's first counted exchange, and
			// blue files it again at a later sitting. A GAP BEFORE THE BENCH IS FILED ON ALL THE SAME: the
			// record refuses a proposal on a docketed gap, or on one another proposal stands on, and the
			// refusal kept is what the oracle reads.
			if r.disputeFiled.has(id) {
				continue
			}
			_, err := r.exec("--json", "motion", "docket", "file", "regrade", "--seat-id", seatID, "--id", id,
				"--"+dim, proposed, "--reason", "fuzz: contesting the grade on "+id)
			// THE REFUSAL IS KEPT, because the oracle downstream reports its ABSENCE and cannot
			// say why. `scenario DISPUTE: G1 has no dispute event` is what a discarded error
			// looks like from the far end — a coverage report about a drive that ran fine.
			if err != nil {
				if r.disputeRefusals == nil {
					r.disputeRefusals = map[string]string{}
				}
				r.disputeRefusals[id] = err.Error()
				continue
			}
			r.disputeFiled.add(id)
		case dirCompute, dirComputeDrifts:
			// SETTLE IT BY COMPUTING. The program is written into a bundle of its own and the tool
			// runs it TWICE in fresh copies, so this drives the real interpreter, the store, the
			// anchor splice and the reproducible/variant grading — and --answers ties the execution
			// to the gap it settles, which is what makes red's re-run targetable rather than arbitrary.
			body := "console.log('settles " + id + "');"
			drifts := r.scenarioOf(id) == dirComputeDrifts
			if drifts {
				body = "console.log(Math.random());" // graded `variant`, and it will not re-run the same
			}
			if dir, argv, err := r.writeBundle("fuzz-answer-"+id+".js", body); err == nil {
				quote, moved := r.reportQuote(fuzzQuote)
				comp := r.do("compute", seatID).
					set("--quote", quote).
					set("--dir", dir).
					set("--answers", id).
					set("--reason", "fuzz: computing rather than arguing").
					runs(argv)
				if drifts {
					comp.set("--variance", "every run prints one number in [0, 1)")
				}
				// The METHOD is cited and the instance computed — that pairing is the whole
				// claim of the computation axis. It passed the FABRICATED label "c-fuzz", which named
				// no citation on the record: a computation claiming a provenance it did not have, and
				// the report rendered the link. `requireCitation` refuses it now, so this takes
				// a real anchor off the record — the same discipline someCitation
				// already impose everywhere else a label is passed.
				if anchor := r.someCitation(); anchor != "" && r.coin(50) {
					comp.set("--cites", anchor)
				}
				_, ok := comp.admit()
				noteMovedQuote("compute", moved, ok)
			}
		case dirIgnore:
			// Deliberately nothing. The oracle asserts NO edit answers this gap, which is what
			// proves --answers records provenance rather than decorating it.
		}
	}
}

// heldUnexchanged reports whether the last attempt at gapID's proposed regrade was refused by the
// exchange gate — a proposal waits for the gap's first counted exchange, and a gap whose lens sitting
// the record cannot close stands NOT MEASURED — or by a ruling's tombstone on it, which bars the dispute
// the scenario asked for (estopped_refused). The drive files again at each later blue sitting on the gap
// until one lands, so the refusal kept is the last attempt's: a count the record reaches after blue's
// last sitting on the gap (a lens sitting closed later, or at the run's end) came too late for any.
//
// A GAP THE RECORD HELD BEFORE THE BENCH takes no proposal either: docketed at impasse, its contest is
// the docketing's and the closings argue it; with another proposal standing on it, the gap holds that
// one; and blue, having filed its closing on the gap in the sitting, cannot owe it a second. The drive's
// last attempt refused by any of these is the record's answer to the scenario.
func (r *runner) heldUnexchanged(gapID string) bool {
	why := r.disputeRefusals[gapID]
	for _, held := range []string{tombstoneStands, "a proposal on a gap is admitted once it has had one exchange",
		"no proposal is filed on a docketed gap", "a gap holds one proposal at a time",
		"a proposal now would owe it a second closing"} {
		if strings.Contains(why, held) {
			return true
		}
	}
	return false
}

// counterEdit makes a real edit that is NOT red's proposed text, or the subject's own act where no edit
// answers the gap.
func (r *runner) counterEdit(seatID, gapID string) {
	if !r.takesEvidence(gapID) {
		r.answerByItsAct(seatID, gapID, "fuzz: blue's answer to "+gapID)
		return
	}
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return
	}
	oldSpan, newSpan, why := r.counterPair(string(cur), gapID)
	if why != "" {
		r.noteUnanswered(gapID, "no edit of the report changes the gap's subject: "+why)
		return
	}
	run := r.edgeRun(cur, oldSpan)
	a := r.do("edit", seatID).set("--quote", oldSpan+run).set("--new", newSpan+run).
		set("--answers", gapID).set("--reason", "fuzz: counter-edit, not the raiser's text")
	out, err := a.result()
	switch {
	case err == nil:
	case heldUntilItsRuling(a.all(), out+err.Error()):
		// THE FREEZE HOLDS THE SPAN for a statement before the bench: kept, as the oracle's answer.
		r.noteUnanswered(gapID, "blue's counter-edit held by the freeze: "+firstLine(out))
	default:
		r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
	}
}

// noteUnanswered keeps why blue's latest edit answering gapID did not land, which the APPLY oracle reads
// (applyHeldByFreeze) and names beside a gap left with no edit answering it.
func (r *runner) noteUnanswered(gapID, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.unanswered == nil {
		r.unanswered = map[string]string{}
	}
	r.unanswered[gapID] = why
}

// applyHeldByFreeze reports whether blue's last attempt to answer gapID was refused by the freeze — red's
// text in a closing holds the span until its ruling — the record's
// answer to an APPLY the scenario asked for.
func (r *runner) applyHeldByFreeze(gapID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Contains(r.unanswered[gapID], "holds until its ruling")
}

// proposalFor returns the concrete pair for ONE gap over the report cur, when it carries one — the
// pair the board serves and `--accept` sends (record.Proposal), so typing it is applying it verbatim.
func (r *runner) proposalFor(gapID, cur string) (string, string, string) {
	b, err := record.FamilyOf(r.run())
	if err != nil {
		return "", "", ""
	}
	g := b.Gap(gapID)
	if g == nil || g.Mint == nil || g.Mint.GetFixBasis() != "verified" {
		return "", "", ""
	}
	old, fixNew, found, err := record.Proposal(r.run(), gapID, cur)
	if err != nil || !found {
		return "", "", ""
	}
	return gapID, old, fixNew
}

// edgeRun is what an edit of span writes after it in both --quote and --new: half the time the
// anchor run standing at its end, quoted as `show report` prints it and carried, and half the time
// nothing — the quote stops before the run, which stays where it stands. Both are legal, so neither
// may add a refusal.
func (r *runner) edgeRun(cur, span string) string {
	if r.coin(50) {
		return ""
	}
	return abuttingRun(cur, span)
}

// abuttingRun is the anchor run standing right after span's first occurrence in cur.
func abuttingRun(cur, span string) string {
	i := strings.Index(cur, span)
	if i < 0 {
		return ""
	}
	after := cur[i+len(span):]
	return after[:anchor.SkipRun(after, 0)]
}

// ---- read-only INVOCATION: the surfaces the event gate is blind to ----
//
// These verbs RECORD NOTHING, so the event-type gate cannot see them: of 44 seat verbs, every
// one with zero fuzz coverage was of this kind, plus 7 of 9 root commands. What follows only
// CALLS them — the counting is done by the execution tally (noteExec), which observes every
// invocation the harness makes rather than keeping a second ledger of its own.

// readOnly invokes a record-nothing seat verb. r.exec tallies it; a non-zero exit shows up in
// the report's refusal count, which is where the dead `lens inquiry` drive and the misrouted
// `frontier` registration were both found.
func (r *runner) readOnly(verb, seatID string, extra ...string) {
	args := append([]string{verb, "--seat-id", seatID}, extra...)
	r.admit(args...)
}

// readOnlySurfaces is the CENSUS, not a sample: every record-nothing surface a seat or the
// operator can reach, with the argv that exercises it. Adding a read-only verb without adding
// it here leaves it unfuzzed, and the gate below is what says so out loud.
//
// `setup` and `capture` are deliberately absent and that is stated rather than silently
// omitted: setup CREATES a run (the fuzz builds its run dir directly, so driving setup would
// mean fuzzing a different thing), and capture needs a transcript directory the harness has no
// analogue for. Both carry their own package tests. `hook` reads a JSON payload on stdin rather
// than argv and is covered by internal/cli's hook tests.
var readOnlySurfaces = [][]string{
	// Every SEAT's `show` with no view, which resolves that seat's DEFAULT. Only the chair's was
	// ever driven, so a regression in any other default was invisible. The seat id is what selects
	// the tree now, so it is what distinguishes these four rather than a role word in front.
	{"show", "--seat-id", "blue-respond"},
	{"show", "--seat-id", "red-lens-evidence"},
	{"show", "--seat-id", "red-chair"},
	{"show", "--seat-id", "judge"},
	// The operator renders, over whatever shape the run actually reached.
	{"graph", "--format", "mermaid"},
	{"graph", "--format", "dot"},
	{"count-claims"},
	{"scorecard"},
	{"scorecard", "--card", "red"},
	// Every command's help on a seat's surface, which it produces by running this binary again
	// once per page. One seat is enough: it is one contract on every surface, keyed once.
	//
	// THE OPERATOR RENDERS IT, `--for` NAMES THE SURFACE. `manual` is a generator's command and its
	// own help says a seat "does not run it and cannot" — it left every seat's surface, and this call
	// kept the old form of passing the seat's own id. The read it is asserting is unchanged: blue's
	// whole surface, every page's help produced live.
	{"manual", "--seat-id", "operator", "--for", "blue-respond"},
}

// dashboardArgv is separate because `dashboard` is POSITIONAL — `dashboard <runDir>
// <transcript-dir>` — not `--run`. Discovered by this very census: the first version of it
// passed --run and dashboard failed on all 60 runs with a usage error, which is the census
// working (the surface had never been driven, so nothing here was known).
func dashboardArgv(runDir string) []string {
	return []string{"dashboard", runDir, runDir, "--seat-id", "operator"}
}

func containsFlag(argv []string, flag string) bool {
	for _, a := range argv {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			return true
		}
	}
	return false
}

// sweepReadOnly runs the census against a finished run and reports the first surface that
// fails. Run AFTER the debate so the state is arbitrary rather than empty — an empty run
// proves only that nothing crashed on nothing.
func sweepReadOnly(bin, runDir string) string {
	// The transcript dir is the run dir here: dashboard tolerates finding no agent-*.jsonl,
	// and what is under test is that it RENDERS whatever board shape the run reached.
	if out, err := drive(bin, dashboardArgv(runDir)...); err != nil {
		return "read-only surface `dashboard` failed on a real run shape:\n" + truncate(string(out))
	}
	for _, argv := range readOnlySurfaces {
		args := append(append([]string{}, argv...), "--run", runDir)
		// THE OPERATOR SAYS SO TOO. graph, count-claims, scorecard and the rest are the operator's,
		// and a surface scoped to whoever is asking has nothing to show a caller who has not said.
		if !containsFlag(argv, "--seat-id") {
			args = append(args, "--seat-id", "operator")
		}
		if out, err := drive(bin, args...); err != nil {
			return "read-only surface `" + strings.Join(argv, " ") + "` failed on a real run shape:\n" + truncate(string(out))
		}
	}
	return ""
}

// NO PER-INQUIRY VOTE: an inquiry is on the worklist because the record says so, not because a
// seat voted it there, so PRESENCE is not a question. What is genuinely open — whether
// blue's body delivered the research a line claims — is an ORDINARY GAP now, with the id, the
// grade, the blue duty and the PASS gate every gap already has.
//
// A fuzz action driving a retired verb is not coverage. It would spend every run issuing a command
// the tool refuses, and the refusals would read as the tool working.

// fieldStr reads a named string field off an event's body, by DESCRIPTOR.
//
// The basisFields table is keyed on field names, which is the right shape for it — the same rule
// stated once per (event, field, value) triple. Reading them off typed bodies with a switch would
// be seven near-identical arms, and reading them out of a map is what the migration removed.
//
// THE MISS IS LOUD. A name the schema does not carry FAILS THE TEST rather than returning "", and
// that is the whole reason this is not a bare lookup: a stale key silently never matches, so the
// gate would report "the report never says so" for a field that no longer exists — or, worse,
// report nothing at all and read as covered. record.go's keyFields carries the same warning about
// the same shape.
func fieldStr(t *testing.T, e *record.Event, name string) string {
	t.Helper()
	body, ok := recordpb.Body(e)
	if !ok {
		return ""
	}
	m := body.ProtoReflect()
	fd := m.Descriptor().Fields().ByName(protoreflect.Name(name))
	if fd == nil {
		t.Fatalf("fuzz: %s has no field %q — the basisFields table names a field the schema does not "+
			"carry, so its rule can never match and the gate would read as covered",
			m.Descriptor().FullName(), name)
	}
	if !m.Has(fd) {
		return ""
	}
	if fd.Kind() == protoreflect.EnumKind {
		// An enum field is compared as the record's word for it.
		if vd := fd.Enum().Values().ByNumber(m.Get(fd).Enum()); vd != nil {
			return recordpb.Spelling(vd)
		}
		return ""
	}
	return m.Get(fd).String()
}

// seatOfRole is a dispatched seat of the given role, for drives that iterate roles. The role is no
// longer part of an invocation; the seat id is what selects the tree it runs in.
func seatOfRole(role string) string {
	return map[string]string{
		"blue": "blue-respond", "lens": "red-lens-evidence",
		"chair": "red-chair", "bench": "judge", "lane": seatclass.LaneSeatPrefix + "1",
	}[role]
}

// TestFuzzUnverifiedPath drives the UNVERIFIED terminal verdict deterministically, on the seat-failure
// path: the forced run's lenses mint material gaps blue disputes, and every blue-respond sitting ends
// without its envelope (runner.blueFails), so debate.js stops the debate at blue's NO_PROGRESS_EPOCHS-th
// failed sitting in a row (seatStop) and stamps UNVERIFIED as the asserted word. The record's docket
// cycle keeps a run with blue sitting in progress until its epoch limit, which is CEILING, so a run that
// never stops on a failed seat does not reach UNVERIFIED; this proves the stop, and the record's
// outcome, as TestFuzzHaltPath drives HALTED.
func TestFuzzUnverifiedPath(t *testing.T) {
	releaseGate(t)
	sweepPath(t)
	bin := buildBinary(t)
	wrapped := debateWrapped(t)
	runDir, err := os.MkdirTemp("", "fuzz-unverified-")
	if err != nil {
		// Not swallowed: an empty runDir resolves every path below against the package
		// directory, which turns a full TMPDIR into a failure that names anything but the disk.
		t.Fatalf("temp dir for the run: %v", err)
	}
	// RELEASE, THEN REMOVE — in that order, and in one defer so the order is the order it reads
	// in. Two defers express it backwards (LIFO), which is the same "the two lines matter in the
	// opposite order to how they read" trap that has now been walked into eleven times. The sweep
	// in runOne releases; these dedicated-path tests copied its MkdirTemp/RemoveAll shape without
	// it, and on Linux the removal succeeds anyway so nothing said a word (#666).
	defer func() {
		_ = recordsql.CloseUnder(runDir)
		_ = os.RemoveAll(runDir)
	}()
	// THE SAME RUN THE SWEEP BUILDS, because driveDebate is only half of one. Without the lanes'
	// parts a lens's mint has no quote to attach to and is refused, so red mints nothing and the
	// run takes the engine's degenerate-merge refusal, which is correct and is not this path. The
	// lanes debate.js dispatches record them, as in runOne.
	r := newRunner(bin, runDir, newLockedRand(1))
	// THE CAST SETUP WRITES, as the halt path and the sweep write it. Without it every `dispatch
	// next` is refused ("the record holds no cast"), the driver's fallback plan dispatches nobody,
	// and the run reached UNVERIFIED without one seat dispatched — through the refusal, not the path.
	unverifiedCast, unverifiedLanes := record.CastFor(3)
	if _, err := record.Append(record.Identity{Run: r.run(), SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: unverifiedCast, LaneSeatIds: unverifiedLanes}); err != nil {
		t.Fatalf("write the cast: %v", err)
	}
	r.forceUnverified = true

	result, settledErr := driveDebate(r, wrapped)
	if settledErr != "" {
		t.Fatalf("unverified run did not settle cleanly: %s", settledErr)
	}
	if v, _ := result["verdict"].(string); v != "UNVERIFIED" {
		t.Fatalf("expected verdict UNVERIFIED, got %q — the terminal path this test exists to drive did not run; %s", v, forcedTrajectory(t, runDir, result))
	}
	// THE PATH, not only the word: debate.js writes UNVERIFIED on four arms, and this run's is blue's stop.
	if msg := r.blueFailsForcedErr(result); msg != "" {
		t.Fatalf("%s; %s", msg, forcedTrajectory(t, runDir, result))
	}
	// AND THE RECORD SAYS SO, not just the returned map. This is the assertion the enum gate
	// actually depends on: `outcome --as UNVERIFIED` has to be a value the tool WROTE.
	//
	// It asserted `len(r.openGaps()) > 0` first, on the reasoning that UNVERIFIED-with-nothing-
	// open is a contradiction. That reasoning is debate.js's and it holds where debate.js
	// applies it — at the decision — but not here: the bench disposes the docket in its terminal
	// sitting, so an empty board AFTER the run is ordinary. Measured, it failed 12 of 12 while
	// the verdict itself was right every time, which makes it an assertion about the wrong
	// moment rather than a defect it caught.
	board, err := record.FamilyOf(runtest.Open(t, runDir))
	if err != nil {
		t.Fatalf("board: %v", err)
	}
	recorded, basis := "", ""
	for _, e := range board.Events {
		if o, ok := recordpb.BodyAs[*recordpb.Outcome](e); ok {
			recorded = strings.ToUpper(recordpb.Word(o.GetVerdict()))
			basis = o.GetVerdictBasis()
		}
	}
	if recorded != "UNVERIFIED" {
		t.Fatalf("the record carries outcome %q, not UNVERIFIED — the enum value this test exists to write was not written", recorded)
	}
	// THE BASIS, not only the stamp. UNVERIFIED is the one verdict the record cannot derive, so
	// the outcome that carries it must say it was ASSERTED — a derived UNVERIFIED would mean the
	// derivation invented a terminal state the record does not hold.
	if basis != record.VerdictAsserted {
		t.Fatalf("outcome verdict_basis %q, expected %q — UNVERIFIED was reached, but not as the asserted word this path drives", basis, record.VerdictAsserted)
	}
}

// forcedTrajectory is what a forced drive that missed its verdict leaves to read: the settled return's
// epochs and termination, each plan the record stored with whom it readied and what it docketed, and
// each failed sitting. The log of a part prints a test's failure and nothing of the run behind it.
func forcedTrajectory(t *testing.T, runDir string, result map[string]any) string {
	t.Helper()
	board, err := record.FamilyOf(runtest.Open(t, runDir))
	if err != nil {
		return "the record does not read: " + err.Error()
	}
	stored, err := record.StoredPlans(board.Events)
	if err != nil {
		return "the stored plans do not read: " + err.Error()
	}
	var plans []string
	for _, sp := range stored {
		p := sp.Plan
		var parties, blockers []string
		for _, pa := range p.Parties {
			parties = append(parties, pa.SeatID+strings.Join(pa.GapIDs, ","))
		}
		for _, b := range p.Blockers {
			blockers = append(blockers, string(b.Kind)+":"+b.Subject)
		}
		plans = append(plans, fmt.Sprintf("epoch %d parties[%s] docket%v blockers[%s] pass %v", p.Epoch, strings.Join(parties, " "), p.Docket, strings.Join(blockers, " "), p.PassPermitted))
	}
	var failed []string
	failedSittings, err := record.FailedSittings(runtest.Open(t, runDir))
	if err != nil {
		return "the record's failed sittings do not read: " + err.Error()
	}
	for _, f := range failedSittings {
		failed = append(failed, fmt.Sprintf("%s#%d@epoch%d", f.SeatID, f.Sitting, f.Epoch))
	}
	return fmt.Sprintf("epochs %v, termination %v; failed sittings %v; plans: %s", result["epochs"], result["termination"], failed, strings.Join(plans, " | "))
}

// TestFuzzVerifiedPath drives verifiedSeed's forced-VERIFIED run alone, through runOne, the call
// the sweep makes for that seed — so a run that ends anywhere but VERIFIED is reproducible with
// -run rather than only as one line of a sixty-run sweep. The sweep's own check stays: this test
// runs after TestFuzzDebate's census and cannot supply the word to it.
func TestFuzzVerifiedPath(t *testing.T) {
	releaseGate(t)
	sweepPath(t)
	bin := buildBinary(t)
	wrapped := debateWrapped(t)
	o := runOne(t, wrapped, bin, verifiedSeed, false, false, true)
	defer func() {
		_ = recordsql.CloseUnder(o.runDir)
		if !t.Failed() {
			_ = os.RemoveAll(o.runDir)
		}
	}()
	stat := fmt.Sprintf("epochs=%d limit=%t reproduces=%d reruns=%d owedKept=%d lensSittings=%d maxLensSittings=%d bySeat=%v blueSittings=%d blueAgain=%d run=%s",
		o.epochs, o.epochLimit, o.reproduces, o.reruns, o.owedKept, sumSittings(o.lensSittings), maxSittings(o.lensSittings), o.lensSittings, o.blueSittings, o.blueAgain, o.runDir)
	if o.err != "" {
		t.Fatalf("the forced-VERIFIED run failed: %s\n%s", o.err, stat)
	}
	if o.verdict != "VERIFIED" {
		t.Fatalf("the forced-VERIFIED run on seed %d ended %q, not VERIFIED.%s\n%s",
			verifiedSeed, o.verdict, forcedWhyClause(o.why), stat)
	}
	t.Logf("VERIFIEDSTAT %s", stat)
}

// THE GUARD THAT WOULD HAVE NAMED #637's 29 RUNS. Every case below reached the sweep's
// distribution as `verdicts[""]++` before this change — a bucket that counts like a verdict,
// sorts like a verdict, and satisfies a coverage gate like a verdict, while meaning "this side
// could not read the result".
//
// The gate is on readVerdict rather than on a driven debate deliberately: the miss is a
// PROPERTY OF THE READ, not of any particular run, and a test that had to reproduce the
// upstream conditions would be exactly as unreliable as the symptom it chases.
func TestReadVerdictRefusesAResultThatCarriesNoVerdict(t *testing.T) {
	for _, tc := range []struct {
		name    string
		result  map[string]any
		wantErr string // a substring the message must carry
	}{
		{
			// The measured shape: driveDebate returned (nil, "") because the promise fulfilled
			// with something that was not an object, and every caller read that as success.
			name:    "a nil result is not a settled debate",
			result:  nil,
			wantErr: "no verdict",
		},
		{
			name:    "a result carrying other keys but no verdict",
			result:  map[string]any{"epochs": int64(3), "runDir": "/tmp/x"},
			wantErr: "no verdict",
		},
		{
			name:    "a verdict that is not a string",
			result:  map[string]any{"verdict": 7},
			wantErr: "non-string verdict",
		},
		{
			name:    "an explicitly empty verdict",
			result:  map[string]any{"verdict": ""},
			wantErr: "EMPTY verdict",
		},
	} {
		got, err := readVerdict(tc.result)
		if err == nil {
			t.Errorf("%s: readVerdict returned %q and NO error — the miss is still indistinguishable "+
				"from a terminal verdict", tc.name, got)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: error = %q, want it to mention %q", tc.name, err, tc.wantErr)
		}
		if got != "" {
			t.Errorf("%s: readVerdict returned %q alongside an error; a refused read yields nothing", tc.name, got)
		}
	}
}

// AND THE FIVE REAL VERDICTS STILL PASS. debate.js computes exactly these; a guard that also
// rejected one of them would turn a working sweep red and be indistinguishable, from the
// outside, from the bug it replaced.
func TestReadVerdictAcceptsEveryVerdictDebateJSComputes(t *testing.T) {
	for _, want := range []string{"HALTED", "VERIFIED", "QUALIFIED", "CEILING", "UNVERIFIED"} {
		got, err := readVerdict(map[string]any{"verdict": want, "epochs": int64(1)})
		if err != nil {
			t.Errorf("readVerdict rejected %q, which debate.js line 1166 can produce: %v", want, err)
		}
		if got != want {
			t.Errorf("readVerdict(%q) = %q", want, got)
		}
	}
}

// The keys are named in the failure, and named STABLY — two failures of one shape must produce
// one message, or a reader cannot tell a recurring defect from a family of them.
func TestSortedKeysIsStableAcrossMapIterationOrder(t *testing.T) {
	m := map[string]any{"runDir": "", "verdict": "", "epochs": 0, "lanes": 0}
	first := fmt.Sprint(sortedKeys(m))
	for i := 0; i < 50; i++ {
		if got := fmt.Sprint(sortedKeys(m)); got != first {
			t.Fatalf("sortedKeys is order-dependent: %s vs %s", got, first)
		}
	}
	if first != "[epochs lanes runDir verdict]" {
		t.Errorf("sortedKeys = %s, want sorted order", first)
	}
}

// standingProposals is every proposal on gapID that stands — unanswered, and ended by no concession —
// as the record folds it (record.Motion.Standing), in filing order: a gap holds one at a time.
func (r *runner) standingProposals(gapID string) []string {
	b, ok := r.board()
	if !ok {
		r.noteActErr("the record could not be read for the proposals standing on " + gapID)
		return nil
	}
	var ids []string
	for _, m := range record.MotionsOf(b.Events, b.At) {
		if m != nil && m.Subject == "docket" && m.GapID == gapID && m.Standing() {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// settledByFuzzBench is the proposition every fuzz ruling bars, on the record and on the envelope.
const settledByFuzzBench = "the proposition this ruling bars"

// benchRulesDocket is the bench ruling each gap its sitting is engaged on: a play's gap by its play, and
// every other by the scenario it was minted with.
func (r *runner) benchRulesDocket(seatID string) {
	stillOpen := map[string]bool{}
	for _, id := range r.openGaps() {
		stillOpen[id] = true
	}
	for _, id := range r.engaged(seatID) {
		if r.playsParty(id) && r.partyBench(seatID, id) {
			continue
		}
		const direction = "blue pursuing the stated direction and reporting what it found"
		// A GAP CLOSED SINCE THE BENCH WAS ENGAGED ON IT IS NOT REMANDED: the bench answers it with
		// a side, as for a lost dispute.
		closed := !stillOpen[id]
		// A GAP AT ITS REMAND LIMIT IS NOT REMANDED EITHER: the bench's work list says a remand of it
		// is refused, the bench reaches for one and is refused naming the dispositions that close
		// the gap, and it rules one of them.
		atLimit := !closed && r.scenarioOf(id) != dirDisputeLost && r.remandPastLimit(seatID, id)
		// Where the gap's parties do not both sit after the ruling, that refusal comes first, and
		// benchDisposes drives it.
		if _, parties := r.sitsAfterRuling(); atLimit && parties {
			r.remandPastLimitRefused(seatID, id)
		}
		if !closed && !atLimit && r.scenarioOf(id) != dirDisputeLost {
			if r.benchDisposes(seatID, id, "remanded", "--direction", direction, "--reason", "fuzz: carried with a stated direction for "+id) {
				r.remandRouted(id)
			}
		}
		if closed || atLimit || r.scenarioOf(id) == dirDisputeLost {
			want := pick(r.rng, []string{"repaired", "not_a_defect"})
			// A RULING THAT CLOSES THE GAP ANSWERS WHAT WOULD REOPEN IT ONE OF TWO WAYS, and the
			// drive takes both: nothing would (--final), or a stated condition (--reopens-on).
			answer := []string{"--final"}
			if r.coin(50) {
				answer = []string{"--reopens-on", "a source the ruling did not weigh"}
			}
			r.benchDisposes(seatID, id, want, append(answer, "--reason", "docket-rationale-for-"+id)...)
		}
	}
}

// benchDisposes is the bench answering each docketing standing on gapID, for the outcome want: the
// dispatch writes the docketing — at impasse, at grade movement, or holding a proposal — and convenes the bench on it, and the bench answers it (docketAnswer). A
// gap the bench sits on with no docketing standing is open only where the dispatch convened it on
// nothing, or where an act after the plan that convened it ended its docketing unruled (§III.B5): a party's concession
// in the same epoch — the raiser's close or `--accept M`, the author's `--accept G` — or an amend of
// the gap; or, at the terminal sitting, where the bench ruled it since that plan (answeredSincePlan). It reports whether a remand landed.
func (r *runner) benchDisposes(seatID, gapID, want string, extra ...string) (remanded bool) {
	// THE BENCH FILES NO DOCKET MOTION: reaching for one on the gap it is about to rule is refused.
	if r.coin(25) {
		r.rulerFilingRefused(seatID, "motion", "docket", "file", "close", "--id", gapID, "--as", "not_a_defect",
			"--verified-by", seatID, "--verified-with", "fuzz: the record read", "--verified-against", "fuzz: the gap as it stands",
			"--reason", "fuzz: the bench docketing "+gapID+" to itself")
	}
	ds := r.standingDocketings(gapID)
	if len(ds) == 0 && r.openOnRecord(gapID) && !r.answeredSincePlan(gapID) {
		r.noteActErr("the bench sat on open gap " + gapID + " with no docketing standing on it to answer, and none a concession ended since the plan convened it: " + r.docketingWords(gapID))
	}
	// A REMAND IS OPEN ONLY WHERE BOTH OF THE GAP'S PARTIES SIT AFTER THE RULING: elsewhere the bench
	// reaches for it, the tool refuses it naming who does not sit, and the bench answers a side.
	if _, parties := r.sitsAfterRuling(); want == "remanded" && !parties {
		r.remandWithNoPartiesAfterRefused(seatID, gapID, ds)
		want = "not_a_defect"
	}
	for _, d := range ds {
		answer, remand, unstated := r.docketAnswer(d.ID, want, extra)
		if answer == nil {
			continue
		}
		common := []string{"motion", "docket", "rule", "--seat-id", seatID, "--id", d.ID,
			"--principle", "correctness", "--tension", "cost",
			"--review-flag", "none: the scenario the gap came from settles it", "--settled", settledByFuzzBench}
		if unstated != 0 {
			r.refuseUnstated(d.ID, unstated, append(slices.Clone(common), "--reason", "fuzz: siding with a side that stated nothing"))
		}
		if r.benchRules(append(common, answer...)) && remand {
			remanded = true
		}
	}
	return remanded
}

// envelopeRefusedEarly drives a seat's envelope while an item it owes stands: the record must refuse
// it (record.EnvelopeRefusal — the PreToolUse hook denies the envelope call with it), naming the item.
// It reports whether the drive ran: the item stood and the refusal named it.
//
// WHETHER THE ITEM STANDS IS ASKED OF THE RECORD, AT THE CHECK, on both sides of it (owesNaming) —
// never of what the caller read earlier. Other seats sit while this one does: blue's verbatim
// re-application of the raiser's text ends a lens's reading debt on the sentence by estoppel, blue's cite,
// edit or retire ends others, a sibling's gap discharges one. CI run 42952536058 (seed 2) drove a
// lens's envelope off a reading-debt list read before the loop's earlier acts and blue's concurrent
// ones, and the record, with no debt left, admitted it. An item the record no longer lists before the
// check, or no longer lists after a refusal that did not name it, was cleared by another act: the
// drive did not run, and nothing is counted. One listed on both sides and not named is a defect.
func (r *runner) envelopeRefusedEarly(seatID, standing string) bool {
	before, err := r.owesNaming(seatID, standing)
	if err != nil {
		r.noteActErr(seatID + "'s work list could not be read before its envelope: " + err.Error())
		return false
	}
	if !before {
		// THE WORK LIST AND THE PASS LIST READ ONE BLOCKER SET (passBlockersOf): a reading debt of the
		// seat's on the second and not owed on the first is the product's disagreement, not a race.
		for _, b := range r.readingDebts() {
			if b.Owner == seatID && strings.Contains(b.WorkItem(), standing) {
				r.noteActErr(fmt.Sprintf("%s's reading debt stands on the PASS list and its work list owes no item naming %q: %s", seatID, standing, b.WorkItem()))
				return false
			}
		}
		noteEnvelope(seatID, "not driven early: the record owed no item naming "+strings.TrimSpace(standing))
		return false
	}
	refusal, err := record.EnvelopeRefusal(r.run(), seatID, true)
	if err != nil {
		r.noteActErr(seatID + "'s envelope could not be checked against the record: " + err.Error())
		return false
	}
	if strings.Contains(refusal, standing) {
		noteEnvelope(seatID, "refused, driven before its last item was cleared")
		return true
	}
	after, err := r.owesNaming(seatID, standing)
	switch {
	case err != nil:
		r.noteActErr(seatID + "'s work list could not be read after its envelope: " + err.Error())
	case !after:
		noteEnvelope(seatID, "not driven early: another seat's act cleared the item during the check")
	default:
		r.noteActErr(fmt.Sprintf("%s's envelope with %q owed on its work list before and after the check was not refused naming it: %q", seatID, standing, refusal))
	}
	return false
}

// owesNaming reports whether seatID's work list, read now, holds a blocking item the seat's own act
// clears whose wording holds standing — the items record.EnvelopeRefusal names, by the same reads.
func (r *runner) owesNaming(seatID, standing string) (bool, error) {
	w, err := record.WorkOfSeat(r.run(), seatclass.RoleOfSeat(seatID), seatID)
	if err != nil {
		return false, err
	}
	if w.Sitting.HoldsPass() {
		return false, nil
	}
	owed, _ := w.Sitting.Owed()
	return slices.ContainsFunc(owed, func(it record.Item) bool { return strings.Contains(it.What, standing) }), nil
}

// envelopeEnds is every seat's envelope at the end of its drive: a seat's sitting ends only once
// nothing it owes stands (record.EnvelopeRefusal), so a drive that returns its envelope with an item
// standing is a drive that leaves undone what the record would refuse the seat for. It reports
// whether the record admitted the envelope.
//
// AN ENVELOPE THE RECORD REFUSES IS ANSWERED AND OFFERED AGAIN, as the hook makes a live seat do:
// another seat's act can land after the drive's last pass — blue's cite or computation while the anchor's
// owner sits is that sitting's to check, a sibling lens's close of the gap that held an inquiry wanting
// the inquiry owner's, or the gap that held a question part wanting the part owner's — so a lens
// clears what it now owes and offers the envelope again, at most four times, as a parallel blue can
// place more than once. The check that decides is the last one, with nothing of the seat's own
// between it and the envelope.
//
// A REFUSAL OVER NOTHING BUT READING DEBTS THE SITTING LEAVES IS ANSWERED BY NO PASS, and ends the
// sitting at the check that reads it (refusedOverLeftDebt): each check returns the record's last
// answer, with what it is over read between two answers that agree, so another seat's act landing
// under the check is answered by the next pass, or admits the envelope where it ended the debt.
func (r *runner) envelopeEnds(seatID string) bool {
	refusal, left, err := r.refusedOverLeftDebt(seatID)
	for i := 0; i < 4 && err == nil && refusal != "" && !left && (strings.HasPrefix(seatID, "red-lens-") || seatID == "blue-respond"); i++ {
		// BLUE'S REMEDY OF A CHECK A LENS SITTING ALONGSIDE FAILED after blue's pass is owed the same way.
		r.dischargeOwed(seatID)
		if seatID == "blue-respond" {
			refusal, left, err = r.refusedOverLeftDebt(seatID)
			continue
		}
		r.answerFailed(seatID)
		// AN INQUIRY A SIBLING'S ACT LEFT UNCHECKED: a lens sitting alongside closed or regraded the gap
		// that held it wanting after the owner's pass, and the owner's list now offers its check.
		r.checkInquiries(seatID)
		// A QUESTION PART LIKEWISE: the gap that held it wanting closed under its owner's sitting, after
		// the owner's pass at the parts. The owner alone, as any other lens's call draws its refusal.
		if seatID == record.QuestionPartOwner() {
			r.checkQuestionParts(seatID)
		}
		refusal, left, err = r.refusedOverLeftDebt(seatID)
	}
	switch {
	case err != nil:
		r.noteActErr(seatID + "'s envelope could not be checked against the record: " + err.Error())
	case left:
		// A READING DEBT THE LENS LEAVES STANDING REFUSES ITS ENVELOPE, and the sitting ends without one,
		// as a live seat's does when the hook denies its call: the debt holds the PASS with the lens named
		// until its next sitting mints the gap or reads again, or blue's remedy ends it.
		noteEnvelope(seatID, "refused over a reading debt the lens left standing")
		r.countReading(func(c *readingCounts) { c.envelopesRefusedOnDebt++ })
		return false
	case refusal != "":
		noteEnvelope(seatID, "refused at the end of its drive")
		r.mu.Lock()
		why := r.owedRecheck[seatID]
		r.mu.Unlock()
		if why == "" {
			why = "no re-check of an owed anchor was refused"
		}
		// A READING DEBT'S STORY IS ITS OWN: the anchor note above says nothing of one, so what the
		// lens's last pass at its debts did, and what stopped it, is named beside it.
		why += "; " + r.debtTriedWords(seatID)
		r.noteActErr(seatID + " ended its drive with an item it owes standing, and its envelope was refused: " + refusal + " [drive: " + why + "] [record: " + r.deliveryTrail(seatID) + "]")
	default:
		noteEnvelope(seatID, "admitted")
		return true
	}
	return false
}

// ruleStandingDockets is the terminal bench answering every docketing that stands at the exit, each
// with an answer that ends it: the terminal prompt names them and says nothing can be remanded — there
// is no next sitting to remand it to.
func (r *runner) ruleStandingDockets(seatID string) {
	for _, d := range r.standingDocketings("") {
		r.ruleDocketAtExit(seatID, d.ID)
	}
}

// ruleDocketAtExit is the bench answering docketing id at the run's exit with a side of its pair, or a
// grade answer: nothing can be remanded, there being no next sitting to remand it to.
func (r *runner) ruleDocketAtExit(seatID, id string) {
	// A PLAY'S GAP IS ITS PLAY'S TO RULE HERE TOO: the exit draws the other gaps' answers alone.
	for _, d := range r.standingDocketings("") {
		if d.ID == id && r.playsParty(d.GapID) && r.partyBench(seatID, d.GapID) {
			return
		}
	}
	want := pick(r.rng, []string{"repaired", "not_a_defect"})
	answer, _, unstated := r.docketAnswer(id, want, []string{"--final"})
	if answer == nil {
		return
	}
	common := []string{"motion", "docket", "rule", "--seat-id", seatID, "--id", id,
		"--principle", "correctness", "--tension", "cost",
		"--review-flag", "none: the run's term ended with this docketing standing", "--settled", settledByFuzzBench,
		"--reason", "fuzz: ruled at the exit, where nothing can be remanded"}
	if unstated != 0 {
		r.refuseUnstated(id, unstated, common)
	}
	r.benchRules(append(common, answer...))
}

// docketingsHolding is the docketing standing that holds each of motionIDs, in motionIDs' order: the
// bench's register at the assembly writes one for each proposal no plan followed.
func (r *runner) docketingsHolding(motionIDs []string) []string {
	held := map[string]string{}
	for _, d := range r.standingDocketings("") {
		if d.MotionID != "" {
			held[d.MotionID] = d.ID
		}
	}
	var out []string
	for _, m := range motionIDs {
		if d, ok := held[m]; ok {
			out = append(out, d)
		} else {
			r.noteActErr("proposal " + m + ", filed after the last plan, stands at the assembly with no docketing holding it")
		}
	}
	return out
}

// docketsSinceTheLastPlan is each proposal standing unruled that was filed after the last plan the
// record stored. Only a stop that lands mid-turn leaves one: a seat sat after the plan and filed it, so
// no plan docketed it, and the bench's register at the assembly does. A proposal the last plan does
// name is the terminal sitting's to rule, and is not among these.
func (r *runner) docketsSinceTheLastPlan() []string {
	b, ok := r.board()
	if !ok {
		r.noteActErr("the assembly could not read the record for the docket motions filed after the last plan")
		return nil
	}
	stored, err := record.StoredPlans(b.Events)
	if err != nil {
		r.noteActErr("the assembly could not read the stored plans: " + err.Error())
		return nil
	}
	last := -1
	if n := len(stored); n > 0 {
		last = stored[n-1].At
	}
	// A PROPOSAL STANDS until its raiser takes it, a concession ends it, or the bench answers the
	// docketing that holds it, as the record folds it (record.Motion.Standing); a docketing no longer
	// standing ended the proposal it holds.
	standing := map[string]bool{}
	for _, m := range record.MotionsOf(b.Events, b.At) {
		if m != nil && m.Subject == "docket" && m.Standing() {
			standing[m.ID] = true
		}
	}
	for _, d := range r.docketings() {
		if d.MotionID != "" && !d.Standing() {
			delete(standing, d.MotionID)
		}
	}
	var out []string
	for i, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Motion](e); ok && i > last && m.GetDocket().GetGapId() != "" && standing[m.GetMotionId()] {
			out = append(out, m.GetMotionId())
		}
	}
	return out
}

// lastPlanWhy gives a run its exit reason from the plan the chair's last sitting stored, where nothing
// more specific has: the reason a forced drive's failure message prints. A plan at the epoch limit
// exited on the limit, and says so with what it held; the plan's first why is the first cast lens's
// state, which names no exit, so it is the reason only where no limit was reached.
func lastPlanWhy(res *outcome, board record.Family) {
	if res.why != "" {
		return
	}
	stored, err := record.StoredPlans(board.Events)
	if err != nil {
		res.why = "the plans the record stored do not read: " + err.Error()
		return
	}
	n := len(stored)
	if n == 0 {
		return
	}
	if p := stored[n-1].Plan; p.EpochLimitReached {
		res.why = epochLimitWhy(p)
	} else if len(p.Why) > 0 {
		res.why = p.Why[0]
	}
}

// epochLimitWhy is the exit reason of a run whose last plan reached its epoch limit: the epoch it was
// asked in against the limit, and what it held undispatched — the blockers by kind, with their owners.
func epochLimitWhy(p record.Plan) string {
	held := map[string][]string{}
	var kinds []string
	for _, b := range p.Blockers {
		k := string(b.Kind)
		if _, seen := held[k]; !seen {
			kinds = append(kinds, k)
		}
		if b.Owner != "" && !slices.Contains(held[k], b.Owner) {
			held[k] = append(held[k], b.Owner)
		}
	}
	parts := make([]string, 0, len(kinds))
	for _, k := range kinds {
		parts = append(parts, fmt.Sprintf("%s (%s)", k, strings.Join(held[k], ", ")))
	}
	what := "nothing the plan names"
	if len(parts) > 0 {
		what = strings.Join(parts, "; ")
	}
	return fmt.Sprintf("the epoch limit: the last chair sitting opened epoch %d of the limit %d with the PASS held by %s", p.Epoch, p.MaxEpochs, what)
}

// forcedWhyClause renders the forced run's exit reason when it has one. Split out because the
// reason is the diagnosis — "PASS refused: … 3 motion(s) filed and never ruled" is what the shape
// is made of — and an empty one must read as absent rather than as an empty pair of quotes.
func forcedWhyClause(why string) string {
	if why == "" {
		return " The run stated no exit reason."
	}
	return " It exited on: " + why
}

// declarationsAgreeWithBoard is "" when every role's work list carries the run's declared count of
// declarations and each gap one names reads as the board states that gap; otherwise what disagreed.
func declarationsAgreeWithBoard(run record.Run, declared int) string {
	bj, err := record.BoardJSONOfRun(run)
	if err != nil {
		return "declarations oracle: the board does not read: " + err.Error()
	}
	board := map[string]record.GapJSON{}
	for _, g := range append(append([]record.GapJSON{}, bj.Open...), bj.Closed...) {
		board[g.ID] = g
	}
	for _, rs := range [][2]string{{"blue", "blue-respond"}, {"lens", "red-lens-evidence"}, {"chair", "red-chair"}, {"bench", "judge"}} {
		w, err := record.WorkOfSeat(run, rs[0], rs[1])
		if err != nil {
			return "declarations oracle: " + rs[1] + "'s work list does not read: " + err.Error()
		}
		if len(w.Declarations) != declared {
			return fmt.Sprintf("declarations oracle: %s's work list carries %d declarations; the record accepted %d", rs[1], len(w.Declarations), declared)
		}
		for _, d := range w.Declarations {
			for _, dg := range d.Gaps {
				g, onBoard := board[dg.ID]
				if !onBoard {
					return fmt.Sprintf("declarations oracle: %s's list names gap %s, which the board does not hold — the write admits only a held gap", rs[1], dg.ID)
				}
				want := record.DeclaredGapJSON{ID: dg.ID, Status: "open"}
				if !g.Open {
					want = record.DeclaredGapJSON{ID: dg.ID, Status: "closed", Fate: dg.Fate, ClosedBy: "red", ClosedEpoch: g.ClosedEpoch}
					if g.ClosedByBench {
						want.ClosedBy = "bench"
					}
					if dg.Fate == "" {
						return fmt.Sprintf("declarations oracle: %s's list names closed gap %s with no fate", rs[1], dg.ID)
					}
				}
				if dg != want {
					return fmt.Sprintf("declarations oracle: %s's list reads declared gap %+v; the board says %+v", rs[1], dg, want)
				}
			}
		}
	}
	return ""
}

// runstatErr is a failed run's error as the RUNSTAT line carries it: its first line, and where the
// error holds a refused act's envelope — exec puts the act's output after the exit status, on the
// lines below — the envelope's code and error, so the job log, which keeps RUNSTAT and drops the
// lines below it, names why the act was refused and not only its exit status. An act run without
// --json prints its refusal as text: the first line of it below the exit status is carried instead.
func runstatErr(err string) string {
	line := firstLine(err)
	if env, ok := refusalEnvelopeIn(err); ok {
		return line + " — refused (" + env.Code + "): " + env.Error
	}
	if _, rest, ok := strings.Cut(err, "\n"); ok {
		if below := firstLine(strings.TrimSpace(rest)); below != "" {
			line += " — " + below
		}
	}
	return line
}

// sumSittings and maxSittings are the RUNSTAT line's lens-sitting cost: the run's total, and the
// most any one lens sat.
func sumSittings(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

func maxSittings(m map[string]int) (n int) {
	for _, v := range m {
		n = max(n, v)
	}
	return n
}

// converseVerdictOracle is the verdict oracle's converse over a finished run: recorded is the
// outcome's word, uppercase. "" when it holds.
//
// THE BOARD IT JUDGES IS THE ONE THE DEBATE ENDED ON. The verdict describes the debate's exit, and
// the bench sits after it: the terminal sitting closes gaps and rules the motions still standing,
// so the board read after the exit has lost what held the run. Two things carry the exit:
//
//   - the gaps the BENCH closed (Gap.ClosedByBench). A non-passing verdict over a board the bench
//     cleaned is correct; one over a board red itself emptied is the contradiction worth catching.
//   - the BLOCKERS of the plan the chair's last sitting stored — the plan the engine ended on, as
//     capture holds every relayed plan to the stored one. A petition the bench was ready for at the
//     final sitting holds the run at its ceiling (record's epochLimitHeldTheBench), and the bench
//     rules it at the exit; the plan recomputed afterwards names no blocker, and the run reads as
//     a CEILING nothing explains. Seed 3 of a 40-run sweep (2026-10-28) ended so: M-45df62f4,
//     filed by red-lens-voice in epoch 11, readied the bench at epoch 12 of 12.
func converseVerdictOracle(recorded string, board record.Family) string {
	open, benchClosed := 0, 0
	for _, gOrd := range board.Gaps {
		g := board.Gap(gOrd.ID)
		if g == nil {
			continue
		}
		if g.Open {
			open++
		}
		if g.ClosedByBench {
			benchClosed++
		}
	}
	stored, err := record.StoredPlans(board.Events)
	if err != nil {
		return "verdict oracle: the plans the record stored do not read: " + err.Error()
	}
	var blockers []record.PlanBlocker
	if n := len(stored); n > 0 {
		blockers = stored[n-1].Plan.Blockers
	}
	if !unfinishedOverRedsWork(recorded, len(board.Gaps), open, benchClosed, blockers) {
		return ""
	}
	if len(stored) == 0 {
		return "verdict oracle: the run recorded " + recorded + " with every gap closed BY RED and no plan stored — the board the debate ended on is not on the record"
	}
	return "verdict oracle: the run recorded " + recorded + " with every gap closed BY RED and no blocker another seat owns on the plan it ended on — an unfinished verdict over work red itself finished"
}

// unfinishedOverRedsWork is the verdict oracle's converse check: a run that ended neither VERIFIED nor
// HALTED over a board red itself emptied — every gap closed, none by the bench — while nothing on the
// plan the debate ended on holds the PASS that another seat must clear (converseVerdictOracle).
//
// ONLY WHERE NO BLOCKER ANOTHER SEAT OWNS STANDS. A blocker the chair cannot clear is work red has not
// finished, whatever the gaps say: a reopened citation or computation its owner sat for and left, and a lens
// still ready at the epoch limit — readied by a head move it has not sat at, owing an unjudged computation
// or below its barren limit. The final sitting dispatches nobody and the run ends CEILING over that
// ready lens, which is the limit's meaning. Seed 26 (fuzz on #1446's pre-merge head) ended CEILING at
// epoch 12 of 12 with every gap closed by red and one blocker, "lens red-lens-computation is ready":
// it held eleven computations nobody had judged and the last edit had moved the head past its pin.
func unfinishedOverRedsWork(recorded string, gaps, open, benchClosed int, blockers []record.PlanBlocker) bool {
	if recorded == "" || passOutcome(recorded) || recorded == "HALTED" || gaps == 0 || open > 0 || benchClosed > 0 {
		return false
	}
	return !slices.ContainsFunc(blockers, func(b record.PlanBlocker) bool { return b.Owner != "red-chair" })
}

// THE CONVERSE VERDICT ORACLE FIRES ON A BOARD RED EMPTIED AND ON NO OTHER. Seed 26's board — CEILING
// at the epoch limit, every gap closed by red, a lens ready — is work red had not finished, and so is a
// reopened anchor its owner left; a board whose only blockers are the chair's own is the contradiction.
func TestTheConverseVerdictOracleFiresOnlyOverWorkRedFinished(t *testing.T) {
	ready := record.PlanBlocker{Kind: record.BlockerLensReady, Subject: "red-lens-computation", Owner: "red-lens-computation"}
	reopened := record.PlanBlocker{Kind: record.BlockerUnchecked, Subject: "K-1", Owner: "red-lens-computation"}
	stale := record.PlanBlocker{Kind: record.BlockerStaleArea, Subject: "red-lens-voice", Owner: "red-chair"}
	for _, c := range []struct {
		name                    string
		recorded                string
		gaps, open, benchClosed int
		blockers                []record.PlanBlocker
		fires                   bool
	}{
		{"seed 26: CEILING at the limit with a lens ready", "CEILING", 9, 0, 0, []record.PlanBlocker{ready}, false},
		{"a reopened anchor its owner left", "UNVERIFIED", 3, 0, 0, []record.PlanBlocker{reopened}, false},
		{"only the chair's own blockers", "CEILING", 3, 0, 0, []record.PlanBlocker{stale}, true},
		{"no blockers at all", "UNVERIFIED", 3, 0, 0, nil, true},
		{"a gap still open", "CEILING", 3, 1, 0, nil, false},
		{"a gap the bench closed", "CEILING", 3, 0, 1, nil, false},
		{"no gaps", "CEILING", 0, 0, 0, nil, false},
		{"VERIFIED", "VERIFIED", 3, 0, 0, nil, false},
		{"QUALIFIED", "QUALIFIED", 3, 0, 0, nil, false},
		{"HALTED", "HALTED", 3, 0, 0, nil, false},
	} {
		if got := unfinishedOverRedsWork(c.recorded, c.gaps, c.open, c.benchClosed, c.blockers); got != c.fires {
			t.Errorf("%s: fires = %v, want %v", c.name, got, c.fires)
		}
	}
}

// envelopeReceived is what the harness expects of the engine once debate.js receives env: the gaps
// the record's read engages blue on are the gaps the engine sits it on next (againOn). Called only for
// an envelope the engine is handed, never for one the harness gave up on (envelopeOutcome). It is read
// off blue-respond's envelope alone, as debate.js reads it: every seat's read names a standing
// engagement until blue sits, and one the engine never sat blue on readies nothing.
func (r *runner) envelopeReceived(seatID string, env map[string]any) {
	if seatID != "blue-respond" {
		return
	}
	read, _ := env["record_read"].(map[string]any)
	named, _ := read["engage"].([]any)
	if len(named) == 0 {
		return
	}
	succ := make([]string, 0, len(named))
	for _, g := range named {
		succ = append(succ, g.(string))
	}
	r.mu.Lock()
	r.againOn = succ
	r.mu.Unlock()
}
