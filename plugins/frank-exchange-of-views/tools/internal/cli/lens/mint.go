package lens

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/blue"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/enumhelp"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportproj"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportvoice"
)

// mint: put a gap on the board.
//
// The id is TOOL-assigned, one run-global sequence (G<n>). Letting seats choose produced
// four different "R5-1"s in one round of run 3, and the collision class dies here
// rather than being policed downstream.
//
// A soft tell in the printed text ("this run", "epoch 3") is flagged and not refused because a
// subject can use those words too.
func newMint() *cobra.Command {
	var st Statement

	c := seat.Prose(seat.New("mint", mintResult{}, func(s seat.Context, cmd *cobra.Command) (seat.Result, error) {
		run, err := s.Run()
		if err != nil {
			return nil, err
		}
		// The argument is resolved BEFORE the retry check, as `edit` and `compute` resolve theirs: a
		// retry is the same act, judged on the same inputs, and the first call recorded them.
		text, err := seat.Reason(cmd)
		if err != nil {
			return nil, err
		}
		// The id is minted once the retry check has passed: a retry answers with the stored one.
		var gapID string
		p, err := st.Fill(run, cmd, text, seat.Str(cmd, flags.Key))
		if err != nil {
			return nil, err
		}

		// Crash-retry idempotency: --key (the stable local label) makes
		// a retried mint return the EXISTING id — when the retry states the gap the key names. It is
		// asked once the gap is built, so the retry is held to the same inputs the first call was.
		if prior, err := record.ExistingMintByKey(run, s.SeatID, seat.Str(cmd, flags.Key)); err != nil {
			return nil, err
		} else if prior != nil {
			// --new is recorded by the fix's verification at the write; the retry states it as given.
			retry := proto.Clone(p).(*recordpb.Mint)
			if fixNew := seat.Str(cmd, flags.New); fixNew != "" {
				retry.FixNew = proto.String(fixNew)
			}
			if err := seat.RepeatsKeyed(seat.Str(cmd, flags.Key), "gap", prior.GetGapId(), prior, retry, mintAsserted...); err != nil {
				return nil, err
			}
			return mintResult{GapID: prior.GetGapId(), Check: prior.GetAcceptanceCheck(), Idempotent: true}, nil
		}
		gapID = record.NewID("gap")
		p.GapId = proto.String(gapID)

		if err := WriteMint(s, p, seat.Str(cmd, flags.Quote), seat.Str(cmd, flags.New)); err != nil {
			return nil, err
		}
		// THE AMBIGUOUS TELLS ARE ADVICE, and they ride back on the confirmation. The write path has
		// already refused the unambiguous ones (record.refuseMintReportVoice), so what remains is the
		// set a pattern cannot tell from subject prose — "this run" or "the red team" may be exactly
		// right in a report about red teams. Same three fields the report prints, never the reason.
		var tells []string
		for _, text := range []string{p.GetProblem(), p.GetRequiredFix(), p.GetFixNew()} {
			for _, f := range reportvoice.Advised(text) {
				tells = append(tells, f.String())
			}
		}
		return mintResult{GapID: gapID, Check: seat.Str(cmd, flags.Check), VoiceTells: tells}, nil
	}))

	c.Flags().String(flags.Key, "", flags.DescKey+". A repeat under the handle that states the gap otherwise — its quote, class, problem, fix, check, grades, subject or --reason — is refused: a handle names one gap")
	st.Register(c)
	// THE GAP ID IS REQUIRED OF THE RECORD AND SUPPLIED BY THE VERB — declared here, at the code
	// that does the supplying, so the fact and what makes it true cannot drift apart. Without it
	// the contract gate reads "mint declares gap_id required and registers no --id" and is right
	// to: a requirement with no flag behind it is invisible to a seat unless something says the
	// tool meets it.
	seat.Supplies(c, "gap_id", "the tool mints it (record.NewID), at random — an id a seat chose would name a gap the record does not hold")
	seat.Supplies(c, "class_material", "stamped from the class's material default at the write path")
	return c
}

