// Command fetchbingen writes the one authored fetch-bin.sh into every plugin that ships hook
// binaries, and checks that every hook guard hands a missing binary to it under its own event.
//
// Dev tooling for this repository only. What ships is the copies it writes.
//
// # Why copies
//
// An install carries only that plugin's tree, so a guard can reach no other plugin's files: each
// plugin with binaries needs its own fetch-bin.sh. The copies are generated from
// scripts/fetchbingen/fetch-bin.sh so the fetch contract is stated once; -check fails on drift.
//
// # Why the guards are checked here
//
// Each guard passes its event name to fetch-bin.sh as a literal, and that literal is a copy of
// the hooks.json key it sits under. fetch-bin.sh decides from it whether a message can reach the
// human, so a copy-paste slip would silently move a guard in or out of the displaying set.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ctoforaday/special-circumstances/scripts/internal/gitx"
)

// src is the authored script.
const src = "scripts/fetchbingen/fetch-bin.sh"

// guardPrefix and agyGuardPrefix are how a guard names its binary on each harness: by path under
// the plugin's libexec/. No binary is on PATH (claude.ai and Cowork refuse a plugin with files in
// bin/), so every hook runs its binary from here.
const (
	guardPrefix    = `"${CLAUDE_PLUGIN_ROOT}/libexec/`
	agyGuardPrefix = `"$R/libexec/`
)

// fetchVar is how a guard names its plugin's fetch-bin.sh.
const fetchVar = `F="${CLAUDE_PLUGIN_ROOT}/hooks/fetch-bin.sh"`

// agyFetchVar and agyEnsureEntry are the Antigravity root hooks.json counterparts.
const (
	agyFetchVar    = `F="$R/hooks/fetch-bin.sh"`
	agyEnsureEntry = `R="${PWD}"; F="$R/hooks/fetch-bin.sh"; if [ -f "$F" ]; then exec sh "$F" ensure SessionStart; fi`
)

// ensureEntry is the SessionStart entry that asks the version question once per session. A guard
// fires only when its binary is ABSENT, so without this a binary from an older release is treated
// as current for as long as it sits there. It checks its script exists before running it for the
// reason every guard checks its binary: a bare path to something missing fails the event.
// prosthetic-conscience's hookinvocation test admits exactly this command as the one hooks.json
// entry that runs no binary, so the two must stay the same string.
const ensureEntry = `F="${CLAUDE_PLUGIN_ROOT}/hooks/fetch-bin.sh"; if [ -f "$F" ]; then exec sh "$F" ensure SessionStart; fi`

func main() {
	check := flag.Bool("check", false, "verify every copy and every guard instead of writing the copies")
	flag.Parse()

	root, err := gitx.Root()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fetchbingen:", err)
		os.Exit(1)
	}
	os.Exit(runIn(root, *check, os.Stdout, os.Stderr))
}

func runIn(root string, check bool, stdout, stderr io.Writer) int {
	body, err := os.ReadFile(filepath.Join(root, src))
	if err != nil {
		fmt.Fprintln(stderr, "fetchbingen:", err)
		return 1
	}
	want := render(body)
	plugins, err := targets(root)
	if err != nil {
		fmt.Fprintln(stderr, "fetchbingen:", err)
		return 1
	}

	if !check {
		for _, p := range plugins {
			dst := filepath.Join(root, "plugins", p, "hooks", "fetch-bin.sh")
			if err := os.WriteFile(dst, want, 0o644); err != nil {
				fmt.Fprintln(stderr, "fetchbingen:", err)
				return 1
			}
		}
		fmt.Fprintf(stdout, "fetchbingen: wrote fetch-bin.sh into %d plugin(s): %s\n", len(plugins), strings.Join(plugins, ", "))
		return 0
	}
	problems := checkPlugins(root, plugins, want)
	if len(problems) > 0 {
		for _, s := range problems {
			fmt.Fprintln(stderr, "fetchbingen:", s)
		}
		fmt.Fprintf(stderr, "fetchbingen: edit %s and run `go -C scripts run ./fetchbingen`; a guard's event literal must be the key it sits under.\n", src)
		return 1
	}
	fmt.Fprintf(stdout, "fetchbingen: %d plugin(s) match %s, every guard names its own event, and no event has more hooks than it may (one sync and one async; three sync on SubagentStart)\n", len(plugins), src)
	return 0
}

