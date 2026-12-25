// Command check runs THE GATE SET — every check CI runs — from one place, and holds the
// gate set as DATA rather than as prose somebody retypes.
//
// Dev tooling for this repository only. Nothing here ships to an installing project.
//
// # Why this exists, measured
//
// The gate set lived in two places: `.github/workflows/hooks.yml`, which is authoritative,
// and a hand-written validation loop in a session checkpoint, which is what actually got run
// during development. Nothing reconciled them, and the copy drifted in the direction that
// always wins — toward the shorter list:
//
//	mjsparity          in CI, absent from the loop
//	decisions          in CI, absent from the loop
//	node --test suites in CI, absent from the loop
//	go vet   × 4       in CI, absent from the loop
//	gofmt    × 4       in CI, absent from the loop
//	-race    × 3       in CI, one module in the loop
//	qlty               in CI, absent from the loop
//	versionguard       in CI, absent until a PR went red on it (2026-08-15)
//
// Roughly half the gates. Two failures came out of that gap in one week: a pull request that
// went red on a gate with no local counterpart, and a goldens entry that recorded the
// REGENERATE command as the check — a check that rewrites its own expectations and therefore
// could never fail.
//
// This is `facts-are-fields` pointed at our own toolchain. The gate set is a record with
// fields; recovering it from prose is a hope about a document nobody validates.
//
// # The half that is load-bearing
//
// A second declaration is worth nothing on its own — it is the same prose duplicate rewritten
// in Go, and it drifts the same way. What makes this hold is parity_test.go: it parses the
// workflow and FAILS when CI names a gate this table does not, or the table names one CI does
// not run. The repo already answers drift that way twice (pluginparity, mjsparity), both after
// the same class recurred.
//
// # What "declared" means, and why a skip is not an absence
//
// Some gates cannot run on a developer machine — `qlty` needs a binary that is not a
// dependency here, and `release` only fires on a tag. Those are DECLARED with a stated reason
// and skipped. Declared-and-skipped is honest and visible; absent is the bug. A gate that
// cannot run must say so in the report rather than quietly not appear in it.
//
// Usage:
//
//	go run ./check              run every gate that can run here
//	go run ./check -list        print the gate set and where each one runs
//	go run ./check -only a,b    run just these (substring match on the gate id)
//	go run ./check -base main   the ref diff-based gates compare against (default origin/main)
package main

import (
	"strings"

	"github.com/ctoforaday/special-circumstances/scripts/internal/testsplit"
)

// workflowPath is the authority FOR THE GATE SET, and the scoping matters: it is not the only
// workflow in the repository. `.github/workflows/labels.yml` runs on `issues` events, marks an
// issue carrying no `area:`/`priority:` label, and is deliberately absent from this table — it
// gates nothing, cannot run locally, and has no merge to block (docs/issue-labels.md says why).
// `.github/workflows/model-gte-small-litert.yml`, which converts feov-embed's model, is absent too:
// it cannot run locally (gVisor, Harden-Runner, five runners, the network) and runs only on a pull
// request that touches its recipe, native/feov-embed/convert/, where its result is read from the checks.
// A gate that cannot run here is DECLARED and skipped; a workflow that is not a gate is neither.
//
// This table is the mirror of hooks.yml, and parity_test.go is what keeps the mirror honest —
// see the package comment.
const workflowPath = ".github/workflows/hooks.yml"

// nightlyRacePath is the one other workflow that holds a gate: feov-record's whole-graph race.
// It is a workflow of its own because a step inside the scheduled `hooks` run does not reliably
// execute — that run's feov-record matrix cancels the Linux leg when Windows fails — and its
// red would be indistinguishable from the standing one.
const nightlyRacePath = ".github/workflows/race-nightly.yml"

// nightlyRaceWithout is the one shipped binary whose own packages the nightly's whole-graph race
// leaves out: the migration tool. It is one process, run once by hand over a database nothing
// else holds, and its code starts no goroutine, so the detector has nothing of its own to find
// there, while its archive replays ran within a minute of the bound and past it. The workflow
// drops the binary from the graph's roots and races what the others link; the pull-request gate
// (racescope) keeps the whole graph, and races a goroutine start that appears in the tool.
const nightlyRaceWithout = "./cmd/feov-migrate"