// gapFlags is the judgment a gap is minted with — its class, problem, fix, proposal, acceptance check
// and grades — as ONE registration and ONE fill: `mint`'s alone, since a reading records and mints
// nothing (record.readingMintedClasses: a gap of a class a reading defines is minted here, on the
// seat's standing reading of its subject).
type gapFlags struct {
	severity, likelihood, impact, cx flags.GradeValue
}

// register registers the ten gap flags on c.
func (g *gapFlags) register(c *cobra.Command) {
	enumhelp.Flag(c, flags.Class, record.MustEnum("mint", "class"), "the KIND of defect, from the values below; its material default is recorded with the gap. unclassified only when none fits, and then --reason names the nearest value and what it does not cover")
	flags.Text(c, flags.Problem, "what is wrong with the report, in the subject's voice — printed in the report's risk matrix. Your argument for the gap goes in --reason, which the report never prints")
	flags.Text(c, flags.Fix, "the required fix, as prose — what must become true. This is the substantive channel: research it, enumerate it, qualify it")
	flags.Text(c, flags.New, fmt.Sprintf("concrete proposal, TEXTUAL DEFECTS ONLY: the exact text %s should become. A replacement more than %d characters longer than the span, counting words and not the anchor tokens it keeps, is refused as AUTHORING — a substantive addition is blue's to write, and you say so in --fix. Passing it records fix_basis: verified, and it is refused where blue's accept would refuse it", "--quote", bluedoc.MaxProposalGrowth))
	flags.Text(c, flags.Check, "the acceptance check red will RUN at re-audit — the pre-agreed contract, not a description. It proves the fix at the gap's one sentence: a defect at several sentences is a gap at each site, each with its own check")
	enumhelp.Flag(c, flags.CheckKind, record.MustEnum("mint", "check_kind"), ("what would SETTLE that check"))
	c.Flags().Var(&g.severity, flags.Severity, flags.GradeUsage(record.AxisMeans(recordpb.GradeDimension_GRADE_DIMENSION_SEVERITY)))
	c.Flags().Var(&g.likelihood, flags.Likelihood, record.AxisMeans(recordpb.GradeDimension_GRADE_DIMENSION_LIKELIHOOD))
	c.Flags().Var(&g.impact, flags.Impact, record.AxisMeans(recordpb.GradeDimension_GRADE_DIMENSION_IMPACT))
	c.Flags().Var(&g.cx, flags.Complexity, record.AxisMeans(recordpb.GradeDimension_GRADE_DIMENSION_COMPLEXITY)+", on the same scale")
}