// checkPlugins runs every fetchbingen verification pass across plugins under root.
func checkPlugins(root string, plugins []string, want []byte) []string {
	var problems []string
	for _, p := range plugins {
		dst := filepath.Join(root, "plugins", p, "hooks", "fetch-bin.sh")
		got, err := os.ReadFile(dst)
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("plugins/%s/hooks/fetch-bin.sh is missing (%v)", p, err))
		case !bytes.Equal(got, want):
			problems = append(problems, fmt.Sprintf("plugins/%s/hooks/fetch-bin.sh has drifted from %s", p, src))
		}
		hj, err := os.ReadFile(filepath.Join(root, "plugins", p, ".claude-plugin", "hooks.json"))
		if err != nil {
			problems = append(problems, fmt.Sprintf("plugins/%s ships binaries but its .claude-plugin/hooks.json cannot be read: %v", p, err))
		} else {
			problems = append(problems, guardProblems(p, hj)...)
		}
		agyHJ, err := os.ReadFile(filepath.Join(root, "plugins", p, "hooks.json"))
		if err != nil {
			problems = append(problems, fmt.Sprintf("plugins/%s ships binaries but its Antigravity root hooks.json cannot be read: %v", p, err))
		} else {
			problems = append(problems, agyGuardProblems(p, agyHJ)...)
		}
	}
	problems = append(problems, ensureCopyProblems(root)...)
	return problems
}

// render is the generated form of the authored script.
func render(body []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Code generated by scripts/fetchbingen from %s. DO NOT EDIT.\n", src)
	b.Write(body)
	return b.Bytes()
}

// targets lists the plugins that ship binaries: those with a tools/cmd directory, the predicate
// the release job and the doctor use.
func targets(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if st, err := os.Stat(filepath.Join(root, "plugins", e.Name(), "tools", "cmd")); err == nil && st.IsDir() {
			out = append(out, e.Name())
		}
	}
	// A plugins/ that yields no target would write nothing and check nothing, and say so as success.
	if len(out) == 0 {
		return nil, fmt.Errorf("no plugin under plugins/ has tools/cmd — refusing to generate nothing")
	}
	sort.Strings(out)
	return out, nil
}

