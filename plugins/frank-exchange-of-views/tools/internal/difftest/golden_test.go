package difftest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
)

// Golden tests are what SURVIVES the oracle.
//
// The differential gate proved the port faithful; it cannot outlive the mjs
// implementation it compares against, and that implementation is being retired
// (it was never used in a run — no run directory contains records/, and the
// engine's toolsDir defaulted to null throughout). But the scenarios ARE the
// executable statement of these semantics, and deleting the oracle without first
// capturing them would throw away the specification along with the thing being
// specified.
//
// So: these goldens were generated while the gate was still green, which means
// every byte in testdata/ is oracle-validated behaviour. From here they are the
// contract — a diff in a golden is a deliberate semantics change, and must be
// justified in the commit that regenerates it.
//
//	go run ./golden -review          (from scripts/ — verify, review each diff, accept what you read)
//
// NOT a -update FLAG: this line used to read `go test ./internal/difftest -run TestGolden
// -update`, and no such flag is declared here — see the env-var note below. A documented
// command that cannot run is worse than none: it sends the reader looking for the mechanism
// somewhere other than where it lives.

// Updating is driven by an ENV VAR rather than a test flag so that one command
// can drive both languages: a Go test flag is package-scoped (passing -update to
// a package that does not declare it is a hard error), while UPDATE_GOLDENS=1
// reaches every suite in the repo, Go and mjs alike. scripts/golden.mjs relies
// on that.
var update = os.Getenv("UPDATE_GOLDENS") == "1"