// fill is the Mint the gap flags state, with text as its argument and key as its --key ("" on a verb
// that takes none, PRESENT and empty as on a mint given none). Where the gap stands — its location or
// subject, its id, a verified --new — is the verb's to set.
func (g *gapFlags) fill(cmd *cobra.Command, text, key string) (*recordpb.Mint, error) {
	// RED'S ARGUMENT IS KEPT.
	//
	// MEASURED 2026-08-16 BY ASKING THE BENCH. Dispatched to a petition sitting about what
	// a required_fix may demand, it reported first among its missing things: "The raiser's closing
	// or reasoning — Why did red mint this gap? Do they believe blue DID run a search and
	// just didn't describe it? The gap's problem statement is clear, but red's intent for
	// the fix isn't visible to me." It was adjudicating red's intent with red's intent
	// unrecorded.
	//
	// `problem` says WHAT IS WRONG. This says why red thinks so, which is the half a seat
	// answers and a bench weighs.
	p := &recordpb.Mint{}
	if text != "" {
		p.MintReason = proto.String(text)
	}
	p.MintKey = proto.String(key)
	// THE CLASS IS A WORD OF THE CLOSED GapClass SET; the flag's parser refused any other, so
	// an empty word here is an absent flag, which the required-field walk names.
	if w := seat.Str(cmd, flags.Class); w != "" {
		gc, ok := record.GapClassOf(w)
		if !ok {
			return nil, feov.Errorf(feov.Validation, "%q is not a gap class — it says what KIND of defect this is", w)
		}
		p.Class = &gc
	}
	// ONE FLAG, ONE FIELD. --problem states what is wrong and is the only thing that does;
	// --reason is red's argument for the gap and is never read as the problem. The problem
	// used to fall back to --reason when --problem was absent, so the same flag meant the
	// problem on one mint and the argument on the next, and a seat could not tell from its own
	// call which field its text had landed in. An absent --problem is refused by the record's
	// required field, in the problem's own words.
	p.Problem = proto.String(seat.Str(cmd, flags.Problem))
	p.RequiredFix = proto.String(seat.Str(cmd, flags.Fix))
	// THE CONCRETE PROPOSAL, AND WHY fix_basis IS DERIVED (#267 stage 3).
	//
	// `required_fix` is prose ("acknowledge the shared definition"), which blue cannot
	// apply verbatim. Red MAY instead state the exact span and the exact replacement —
	// and stating one legally is impossible from memory of what the report probably
	// says, which is the forced re-read this whole axis exists for: all three of the
	// smoke's round-2 gaps were contradictions between blue's new text and text red
	// never re-read before prescribing.
	//
	// So `fix_basis` is COMPUTED from whether a validated pair is present. It is not a
	// flag. A seat asked to self-report "verified | proposed" reports the flattering
	// one, and the field becomes decoration — the same reason the gap id is
	// tool-assigned rather than claimed. The verb's guard (verifiedFix) sets it to
	// verified.
	//
	// THE PAIR IS CHECKED AGAINST THE REPORT THE MINT LANDS ON. Blue's edit can commit in
	// parallel, and a pair validated against the report before it is a "verified" fix of text
	// the report no longer holds.
	p.FixBasis = proto.String("proposed")
	p.AcceptanceCheck = proto.String(seat.Str(cmd, flags.Check))
	if w := seat.Str(cmd, flags.CheckKind); w != "" {
		ck, ok := record.CheckKindOf(w)
		if !ok {
			return nil, feov.Errorf(feov.Validation, "%q is not a check kind — it says WHAT WOULD SETTLE the acceptance check", w)
		}
		p.CheckKind = &ck
	}
	p.Severity = seat.GradeOrNil(&g.severity)
	p.Likelihood = seat.GradeOrNil(&g.likelihood)
	p.Impact = seat.GradeOrNil(&g.impact)
	p.ComplexityCost = seat.GradeOrNil(&g.cx)
	return p, nil
}

// mintResult reports the tool-assigned gap id; a retry returns the existing one.
type mintResult struct {
	GapID      string `json:"gap_id"`
	Idempotent bool   `json:"idempotent,omitempty"`
	// Check is the acceptance check AS RECORDED, echoed back because the seat cannot otherwise
	// see what landed.
	//
	// MEASURED: in research/2026-09-02_quadratic-formula (red-merge-r3) backticks in two --check
	// strings were substituted by the shell BEFORE mint ever saw them, so one gap's recorded check
	// held the command OUTPUTS instead of the commands and another lost its projection name. The
	// mint succeeded, printed only the new id, and echoed nothing — the corruption surfaced only
	// when someone read the board afterwards. The tool cannot prevent a shell from rewriting its
	// own argv; what it can do is show what it stored, which is the one thing that makes the
	// difference visible while the seat is still there to fix it: an amend at the seat's next
	// sitting restates the check, and this echo is what tells it one is owed.
	Check string `json:"acceptance_check,omitempty"`
	// VoiceTells is ADVICE on the problem, the fix and a --new replacement, and the gap is already on the board by the
	// time it renders. The fix for a tell that turns out to be real is the seat's amend of the gap;
	// nothing here asks the seat to undo the write.
	VoiceTells []string `json:"voice_tells,omitempty"`
}

func (r mintResult) Human() string {
	head := "minted " + r.GapID
	if r.Idempotent {
		head = seat.Repeated("gap " + r.GapID)
	}
	return head + mintEcho(r.Check, r.VoiceTells)
}

// mintEcho is what a minted gap's confirmation prints after its head, on `mint` and on a reading that
// mints in its own act alike: the acceptance check as recorded, and the advice on the gap's printed
// text.
func mintEcho(check string, tells []string) string {
	note := reportvoice.Note("the risk matrix, the first sentence of the problem and of the fix, while the gap is open; the body, a --new replacement blue accepts", tells)
	if check == "" {
		return note
	}
	return "\n  acceptance check RECORDED as: " + check +
		"\n  (read it back — a shell may have rewritten it before this tool saw it; your amend restates it at your next sitting)" + note
}

