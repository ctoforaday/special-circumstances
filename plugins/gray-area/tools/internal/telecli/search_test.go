package telecli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
)

// peerTurn is a peer's message holding "conduct section", as the client writes one.
func peerTurn(uuid string) string {
	return turnLine(uuid, "S", "/w", 0, map[string]any{"isMeta": true, "origin": map[string]any{"kind": "peer"}},
		"is the conduct section settled?")
}

// matchIn is the ripRecord ripgrep would report for "conduct section" on line n of a file whose
// line n starts at byte lineStart and holds line.
func matchIn(path string, n int, lineStart int64, line string) ripRecord {
	i := strings.Index(line, "conduct section")
	return ripRecord{path: path, line: n, matches: []rawMatch{{abs: lineStart + int64(i), text: "conduct section"}}}
}

// EVERY WAY A RECORD CAN FAIL TO READ BACK IS COUNTED, one at a time and all together, and none of
// them can become a row. A record search could not read as ripgrep matched it was dropped in silence
// — or read as `?` — and under --in that made "none has a hit in C" out of a record that might
// have been C's.
func TestRecordsAtCountsWhatItCannotReadBack(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second := peerTurn("p1"), peerTurn("p2")

	// The file changed since the search: the bytes at the offset are not the match.
	changed := write("changed.jsonl", first+"\n")
	changedRec := matchIn(changed, 1, 0, first)
	changedRec.matches[0].abs += 2
	// The line ripgrep matched is past the end of the file.
	short := write("short.jsonl", first+"\n")
	pastEnd := ripRecord{path: short, line: 3, matches: []rawMatch{{abs: 5000, text: "conduct section"}}}
	// The transcript went away.
	gone := ripRecord{path: filepath.Join(dir, "gone.jsonl"), line: 1, matches: []rawMatch{{abs: 10, text: "conduct section"}}}
	// The file grew AHEAD of the line since the search, so its absolute offset now lies before
	// the line's start: a negative Start.
	grown := write("grown.jsonl", first+"\n"+second+"\n")
	grownRec := matchIn(grown, 2, 0, second)
	// Truncated THROUGH its only match: the span runs past the torn line.
	cut := strings.Index(first, "conduct section") + 4
	through := write("through.jsonl", first[:cut])
	throughRec := matchIn(through, 1, 0, first)
	// Truncated AFTER its only match but before the line's end: span bytes intact, line
	// unparseable.
	after := write("after.jsonl", first[:strings.Index(first, "settled")])
	afterRec := matchIn(after, 1, 0, first)

	all := []ripRecord{changedRec, pastEnd, gone, grownRec, throughRec, afterRec}
	names := []string{"bytes differ", "line past the end", "file gone", "negative start", "truncated through the match", "truncated after the match"}
	paths := map[string]catalogue.TranscriptFile{}
	for i, r := range all {
		paths[r.path] = catalogue.TranscriptFile{Path: r.path, SessionID: "S" + names[i]}
		hits, stale := recordsAt(r.path, []ripRecord{r}, false)
		if stale != 1 {
			t.Errorf("%s: stale = %d, want 1", names[i], stale)
		}
		for _, h := range hits {
			if !h.Stale {
				t.Errorf("%s: a record not read back was returned as a current hit (%q)", names[i], h.Channel)
			}
		}
	}

	rows, matched, stale := decodeHits(all, paths, "")
	if stale != len(all) || matched != len(all) || len(rows) != 0 {
		t.Errorf("together: %d rows, %d matched, %d stale — want no row, %d matched, %d stale",
			len(rows), matched, stale, len(all), len(all))
	}

	// BOTH TRUNCATED CASES REFUSE through settle under --in: the silent zero criterion 4 names.
	// The after-the-match case is the one that fails if recordsAt drops DecodeHit's ok.
	for _, r := range []ripRecord{throughRec, afterRec} {
		rows, matched, stale := decodeHits([]ripRecord{r}, paths, catalogue.ChannelPeer)
		var out, errw bytes.Buffer
		err := settle(&out, &errw, rows, matched, stale, "conduct section", catalogue.ChannelPeer, false)
		if !errors.Is(err, errStaleZero) {
			t.Errorf("%s: settle returned %v with stdout %q, want errStaleZero", filepath.Base(r.path), err, out.String())
		}
	}
}