func TestGolden(t *testing.T) {
	bin := buildBinary(t)
	writer := testbuild.Binary(t, "feov-sitting-write")
	for _, sc := range scenarios() {
		t.Run(sc.name, func(t *testing.T) {
			runDir := t.TempDir()
			storeQuestion(t, runDir)
			m := newMapper()
			prepareRun(t, bin, runDir, m, sc.seed, sc.cast)

			var transcript strings.Builder

			// A DRIVE STEP IS A SEAT READING WHAT IT IS OWED (readStep): the writer hands its report text
			// one item per call, as the PostToolUse hook does, so an act that stands on delivered text
			// reaches the rule the scenario is named for rather than the delivered-text refusal. Only a
			// drive step hands anything; the scenario's own commands are typed as they were.
			drive := &replayDrive{t: t, bin: bin, writer: writer, runDir: runDir}
			for _, c := range sc.cmds {
				if c.do != nil {
					c.do(drive)
					m.observe(filepath.Join(runDir, "records"))
					fmt.Fprintf(&transcript, "drive: %s\n\n", c.drive)
					continue
				}
				inv := runGo(bin, runDir, m, c)
				m.observe(filepath.Join(runDir, "records"))
				applyMtimes(t, runDir, m, c)
				got := normalizeOutput(inv, runDir, m)
				fmt.Fprintf(&transcript, "$ %s %s\nexit %d\n", c.verb, transcriptArgs(c.args), got.code)
				if got.stdout != "" {
					fmt.Fprintf(&transcript, "stdout:\n%s", got.stdout)
				}
				if got.stderr != "" {
					fmt.Fprintf(&transcript, "stderr:\n%s", got.stderr)
				}
				transcript.WriteString("\n")
			}

			st := collect(t, runDir, m)

			// TIMESTAMPS BECOME THEIR RANK, not a placeholder.
			//
			// Every event carries the wall clock, which differs on every run, so a raw
			// value makes the golden unreproducible — the machine-dependence that once
			// baked a developer's home directory into these files. Blanking it to a
			// constant would fix that and throw away the ORDER, which is precisely what
			// this field was added to establish after replay-by-filename silently
			// dropped the bench's closures. Ranking keeps it: an event's POSITION in
			// the canonical (TS, SeatID, Seq) order is written in place of its clock,
			// so two events swapping places CHANGES the golden and a reordering cannot
			// slip past as "just the clock".
			//
			// Normalized here rather than faked in the binary: a production code path
			// whose only purpose is to lie about the clock is the worse trade.
			// THE CLOCK IS REPLACED BY POSITION, and position now comes from the record rather
			// than from a sort this harness performs. The events arrive in `events.id` order —
			// one sequence the store assigns at the write — so ranking them is reading them.
			// The old key was (TS, SeatID, Seq) across shard files, and it had to be
			// reconstructed because a run's events lived in several files that each knew only
			// their own order.
			transcript.WriteString("═══ EVENTS ═══\n")
			for i, ev := range st.events {
				if _, ok := ev["ts"]; ok {
					ev["ts"] = i
				}
				fetchedAtPresent(ev)
				b, _ := json.Marshal(ev)
				transcript.Write(b)
				transcript.WriteString("\n")
			}

			// RENDERS: the markdown projections, pulled through the SAME path a seat uses —
			// `show <v>`, which renders in-memory from the record via internal/view (no
			// render-shadow). This byte-pins every projection across every scenario, the coverage
			// the render-shadow removal (#203) dropped when it deleted the materialized snapshot.
			// A view that errors on a given run (e.g. a pure-help/error scenario with no record)
			// contributes nothing, so degenerate runs carry no RENDERS section — as before.
			var renders strings.Builder
			for _, v := range []string{"ledger", "archive", "debate", "changelog", "citation-ledger", "inquiries"} {
				// THE SEAT SELECTS THE TREE, so the projection is read the way a chair seat reads
				// it: `show <v> --seat-id red-chair`. This said `cmd{role: "chair", args:
				// {"show", ...}}`, which composes `chair show ledger` — a path that stopped
				// existing when the surface became seat-scoped, and no --seat-id at all, so the
				// root exposed no verbs to begin with.
				//
				// IT FAILED SILENTLY BY DESIGN. The block only appends when `got.code == 0`,
				// because a degenerate run legitimately renders nothing — so every scenario simply
				// lost its RENDERS and REPORT halves, and regenerating would have recorded that as
				// the new expected output. 2278 deletions against 323 insertions across 20 files,
				// and every one of them would have been "the goldens moved with the surface".
				got := normalizeOutput(runGo(bin, runDir, m, cmd{verb: "show", args: []string{v, "--run", runDir, "--seat-id", "red-chair"}}), runDir, m)
				if got.code == 0 {
					fmt.Fprintf(&renders, "-- %s\n%s\n", v, got.stdout)
				}
			}
			if renders.Len() > 0 {
				transcript.WriteString("\n═══ RENDERS ═══\n")
				transcript.WriteString(renders.String())
			}

			// REPORT: the artifact a HUMAN reads, which until now had no golden at all (#447).
			//
			// The RENDERS above pin the projections a SEAT reads back mid-run. `bench assemble`
			// composes something different — the end-of-run document the person the whole run is
			// for actually opens — and nothing byte-pinned it. Measured: renaming the `## Record
			// verification` heading added by #437 left `internal/report`, `internal/difftest` and
			// the whole golden suite GREEN. Its unit test asserts `strings.HasPrefix(got, "##
			// Record verification")`, which any suffix satisfies, so the miss and the pass were
			// the same bytes — `facts-are-fields` clause 3, in a test rather than in a parser.
			//
			// Read from DISK rather than stdout: assemble prints a confirmation line and writes
			// the document to <run>/report.md. A scenario with no terminal outcome or no audited
			// blue/report.md cannot assemble, so it contributes no section — the same
			// degenerate-run rule RENDERS already follows, and the reason this could be added to
			// every scenario rather than needing a fixture of its own.
			//
			// The bench sits to assemble first: the record refuses `assemble` in any other sitting
			// (record.RequireAssemblySitting), and the register is outside the transcript.
			_ = runGo(bin, runDir, m, cmd{verb: "register", args: []string{"--run", runDir, "--seat-id", "judge", "--occasion", "assemble"}})
			if inv := runGo(bin, runDir, m, cmd{verb: "assemble", args: []string{"--run", runDir, "--seat-id", "judge"}}); inv.code == 0 {
				body, err := os.ReadFile(filepath.Join(runDir, "report.md"))
				if err != nil {
					t.Fatalf("bench assemble exited 0 but wrote no report.md: %v", err)
				}
				transcript.WriteString("\n═══ REPORT ═══\n")
				transcript.WriteString(normalizeOutput(invocation{stdout: string(body)}, runDir, m).stdout)
			}
			compareGolden(t, sc.name, transcript.String())
		})
	}
}