// mintPlacementRefusal is the placement refusal, worded for a gap: one whose quote repeats
// may name its section instead, and one about something not in the report names that.
func mintPlacementRefusal(err error) error {
	r := placementRefusal("gap", err)
	switch {
	case errors.Is(err, anchortext.ErrAmbiguous):
		return fmt.Errorf("%w; name its section with --about-kind section", r)
	case errors.Is(err, anchortext.ErrOnHeading):
		return r
	}
	return fmt.Errorf("%w\n\nFor a gap about something that is NOT in the report, do not borrow a nearby sentence: name it with --about-kind/--about", r)
}

// requireNotToolSection refuses a section gap about a section the tool composes from the record,
// other than the inquiry sections (§III.B0 "Sections"): no edit writes its text, so no gap about it is
// answerable as a section's; the refusal names the record rows it prints, where the defect is.
func requireNotToolSection(kind, ref string) error {
	if kind != recordpb.Word(recordpb.AboutKind_ABOUT_KIND_SECTION) {
		return nil
	}
	key := reportheading.HeadingKey(ref)
	for _, row := range report.Sections() {
		if row.Composer != report.Tool || reportheading.HeadingKey(row.Heading) != key || slices.ContainsFunc(reportheading.InquirySections, func(s reportheading.InquirySection) bool { return reportheading.HeadingKey(s.Heading) == key }) {
			continue
		}
		return feov.Errorf(feov.Validation, "--about %q with --about-kind section names a section the tool composes, from %s. No edit writes it, so a gap about it is a gap about those records: anchor it on the act or the sentence the defect is in. Nothing was recorded", ref, row.From)
	}
	return nil
}

// headingPlacedActs is a section gap's write (§III.B0 "Sections"): the mint, then the Anchor placing its
// token at the end of the one heading of blue's text its reference keys to — the one anchor a heading
// holds. The heading is found in the report as it stands, and asked again of the report the write lands
// on: a heading another seat's edit took or doubled in between refuses the mint rather than placing the
// token on whatever line now matches.
func headingPlacedActs(s seat.Context, p *recordpb.Mint, ref string, guards []record.Guard) ([]record.Act, error) {
	run, err := s.Run()
	if err != nil {
		return nil, err
	}
	report, _, err := record.ReportAtHead(run)
	if err != nil {
		return nil, err
	}
	loc, _, err := anchortext.HeadingLocation(report, ref)
	if err != nil {
		return nil, feov.Errorf(feov.Validation, "--about %q with --about-kind section: %v. Nothing was recorded", ref, err)
	}
	stands := record.Check(func(l *record.Landing) error {
		current, err := l.Report()
		if err != nil {
			return err
		}
		if got, _, err := anchortext.HeadingLocation(current, ref); err != nil || got != loc {
			return feov.Errorf(feov.Conflict, "the heading --about %q keys changed while this gap was minted (another seat's edit landed first), so its token has no one heading to stand on. Read the report again and mint about the section as it now stands. Nothing was recorded", ref)
		}
		return nil
	})
	return record.PlacedActs(p, p.GetGapId(), loc, append([]record.Guard{stands}, guards...)...), nil
}

// estopped is the estoppel guard's refusal: the prescription the mint's quote names, which blue
// applied verbatim. The verb words it and logs it once the write has rolled back.
type estopped struct{ record.Estoppel }

func (e estopped) Error() string { return "estoppel against " + e.Gap }

// gapPlace is where a gap's anchor stands, as `--new` is verified against it: at the end of a quote
// the report holds once (`mint --quote`, `verify --url`), or at the end of the sentence a citation's
// token sits in (`verify --anchor`, by that token's identity, so a sentence whose words the report
// holds twice is still one place). quote is the gap's location — the text blue's accept replaces —
// and subject is how a refusal names the call's subject, so a verb that took no --quote is never
// told about one.
type gapPlace struct {
	quote, of, subject string
}

// quotePlace is a gap placed at the end of --quote.
func quotePlace(quote string) gapPlace { return gapPlace{quote: quote, subject: "--quote"} }