// parseRipgrep HAS NO LINE CAP: a bufio.Scanner with an 8 MB buffer dropped a longer match line
// and every line after it, with its error unchecked.
func TestParseRipgrepHasNoLineCap(t *testing.T) {
	long := strings.Repeat("x", 9<<20)
	raw := "a.jsonl\x001:0:first\n" + "b.jsonl\x002:40:" + long + "\n" + "c.jsonl\x003:70:th:ird\n"
	recs := parseRipgrep(raw)
	if len(recs) != 3 {
		t.Fatalf("%d records, want 3", len(recs))
	}
	if recs[1].path != "b.jsonl" || len(recs[1].matches[0].text) != len(long) {
		t.Errorf("the long match came back as %q with %d bytes", recs[1].path, len(recs[1].matches[0].text))
	}
	if c := recs[2]; c.path != "c.jsonl" || c.line != 3 || c.matches[0].abs != 70 || c.matches[0].text != "th:ird" {
		t.Errorf("the record after the long one read as %+v", c)
	}
}

// settle REFUSES A ZERO IT COULD NOT READ, filtered or not, and says nothing false beside it.
func TestSettleRefusesAZeroItCouldNotRead(t *testing.T) {
	run := func(rows []row, stale int, only catalogue.Channel) (string, string, error) {
		var out, errw bytes.Buffer
		err := settle(&out, &errw, rows, 2, stale, "conduct section", only, false)
		return out.String(), errw.String(), err
	}
	out, _, err := run(nil, 2, catalogue.ChannelPeer)
	if !errors.Is(err, errStaleZero) || strings.Contains(out, "none has a hit") {
		t.Errorf("--in peer, stale 2: err %v, stdout %q — want errStaleZero and no worded zero", err, out)
	}
	out, _, err = run(nil, 2, "")
	if !errors.Is(err, errStaleZero) || strings.Contains(out, "SESSION") {
		t.Errorf("unfiltered, stale 2: err %v, stdout %q — want errStaleZero and no table", err, out)
	}
	out, _, err = run(nil, 0, catalogue.ChannelPeer)
	if err != nil || !strings.Contains(out, `none has a hit in "peer"`) {
		t.Errorf("--in peer, stale 0: err %v, stdout %q — want the worded zero", err, out)
	}
	one := []row{{f: catalogue.TranscriptFile{Path: "p", SessionID: "S"}, hits: 1,
		best: catalogue.Hit{Channel: catalogue.ChannelUser, Snippet: "the conduct section"}}}
	out, errOut, err := run(one, 1, "")
	if err != nil || !strings.Contains(out, "the conduct section") ||
		!strings.Contains(errOut, "1 matching record(s) could not be read back as ripgrep matched them") {
		t.Errorf("rows and stale 1: err %v, stdout %q, stderr %q — want the rows and the stated count", err, out, errOut)
	}
}

// RIPGREP'S OFFSETS ARE THE FILE'S RAW BYTES only under --encoding none: by default it strips a
// UTF-8 byte-order mark and reports every offset after it three bytes short, so every record of
// such a file would read back stale. Run through real ripgrep with exactly search's flags.
func TestRipgrepOffsetsAreRawBytes(t *testing.T) {
	rg, err := exec.LookPath("rg")
	if err != nil {
		t.Skip("ripgrep is not installed, so `search` cannot be exercised here — a skipped assertion, not a passing one")
	}
	path := filepath.Join(t.TempDir(), "bom.jsonl")
	// Line 1 is the byte-order mark and an unrelated record (it never parses, and holds no match).
	body := "\xEF\xBB\xBF" + `{"type":"queue-operation","operation":"enqueue"}` + "\n" +
		turnLine("u1", "S", "/w", 0, origin("human"), []any{map[string]any{"type": "text", "text": "tidy the conduct section"}}) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(rg, ripgrepArgs("conduct section", false, []string{path})...).Output()
	if err != nil {
		t.Fatalf("ripgrep: %v", err)
	}
	recs := parseRipgrep(string(raw))
	if len(recs) != 1 {
		t.Fatalf("%d records from %q, want 1", len(recs), raw)
	}
	hits, stale := recordsAt(path, recs, false)
	if stale != 0 || len(hits) != 1 || hits[0].Channel != catalogue.ChannelUser {
		t.Errorf("stale %d, hits %+v — want the human's record read back as ripgrep matched it", stale, hits)
	}
}