// kind groups a gate by what it is, so the report can be read at a glance and so parity can
// compare like with like.
type kind string

const (
	kindVet     kind = "vet"     // go vet over a module
	kindFmt     kind = "fmt"     // gofmt -l must be empty over a module
	kindTest    kind = "test"    // go test over a module
	kindRace    kind = "race"    // go test -race over some subset of a module
	kindTool    kind = "tool"    // a dev tool, run via go run: under scripts/, or a plugin's tools/devcmd/
	kindSuite   kind = "suite"   // go test over a module, driven by scripts/testsplit
	kindNode    kind = "node"    // a node --test suite
	kindExtern  kind = "extern"  // needs a binary this repo does not vendor
	kindRelease kind = "release" // only meaningful on a tag
)

// gate is one check. The fields are the record; nothing here is recovered from a string.
//
// `id` is stable and is what -only matches and what the report prints. `dir` is relative to
// the repository root. `needsBase` marks the gates that compare against a ref, because those
// are the ones a stale origin/main makes pass locally and fail in CI — measured, twice.
type gate struct {
	id        string
	kind      kind
	dir       string
	args      []string
	needsBase bool
	// skip, when non-empty, is why this gate cannot run here. It is REPORTED, never hidden:
	// a gate that silently vanishes from the run is indistinguishable from one that passed.
	skip string
	// ciJob is the workflow job that runs it. Parity is checked per job, so a gate moving
	// between jobs is a change somebody makes deliberately rather than one that slips.
	ciJob string
	why   string
	// memory is the most this gate's processes are measured to hold at once, with a margin. A
	// gate that declares it does not start unless that much is available (memory.go): started
	// short, it does not fail, it sits in reclaim for hours and stalls every other process in
	// its cgroup.
	memory uint64
}

// noCache is the difference between running the suite and reading a memory of it. CI passes it
// too, as GOFLAGS=-count=1, set by .github/actions/go-cache in every job that restores a build
// cache.
//
// A GREEN CACHE AND A GREEN SUITE ARE THE SAME BYTES. Go caches a test package's PASS keyed on
// the inputs it can see, and a test that shells out to a built binary — which is what the help
// and golden contracts do — has inputs the cache cannot see. Change the help text in
// `internal/cli`, and `go test ./internal/difftest/` still answers `ok (cached)`.
//
// Measured 2026-08-16, and it is why this flag exists rather than being an abundance of caution:
// `go test ./...` in `plugins/frank-exchange-of-views/tools` reported the whole module green,
// exit 0. The same package under `-count=1` FAILED on a stale help golden that a commit three
// back had invalidated. The green was reported to a human as verification.
//
// CI is exposed to it the same way: a pull request's jobs restore main's Go build cache, and the
// build cache is where Go keeps test results. So the defeat is set in both places — here per gate,
// in CI per job — and a stale PASS is impossible in either. Leaving either side without it would
// mean one gate set can pass where the other fails, which is the original defect wearing this
// tool's name. parity_test.go compares gate IDENTITY (which module,
// which race scope, which tool), not argv, so declaring it here claims no coverage CI lacks.
//
// One constant for both carriers: a suite gate passes it itself, and a module whose suite is
// run by scripts/testsplit has it passed for it, on both of that tool's paths.
const noCache = testsplit.NoCache

// modules are the five Go modules. Enumerated rather than globbed for the same reason CI
// enumerates them: a glob that matches nothing is a silent pass.
var modules = []struct{ dir, ciJob string }{
	{"plugins/prosthetic-conscience/tools", "run"},
	{"plugins/frank-exchange-of-views/tools", "feov-record"},
	{"plugins/gray-area/tools", "gray-area"},
	{"scripts", "scripts"},
	{"shared", "shared"},
}