// placed is report with gapID's anchor standing where at puts it.
func (at gapPlace) placed(report, gapID string) (string, error) {
	if at.of != "" {
		return anchortext.AttachToSentenceOf(report, gapID, at.of)
	}
	return anchortext.Attach(report, gapID, at.quote)
}

// verifiedFix marks p's fix verified where the gap's location and --new are a pair blue's accept
// applies to report with the gap's anchor placed — judged by the accept's own planner
// (blue.PlanAccept), so a fix verified here is one the accept applies, and one it would refuse is
// refused here. The anchor is placed as the act places it (gapPlace), and the refusal names the
// subject the call took.
func verifiedFix(p *recordpb.Mint, report, gapID string, at gapPlace, fixNew string) error {
	if err := bluedoc.RefuseAuthoring(at.quote, fixNew); err != nil {
		return err
	}
	placed, err := at.placed(report, gapID)
	if err != nil {
		return err
	}
	a, err := blue.PlanAccept(placed, gapID, at.quote, fixNew)
	if errors.Is(err, reportproj.ErrNoChange) {
		return fmt.Errorf("%w A prescription blue would apply to no effect cannot be verified: fix %s so its replacement changes the report, or state the fix as prose in --fix", err, fixWhat(at))
	} else if err != nil {
		// The accept's refusal of a dropped anchor is worded for blue, whose acts it names; red's is the
		// same fact, the anchor and its sentence.
		why := err.Error()
		// THE FORM THAT WORKS IS NAMED WITH THE ANCHOR IN IT. Told to write "the anchor" into --new
		// "as `show report` prints it", three lenses of the #1663 smoke read that the quote had to
		// carry it too, or gave up and wrote the fix as prose (ev130, ev172, ev205).
		carry := "write the anchor into --new after the text it marks, as `show report` prints it"
		var dropped *bluedoc.ErrAnchorDropped
		if errors.As(err, &dropped) {
			why = fmt.Sprintf("the span carries %s %s %s, and --new neither carries it nor keeps that sentence word for word", anchor.Kind(dropped.ID), anchor.Token(dropped.ID), dropped.On())
			carry = fmt.Sprintf("write %s into --new after the text it marks — %s stays as it is", anchor.Token(dropped.ID), at.subject)
		}
		return feov.Wrap(feov.Validation, err, "--new is not a fix blue's accept would apply to the report as it stands, with this gap's anchor at the end of %s: %s. "+
			"NOTHING IS RECORDED. A fix is verified only where the accept applies it, so what the accept would refuse is refused here. "+
			"The accept moves the gaps' anchors at the sentence's end to the end of --new; any other anchor in the span — a citation or a computation, which backs its sentence, or one inside the sentence — stays only where --new keeps its sentence word for word or holds the anchor itself. "+
			"Where such an anchor is what does not survive: keep the sentence it marks word for word in --new, and the tool puts the anchor back on it; "+
			"or %s; "+
			"or leave --new off and state the fix as prose in --fix", at.subject, why, carry)
	}
	// The accept refuses a rewrite that leaves an anchor of any kind on a sentence with no words
	// (blue.BaredAnchors), so the mint asks the same of the edit it planned, and words it for red.
	if bared := blue.BaredAnchors(placed, a.Planned); len(bared) > 0 {
		return feov.Errorf(feov.Validation, "%s", mintBaredRefusal(at, bared))
	}
	p.FixNew = proto.String(fixNew)
	p.FixBasis = proto.String("verified")
	return nil
}

// fixWhat is what a no-op prescription is told to fix: its quote, or, for a reading of a citation,
// its --new — the sentence is the tool's to read, not the seat's to change.
func fixWhat(at gapPlace) string {
	if at.of != "" {
		return "--new"
	}
	return "the quote"
}

// mintBaredRefusal is the refusal of a prescription whose --new would leave these anchor tokens on a
// sentence with no words. A prescription is a rewrite — the accept's replacement always carries the
// gap's token — and an edit takes an anchor out only by cutting its whole sentence, so it names the two ways a fix
// stands: words before every anchor, or the fix stated as prose. A reading's gap stands on the sentence
// the tool reads by its citation's token, which the seat cannot widen.
func mintBaredRefusal(at gapPlace, bared []string) string {
	what, it, its := "anchor "+bared[0], "it", "its"
	if len(bared) > 1 {
		what, it, its = "anchors "+strings.Join(bared, ", "), "them", "their"
	}
	return fmt.Sprintf(
		"--new would leave %s standing bare — no prose before %s in %s sentence — and an anchor marks a sentence, so blue's accept would refuse it: an edit takes an anchor out only by cutting its whole sentence, and a fix is a rewrite. NOTHING IS RECORDED. "+
			"Keep words before %s in --new, on %s; or leave --new off and state the fix as prose in --fix",
		what, it, its, it, at.subject)
}

