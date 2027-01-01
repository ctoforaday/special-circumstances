package migrate_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migrate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
)

// EVERY ARCHIVED FATE PRINTS WHERE ITS WORD SAYS, AND EVERY ARCHIVED ANSWER STILL FITS THE SECTION IT
// PRINTS IN. A fate names a gap about an inquiry section only where that section prints the inquiry
// before or after it (record.requireInquiryAnswers), and migrate writes each archived fate through that
// check, so which section a fate prints under decides what an archive can hold. Read here off the
// migrated record and the report laid out from it, over every archive:
//
//   - no event is refused;
//   - a fate that answers a gap about an inquiry section moves its inquiry into, out of or within it;
//   - the latest fate of each inquiry puts one row in the section this table names, and no other.
//
// The table is the test's own, so a fate that changes sections is seen here as well as in the report's
// tests. The totals are counted off the archives and pinned, so an archive that stops being read, or a
// record that stops holding inquiries, is no pass. Which fates act on the gap about a section is the
// fold's to say (record's TestArchivedFatesActOnTheGapAboutTheSectionThatPrintsThem).
func TestEveryArchivedFatePrintsUnderItsSection(t *testing.T) {
	sectionOf := map[string]string{
		"confirmed": "Research areas", "refuted": "Research areas",
		"proposed": "Future research directions", "underway": "Future research directions",
		"deferred": "Future research directions", "abandoned": "Future research directions",
		"declined": "Alternatives considered",
	}
	latest := map[string]int{}  // a fate -> the inquiries of every archive that end on it
	answers := map[string]int{} // an archive -> its fates that answer a gap
	for _, name := range migrate.ArchivedRuns(t) {
		res, run := migrateArchive(t, name)
		if len(res.Refusals) != 0 {
			t.Errorf("%s: %d event(s) refused migrating; the first: %+v", name, len(res.Refusals), res.Refusals[0])
			continue
		}
		merged, err := record.MergedEvents(run)
		if err != nil {
			t.Fatal(err)
		}
		status := map[string]string{}
		about := map[string]string{} // a gap about an inquiry section -> that section
		for _, e := range merged.Events {
			if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_SECTION {
				for _, h := range sectionOf {
					if reportheading.HeadingKey(m.GetAboutRef()) == reportheading.HeadingKey(h) {
						about[m.GetGapId()] = h
					}
				}
			}
			q, ok := recordpb.BodyAs[*recordpb.Inquiry](e)
			if !ok {
				continue
			}
			was, now := status[q.GetInquiryId()], recordpb.Word(q.GetStatus())
			status[q.GetInquiryId()] = now
			if q.GetAnswers() != "" {
				answers[name]++
			}
			prints := []string{sectionOf[now]}
			if was != "" {
				prints = append(prints, sectionOf[was])
			}
			if h := about[q.GetAnswers()]; h != "" {
				// None does today: the archives hold gaps about these sections and no fate names one. The
				// rule itself is held on live records (cli's TestAFateAnswersAGapAboutTheSectionItsWordPrintsUnder).
				if !slices.Contains(prints, h) {
					t.Errorf("%s: the fate %s -> %s of %s answers %s, about %q, which prints it neither before nor after", name, was, now, q.GetInquiryId(), q.GetAnswers(), h)
				}
			}
		}
		want := map[string]int{}
		for _, s := range status {
			latest[s]++
			want[sectionOf[s]]++
		}
		layout, err := report.Layout(run)
		if err != nil {
			t.Fatalf("%s: the migrated record's report does not lay out: %v", name, err)
		}
		for _, s := range layout.Sections {
			if !slices.Contains(slices.Collect(maps.Values(sectionOf)), s.Heading) {
				continue
			}
			if got := strings.Count("\n"+s.Text, "\n- **Question:** "); got != want[s.Heading] {
				t.Errorf("%s: %s prints %d inquirie(s), want %d:\n%s", name, s.Heading, got, want[s.Heading], s.Text)
			}
		}
	}
	if want := map[string]int{"confirmed": 113, "refuted": 40, "underway": 145, "deferred": 61, "abandoned": 35, "declined": 47}; !maps.Equal(latest, want) {
		t.Errorf("the archived inquiries end on %v, want %v", latest, want)
	}
	if want := map[string]int{"2026-12-09_great-wall-leo-visibility.tar.gz": 29, "2026-12-17_great-wall-leo.tar.gz": 34, "2026-12-26_report-doclang-tree.tar.gz": 6, "2026-12-30_auditing-constitutions.tar.gz": 20}; !maps.Equal(answers, want) {
		t.Errorf("the archived fates that answer a gap are %v, want %v", answers, want)
	}
}