// raceScope is what each job races. NOT uniform, and the difference is deliberate. Encoding
// the real scopes means this table cannot claim coverage the workflow does not have.
//
// Three modules race `./...`: their suites are seconds to two minutes under the detector.
//
// feov-record's scope is a deps: marker — THE SHIPPED BINARIES' IMPORT GRAPH, every directory under cmd/ — and what is raced
// inside it is derived, not listed: `scripts/racescope` races every test in that graph that
// starts a goroutine, and fails when a goroutine start in a non-test file went unexecuted.
// Every concurrency start and every test that makes one, on every pull request; not every test.
// The detector reports a race between two goroutines of the test binary, so a test that starts
// none pays 12-26x for nothing: raced whole, the graph's two slowest packages took 1,012s and
// 846s in CI, and the slowest of them starts no goroutine in source or tests.
//
// What that derivation cannot see — a start reached only through a function value, a library
// call its table does not list — is raced by `.github/workflows/race-nightly.yml`, which runs
// the whole graph once a day, but for the migration tool's own packages (nightlyRaceWithout).
// feov-record:race-nightly below declares it.
//
// The module's harness packages (releasegate/fuzz, testbuild, difftest) are outside the graph:
// what they do with their concurrency is SPAWN the real binary, which no race detector
// observes from the parent.
//
// A STATED LIMIT: the race gate covers the Go codebase — the standalone native helpers
// (feov-ocr, feov-embed) sit behind a process boundary and are not race-instrumented anywhere
// (plans/native-helpers.md §1.7). The helpers are tested on real data per target by native-run.
var raceScope = map[string][]string{
	"plugins/prosthetic-conscience/tools":   {"./..."},
	"plugins/frank-exchange-of-views/tools": {depsScopePrefix + "./cmd/..."},
	"plugins/gray-area/tools":               {"./..."},
	// scripts WAS the one module with no -race leg, absent on purpose while it was
	// straight-line tooling. It stopped being that: golden/interrupt.go guards signal state
	// with a mutex against an interrupt handler that puts a file back, and an unsynchronised
	// read of the path/bytes pair shipped — so an interrupt could pair one file's path with
	// another file's contents and write it over real source.
	// It was found by reading, not by CI, because CI could not look. `./...` rather than a
	// package list: a hand-kept list of "the concurrent ones" is the next thing to go stale,
	// and this module's suite is seconds.
	"scripts": {"./..."},
	"shared":  {"./..."},
}

// depsScopePrefix marks a race scope that is a binary's module-local import graph. A scope so
// marked is handed to scripts/racescope, which resolves it in the gate's own module when the
// gate runs (internal/racescope.Scope); it is never an argument to `go test`.
const depsScopePrefix = "deps:"

// narrowRace are -race legs scoped to ONE NAMED TEST rather than to a package.
//
// Deliberately not entries in raceScope: that map is module -> scope and the parity test holds
// it to exactly what CI races, so putting "./releasegate/fuzz/" there would claim the whole
// package is raced when one test is. Under-claiming is the other half of the same defect,
// which is why these are declared here instead of left out — a CI gate with no local
// counterpart is the drift this command's package comment opens with.
//
// The run-handle guard is the HARNESS CARVE-OUT from the scope rule above, kept by ruling
// ("keep fuzz on the hook", #686). A harness race cannot ship, but it makes fuzz verdicts
// flaky, and a flaky verdict is a measurement defect; one dedicated ~1s test keeps the
// harness accountable without paying the race tax on the whole package.
var narrowRace = []gate{
	{id: "feov-record:race-runhandle", kind: kindRace, dir: "plugins/frank-exchange-of-views/tools",
		args:  []string{"test", "-race", noCache, "-run", "^TestTheRunHandleIsImmutableAfterConstruction$", "./releasegate/fuzz/"},
		ciJob: "feov-record",
		why:   "the fuzz runner's seats are concurrent; its run handle was briefly resolved lazily, and two full debate runs under -race did not report it"},
}