// mintAsserted is what a gap states, and so what a retry under its key must state again: everything
// the seat says of the defect and where, and its argument for it.
var mintAsserted = []seat.Asserted{
	{Flag: flags.Quote, Field: "location"},
	{Flag: flags.Reason, Field: "mint_reason"},
	{Flag: flags.Class, Field: "class"},
	{Flag: flags.Problem, Field: "problem"},
	{Flag: flags.Fix, Field: "required_fix"},
	{Flag: flags.New, Field: "fix_new"},
	{Flag: flags.Check, Field: "acceptance_check"},
	{Flag: flags.CheckKind, Field: "check_kind"},
	{Flag: flags.Severity, Field: "severity"},
	{Flag: flags.Likelihood, Field: "likelihood"},
	{Flag: flags.Impact, Field: "impact"},
	{Flag: flags.Complexity, Field: "complexity_cost"},
	{Flag: flags.AboutKind, Field: "about_kind"},
	{Flag: flags.About, Field: "about_ref"},
}

// familyReader is the one read the estoppel guard makes of the record a mint lands on.
type familyReader interface {
	Family() (record.Family, error)
}

// requireNotEstopped refuses seat's mint whose location is text seat prescribed and blue applied
// verbatim — and refuses any mint whose record could not be read to ask: a gap opened because the
// estoppel question could not be asked is one the tool admitted on nothing. Every `--quote` mint meets
// it, a found source's claim_contradicts_source included (gblock, 2026-11-06, F4 (a)). Estoppel binds
// only the prescribing lens (#1695 X11).
func requireNotEstopped(l familyReader, seat, quote string) error {
	fam, err := l.Family()
	if err != nil {
		return unreadableRefusal("whether this location is text you prescribed", err)
	}
	if est, ok := record.EstoppelConflict(fam, seat, quote); ok {
		return estopped{est}
	}
	return nil
}

// placementRefusal is the refusal `mint` gives for a quote Attach will not place; noun is what the
// quote anchors. A section is named by --about-kind, so a quote on a heading is told to.
func placementRefusal(noun string, err error) error {
	switch {
	case errors.Is(err, anchortext.ErrMisQuote):
		return feov.Errorf(feov.Validation, "--quote was not found in report.md.\n\nIt is matched LITERALLY against the report, so it must be the quoted text ALONE. A section heading in front of it (\"Findings: …\", \"## Method — …\") is the common cause and makes it match nothing — measured, four times in one sitting with four different separators. Name the section in --reason instead.\n\nA quote may not cross a blank line: a %s anchors ONE passage", noun)
	case errors.Is(err, anchortext.ErrInFence):
		return feov.Errorf(feov.Validation, "the quote resolves inside a code fence — anchor a prose sentence, not code")
	case errors.Is(err, anchortext.ErrOnHeading):
		return fmt.Errorf("%w; for a %s about the whole section, name the section with --about-kind section", anchortext.Refusal(err), noun)
	}
	return anchortext.Refusal(err)
}

