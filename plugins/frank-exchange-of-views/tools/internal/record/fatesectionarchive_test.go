package record

import (
	"maps"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// WHICH ARCHIVED FATES CHANGE WHAT A SECTION'S GAP IS ABOUT, by the fold the plan reads. A gap about a
// composed section is its raiser's to re-audit after a fate that section prints, before or after it, so
// the section a fate prints under decides whose turn has come. These two archives hold every blue fate
// recorded behind a gap about an inquiry section, and each count is the fates fateActsOf reads as acts
// on that gap: none on the Eiffel run's gap about Alternatives considered, whose own fates were
// unfinished or abandoned research, which prints as future research.
func TestArchivedFatesActOnTheGapAboutTheSectionThatPrintsThem(t *testing.T) {
	for archive, want := range map[string]map[string]int{
		"2026-11-04_eiffel-tower-height.tar.gz": {"G-70de203c Alternatives considered": 0, "G-8cabb626 Future research directions": 28},
		m38Archive:                              {"G-ca807516 Research areas": 8},
	} {
		t.Run(archive, func(t *testing.T) {
			evs := archivedEvents(t, archive)
			fates := fateActsOf(evs)
			got := map[string]int{}
			for _, e := range evs {
				m := e.GetMint()
				if m.GetAboutKind() != recordpb.AboutKind_ABOUT_KIND_SECTION {
					continue
				}
				if _, ok := want[m.GetGapId()+" "+m.GetAboutRef()]; !ok {
					continue
				}
				got[m.GetGapId()+" "+m.GetAboutRef()] = 0
				for _, on := range fates {
					for _, g := range on {
						if g == m.GetGapId() {
							got[g+" "+m.GetAboutRef()]++
						}
					}
				}
			}
			if !maps.Equal(got, want) {
				t.Errorf("the fates that act on each section's gap are %v, want %v", got, want)
			}
		})
	}
}