// guardProblems reports every guard in one plugin's hooks.json that does not hand a missing
// binary to fetch-bin.sh under the event key it sits under. A guard is a command that runs a
// binary from guardPrefix; every command but the ensure entry is one, so a command that names no
// binary there is reported rather than skipped.
func guardProblems(plugin string, data []byte) []string {
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
				Async   bool   `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return []string{fmt.Sprintf("plugins/%s/.claude-plugin/hooks.json does not parse: %v", plugin, err)}
	}
	events := make([]string, 0, len(doc.Hooks))
	for ev := range doc.Hooks {
		events = append(events, ev)
	}
	sort.Strings(events)

	var out []string
	guards := 0
	syncHooks := map[string]int{}
	asyncHooks := map[string]int{}
	hasEnsureEntry := false
	hasSessionStartBin := false
	checksVersion := false
	for _, ev := range events {
		for _, entry := range doc.Hooks[ev] {
			for _, h := range entry.Hooks {
				if h.Async {
					asyncHooks[ev]++
				} else {
					syncHooks[ev]++
				}
				if ev == "SessionStart" && h.Command == ensureEntry {
					hasEnsureEntry = true
					if h.Async {
						out = append(out, fmt.Sprintf("plugins/%s: SessionStart ensure entry must be synchronous, not async", plugin))
					} else {
						checksVersion = true
					}
					continue
				}
				if !strings.Contains(h.Command, guardPrefix) {
					out = append(out, fmt.Sprintf("plugins/%s: a %s hook is neither the ensure entry nor a guard that runs a binary from %s", plugin, ev, guardPrefix))
					continue
				}
				if ev == "SessionStart" {
					hasSessionStartBin = true
					if !h.Async {
						checksVersion = true // a synchronous SessionStart binary runs hookfailures.Ensure
					}
				}
				guards++
				if !strings.Contains(h.Command, fetchVar) {
					out = append(out, fmt.Sprintf("plugins/%s: a %s guard does not hand a missing binary to fetch-bin.sh", plugin, ev))
					continue
				}
				if !strings.Contains(h.Command, `exec sh "$F" hook `+ev+`;`) {
					out = append(out, fmt.Sprintf("plugins/%s: a %s guard passes fetch-bin.sh an event other than %s", plugin, ev, ev))
				}
			}
		}
	}
	// AT MOST ONE ASYNC HOOK PER EVENT PER PLUGIN, AND syncLimit SYNCHRONOUS ONES. Two synchronous hooks on
	// one event are two blocking processes answering it (fold the second duty into the first, such
	// as the version check via hookfailures.Ensure). One synchronous hook plus one `"async": true`
	// hook is admitted so a plugin can split fast synchronous work from non-blocking background
	// maintenance (Claude Code cannot run both modes in one process).
	for _, ev := range events {
		if syncHooks[ev] == 0 && asyncHooks[ev] == 0 {
			out = append(out, fmt.Sprintf("plugins/%s: %s has 0 hooks — remove empty event key", plugin, ev))
			continue
		}
		if limit := syncLimit(ev); syncHooks[ev] > limit {
			out = append(out, fmt.Sprintf("plugins/%s: %s has %d synchronous hooks — at most %d per plugin on this event; fold the extra duty into another hook", plugin, ev, syncHooks[ev], limit))
		}
		if asyncHooks[ev] > 1 {
			out = append(out, fmt.Sprintf("plugins/%s: %s has %d async hooks — at most one async hook per event per plugin; fold the second duty into the first", plugin, ev, asyncHooks[ev]))
		}
		if ev == "SessionStart" && hasEnsureEntry && hasSessionStartBin && syncHooks[ev] <= 1 {
			out = append(out, fmt.Sprintf("plugins/%s: SessionStart has both the ensure entry and a SessionStart binary — fold the version check into a synchronous SessionStart binary via hookfailures.Ensure", plugin))
		}
	}
	// The version question is asked once per session, from SessionStart. A plugin with no SessionStart
	// hook heals only when a binary is missing outright, which is the state frank-exchange-of-views was
	// in: three guards, no SessionStart hook at all, and a stale binary would have stayed. The hook is
	// either the ensure entry itself or the plugin's own SessionStart binary, which runs the check
	// through hookfailures.Ensure — each such binary's tests pin that it does.
	if !checksVersion {
		out = append(out, fmt.Sprintf("plugins/%s: no SessionStart hook runs the version check — its one SessionStart hook must be the ensure entry, or a guarded binary that calls hookfailures.Ensure", plugin))
	}
	// Zero guards in a plugin that ships binaries means the pattern moved, not that all is well.
	if guards == 0 {
		out = append(out, fmt.Sprintf("plugins/%s: no guard found in hooks.json — the shape this check reads has moved, so it would pass without reading anything", plugin))
	}
	return out
}

// syncLimit is how many synchronous hooks a plugin may have on an event. SubagentStart has three:
// the client caps what ONE hook hands a subagent at 10,000 characters, so frank-exchange-of-views' three
// deliveries there, the seat's work list, the run's question and the seat's opening text, do not fit in
// one hook.
func syncLimit(event string) int {
	if event == "SubagentStart" {
		return 3
	}
	return 1
}

// agyGuardProblems checks a plugin's Antigravity root hooks.json with the same invariants:
// every agyGuardPrefix guard hands missing binaries to fetch-bin.sh under its event, and SessionStart
// runs either agyEnsureEntry or a guarded SessionStart binary (which calls hookfailures.Ensure).
func agyGuardProblems(plugin string, data []byte) []string {
	type agyEntry struct {
		Command string `json:"command"`
		Hooks   []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	var doc map[string]map[string][]agyEntry
	if err := json.Unmarshal(data, &doc); err != nil {
		return []string{fmt.Sprintf("plugins/%s/hooks.json does not parse: %v", plugin, err)}
	}
	groups := make([]string, 0, len(doc))
	for g := range doc {
		groups = append(groups, g)
	}
	sort.Strings(groups)

	var out []string
	guards := 0
	checksVersion := false
	for _, g := range groups {
		evMap := doc[g]
		events := make([]string, 0, len(evMap))
		for ev := range evMap {
			events = append(events, ev)
		}
		sort.Strings(events)
		for _, ev := range events {
			evHooks := 0
			hasEnsureEntry := false
			hasSessionStartBin := false
			hasSubagentStart := false
			for _, entry := range evMap[ev] {
				var cmds []string
				if entry.Command != "" {
					cmds = append(cmds, entry.Command)
				}
				for _, h := range entry.Hooks {
					if h.Command != "" {
						cmds = append(cmds, h.Command)
					}
				}
				for _, cmd := range cmds {
					evHooks++
					if ev == "SessionStart" && cmd == agyEnsureEntry {
						checksVersion = true
						hasEnsureEntry = true
						continue
					}
					if !strings.Contains(cmd, agyGuardPrefix) {
						out = append(out, fmt.Sprintf("plugins/%s/hooks.json: a %s hook is neither the ensure entry nor a guard that runs a binary from %s", plugin, ev, agyGuardPrefix))
						continue
					}
					guards++
					if !strings.Contains(cmd, agyFetchVar) {
						out = append(out, fmt.Sprintf("plugins/%s/hooks.json: a %s guard does not hand a missing binary to fetch-bin.sh", plugin, ev))
						continue
					}
					wantEv := ev
					if ev == "SessionStart" && strings.Contains(cmd, "-subagentstart") {
						wantEv = "SubagentStart"
						hasSubagentStart = true
					} else if ev == "Stop" && strings.Contains(cmd, "-subagentstop") {
						wantEv = "SubagentStop"
					}
					if !strings.Contains(cmd, `exec sh "$F" hook `+wantEv+`;`) {
						out = append(out, fmt.Sprintf("plugins/%s/hooks.json: a %s guard passes fetch-bin.sh an event other than %s", plugin, ev, wantEv))
						continue
					}
					if ev == "SessionStart" && wantEv == "SessionStart" {
						checksVersion = true // the plugin's own SessionStart binary, which runs hookfailures.Ensure
						hasSessionStartBin = true
					}
				}
			}
			// One hook per event per plugin, except Antigravity's SessionStart when a plugin with no
			// SessionStart binary carries both the ensure entry and a subagentstart hook (since agy
			// routes subagent starts through SessionStart).
			if ev == "SessionStart" && hasEnsureEntry && hasSessionStartBin {
				out = append(out, fmt.Sprintf("plugins/%s/hooks.json: SessionStart has both the ensure entry and a SessionStart binary — fold the version check into the binary via hookfailures.Ensure", plugin))
			} else if evHooks != 1 && !(ev == "SessionStart" && evHooks == 2 && hasEnsureEntry && hasSubagentStart) {
				out = append(out, fmt.Sprintf("plugins/%s/hooks.json: %s has %d hooks — one hook per event per plugin", plugin, ev, evHooks))
			}
		}
	}
	if !checksVersion {
		out = append(out, fmt.Sprintf("plugins/%s/hooks.json: no SessionStart hook runs the version check — SessionStart must carry the ensure entry or a guarded SessionStart binary that calls hookfailures.Ensure", plugin))
	}
	if guards == 0 {
		out = append(out, fmt.Sprintf("plugins/%s/hooks.json: no guard found — the shape this check reads has moved, so it would pass without reading anything", plugin))
	}
	return out
}

// ensureCopies are the tests that admit the ensure entry by its exact string. They sit in plugin
// modules that cannot import this one, so the string is copied rather than shared, and a copy that
// drifts rejects the shipped entry. frank-exchange-of-views' copy runs only under
// FEOV_RELEASE_GATE=1: when #980 added the entry without it, no PR gate noticed and the 1.69.0 tag's
// release run failed on it. This check runs everywhere.
var ensureCopies = []string{
	"plugins/frank-exchange-of-views/tools/releasegate/fuzz/hookinvocation_test.go",
}

func ensureCopyProblems(root string) []string {
	var out []string
	for _, rel := range ensureCopies {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			out = append(out, fmt.Sprintf("%s cannot be read, so its copy of the ensure entry is unchecked: %v", rel, err))
			continue
		}
		if !bytes.Contains(b, []byte(ensureEntry)) {
			out = append(out, fmt.Sprintf("%s does not carry the exact ensure entry, so it rejects what every plugin ships", rel))
		}
	}
	return out
}