// tools are the scripts/ commands CI runs.
var tools = []gate{
	{id: "rulesweep", kind: kindTool, dir: "scripts", args: []string{"run", "./rulesweep"}, needsBase: true, ciJob: "rule-sweep",
		why: "a protocol-surface change must name a registry class"},
	{id: "versionguard", kind: kindTool, dir: "scripts", args: []string{"run", "./versionguard"}, needsBase: true, ciJob: "rule-sweep",
		why: "a version that goes BACKWARDS ships content under a number a consumer already has"},
	{id: "archaeology", kind: kindTool, dir: "scripts", args: []string{"run", "./archaeology"}, needsBase: true, ciJob: "rule-sweep",
		why: "prose about a thing that no longer exists costs every seat context it cannot act on"},
	{id: "archaeology-selftest", kind: kindTool, dir: "scripts", args: []string{"run", "./archaeology", "-selftest"}, ciJob: "rule-sweep",
		why: "a matcher whose patterns went stale reports zero findings, which is a clean diff's bytes"},
	{id: "stackguard", kind: kindTool, dir: "scripts", args: []string{"run", "./stackguard"}, needsBase: true, ciJob: "stackguard",
		why: "a stacked pull request merged into an already-merged base lands in a branch nobody reads (#633)"},
	// The sweep is a SECOND declaration rather than a flag on the first, because it is a
	// different question asked at a different moment: -base checks this pull request at open
	// time, -sweep checks every open pull request each time main moves. Folding them would let
	// the table claim the push-side coverage while CI ran only the pull-request leg.
	{id: "stackguard-sweep", kind: kindTool, dir: "scripts", args: []string{"run", "./stackguard", "-sweep"}, ciJob: "stackguard",
		skip: "reads OPEN pull requests over the API; it is a push-to-main gate, and there is no local push to main",
		why:  "the base of an open stack can be merged AFTER that stack's checks went green — #633's actual timeline"},
	{id: "golden", kind: kindTool, dir: "scripts", args: []string{"run", "./golden"}, ciJob: "goldens",
		why: "a stale golden is an unrecorded behaviour change"},
	{id: "mjsparity", kind: kindTool, dir: "scripts", args: []string{"run", "./mjsparity"}, ciJob: "debate-sim",
		why: "node --test exits 0 on a path that does not exist"},
	{id: "lawqueue", kind: kindTool, dir: "scripts", args: []string{"run", "./lawqueue"}, ciJob: "debate-sim",
		why: "a holding promoted with its reviewer placeholders still in it is a holding nobody read, sitting in the corpus other rulings are decided against"},
	{id: "validatejson", kind: kindTool, dir: "scripts", args: []string{"run", "./validatejson"}, ciJob: "debate-sim",
		why: "manifests break silently"},
	{id: "frontmatter", kind: kindTool, dir: "scripts", args: []string{"run", "./frontmatter"}, ciJob: "debate-sim",
		why: "a broken block drops ALL its fields, silently"},
	{id: "decisions", kind: kindTool, dir: "scripts", args: []string{"run", "./decisions"}, ciJob: "debate-sim",
		why: "every recorded decision names the issue that tracks it"},
	{id: "pluginparity", kind: kindTool, dir: "scripts", args: []string{"run", "./pluginparity"}, ciJob: "debate-sim",
		why: "every marketplace plugin is installed by both bootstrap paths"},
	{id: "fixtureparity", kind: kindTool, dir: "scripts", args: []string{"run", "./fixtureparity"}, ciJob: "debate-sim",
		why: "a file shape two modules must agree on drifted once and nothing failed"},
	{id: "fetchbingen", kind: kindTool, dir: "scripts", args: []string{"run", "./fetchbingen", "-check"}, ciJob: "debate-sim",
		why: "one authored fetch-bin.sh, copied into every plugin that ships binaries; a guard's event literal decides whether its message is displayed"},
	{id: "marketplacegen", kind: kindTool, dir: "scripts", args: []string{"run", "./marketplacegen", "-check"}, ciJob: "debate-sim",
		why: "a plugin with binaries is installed from its release tag; a version bump that left the ref behind ships main's hooks against the old release's binaries"},
	{id: "rulesgen", kind: kindTool, dir: "scripts", args: []string{"run", "./rulesgen", "-check"}, ciJob: "debate-sim",
		why: "Antigravity inlines rules/*.md (trigger: always_on) and never opens skills by itself; plugins/prosthetic-conscience/rules/ is generated from the Always-on SKILL.md files so a stale or hand-edited copy fails here"},
	{id: "schemagen", kind: kindTool, dir: "scripts", args: []string{"run", "./schemagen", "-check"}, ciJob: "debate-sim",
		why: "the binary and the plugin must read the same event-schema epoch"},
	{id: "protogen", kind: kindTool, dir: "scripts", args: []string{"run", "./protogen", "-check"}, ciJob: "debate-sim",
		why: "the record's bindings, body switch and body decode are generated from record.proto; a stale switch reads an arm's events as having no body, and a stale decode reads a field back unset"},
	{id: "vocabdoc", kind: kindTool, dir: "scripts", args: []string{"run", "./vocabdoc", "-check"}, ciJob: "debate-sim",
		why: "docs/vocabulary.md is generated from the terms registry; a hand-kept copy drifts"},
	{id: "agentgen", kind: kindTool, dir: "scripts", args: []string{"run", "./agentgen", "-check"}, ciJob: "debate-sim",
		why: "each agent definition carries the verb surface the tool renders, and each definition and preloaded skill is written from its source; a hand-edited or stale one teaches a seat a surface the binary does not have, or a duty its source no longer states"},
	{id: "secretsgen", kind: kindTool, dir: "plugins/prosthetic-conscience/tools", args: []string{"run", "./devcmd/secretsgen", "-check"}, ciJob: "debate-sim",
		why: "the secrets gate builds its detector from a table generated from gitleaks.toml and gitleaks' default configuration; a stale table refuses what the configuration no longer names, or lets through what it now does"},
	// MEASURED 2026-11-23: 3.26 GiB peak resident (/usr/bin/time -v), 33s on a quiet box; started
	// under a 6G memory.high with 2.5 GB of tmpfs beside it, it ran 2h43m without finishing.
	{id: "deadcode", kind: kindTool, dir: "scripts", args: []string{"run", "./deadcode"}, ciJob: "debate-sim", memory: 4 << 30,
		why: "a function nothing reaches reads as part of the design to whoever opens the file; every Go module is analysed with its tests, on each platform it ships on, a generated copy's caller keeps its authored source alive, and every function left is a failure"},
	{id: "enginegen", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools", args: []string{"run", "./devcmd/enginegen", "-check"}, ciJob: "debate-sim",
		why: "the engine script's seat block and envelope vocabulary are written from the record's roster, enums and plan; a stale or hand-edited one dispatches a seat under a configuration, tier, area or occasion the record does not give it, or offers an envelope word or a plan shape the record does not hold"},
	{id: "vocabgen", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools", args: []string{"run", "./devcmd/vocabgen", "-check"}, ciJob: "debate-sim",
		why: "the enum-value annotations and the term definitions every record process reads are generated as Go literals from record.proto and terms.json; a stale table gives a value a meaning, a facet or a ruler the schema no longer declares"},
	{id: "cmdtreegen", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools", args: []string{"run", "./devcmd/cmdtreegen", "-check"}, ciJob: "debate-sim",
		why: "each verb's help page and each event body's required fields are written from the help documents and the schema's annotations; a stale page ships text its document no longer says, and a stale table marks REQUIRED a set the write does not refuse"},
}

