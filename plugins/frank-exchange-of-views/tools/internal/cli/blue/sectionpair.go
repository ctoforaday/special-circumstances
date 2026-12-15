package blue

import (
	"strconv"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/claimcount"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	reportlayout "github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
)

// planSection is PlanAccept's arm for a section gap — its token standing on heading h (§III.B0
// "Sections", T-B52): the pair planned as every pair is, then held to the section. Its span lies in the
// heading's line, which keeps a heading holding the token, or in the section's opening block; a heading
// the report's layout names (reportlayout.LayoutFixedHeading) is a row of the text's order, and a rename takes
// the section out of it, so there the opening block alone is the pair's place.
func planSection(report, gapID string, h anchortext.Heading, old, new string) (Accepted, error) {
	a, err := planTyped(report, old, new)
	if err != nil {
		return a, err
	}
	start, end, located := bluedoc.SpliceSpan(report, a.Old, a.Exact)
	if !located {
		return Accepted{}, feov.Errorf(feov.Conflict, "the pair planned over the report and its span no longer locates in it by replay's rule: %q", a.Old)
	}
	heading := strings.TrimSpace(claimcount.StripAnchors(report[h.Start:h.Stop]))
	fixed := reportlayout.LayoutFixedHeading(h.Text)
	bs, be, opens := h.OpeningBlock(report)
	switch {
	case start >= h.Start && end <= h.Stop && !fixed:
		if _, ok := anchortext.HeadingHolding(a.Planned, gapID); !ok {
			return Accepted{}, feov.Errorf(feov.Validation, "gap %s is about the section under %q and stands on that heading: a pair over the heading leaves a heading holding the gap's marker, and this one leaves none", gapID, heading)
		}
		return a, nil
	case opens && start >= bs && end <= be:
		return a, nil
	}
	where := "its heading, " + strconv.Quote(heading) + ", or the section's opening block"
	if fixed {
		where = "the section's opening block: its heading, " + strconv.Quote(heading) + ", is one the report's layout names, and a rename takes the section out of its place"
	}
	if !opens {
		where += " (this section opens with a subsection, so it has no opening block)"
	}
	return Accepted{}, feov.Errorf(feov.Validation, "gap %s is about the section under %q, and a pair on it quotes a span of %s; %q is not in it", gapID, heading, where, a.Old)
}
