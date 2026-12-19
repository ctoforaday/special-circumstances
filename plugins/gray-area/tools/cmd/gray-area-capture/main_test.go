package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/shared/buildid"
)

var noon = time.Date(2026, 7, 28, 13, 0, 0, 0, time.UTC)

// okStat is a stat that always succeeds, reporting the size it was given. IT USED TO IGNORE
// ITS ARGUMENT and return 4242 unconditionally, which made `okStat(12)` and `okStat(9)` read
// like they set a size and quietly not: a parameter that looks meaningful and is inert is a
// test lying about what it controls, and it took a real assertion (`SizeBytes != 42`) to
// notice. The one assertion that needs a NON-ZERO size stats a real file, so honouring the
// argument changed no existing expectation.
func okStat(size int64) statFunc {
	return func(string) (int64, error) { return size, nil }
}

// The row is an INDEX. Recording conversation content would spread it into a
// second file for no evidentiary gain — a finding cites the trajectory itself.
func TestRowNeverCarriesConversationContent(t *testing.T) {
	// last_assistant_message is present in real SubagentStop payloads.
	raw := `{
	  "session_id":"s1","agent_id":"a1","agent_type":"red-auditor",
	  "agent_transcript_path":"/t/agent-a1.jsonl",
	  "last_assistant_message":"SECRET CONCLUSION THE SEAT REACHED",
	  "background_tasks":[],"session_crons":[]
	}`
	var in hookInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(buildRow(in, nil, "SubagentStop", noon, okStat(0)))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"SECRET CONCLUSION", "last_assistant_message"} {
		if strings.Contains(string(out), leak) {
			t.Fatalf("manifest row carried conversation content (%q): %s", leak, out)
		}
	}
}

// An unresolvable path is DATA, not a reason to lose the row. The miner must be
// able to see that a seat's trajectory was missing rather than see nothing.
func TestUnresolvablePathIsRecordedNotDropped(t *testing.T) {
	missing := func(string) (int64, error) { return 0, errors.New("no such file") }
	cases := []struct {
		name     string
		in       hookInput
		stat     statFunc
		resolved bool
		errHas   string
		category string
	}{
		{
			name:     "resolves",
			in:       hookInput{AgentTranscriptPath: "/t/a.jsonl", AgentType: "red-auditor"},
			stat:     okStat(0),
			resolved: true,
		},
		{
			name:     "path missing from the payload",
			in:       hookInput{},
			stat:     okStat(0),
			resolved: false,
			errHas:   "no agent_transcript_path",
			category: captureNoPath,
		},
		{
			// THE ALARMING POPULATION: a seat that carried a type, so a transcript was
			// expected. One file in 16 arrived AFTER its stat, so this stays visible.
			name:     "typed seat whose transcript is missing",
			in:       hookInput{AgentTranscriptPath: "/t/gone.jsonl", AgentType: "red-auditor"},
			stat:     missing,
			resolved: false,
			errHas:   "did not resolve",
			category: captureMissing,
		},
		{
			// THE EXPECTED POPULATION, 50 of 69 seats. Byte-identical to the case above
			// before #398, which is how it was read three times as a filesystem problem.
			name:     "untyped seat, permanently uncapturable",
			in:       hookInput{AgentTranscriptPath: "/t/subagents/agent-.jsonl"},
			stat:     missing,
			resolved: false,
			errHas:   "did not resolve",
			category: captureUntypedSeat,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := buildRow(tc.in, nil, "SubagentStop", noon, tc.stat)
			if r.Resolved != tc.resolved {
				t.Errorf("resolved = %v, want %v", r.Resolved, tc.resolved)
			}
			if tc.errHas == "" && r.CaptureError != "" {
				t.Errorf("unexpected capture_error: %q", r.CaptureError)
			}
			if tc.errHas != "" && !strings.Contains(r.CaptureError, tc.errHas) {
				t.Errorf("capture_error = %q, want it to mention %q", r.CaptureError, tc.errHas)
			}
			if r.CaptureCategory != tc.category {
				t.Errorf("capture_category = %q, want %q — the category is the field a counter "+
					"reads; the error string is prose for a human and cannot be counted",
					r.CaptureCategory, tc.category)
			}
			if r.Schema != schema || r.CapturedAt == "" {
				t.Errorf("row lost its provenance: %+v", r)
			}
		})
	}
}