// nodeSuites are the .mjs suites CI drives directly. Enumerated in the workflow because
// `node --test <dir>` fails on Windows; mjsparity is the guard that this list matches the tree.
var nodeSuites = []string{
	"plugins/frank-exchange-of-views/tests/simulator/debate.test.mjs",
	"plugins/frank-exchange-of-views/tests/simulator/prompts.test.mjs",
}

// raceTimeout bounds each package's run under the race detector, and it is SET because Go's
// default of ten minutes was the wrong question.
//
// A test timeout exists to catch a HANG, which is unbounded. It was instead catching a correct,
// slow, serial suite. MEASURED 2026-09-26: feov-record's internal/cli — 400 tests, 20 of them
// parallel, the rest serialised by t.Setenv and a package-level fetcher swap — took 435 seconds
// under -race on an IDLE four-core box, 72% of the default before anything else ran. Under the
// load this box actually carries it reached 776 seconds, and the gate went red three times in a
// week on timeouts with ZERO `WARNING: DATA RACE` in any log. A gate that is red for reasons
// unrelated to what it measures is one people stop reading, and that is how a real race ships.
//
// Thirty minutes is more than twice the worst measured run and still finite, so a genuine hang
// is caught. CI's race leg carries the same bound, so this command and the workflow keep
// measuring one thing.
const raceTimeout = "-timeout=30m"

