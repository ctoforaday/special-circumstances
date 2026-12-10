package migrate

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migration"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// restatedSource is an archived source with each of its closings filed a second time straight after
// it, by the same seat on the same gap.
type restatedSource struct{ evs []OldEvent }

func (s restatedSource) Events() ([]OldEvent, error)   { return s.evs, nil }
func (s restatedSource) Files() []migration.SourceFile { return nil }
func (s restatedSource) Close() error                  { return nil }

// A PARTY'S SECOND CLOSING ON ONE DOCKETING IS LISTED, READ OFF THE REFUSAL (R13 finding C). No
// archive holds one (the "restated closings" row of wantDocketResidue, which
// TestAnArchivedDocketBecomesADocketing checks per run and in its census), so the eiffel run's source is
// replayed with each closing filed twice: every closing migrate writes has its second refused as a
// restatement (record.RestatedClosingRefusal) and listed in DocketResidue.RestatedClosings, and no
// other closing is listed — the seconds of closings migrate refuses for another reason among them.
func TestAnArchivedSecondClosingIsListedAsRestated(t *testing.T) {
	const name = "2026-11-11_eiffel-tower-height.tar.gz"
	evs, err := archivedSource(t, recordtest.ExtractArchive(t, name)).Events()
	if err != nil {
		t.Fatal(err)
	}
	next := int64(0)
	for _, e := range evs {
		next = max(next, e.ID)
	}
	var src restatedSource
	seconds := map[int64]bool{} // each second closing's id
	for _, e := range evs {
		src.evs = append(src.evs, e)
		if e.Word == "closing" {
			next++
			dup := e
			dup.ID, dup.Key = next, e.Key+":again"
			seconds[dup.ID] = true
			src.evs = append(src.evs, dup)
		}
	}
	dst := runtest.New(t, recordtest.TmpRun(t))
	res, err := Replay(src, Entries(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := record.MergedEvents(dst)
	if err != nil {
		t.Fatal(err)
	}
	written := 0
	for _, e := range m.Events {
		if e.GetType() == recordpb.EventType_EVENT_TYPE_CLOSING {
			written++
		}
	}
	t.Logf("%s: %d closings filed, %d written, %d seconds listed as restated", name, len(seconds), written, len(res.Dockets.RestatedClosings))
	if written == 0 || len(res.Dockets.RestatedClosings) != written {
		t.Errorf("%d closings written and %d seconds listed as restated (%v); want each written closing's second listed, and more than none",
			written, len(res.Dockets.RestatedClosings), res.Dockets.RestatedClosings)
	}
	for _, id := range res.Dockets.RestatedClosings {
		if !seconds[id] {
			t.Errorf("closing %d, filed once, is listed as restated", id)
		}
	}
}