// WriteMint is the mint's write. before is what the same transaction writes ahead of the mint. Its
// effects ride with the mint: --new verified against the report the
// mint lands on (verifiedFix), the estoppel guard and its TOOL log, and the Places guard with the
// Anchor that places the gap's marker. quote is the sentence as the seat typed it; fixNew its --new.
func WriteMint(s seat.Context, p *recordpb.Mint, quote, fixNew string, before ...record.Act) error {
	gapID := p.GetGapId()
	var guards []record.Guard
	// THE CONCRETE PROPOSAL is verified against the report the mint lands on (gapFlags.fill says
	// why fix_basis is derived, not claimed).
	if fixNew != "" {
		guards = append(guards, record.Check(func(l *record.Landing) error {
			report, err := l.Report()
			if err != nil {
				return err
			}
			return verifiedFix(p, report, gapID, quotePlace(quote), fixNew)
		}))
	}
	// ESTOPPEL: RED IS BOUND BY THE FIX IT PRESCRIBED (#267 stage 4).
	//
	// A gap whose location is text red PRESCRIBED and blue applied VERBATIM is an
	// amendment to the gap that prescribed it, not a fresh gap. Measured: 3 of 3 of the
	// 2026-08-04 smoke's round-2 gaps were about text blue added in round 1 at red's own
	// instruction, and blue had no channel to say so.
	//
	// Red is not silenced — it argues the point on the ORIGINAL gap, where its own
	// prescription sits on the record beside the complaint. What it may not do is open a clean slate against its own
	// words.
	//
	// THE REJECTION IS LOGGED, AS AN ESTOPPEL, not merely refused. A guard that silently
	// blocks is invisible: this makes "how often does red relitigate its own
	// prescriptions" a per-run number on the record, which is the measurement of the
	// pathology the guard prevents. Same discipline as `blue cite`'s unreachable-source
	// rejection — the tool records the block, never the seat's memory of it.
	//
	// ASKED OF THE RECORD THE MINT LANDS ON: blue's `edit --accept` of a prescription commits in
	// parallel, and a mint checked against the record before it opens a fresh gap against red's
	// own words. The refusal is decided under the write lock; the log entry
	// that records it is written after, as its own act.
	//
	// A FOUND-SOURCE 32 IS A QUOTE MINT AND MEETS THE GUARD LIKE ANY GAP (gblock, 2026-11-06, F4
	// (a)): red argues it on the prescribing gap, as the refusal says. A reword of the applied
	// text by blue writes the row that ends the estoppel (record.writeTombstones).
	guards = append(guards, record.Check(func(l *record.Landing) error {
		return requireNotEstopped(l, s.SeatID, quote)
	}))

	placing := seat.PlacedActs(p, gapID, p.GetLocation(), mintPlacementRefusal, guards...)
	if ref, ok := record.HeadingSection(p); ok {
		acts, err := headingPlacedActs(s, p, ref, guards)
		if err != nil {
			return err
		}
		placing = acts
	}
	var est estopped
	switch _, err := record.AppendActs(s.Identity(), append(before, placing...)...); {
	case errors.As(err, &est):
		prior := est.Gap
		road := fmt.Sprintf("restate it on %s with your amend of it (`amend --id %s`), where your prescription sits beside the complaint", prior, prior)
		if run, err := s.Run(); err == nil {
			if open, err := record.GapOpenOf(run, prior); err == nil && !open {
				road = fmt.Sprintf("%s is closed, so no act of yours restates it: the text stands as you prescribed it", prior)
			}
		}
		msg := fmt.Sprintf("estoppel — this gap's location is text you prescribed and blue applied verbatim: your fix for %s. Your own applied prescription binds you, so it is not a fresh gap: %s. Another lens audits that text as it audits any of blue's. Applied text: %q",
			prior, road, est.Text)
		// The KIND is a field, not something a reader infers from the wording. The
		// prose above is aimed at a seat and must stay editable; the count an
		// operator reads must not move when it is edited (#283).
		// THE TYPE IS A VALUE NOW, not a key/word pair. `text` is the field the log
		// projection reads, and the old payload set the wrong key — every estoppel
		// block recorded an entry that rendered with EMPTY TEXT, so the block was
		// logged and its explanation was not. The schema removes the way to make that
		// mistake: one prose field, one typed assertion, one source.
		//
		// SOURCE IS TOOL, and that is the axis the old single enum conflated: this is
		// the tool refusing a mint, not a seat filing a report about its sitting, and
		// an operator filtering for seat reports must not have to know which VALUES
		// were tool values to exclude it.
		lt := recordpb.LogType_LOG_TYPE_ESTOPPEL
		src := recordpb.LogSource_LOG_SOURCE_TOOL
		fr := &recordpb.Log{
			Text:   proto.String(msg),
			Type:   &lt,
			Source: &src,
		}
		if _, ferr := record.Append(s.Identity(), fr); ferr != nil {
			return ferr
		}
		return record.ToolLogged(feov.Errorf(feov.Conflict, "%s", msg))
	case err != nil:
		return err
	}
	return nil
}