// prepareRun gives a run directory the state every scenario and every fuzz sequence starts
// from: the seed files written and the report recorded.
//
// SHARED, because the determinism fuzz used to start from a bare directory. With no report, every
// lens verb that anchors into the report could only ever refuse — so the fuzz could not have exercised an acceptance even once its
// commands were spelled right.
func prepareRun(t *testing.T, bin, runDir string, m *nonceMapper, files map[string]string, cast []string) {
	t.Helper()
	seed(t, runDir, files)
	if cast != nil {
		seedCast(t, runDir, cast)
	}
	// A quoted gap anchors into the report and is refused unless its --quote quote is
	// present, so the report carries the scenario quotes (a claim under ## S2 / ## S4); a section gap
	// names a heading the report holds, so it carries the Findings section the scenarios mint about.
	//
	// THE REPORT IS RECORDED AS ONE PART, under the harness: a scenario stands for a run whose lanes
	// recorded their parts, and a scenario with no cast seats no lane to record one. blue-synthesize
	// registers first, as the seat that works on the report from here. Invisible setup, like the
	// seed files — the scenario's own commands are what the golden is about, but the part and this
	// register DO appear in the EVENTS section, as they must.
	if inv := runGo(bin, runDir, m, cmd{verb: "register", args: []string{"--run", "{RUN}", "--seat-id", "blue-synthesize"}}); inv.code != 0 {
		t.Fatalf("setup register: exit %d\nstderr: %s", inv.code, inv.stderr)
	}
	recordtest.Seed(t, runDir, recordtest.At(t, record.HarnessSeat, record.HarnessSeat+":setup:report",
		&recordpb.ReportPart{Text: proto.String("## Findings\n\nThe findings stand under this heading.\n\n## S2\n\nA claim sits under S2.\n\n## S4\n\nA claim sits under S4.\n")}))
	m.observe(filepath.Join(runDir, "records"))
}

// seedCast writes the run's cast under the harness seat, the first event on the record, as setup
// writes it before any seat sits: its lanes are the lane seats setup would name that it seats.
func seedCast(t *testing.T, runDir string, seats []string) {
	t.Helper()
	var lanes []string
	for _, l := range record.LaneSeatIDs(3) {
		if slices.Contains(seats, l) {
			lanes = append(lanes, l)
		}
	}
	recordtest.Seed(t, runDir, recordtest.At(t, record.HarnessSeat, record.HarnessSeat+":setup:cast", &recordpb.Cast{SeatIds: seats, LaneSeatIds: lanes}))
}

// castOf is a fixture's cast: the cast setup writes for one blue lane with only the lenses of
// these areas, so a golden lists no lens its scenario never sits.
func castOf(areas ...string) []string {
	all, _ := record.CastFor(1)
	var seats []string
	for _, s := range all {
		if area, lens := strings.CutPrefix(s, "red-lens-"); !lens || slices.Contains(areas, area) {
			seats = append(seats, s)
		}
	}
	return seats
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("regenerated %s", path)
		return
	}
	wantBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (regenerate with UPDATE_GOLDENS=1): %v", path, err)
	}
	want := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	if diff := cmp.Diff(want, got); diff != "" {
		// `UPDATE_GOLDENS=1`, NOT `-update`. The comment at the top of this file exists because
		// someone already wrote `-update` there and no such flag is declared — and this message,
		// the one a reader actually hits, went on saying it anyway. Instructions that name a
		// mechanism nobody implements are the same defect as a refusal naming a flag no verb
		// registers; this one had its own correction written thirty lines above it.
		t.Errorf("%s differs from its golden (-want +got).\nIf this change is INTENTIONAL, regenerate with UPDATE_GOLDENS=1 go test ./internal/difftest and justify the diff in the commit.\n%s",
			name, diff)
	}
}

// transcriptArgs renders an invocation's arguments for the golden. An EMPTY argument is written
// `""`: joined bare, `--settled ""` and an omitted --settled read alike, and on a flag
// whose blank is an answer and whose omission is refused that is the whole difference.
func transcriptArgs(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" {
			a = `""`
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}