// gateSet builds the full set. One function so there is exactly one answer to "what are the
// gates", and both the runner and the parity test read it.
func gateSet() []gate {
	var gs []gate
	for _, m := range modules {
		gs = append(gs,
			gate{id: m.ciJob + ":vet", kind: kindVet, dir: m.dir, args: []string{"vet", "./..."}, ciJob: m.ciJob,
				why: "vet catches what compiles and cannot be right"},
			gate{id: m.ciJob + ":fmt", kind: kindFmt, dir: m.dir, ciJob: m.ciJob,
				why: "unformatted Go keeps reaching CI (#352)"},
			suiteGate(m.dir, m.ciJob),
		)
		if scope, ok := raceScope[m.dir]; ok {
			gs = append(gs, raceGate(m.dir, m.ciJob, scope))
		}
	}
	gs = append(gs, narrowRace...)
	gs = append(gs, tools...)
	for _, s := range nodeSuites {
		gs = append(gs, gate{id: "node:" + baseName(s), kind: kindNode, dir: ".", args: []string{"--test", s}, ciJob: "debate-sim",
			why: "the zero-token regression suite for the debate engine"})
	}
	gs = append(gs,
		// The corpus reads real scans through the real engine: minutes of work, in its own
		// Linux-only job so no matrix leg pays for it twice. Declared here because a gate that
		// cannot run on a stackless box must still appear in the report.
		gate{id: "ocr-corpus", kind: kindExtern, dir: "plugins/frank-exchange-of-views/tools", ciJob: "ocr-corpus",
			skip: "needs the feov-ocr helper and FEOV_OCR_CORPUS=1; build it with native/build.sh and run with NATIVE_HELPER_DIR=<dir>. Each target has its own golden set (reading.<goos>-<goarch>.golden); this compares the host target's, and fails in CI where that set is missing. ANY edit under internal/tessocr/**, native/feov-ocr/** (its own PINS.txt included), native/frame/**, native/build.sh, native/pins.sh and native/PINS.txt re-arms it, COMMENTS INCLUDED: every golden's first line carries DefaultPageEngine.Identity(), which hashes those inputs and names the target, so every golden fails together on a hash nothing else notices",
			why:  "the committed scans that beat the reader, read end to end and pinned byte for byte"},
		// Every archived computation re-run under pinned interpreters, in its own job that holds no
		// write credential and saves no cache: it executes every archived program. Declared so the
		// report says what the local gates leave to it.
		gate{id: "archiverun", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools", args: []string{"run", "./devcmd/archiverun"}, ciJob: "archive-rerun",
			skip: "its outcomes are measured under the interpreters the archive-rerun job pins, so off that image it fails by design; the job checks it nightly. Here, `go run ./devcmd/archiverun -migrate-only` migrates every archive and executes nothing",
			why:  "every archived computation, migrated and re-run, against the committed measured outcomes"},
		gate{id: "archiverun-write", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools", args: []string{"run", "./devcmd/archiverun", "-write"}, ciJob: "archive-rerun",
			skip: "the measurement: the archive-rerun job runs it on workflow_dispatch and uploads the outcomes file it writes, which is committed from that artifact",
			why:  "the outcomes the nightly check compares against are measured, never forecast"},
		// The whole graph under the detector but for nightlyRaceWithout's own packages, once a
		// day, in a workflow of its own. Declared so
		// the report says what the pull-request gate leaves to it.
		gate{id: "feov-record:race-nightly", kind: kindRace, dir: "plugins/frank-exchange-of-views/tools",
			args:  []string{"test", "-race", noCache, raceTimeout, depsScopePrefix + "./cmd/..."},
			ciJob: "race-nightly",
			skip:  "the whole import graph under -race is 15-45 minutes on this box; " + nightlyRacePath + " runs it on a schedule and on dispatch, without what " + nightlyRaceWithout + " alone links",
			why:   "a goroutine started through a function value, or by a library call racescope's table does not list, is raced here and nowhere else"},
		gate{id: "qlty", kind: kindExtern, dir: ".", ciJob: "qlty", needsBase: true,
			skip: "qlty is not a dependency of this repo; CI installs it. Run it there, or install qlty locally.",
			why:  "lint and static analysis against the merge base"},
		gate{id: "bootstrap-guard", kind: kindExtern, dir: ".", ciJob: "debate-sim",
			skip: "an inline shell block in the workflow, not a tool this can invoke",
			why:  "hook bootstrap guards must degrade gracefully in the empty-libexec window"},
		gate{id: "fetch-bin-platforms", kind: kindExtern, dir: ".", ciJob: "fetch-bin-platforms",
			skip: "needs macOS and Windows runners; on this host the doctor package's fetch-bin contract tests drive the same script",
			why:  "the hooks' fetcher must install on every OS a consumer runs, and its fetch must outlive the guard"},
		gate{id: "release", kind: kindRelease, dir: ".", ciJob: "release",
			skip: "only meaningful on a tag",
			why:  "cross-compile and publish"},
		// The feov sweeps' pull-request leg. Declared and skipped HERE, deliberately: a local
		// sweep on a shared box is the load this job exists to remove, so `check` reads as
		// pointing at CI's result rather than running forty debates.
		gate{id: "release-fuzz", kind: kindTest, dir: "plugins/frank-exchange-of-views/tools", ciJob: "release-fuzz",
			args: []string{"test", noCache, "-v", "-timeout=100m", "./releasegate/fuzz/"},
			skip: "the release-fuzz CI job runs it in four parts (FUZZ_PART=k/4) on a pull request that changes what the sweeps drive, and release-fuzz-tally judges the sweep's gates over them; read both jobs' results, and run one whole-sweep invocation by hand at most once per PR, on the final head, only when CI cannot: FEOV_RELEASE_GATE=1 go test -v -count=1 -timeout=100m ./releasegate/fuzz/ in plugins/frank-exchange-of-views/tools",
			why:  "the debate sweeps hold on the branch that could break them"},
		// The split sweep's gates, judged over the parts' tallies. Declared so the report names
		// the job; it reads tallies only the release-fuzz parts write.
		gate{id: "release-fuzz-tally", kind: kindTest, dir: "plugins/frank-exchange-of-views/tools", ciJob: "release-fuzz-tally",
			args: []string{"test", noCache, "-v", "-run", "^TestFuzzSweepTally$", "./releasegate/fuzz/"},
			skip: "reads the four tallies the release-fuzz parts write in CI (FUZZ_TALLIES=<dir>); a local whole-sweep run judges the same gates in one process",
			why:  "a sweep split into parts is judged as one sweep, and refused when a part is missing"},
		// The feov sweeps' release leg. Declared for the reason every release gate is: a
		// gate that cannot run here must still appear in the report. Locally the same
		// sweeps run with FEOV_RELEASE_GATE=1 against releasegate/fuzz.
		gate{id: "release-fuzz-sweep", kind: kindRelease, dir: "plugins/frank-exchange-of-views/tools", ciJob: "release",
			skip: "only meaningful on a feov tag; the release job runs releasegate/fuzz with FEOV_RELEASE_GATE=1",
			why:  "the debate sweeps hold at the boundary where the binary ships"},
		// The RELEASE BOUNDARY invariant (#405). Declared and skipped for the same reason as
		// `release` itself — it runs in the release job, on a tag, before anything is published
		// — but declared, because a gate that cannot run here must still appear in the report.
		// The parity test caught its absence the moment CI grew it, which is what that test is
		// for.
		gate{id: "release-tag-matches-manifest", kind: kindTool, dir: "scripts",
			args: []string{"run", "./versionguard", "-tag"}, ciJob: "release",
			skip: "needs the tag it validates; the release job runs it on a tag before publishing",
			why:  "a tag and the manifest it publishes cannot disagree — one release act writes both"},
		gate{id: "releaseassets-scope", kind: kindTool, dir: "scripts",
			args: []string{"run", "./releaseassets", "-scope"}, ciJob: "native-scope",
			skip: "decides native build matrix and caching for CI",
			why:  "native jobs decide build legs and cache mode dynamically"},
		gate{id: "releaseassets-testpackages", kind: kindTool, dir: "scripts",
			args: []string{"run", "./releaseassets", "-testpackages"}, ciJob: "native-run",
			skip: "lists the packages native-run tests against each target's helper; the list is only an input to that job",
			why:  "native-run runs every package that calls nativehelper.Require, found by parsing their calls"},
		gate{id: "nativedigest-print", kind: kindTool, dir: "plugins/frank-exchange-of-views/tools",
			args: []string{"run", "./devcmd/nativedigest", "-print"}, ciJob: "native-build",
			skip: "prints helper source digest for CI cache key",
			why:  "helper cache key tracks source changes"},
		gate{id: "staticproof", kind: kindTool, dir: "scripts",
			args: []string{"run", "./staticproof"}, ciJob: "native-build",
			skip: "proves staticness of built helpers in native-build",
			why:  "no helper links disallowed shared libraries"},
		gate{id: "releaseassets-check", kind: kindTool, dir: "scripts",
			args: []string{"run", "./releaseassets", "-check"}, ciJob: "release",
			skip: "only meaningful on a tag; the release job checks dist assets before publishing",
			why:  "every published asset is static and matches allowlists"},
	)
	return gs
}

