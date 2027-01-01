package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

func TestDebatePyCompilesAndSimulatesWorkflowPrimitives(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	pyPath, err := repotree.DebatePy()
	if err != nil {
		t.Fatal(err)
	}
	compileCheck := `import ast, sys
src = open(sys.argv[1]).read()
compile(src, sys.argv[1], "exec", flags=ast.PyCF_ALLOW_TOP_LEVEL_AWAIT)
`
	if out, err := exec.Command("python3", "-c", compileCheck, pyPath).CombinedOutput(); err != nil {
		t.Fatalf("top-level await compile failed: %v\n%s", err, out)
	}

	harness := `
import asyncio, json, os, sys

py_path = sys.argv[1]
with open(py_path, "r") as f:
    src = f.read()

# Strip top-level await run_debate() invocation so we can inject mock primitives and test scenarios.
body = src.split("result = await run_debate()")[0]

# What the opening write prints, in the order it prints it: the question, whose own spacing is the
# operator's, then the seat's work.
HANDED = "THE QUESTION\n\n  Is 91 prime?  \n\nWORK LIST\n"
# An invoker that types the question into the args as well changes no prompt.
TYPED = "a question typed into the args"

def make_env(scenario, args_dict, conv_id="lead-conv-sim", agent_conv_id=None):
    logs = []
    phases = []
    calls = []
    sitting_writes = []
    close_calls = []
    chair_turn = {"n": 0}
    refusal_once = {"done": False}
    agent_types = {}

    class WorkflowError(Exception):
        pass

    class _FakeCompleted:
        def __init__(self, stdout="", stderr="", returncode=0):
            self.stdout = stdout
            self.stderr = stderr
            self.returncode = returncode

    def agent(prompt=None, schema=None, role=None, type_name="self", workspace="inherit", model=None):
        class _SeatAgent:
            def __init__(self):
                self.conversation_id = None

            async def __call__(self, turn_prompt, turn_schema=None):
                calls.append({"type_name": type_name, "model": model, "role": role, "prompt": turn_prompt})
                if agent_conv_id is not None:
                    self.conversation_id = agent_conv_id(type_name) if callable(agent_conv_id) else agent_conv_id
                if scenario == "lens_error" and type_name.startswith("red-lens-"):
                    raise WorkflowError("simulated seat timeout")
                return {}
        return _SeatAgent()

    def fake_sitting_write(args_list, stdin_text=None):
        phase_name = args_list[args_list.index("-phase") + 1]
        agent_id = args_list[args_list.index("-agent-id") + 1]
        sitting_writes.append((phase_name, agent_id))
        # The writer holds a sitting for report text, and Antigravity delivers none: a step that does not
        # name the harness makes a lens wait for text no call can hand it.
        if phase_name == "envelope":
            assert args_list[args_list.index("-engine") + 1] == "antigravity", f"envelope names no harness: {args_list}"
        if phase_name == "close":
            close_calls.append(list(args_list))
        if phase_name == "open":
            at = args_list[args_list.index("-agent-type") + 1]
            agent_types[agent_id] = at
            # THE WRITER IS TOLD WHICH HARNESS IT HANDS WORK FOR: report text reaches no seat here.
            assert args_list[args_list.index("-engine") + 1] == "antigravity", args_list
            if scenario == "open_fail" and at.endswith("red-lens-logic"):
                return _FakeCompleted(stderr="open boom", returncode=1)
            warning = "sittingwrite: handing it the question: disk full" if scenario == "open_warns" else ""
            return _FakeCompleted(stdout=HANDED, stderr=warning)
        if phase_name == "admission":
            at = agent_types.get(agent_id, "")
            if scenario == "admission_fail" and at.endswith("red-lens-logic"):
                return _FakeCompleted(stderr="admit boom", returncode=1)
            return _FakeCompleted()
        if phase_name == "envelope":
            at = agent_types.get(agent_id, "")
            rr = {"event": 10, "bench_owed": [], "halted": False, "engage": [], "found_closed": []}
            # Each hearing the engine convenes on a read, owed on the chair's first.
            if scenario == "bench" and at.endswith("red-chair") and chair_turn["n"] == 0:
                rr["bench_owed"] = ["docket", "petition", "position"]
            # The record engages blue at its every close, and the engine sits it on one of them alone.
            if scenario == "engage" and at.endswith("blue-researcher"):
                rr["engage"] = ["G-0000000a"]
            if scenario == "envelope_empty" and at.endswith("red-lens-logic"):
                return _FakeCompleted(stdout="")
            if scenario == "refusal_cap" and at.endswith("red-lens-logic"):
                return _FakeCompleted(stdout=json.dumps({"refusal": "still blocked"}))
            if scenario == "missing_read" and at.endswith("blue-synthesizer"):
                return _FakeCompleted(stdout=json.dumps({}))
            if scenario == "refusal_retry" and at.endswith("red-lens-logic") and not refusal_once["done"]:
                refusal_once["done"] = True
                return _FakeCompleted(stdout=json.dumps({"refusal": "open blocker stands"}))
            if at.endswith("red-chair"):
                chair_turn["n"] += 1
                n = chair_turn["n"]
                if scenario == "no_progress":
                    plan = {
                        "key": "stuck-key", "head": 2,
                        "parties": [{"seat_id": "red-lens-logic", "gap_ids": []}],
                        "docket": [], "remand_owed": [], "exchanges": [],
                        "pass_permitted": False, "stale_areas": [],
                        "ceiling": False, "max_epochs": 12, "epoch": n,
                        "final_sitting": False, "epoch_limit_reached": False,
                        "blockers": [{"kind": "unchecked", "owner": "red-lens-logic", "subject": "report"}],
                        "why": ["open"],
                    }
                elif n == 1:
                    plan = {
                        "key": "k1", "head": 2,
                        "parties": [
                            {"seat_id": "red-lens-logic", "gap_ids": []},
                            {"seat_id": "blue-respond", "gap_ids": []},
                        ] + ([{"seat_id": "judge", "gap_ids": ["G-0000000b"]}] if scenario == "bench" else []),
                        "docket": [], "remand_owed": [], "exchanges": [],
                        "pass_permitted": False, "stale_areas": [],
                        "ceiling": False, "max_epochs": 12, "epoch": 1,
                        "final_sitting": False, "epoch_limit_reached": False,
                        "blockers": [{"kind": "unchecked", "owner": "red-lens-logic", "subject": "report"}],
                        "why": ["open"],
                    }
                else:
                    plan = {
                        "key": "k2", "head": 2,
                        "parties": [], "docket": [], "remand_owed": [], "exchanges": [],
                        "pass_permitted": True, "stale_areas": [],
                        "ceiling": False, "max_epochs": 12, "epoch": 2,
                        "final_sitting": False, "epoch_limit_reached": False,
                        "blockers": [], "why": [], "passed": True,
                    }
                return _FakeCompleted(stdout=json.dumps({"record_read": rr, "envelope": plan}))
            return _FakeCompleted(stdout=json.dumps({"record_read": rr}))
        return _FakeCompleted()

    async def parallel(items, fn):
        return await asyncio.gather(*(fn(x) for x in items))

    def phase(name):
        phases.append(name)

    def log(*a):
        logs.append(" ".join(str(x) for x in a))

    ns = {"args": args_dict, "agent": agent, "parallel": parallel, "phase": phase, "log": log, "WorkflowError": WorkflowError, "CONVERSATION_ID": conv_id}
    exec(compile(body, py_path, "exec"), ns)
    ns["_run_sitting_write"] = fake_sitting_write
    ns["_test_close_calls"] = close_calls
    return ns, phases, calls, logs

import tempfile
tmp_run = tempfile.mkdtemp(prefix="debate-py-sim-")
base_seats = {k: {"harness": "antigravity", "model": "flash"} for k in [
    "frontier", "blue-lane", "blue-synthesize", "blue-respond", "red-chair", "judge", "assemble",
    "red-lens-adversary", "red-lens-architecture", "red-lens-computation",
    "red-lens-dark-side", "red-lens-evidence", "red-lens-logic", "red-lens-voice",
]}
base_args = {"topic": TYPED, "runDir": tmp_run, "lanes": 1, "laneFloorOverride": "smoke", "seats": base_seats, "binDir": "/tmp/bin"}

# 1. Refuses maxRounds
try:
    make_env("pass", {**base_args, "maxRounds": 3})
    raise AssertionError("expected maxRounds error")
except RuntimeError as e:
    assert "maxRounds" in str(e)

# 2. Full PASS flow
ns, phases, calls, _ = make_env("pass", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS" and res["epochs"] == 2, res
assert phases == ["Frontier", "Blue", "Debate", "Assemble"], phases
assert all(":" not in c["type_name"] for c in calls), calls
# WHAT THE OPENING END PRINTS IS IN EVERY SEAT'S PROMPT: its standing and its current item.
assert calls and all(c["prompt"].endswith("\n\n" + HANDED) for c in calls), [c["type_name"] for c in calls if not c["prompt"].endswith("\n\n" + HANDED)]
journal_file = os.path.join(tmp_run, ".agy-workflow", "journal.jsonl")
assert os.path.exists(journal_file) and len(open(journal_file).read().splitlines()) >= 6
sittings_dir = os.path.join(tmp_run, ".agy-sittings")
assert not os.listdir(sittings_dir), f"leftover sitting files: {os.listdir(sittings_dir)}"

# 2b. Blue sits a second time on the gaps the record's read engages it on, and never a third
ns, _, calls, _ = make_env("engage", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
blue = [c["prompt"] for c in calls if c["prompt"].startswith("Blue response")]
assert len(blue) == 2, [c["type_name"] for c in calls]
assert "G-0000000a" in blue[1] and "G-0000000a" not in blue[0], blue

# 2c. EVERY PROMPT THE ENGINE WRITES, for the caller to classify: each seat it sits, and each hearing and
# sitting of the bench. None holds the question, which only the opening write hands.
ns, _, calls, _ = make_env("bench", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
prompts = [{"type": c["type_name"], "prompt": c["prompt"][: -len(HANDED)]} for c in calls]
assert sum(1 for p in prompts if p["type"] == "lead-judge") == 5, [p["prompt"][:40] for p in prompts]
assert not [p for p in prompts if TYPED in p["prompt"]], prompts
assert all("the question this run was asked, which is handed to you" in p["prompt"] for p in prompts), prompts
with open(sys.argv[2], "w") as f:
    json.dump(prompts, f)

# 2d. A sitting that opened with something it could not hand says so in the log, and sits.
ns, _, calls, logs = make_env("open_warns", base_args)
sit_res = asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
assert sit_res is not None and any("disk full" in l for l in logs), logs

# 3. WorkflowError on lens returns None without crashing engine
ns, _, _, logs = make_env("lens_error", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
assert any("simulated seat timeout" in l for l in logs), logs

# 4. Envelope refusal retries on the same seat agent
ns, _, calls, logs = make_env("refusal_retry", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
assert any("envelope refused (retry 1)" in l for l in logs), logs
assert any("open blocker stands" in c["prompt"] for c in calls), calls

# 5. No-progress valve stops after NO_PROGRESS_EPOCHS identical plans
ns, _, _, logs = make_env("no_progress", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "UNVERIFIED" and res["epochs"] == 3, res
assert any("no-progress valve" in l for l in logs), logs

# 6. open returning non-zero -> sit() returns None without calling agent()
ns, _, calls, logs = make_env("open_fail", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
assert not any(c["type_name"] == "red-lens-logic" for c in calls), calls
assert any("sitting open failed" in l for l in logs), logs

# 7. envelope returning empty stdout -> sit() returns None and logs both causes
ns, _, _, logs = make_env("envelope_empty", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
assert any("agent bound to no seat or record error" in l for l in logs), logs

# 8. admission returning non-zero -> sit() returns None (tested directly so reverting return None fails)
ns, _, _, logs = make_env("admission_fail", base_args)
sit_res = asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
assert sit_res is None, f"expected sit() to return None on admission failure, got {sit_res!r}"
assert any("admission failed" in l for l in logs), logs

# 9. refusal cap exhausted -> sit() returns None after ENVELOPE_REFUSAL_RETRIES + 1 attempts
ns, _, calls, logs = make_env("refusal_cap", base_args)
res = asyncio.run(ns["run_debate"]())
assert res["verdict"] == "PASS", res
assert sum(1 for c in calls if c["type_name"] == "red-lens-logic") == 6, calls
assert any("envelope refused 6 times" in l for l in logs), logs

# 10. empty CONVERSATION_ID fails loud at exec time
prev_agy_conv = os.environ.pop("ANTIGRAVITY_CONVERSATION_ID", None)
try:
    try:
        make_env("pass", base_args, conv_id="")
        raise AssertionError("expected RuntimeError on empty CONVERSATION_ID")
    except RuntimeError as e:
        assert "CONVERSATION_ID" in str(e), e
finally:
    if prev_agy_conv is not None:
        os.environ["ANTIGRAVITY_CONVERSATION_ID"] = prev_agy_conv

# 11. stale .bound / .conv / .transcript / conv-<old>.json are cleared BEFORE open runs
ns, _, _, _ = make_env("open_fail", base_args)
os.makedirs(sittings_dir, exist_ok=True)
stale_bound = os.path.join(sittings_dir, "seat-red-lens-logic.bound")
stale_conv = os.path.join(sittings_dir, "seat-red-lens-logic.conv")
stale_tr = os.path.join(sittings_dir, "seat-red-lens-logic.transcript")
stale_conv_json = os.path.join(sittings_dir, "conv-old-dead-conv.json")
open(stale_bound, "w").write("old-dead-conv\n")
open(stale_conv, "w").write("old-dead-conv")
open(stale_tr, "w").write("/old/tr")
open(stale_conv_json, "w").write("{}")
sit_res = asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
assert sit_res is None, sit_res
for p in (stale_bound, stale_conv, stale_tr, stale_conv_json):
    assert not os.path.exists(p), f"stale binding file survived sit() republish: {p}"

# 12. seat_agent.conversation_id fallback transcript recovery and conv-<cid>.json cleanup
prev_app_data = os.environ.get("ANTIGRAVITY_APP_DATA_DIR")
try:
    app_data = tempfile.mkdtemp(prefix="debate-py-appdata-")
    os.environ["ANTIGRAVITY_APP_DATA_DIR"] = app_data

    # 12a. Missing seat-<id>.transcript (including crash after conversation creation): falls back
    # to conversation_id transcript and cleans conv-<cid>.json.
    cid_recover = "conv-recover-12a"
    cand_dir = os.path.join(app_data, "brain", cid_recover, ".system_generated", "logs")
    os.makedirs(cand_dir, exist_ok=True)
    cand_tr = os.path.join(cand_dir, "transcript_full.jsonl")
    open(cand_tr, "w").write("{}\n")
    ns, _, _, _ = make_env("lens_error", base_args, agent_conv_id=cid_recover)
    os.makedirs(sittings_dir, exist_ok=True)
    conv_json_12a = os.path.join(sittings_dir, f"conv-{cid_recover}.json")
    open(conv_json_12a, "w").write("{}")
    sit_res = asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
    assert sit_res is None, sit_res
    assert len(ns["_test_close_calls"]) == 1, ns["_test_close_calls"]
    close_cmd = ns["_test_close_calls"][0]
    assert "-transcript" in close_cmd and close_cmd[close_cmd.index("-transcript") + 1] == cand_tr, close_cmd
    assert not os.path.exists(conv_json_12a), f"conv-{cid_recover}.json was not cleaned up"

    # 12b. When both seat-<id>.transcript and seat_agent.conversation_id exist, seat-<id>.transcript wins.
    cid_both = "conv-both-12b"
    cand_both_dir = os.path.join(app_data, "brain", cid_both, ".system_generated", "logs")
    os.makedirs(cand_both_dir, exist_ok=True)
    open(os.path.join(cand_both_dir, "transcript_full.jsonl"), "w").write("{}\n")
    ns, _, _, _ = make_env("pass", base_args, agent_conv_id=cid_both)
    orig_write = ns["_run_sitting_write"]
    def write_with_tr(args_list, stdin_text=None):
        if args_list[args_list.index("-phase") + 1] == "open":
            os.makedirs(sittings_dir, exist_ok=True)
            open(os.path.join(sittings_dir, "seat-red-lens-logic.transcript"), "w").write("/hook/recorded/tr")
        return orig_write(args_list, stdin_text)
    ns["_run_sitting_write"] = write_with_tr
    asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
    close_cmd = ns["_test_close_calls"][0]
    assert close_cmd[close_cmd.index("-transcript") + 1] == "/hook/recorded/tr", close_cmd

    # 12c. None or unsafe traversal conversation_id omits -transcript and touches nothing outside.
    outside_dir = os.path.join(app_data, "escape", ".system_generated", "logs")
    os.makedirs(outside_dir, exist_ok=True)
    open(os.path.join(outside_dir, "transcript_full.jsonl"), "w").write("{}\n")
    for bad_cid in (None, "../escape", "bad/slash", "bad\\slash", "with space"):
        ns, _, _, _ = make_env("lens_error", base_args, agent_conv_id=bad_cid)
        asyncio.run(ns["sit"]("red-lens-logic", "audit prompt", ns["LENS_FINISH_ENVELOPE"], "Red Lens Logic"))
        close_cmd = ns["_test_close_calls"][0]
        assert "-transcript" not in close_cmd, f"unsafe cid {bad_cid!r} passed -transcript: {close_cmd}"
finally:
    if prev_app_data is None:
        os.environ.pop("ANTIGRAVITY_APP_DATA_DIR", None)
    else:
        os.environ["ANTIGRAVITY_APP_DATA_DIR"] = prev_app_data

print("ALL_PY_SIM_OK")
`
	harnessPath := filepath.Join(t.TempDir(), "sim.py")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	promptsPath := filepath.Join(t.TempDir(), "prompts.json")
	out, err := exec.Command("python3", harnessPath, pyPath, promptsPath).CombinedOutput()
	if err != nil {
		t.Fatalf("python simulator failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "ALL_PY_SIM_OK") {
		t.Fatalf("unexpected simulator output: %s", out)
	}
	headsNameTheirSeats(t, promptsPath)
	promptsStateTheOpening(t, promptsPath)
}

// promptsStateTheOpening checks what this engine's prompts tell the seats that write hypotheses and the
// report's Open questions, which debate.js's goldens cannot answer for: one prediction per hypothesis to
// the frontier and the lanes, and to the synthesizer what Open questions holds and the one reason it has
// to propose an inquiry.
func promptsStateTheOpening(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []struct{ Type, Prompt string }
	if err := json.Unmarshal(b, &prompts); err != nil {
		t.Fatal(err)
	}
	const one = "one that could turn out true or false by itself"
	want := map[string][]string{
		"blue-frontier": {one, "cannot say that half of a hypothesis held"},
		"blue-lane":     {one, "cannot say that half of a hypothesis held"},
		"blue-synthesizer": {"what the answers raise and nobody took up", "never listed there alone", "propose one only to split a hypothesis",
			"decline the joined one as asked piece by piece"},
	}
	for _, p := range prompts {
		for _, w := range want[p.Type] {
			if !strings.Contains(p.Prompt, w) {
				t.Errorf("debate.py's %s prompt does not say %q:\n%s", p.Type, w, p.Prompt)
			}
		}
		delete(want, p.Type)
	}
	if len(want) != 0 {
		t.Errorf("debate.py dispatched no seat of these types, so its prompts were not read: %v", want)
	}
}

// headsNameTheirSeats checks that each prompt debate.py wrote classifies to the seat it was dispatched
// as. The simulator's goldens hold debate.js's prompts alone, so a head of this engine's that the table
// does not know would read as `other` in every cost and tier report, and nothing else would say so.
func headsNameTheirSeats(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []struct{ Type, Prompt string }
	if err := json.Unmarshal(b, &prompts); err != nil {
		t.Fatal(err)
	}
	base := map[string]string{seatclass.Lane.AgentType: seatclass.Lane.Base}
	for _, s := range seatclass.Seats {
		base[s.AgentType] = s.Base
	}
	seen := map[string]bool{}
	for _, p := range prompts {
		want := base[seatclass.AgentTypePrefix+p.Type]
		if got := seatclass.ClassifySeat(p.Prompt).Seat; got != want || want == "" {
			t.Errorf("a %s prompt classifies as %q, want %q: %.100s", p.Type, got, want, p.Prompt)
		}
		seen[want] = true
	}
	for seat := range seatclass.SeatClass {
		if !seen[seat] {
			t.Errorf("no prompt of a %s was checked", seat)
		}
	}
}