// THE INVARIANT THAT MAKES ABSENCE MEAN SOMETHING. capture_category is omitempty, so a
// reader can only treat a missing key as "this row resolved" if EVERY unresolved row carries
// one. An unresolved row with no category is the plausible zero all over again, one field
// further in.
func TestEveryUnresolvedRowCarriesACategoryAndNoResolvedOneDoes(t *testing.T) {
	missing := func(string) (int64, error) { return 0, errors.New("no such file") }
	for _, in := range []hookInput{
		{},
		{AgentTranscriptPath: "/t/gone.jsonl"},
		{AgentTranscriptPath: "/t/gone.jsonl", AgentType: "red-auditor"},
		{AgentType: "red-auditor"},
	} {
		if r := buildRow(in, nil, "SubagentStop", noon, missing); r.CaptureCategory == "" {
			t.Errorf("unresolved row with no category: %+v", r)
		}
	}
	if r := buildRow(hookInput{AgentTranscriptPath: "/t/a.jsonl"}, nil, "SubagentStop", noon, okStat(7)); r.CaptureCategory != "" {
		t.Errorf("a resolved row has nothing to categorise, got %q", r.CaptureCategory)
	}
}

// THE OBSERVATION BEATS THE PREDICTION. agent_type being empty correlated with an absent
// transcript 50 times out of 50 — but that is one session's evidence, and what makes
// agent_type empty is not determined. So the untyped seat is still STAT'ED: if a transcript
// is there, the row says resolved, and the correlation is contradicted where it can be seen.
// Short-circuiting on agent_type would have made this row unable to disagree.
func TestAnUntypedSeatThatDoesResolveIsRecordedAsResolved(t *testing.T) {
	r := buildRow(hookInput{AgentTranscriptPath: "/t/a.jsonl"}, nil, "SubagentStop", noon, okStat(42))
	if !r.Resolved || r.SizeBytes != 42 {
		t.Errorf("an untyped seat WITH a transcript must be recorded as resolved: %+v", r)
	}
	if r.CaptureCategory != "" {
		t.Errorf("category = %q on a row that resolved — the prediction overrode the measurement",
			r.CaptureCategory)
	}
}

// The bump is load-bearing: without it a reader cannot tell an old binary's row (no category,
// ever) from a new binary's resolved row (no category, correctly).
func TestSchemaAnnouncesTheCategoryField(t *testing.T) {
	if schema < 2 {
		t.Errorf("schema = %d; capture_category is omitempty, so its absence only means "+
			"something to a reader that can date the row", schema)
	}
}

// In-flight handles come from the harness rather than being hand-authored.
func TestBackgroundTaskIDsAreCarried(t *testing.T) {
	in := hookInput{
		AgentTranscriptPath: "/t/a.jsonl",
		BackgroundTasks: []backgroundTask{
			{ID: "task-1", Type: "shell", Status: "running"},
			{ID: "", Type: "subagent"}, // an id-less entry must not produce an empty id
			{ID: "task-2", Type: "monitor", Status: "running"},
		},
		SessionCrons: []json.RawMessage{[]byte(`{"id":"c1"}`)},
	}
	r := buildRow(in, nil, "SubagentStop", noon, okStat(0))
	if got := strings.Join(r.BackgroundTaskIDs, ","); got != "task-1,task-2" {
		t.Errorf("background_task_ids = %q", got)
	}
	if r.SessionCronCount != 1 {
		t.Errorf("session_cron_count = %d, want 1", r.SessionCronCount)
	}
}