// raceGate is a module's race gate. A deps: scope is raced by scripts/racescope, built and run
// from the scripts module with the gated module named by a path relative to it; any other scope
// is `go test -race` over the packages it names.
func raceGate(dir, ciJob string, scope []string) gate {
	const why = "the concurrency guards are the ones that fail in production, not in a suite"
	if len(scope) == 1 && strings.HasPrefix(scope[0], depsScopePrefix) {
		return gate{id: ciJob + ":race", kind: kindTool, dir: "scripts",
			args: []string{"run", "./racescope", "-module", "../" + dir,
				"-deps", strings.TrimPrefix(scope[0], depsScopePrefix), raceTimeout},
			ciJob: ciJob, why: why}
	}
	return gate{id: ciJob + ":race", kind: kindRace, dir: dir,
		args: append([]string{"test", "-race", noCache, raceTimeout}, scope...), ciJob: ciJob, why: why}
}

// suiteGate is a module's `:test` gate. A module with a row in internal/testsplit's table runs
// its suite through scripts/testsplit — the whole of `./...`, the table's serial packages as
// several processes each where the box has cores to spare — and every other module runs plain
// `go test`. The tool passes -count=1 on both of its paths (testsplit.NoCache), which is why
// this gate's own arguments do not show it.
//
// A KIND OF ITS OWN, NOT kindTool: CI does not run this tool. Its runners have four cores, where
// splitting is slower than plain `go test` (measured; testsplit's defaultProcesses carries the
// numbers), so the workflow's suite step is the plain command and the tool-parity tests, which
// hold every kindTool gate to a `go run` line in the workflow, must not read this one.
// TestTheSplitSuiteIsTheWorkflowsSuite holds the two together instead.
func suiteGate(dir, ciJob string) gate {
	if testsplit.Splits(dir) {
		return gate{id: ciJob + ":test", kind: kindSuite, dir: "scripts", args: testsplit.SuiteArgs("../" + dir),
			ciJob: ciJob, why: "the suite"}
	}
	return gate{id: ciJob + ":test", kind: kindTest, dir: dir, args: []string{"test", noCache, "./..."}, ciJob: ciJob,
		why: "the suite"}
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