// Statement is a gap's statement as a verb takes it: its judgment (class, problem, fix, proposal,
// acceptance check, grades) and its subject — the one sentence it lives at (--quote), or what
// --about-kind/--about name. `mint` takes it.
type Statement struct{ g gapFlags }

// Register registers the statement's flags on c.
func (st *Statement) Register(c *cobra.Command) {
	st.g.register(c)
	flags.Text(c, flags.Quote, "the ONE sentence the defect lives at — "+flags.DescQuoteAlone+". The tool anchors the gap at its end, and the board shows that sentence with its section")
	seat.RequiredUnless(c, flags.Quote, "unless --about-kind/--about name the subject")
	enumhelp.Flag(c, flags.AboutKind, record.MustEnum("mint", "about_kind"),
		"anchor this gap to something that is NOT report text — a section for what is missing from it, an inquiry, the question this run was asked or one of its question parts, a computation whose sentence you judged unsound, or another lens's open gap whose printed wording or grades are the defect; use instead of --quote, together with --about")
	flags.Text(c, flags.About, "the `reference` --about-kind names: a section heading, an inquiry id, a question part id (none with --about-kind question, for a part of the question no question part covers), a computation's anchor, which is the bare id inside its `"+anchor.Token("K-…")+"` token in the report ("+flags.BareID("K-…")+") or that token whole, or another lens's open gap id. It is CHECKED against the record. Give it together with --about-kind: the two are one anchor, and either one alone is refused, save --about-kind question with no --about")
}

// Fill is the Mint the statement's flags state, with text as its argument and key as its --key, its
// subject resolved against run's record. Its id and a verified --new are the writer's.
func (st *Statement) Fill(run record.Run, cmd *cobra.Command, text, key string) (*recordpb.Mint, error) {
	p, err := st.g.fill(cmd, text, key)
	if err != nil {
		return nil, err
	}
	// THE LOCATION IS MATCHED AGAINST THE REPORT, and it was not.
	//
	// A quote is REFUSED on a mis-quote — the anchor cannot be spliced where the text is
	// not. Mint's took prose, on the reasoning that a gap's location is
	// "recorded for a reader". Measured (#359): three gaps were minted naming report
	// sections that do not exist, two of them `--existence verified`. A seat asserted it
	// had checked a defect at the leaf, at a place the tool never confirmed was there.
	//
	// A location a reader cannot find is not a location, and it is refused.
	//
	// AN OMISSION HAS A PLACE, AND IT IS NOT A BORROWED SENTENCE: an absence names the
	// section it is missing from, the inquiry whose question it argues against, or the
	// anchor whose check failed, and the record CHECKS the reference.
	loc := seat.Location(cmd)
	// ONE SUBJECT, and exactly one: a quote or an --about. A gap that claims both is claiming
	// two; a gap with neither is a problem nothing locates, which the record refuses
	// (record.requireMintSubject). Asked before the reference is checked, so the seat is told the
	// shape is wrong before it is told the reference is.
	if strings.TrimSpace(loc) != "" && (seat.Str(cmd, flags.AboutKind) != "" || seat.Str(cmd, flags.About) != "") {
		return nil, feov.Errorf(feov.Validation, "takes --quote OR --about, not both: a gap has one subject")
	}
	if err := requireNotToolSection(seat.Str(cmd, flags.AboutKind), seat.Str(cmd, flags.About)); err != nil {
		return nil, err
	}
	about, aboutRefP, aerr := record.ResolveAbout(run, record.MustEnum("mint", "about_kind"), seat.Str(cmd, flags.AboutKind), seat.Str(cmd, flags.About))
	if aerr != nil {
		return nil, aerr
	}
	// THE GAP'S ANCHOR IS PLACED as every kind's is: at the end of its quote, which must occur
	// once within one paragraph of the report the mint lands on (seat.AppendPlaced, below). A gap
	// is one sentence (R-4), and the board reads its location from where its anchor stands.
	p.Location = proto.String(loc)
	p.AboutKind = about
	p.AboutRef = aboutRefP
	return p, nil
}