// A TRANSCRIPT THE STORE NAMES AND THE DISK NO LONGER HOLDS IS COUNTED OUT, NOT SEARCHED. Handed to
// ripgrep it was exit 2, and every search on a box whose client had aged out one transcript read
// INCOMPLETE — a floor under hundreds of "No such file" lines, for a corpus that was not changing.
// The rows are the same as with the file present, the gone are stated once, the empty result
// counts only what was on disk, and a store whose every transcript is gone refuses.
func TestSearchCountsOutTranscriptsGoneFromDisk(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep is not installed, so `search` cannot be exercised here — a skipped assertion, not a passing one")
	}
	h := newHarness(t)
	transcripts := func() []string {
		var out []string
		if err := filepath.WalkDir(h.projects, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
				out = append(out, p)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := transcripts()

	// delta's transcript goes the way retention cleanup takes it; the store keeps its rows.
	if err := os.Remove(filepath.Join(h.projects, "-work-delta", deltaID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := h.run(t, "search", "mint.go")
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, errOut)
	}
	assertGolden(t, "search-hit", out)
	if !strings.Contains(errOut, "1 transcript(s) the store names are no longer on disk") ||
		!strings.Contains(errOut, "`/plugin-dir/telepathy sql` answers for them") ||
		strings.Contains(errOut, "INCOMPLETE") || strings.Contains(errOut, "No such file") {
		t.Errorf("one transcript gone: stderr %q — want it counted once and no INCOMPLETE", errOut)
	}

	// The worded empty result counts the transcripts that WERE searched, not the ones named.
	out, _, code = h.run(t, "search", "no-such-term-anywhere")
	want := fmt.Sprintf("searched %d transcripts", len(all)-1)
	if code != 0 || !strings.Contains(out, want) {
		t.Errorf("empty result with one gone: exit %d, stdout %q — want %q", code, out, want)
	}

	// Every named transcript gone is a refusal, never a search that found nothing.
	for _, p := range all {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	out, errOut, code = h.run(t, "search", "mint.go")
	if code == 0 || !strings.Contains(errOut, "nothing to search") || strings.Contains(out, "no transcript contains") {
		t.Errorf("every transcript gone: exit %d, stdout %q, stderr %q — want a refusal", code, out, errOut)
	}
}

// THE STORE SAYS WHEN THE FILE UNDER ITS ROWS IS GONE. The rows outlive the transcript on purpose
// — they are then the only record — and without this a session whose transcript is a path away
// and one whose rows are all there is read the same: to `sql`, and to `session`.
func TestTheStoreSaysATranscriptIsGone(t *testing.T) {
	h := newHarness(t)
	gone := func() string {
		t.Helper()
		out, errOut, code := h.run(t, "sql", "SELECT session_id, agent_id FROM v_transcript WHERE gone_at IS NOT NULL ORDER BY 1, 2")
		if code != 0 {
			t.Fatalf("sql exited %d: %s", code, errOut)
		}
		return out
	}
	if out := gone(); strings.Contains(out, deltaID) {
		t.Fatalf("with every transcript on disk, v_transcript marks one gone:\n%s", out)
	}
	before, _, _ := h.run(t, "session", deltaID)
	if strings.Contains(before, "gone from disk") {
		t.Fatalf("session reports a transcript gone while it is on disk:\n%s", before)
	}

	if err := os.Remove(filepath.Join(h.projects, "-work-delta", deltaID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	// The look is the backfill's (and the daily pass's): until one runs, nothing is recorded.
	out, errOut, code := h.run(t, "backfill")
	if code != 0 || !strings.Contains(out, "1 transcript(s) the store names are gone from disk") {
		t.Fatalf("backfill after a removal: exit %d, stdout %q, stderr %q — want the gone count", code, out, errOut)
	}
	if out := gone(); !strings.Contains(out, deltaID) || strings.Contains(out, alphaID) {
		t.Errorf("v_transcript after the look:\n%s\nwant delta's transcript and no other", out)
	}
	after, _, code := h.run(t, "session", deltaID)
	if code != 0 || !strings.Contains(after, "1 of 1 transcript file(s) are gone from disk") {
		t.Errorf("session for a transcript that is gone: exit %d\n%s\nwant the line that says so", code, after)
	}
	// Everything else the verb said is still said: the rows are the record that is left.
	if !strings.HasPrefix(after, strings.SplitAfter(before, "\n")[0]) || !strings.Contains(after, "words") {
		t.Errorf("session lost what it printed before the file went:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if out, _, _ := h.run(t, "session", alphaID); strings.Contains(out, "gone from disk") {
		t.Errorf("a session whose transcripts are on disk reports one gone:\n%s", out)
	}
}