// Never nil: a nil slice marshals to null and forces every reader to special-case it.
func TestBackgroundTaskIDsMarshalAsArrayNotNull(t *testing.T) {
	out, err := json.Marshal(buildRow(hookInput{AgentTranscriptPath: "/t/a.jsonl"}, nil, "SubagentStop", noon, okStat(0)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"background_task_ids":[]`) {
		t.Fatalf("want an empty array, got: %s", out)
	}
}

// Concurrent runs must not interleave into one manifest.
func TestManifestPathIsKeyedBySession(t *testing.T) {
	a := manifestPath("/p", "sess-a")
	b := manifestPath("/p", "sess-b")
	if a == b {
		t.Fatalf("two sessions share a manifest: %q", a)
	}
	if !strings.Contains(a, "gray-area") || !strings.HasSuffix(a, "trajectories-sess-a.jsonl") {
		t.Errorf("unexpected manifest path: %q", a)
	}
	if got := manifestPath("/p", ""); !strings.HasSuffix(got, "trajectories-unknown-session.jsonl") {
		t.Errorf("missing session id should not produce a bare name: %q", got)
	}
}

// failStat is a probe for which nothing resolves, so the unresolved branch is reachable without
// depending on what happens to be on disk.
func failStat(string) (int64, error) { return 0, errors.New("no such file") }

// #189, SCHEMA 3: AN UNEXPLAINED POPULATION MUST AT LEAST BE DESCRIBABLE.
//
// Measured 2026-08-17 on this repository's own manifest: 141 seat rows carry no agent_type and no
// transcript, and NONE corresponds to an `Agent` tool call — 20 in the whole session, with all 19
// typed rows accounted for. So whatever fires SubagentStop for them is not an Agent-tool subagent,
// and until now this program recorded only the eight fields it already modelled, which meant the
// population it could not explain was one it could not even describe.
func TestUnresolvedRowsRecordThePayloadsShape(t *testing.T) {
	raw := []byte(`{"session_id":"s","agent_id":"a","agent_transcript_path":"/t/gone.jsonl",
	                "some_unmodelled_field":1,"another_one":"x"}`)
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	r := buildRow(in, raw, "SubagentStop", noon, failStat)
	if r.Resolved {
		t.Fatal("setup: this row must be unresolved")
	}
	got := strings.Join(r.PayloadKeys, ",")
	for _, want := range []string{"another_one", "some_unmodelled_field", "agent_transcript_path"} {
		if !strings.Contains(got, want) {
			t.Errorf("payload_keys is missing %q — an unmodelled key is exactly what this records: %v", want, r.PayloadKeys)
		}
	}
	if !sort.StringsAreSorted(r.PayloadKeys) {
		t.Errorf("payload_keys must be sorted so two rows compare at a glance: %v", r.PayloadKeys)
	}
}

// THE PRIVACY BOUNDARY, AND IT IS THE POINT OF RECORDING NAMES RATHER THAN THE PAYLOAD.
//
// SubagentStop carries `last_assistant_message`. This program refuses to copy conversation content
// into a second file (plans/gray-area.md G6), so the shape of an event may be recorded and its
// contents may not. A future edit that "just logs the payload" to debug #189 would trade the
// plugin's whole posture for one investigation.
func TestPayloadKeysRecordNamesAndNeverValues(t *testing.T) {
	raw := []byte(`{"agent_transcript_path":"/t/gone.jsonl","last_assistant_message":"SECRET-CONTENT","cwd":"/w"}`)
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	r := buildRow(in, raw, "SubagentStop", noon, failStat)

	blob, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "SECRET-CONTENT") {
		t.Fatal("a payload VALUE reached the manifest; only key names may be recorded")
	}
	if !strings.Contains(string(blob), "last_assistant_message") {
		t.Error("the key NAME should be recorded — that is what describes the event's shape")
	}
}

// THE COMPARISON MUST BE POSSIBLE, AND THE FIRST VERSION OF THIS FIELD MADE IT IMPOSSIBLE.
//
// Schema 3 recorded payload_keys on UNRESOLVED rows only, reasoning that a resolved row has
// nothing to explain. But the stated falsification test for #189 is "compare a typeless row's key
// set against a TYPED row's" — and typed rows resolve, so they never carried keys. The instrument
// could not perform the comparison it was built for.
//
// A field recorded only where the answer is already suspected cannot DISTINGUISH two populations;
// it can only describe one of them. So both carry it, and this test is what stops the "resolved
// rows have nothing to explain" tidiness argument from returning.
func TestBothPopulationsCarryPayloadKeysSoTheyCanBeCompared(t *testing.T) {
	raw := []byte(`{"agent_transcript_path":"/t/a.jsonl","agent_type":"general-purpose","prompt_id":"p1"}`)
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	resolved := buildRow(in, raw, "SubagentStop", noon, okStat(9))
	if !resolved.Resolved {
		t.Fatal("setup: this row must resolve")
	}
	if len(resolved.PayloadKeys) == 0 {
		t.Fatal("a RESOLVED row carries no payload_keys, so it cannot be compared against a " +
			"typeless one — which is the only comparison #189 turns on")
	}

	unresolved := buildRow(in, raw, "SubagentStop", noon, failStat)
	if strings.Join(resolved.PayloadKeys, ",") != strings.Join(unresolved.PayloadKeys, ",") {
		t.Errorf("the same payload produced different key sets: %v vs %v",
			resolved.PayloadKeys, unresolved.PayloadKeys)
	}
}

// #189: WHAT THE WIRING CLAIMS AND WHAT THE HARNESS SAYS ARE TWO FACTS, RECORDED SEPARATELY.
//
// The event is taken from hooks.json rather than inferred from the payload, and that stays right —
// inferring it from which fields happen to be present is a guess that goes wrong silently. But
// "do not infer it" is not "do not record what the payload claims". #189 turns on whether the two
// agree, and until now only one of them was written down.
func TestBothTheDeclaredAndThePayloadEventAreRecorded(t *testing.T) {
	raw := []byte(`{"agent_transcript_path":"/t/gone.jsonl","hook_event_name":"Stop"}`)
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	r := buildRow(in, raw, "SubagentStop", noon, failStat)
	if r.DeclaredEvent != "SubagentStop" {
		t.Errorf("declared_event = %q; want what the wiring passed", r.DeclaredEvent)
	}
	if r.HookEventName != "Stop" {
		t.Errorf("hook_event_name = %q; want what the payload claimed", r.HookEventName)
	}
	if r.DeclaredEvent == r.HookEventName {
		t.Fatal("this fixture exists to show a DISAGREEMENT; if the two collapse the comparison is lost")
	}
}

// THE VALUE BOUNDARY, RESTATED WHERE IT IS NOW LOAD-BEARING. Recording one payload value does not
// open the door to recording payload values: `hook_event_name` is harness metadata naming its own
// event, while `last_assistant_message` in the same payload is conversation content and stays out
// (G6). A future edit that reaches for one more "just this once" field fails here.
func TestRecordingTheEventNameDidNotOpenTheDoorToContent(t *testing.T) {
	raw := []byte(`{"agent_transcript_path":"/t/gone.jsonl","hook_event_name":"SubagentStop",
	                "last_assistant_message":"SECRET-CONTENT","prompt_id":"p-123"}`)
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	blob, err := json.Marshal(buildRow(in, raw, "SubagentStop", noon, failStat))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "SECRET-CONTENT") {
		t.Fatal("conversation content reached the manifest")
	}
	if !strings.Contains(string(blob), `"hook_event_name":"SubagentStop"`) {
		t.Error("the event name is the one value this row may carry, and it is missing")
	}
	// The key NAMES still describe everything else, including fields whose values stay out.
	for _, want := range []string{"last_assistant_message", "prompt_id"} {
		if !strings.Contains(string(blob), want) {
			t.Errorf("payload_keys should still name %q even though its value is refused", want)
		}
	}
}

// THE CONJUNCTION IS THE CLASSIFIER, and each half alone must leave the row a seat.
//
// #189: a SubagentStop carrying no agent_type AND no file at the path it predicted is a main
// agent turn end, not a subagent. The measurement is in main.go's kind block — 146 such rows,
// 146 distinct ids, 0 on disk, and 0 of 3406 mid-turn windows containing one.
//
// The two unobserved combinations are the point of this test. A typed row that did not stat is
// the alarm; an untyped row that DID stat is a real trajectory whose name is missing. Neither
// has ever been seen, and neither may be quietly filed under an explanation that was measured
// on the other population.
func TestOnlyTheConjunctionIsATurnEnd(t *testing.T) {
	missing := func(string) (int64, error) { return 0, errors.New("no such file") }
	for _, c := range []struct {
		name string
		in   hookInput
		stat statFunc
		want string
	}{
		{"no type, no file — the measured signature",
			hookInput{AgentTranscriptPath: "/t/gone.jsonl"}, missing, kindTurnEnd},
		{"typed, no file — the alarm, still a seat",
			hookInput{AgentTranscriptPath: "/t/gone.jsonl", AgentType: "red-auditor"}, missing, kindSeat},
		{"no type, file present — a nameless trajectory, still a seat",
			hookInput{AgentTranscriptPath: "/t/a.jsonl"}, okStat(42), kindSeat},
		{"typed, file present — an ordinary seat",
			hookInput{AgentTranscriptPath: "/t/a.jsonl", AgentType: "Explore"}, okStat(42), kindSeat},
		{"no path at all — nothing was attempted, so nothing is concluded",
			hookInput{}, missing, kindSeat},
	} {
		if got := buildRow(c.in, nil, "SubagentStop", noon, c.stat).Kind; got != c.want {
			t.Errorf("%s: kind = %q, want %q", c.name, got, c.want)
		}
	}
}

// A turn-end row must still carry everything that made it classifiable, so a reader can
// re-derive the verdict instead of trusting it. The classification is a convenience over the
// fields, never a replacement for them.
func TestATurnEndRowStillCarriesTheEvidenceForItsOwnClassification(t *testing.T) {
	r := buildRow(hookInput{AgentID: "a1", AgentTranscriptPath: "/t/gone.jsonl"}, nil,
		"SubagentStop", noon, func(string) (int64, error) { return 0, errors.New("no such file") })
	if r.Kind != kindTurnEnd {
		t.Fatalf("kind = %q", r.Kind)
	}
	if r.AgentID == "" || r.AgentTranscriptPath == "" || r.Resolved || r.AgentType != "" {
		t.Errorf("a turn end must keep its id, its predicted path, and both empties: %+v", r)
	}
	if r.CaptureCategory != captureUntypedSeat || r.CaptureError == "" {
		t.Errorf("the reason it did not resolve is still the reason: %+v", r)
	}
}

// The kinds are a CLOSED set and the three must stay distinct. A reader filters on this field
// first; two kinds colliding would silently merge two populations, which is the defect schema 4
// exists to undo.
func TestTheKindsAreThreeDistinctValues(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range []string{kindSeat, kindTurnEnd, kindSession} {
		if k == "" || seen[k] {
			t.Fatalf("kind %q is empty or duplicated", k)
		}
		seen[k] = true
	}
}

// Schema 4 is what lets a reader date the meaning of `kind`. Rows 1-3 called every SubagentStop
// a seat; without the bump, counting seats across the boundary mixes 19 with 165 and reports a
// coverage figure that is an artifact of the instrument.
func TestSchemaAnnouncesTheKindChange(t *testing.T) {
	if schema < 4 {
		t.Errorf("schema = %d; `kind` changed meaning, and a reader with no version cannot "+
			"tell a schema-3 seat row from a schema-4 one", schema)
	}
}

// EVERY ROW NAMES THE BINARY THAT WROTE IT, whatever its kind.
//
// The absence of this field cost 2026-09-06 a whole argument: three capture binaries were
// installed at once, all writing schema 4, and two sessions read opposite conclusions out of
// rows that recorded the contract but not the producer. Both were wrong and the manifest could
// not say so. `-version` had the answer inside every one of those binaries already.
//
// The assertion is on the SERIALISED row rather than the struct, because the failure being
// guarded is a missing JSON key — a reader greps the file, not the type.
func TestEveryRowNamesTheBuildThatWroteIt(t *testing.T) {
	var in hookInput
	if err := json.Unmarshal([]byte(`{"session_id":"s1","agent_id":"a1","agent_type":"red-auditor",
	  "transcript_path":"/t/sess.jsonl","agent_transcript_path":"/t/agent-a1.jsonl"}`), &in); err != nil {
		t.Fatal(err)
	}
	rows := map[string]manifestRow{
		"seat":    buildRow(in, nil, "SubagentStop", noon, okStat(10)),
		"session": buildSessionRow(in, noon, okStat(10)),
	}
	for kind, r := range rows {
		var back map[string]any
		out, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out, &back); err != nil {
			t.Fatal(err)
		}
		got, present := back["capture_build"]
		if !present {
			t.Errorf("%s row carries no capture_build key — a reader cannot tell which binary wrote it: %s", kind, out)
			continue
		}
		// NOT omitempty, so an unstamped build must serialise its `unknown` rather than
		// vanish. An empty string here would put a schema-5 row and a pre-5 row into the
		// same bytes, which is the state the field exists to separate.
		if got == "" {
			t.Errorf("%s row's capture_build is empty; a schema-5 row is then indistinguishable "+
				"from a row written before the field existed", kind)
		}
		if got != buildid.Revision() {
			t.Errorf("%s row's capture_build = %v, want the running binary's revision %q", kind, got, buildid.Revision())
		}
	}
}

// The bump is what makes the field's absence mean one thing. Without it, `schema: 4` would
// describe both a row that names its writer and a row that cannot — one number covering two
// shapes, in the field whose only job is to tell shapes apart.
func TestSchemaAnnouncesTheBuildField(t *testing.T) {
	if schema < 5 {
		t.Errorf("schema = %d; capture_build was added, so a reader gating on the version "+
			"cannot tell a row that omits it from one written before it existed", schema)
	}
}

func TestAntigravityHooksResolveAndHonourStrictProtojsonContract(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hooks.json invokes POSIX sh")
	}
	pluginRoot := t.TempDir()
	binDir := filepath.Join(pluginRoot, "libexec")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	buildCmd := exec.Command("go", "build", "-o", filepath.Join(binDir, buildid.ExeName("gray-area-capture")), ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build gray-area-capture: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "hooks.json"))
	if err != nil {
		t.Fatalf("cannot read root hooks.json: %v", err)
	}
	var top map[string]map[string][]struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatalf("root hooks.json is not valid JSON: %v", err)
	}

	project := t.TempDir()
	pluginData := t.TempDir()
	home := t.TempDir()
	driven := 0
	for _, events := range top {
		for event, entries := range events {
			for _, e := range entries {
				driven++
				// 1. Degrades cleanly when binary is missing
				emptyRoot := t.TempDir()
				degCmd := exec.Command("sh", "-c", e.Command)
				degCmd.Dir = emptyRoot
				degCmd.Env = append(os.Environ(), "PLUGIN_ROOT="+emptyRoot, "PLUGIN_DATA="+pluginData, "HOME="+home)
				degCmd.Stdin = strings.NewReader("{}")
				if out, err := degCmd.Output(); err != nil || len(out) != 0 {
					t.Errorf("%s command failed to degrade cleanly when binary missing: err=%v out=%q", event, err, out)
				}

				// 2. Runs against built binary and satisfies strict .exa.hooks_pb schema
				payload, err := json.Marshal(map[string]any{
					"hookEventName":      event,
					"conversationId":     "conv-ga-1873",
					"cwd":                project,
					"workspacePaths":     []string{project},
					"invocationNum":      0,
					"continuationActive": false,
				})
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("sh", "-c", e.Command)
				cmd.Dir = pluginRoot
				cmd.Env = append(os.Environ(),
					"ANTIGRAVITY_CONVERSATION_ID=conv-ga-1873",
					"PLUGIN_ROOT="+pluginRoot,
					"PLUGIN_DATA="+pluginData,
					"HOME="+home,
				)
				cmd.Stdin = strings.NewReader(string(payload))
				var out, errb bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &errb
				if err := cmd.Run(); err != nil {
					t.Errorf("%s hook exited non-zero: %v\nstderr: %s", event, err, errb.String())
					continue
				}
				s := strings.TrimSpace(out.String())
				if s == "" {
					continue
				}
				dec := json.NewDecoder(bytes.NewReader([]byte(s)))
				dec.DisallowUnknownFields()
				switch event {
				case "SessionStart", "PreInvocation", "PostInvocation":
					var res struct {
						InjectSteps []struct {
							EphemeralMessage string `json:"ephemeralMessage"`
							SystemMessage    *struct {
								SystemMessage string         `json:"systemMessage"`
								Metadata      map[string]any `json:"metadata"`
							} `json:"systemMessage"`
							ErrorMessage *struct {
								ModelMessage string `json:"modelMessage"`
								UserMessage  string `json:"userMessage"`
							} `json:"errorMessage"`
						} `json:"injectSteps"`
						TerminationBehavior string `json:"terminationBehavior"`
					}
					if err := dec.Decode(&res); err != nil {
						t.Errorf("%s stdout failed strict .exa.hooks_pb schema: %v\n%s", event, err, s)
					}
				case "Stop":
					var res struct {
						Decision string `json:"decision"`
						Reason   string `json:"reason"`
					}
					if err := dec.Decode(&res); err != nil {
						t.Errorf("%s stdout failed strict StopHookResult: %v\n%s", event, err, s)
					}
				}
			}
		}
	}
	if driven == 0 {
		t.Fatal("drove 0 Antigravity hooks from gray-area hooks.json")
	}
}

func TestAntigravitySessionStartRunsRealEnsureWithPluginRootOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fetch-bin.sh is a POSIX shell script")
	}
	root := t.TempDir()
	script := filepath.Join(root, "hooks", "fetch-bin.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "[ \"$1\" = ensure ] && [ \"$2\" = SessionStart ] && printf '{\"systemMessage\":\"agy-ga-self-heal-ok\"}\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_PLUGIN_ROOT", "")
	t.Setenv("PLUGIN_ROOT", root)
	t.Setenv("PLUGIN_DATA", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	proj := t.TempDir()
	trPath := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(trPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{
		"hookEventName":  "SessionStart",
		"conversationId": "conv-ensure-ga",
		"cwd":            proj,
		"transcriptPath": trPath,
	})
	var stdout, stderr bytes.Buffer
	code := run([]string{"-event", "SessionStart"}, bytes.NewReader(payload), &stdout, &stderr, proj, noon, okStat(2))
	if code != 0 {
		t.Fatalf("SessionStart exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "agy-ga-self-heal-ok") || !strings.Contains(stdout.String(), "injectSteps") {
		t.Fatalf("expected Antigravity gray-area-capture SessionStart to emit fetch-bin.sh ensure message via PLUGIN_ROOT, got: %s", stdout.String())
	}

	// N3: Resumed Antigravity conversation runs ensure on PreInvocation(invocationNum==0) and skips mid-turn (invocationNum==1).
	preBody := "[ \"$1\" = ensure ] && [ \"$2\" = PreInvocation ] && printf '{\"systemMessage\":\"agy-ga-pre-heal-ok\"}\\n'\n"
	if err := os.WriteFile(script, []byte(preBody), 0o755); err != nil {
		t.Fatal(err)
	}
	midPayload, _ := json.Marshal(map[string]any{
		"hookEventName":  "PreInvocation",
		"conversationId": "conv-ensure-ga-resume",
		"invocationNum":  1,
	})
	stdout.Reset()
	if code := run([]string{"-event", "PreInvocation"}, bytes.NewReader(midPayload), &stdout, &stderr, proj, noon, okStat(2)); code != 0 {
		t.Fatalf("PreInvocation(1) exit %d stderr=%s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "agy-ga-pre-heal-ok") {
		t.Fatalf("mid-turn PreInvocation(1) must not run ensure, got: %s", stdout.String())
	}

	turnStartPayload, _ := json.Marshal(map[string]any{
		"hookEventName":  "PreInvocation",
		"conversationId": "conv-ensure-ga-resume",
		"invocationNum":  0,
	})
	stdout.Reset()
	if code := run([]string{"-event", "PreInvocation"}, bytes.NewReader(turnStartPayload), &stdout, &stderr, proj, noon, okStat(2)); code != 0 {
		t.Fatalf("PreInvocation(0) exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "agy-ga-pre-heal-ok") || !strings.Contains(stdout.String(), "injectSteps") {
		t.Fatalf("expected Antigravity gray-area-capture PreInvocation(0) to emit ensure message, got: %s", stdout.String())
	}
}

func TestClaudeHooksAsyncContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".claude-plugin", "hooks.json"))
	if err != nil {
		t.Fatalf("cannot read .claude-plugin/hooks.json: %v", err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
				Async   bool   `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf(".claude-plugin/hooks.json invalid JSON: %v", err)
	}
	type wantEntry struct {
		async   bool
		cmdPart string
	}
	want := map[string][]wantEntry{
		"SessionStart": {
			{async: false, cmdPart: "-event SessionStart -phase fast"},
			{async: true, cmdPart: "-event SessionStart -phase sweep"},
		},
		"Stop": {
			{async: true, cmdPart: "-event Stop"},
		},
		"SubagentStop": {
			{async: false, cmdPart: "-event SubagentStop"},
		},
		"SessionEnd": {
			{async: false, cmdPart: "-event SessionEnd"},
		},
	}
	for ev, entries := range want {
		groups := doc.Hooks[ev]
		if len(groups) != 1 || len(groups[0].Hooks) != len(entries) {
			t.Fatalf(".claude-plugin/hooks.json %s hook entries = %d groups, want 1 group with %d entries", ev, len(groups), len(entries))
		}
		for i, exp := range entries {
			h := groups[0].Hooks[i]
			if h.Async != exp.async {
				t.Errorf("%s[%d] async = %v, want %v", ev, i, h.Async, exp.async)
			}
			if !strings.Contains(h.Command, exp.cmdPart) {
				t.Errorf("%s[%d] command %q does not contain %q", ev, i, h.Command, exp.cmdPart)
			}
		}
	}
}
