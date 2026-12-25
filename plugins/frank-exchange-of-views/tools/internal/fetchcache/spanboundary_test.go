package fetchcache

import (
	"errors"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

// m31Fermat is the extraction m31's blue cited (C-4d61e3f8): a display formula breaks the
// definition into three blocks, and the third starts lowercase.
const m31Fermat = "If one wants to test whether p is prime, then we can pick random integers a. This congruence is unlikely to hold.\n\n" +
	"Any a such that\n\n" +
	"a n − 1 ≡ 1 ( mod n ) {\\displaystyle a^{n-1}\\equiv 1{\\pmod {n}}}\n\n" +
	"when n is composite is known as a Fermat liar. In this case n is called Fermat pseudoprime to base a.\n"

// p247Findings is the extraction universe-p247's blue quoted (a paper's PDF text layer, at a page's
// foot): the footnote's number is set flush against the sentence's stop.
const p247Findings = "5.2 Policy Interventions\nRed teaming entails working with inherently controversial subject matter, and most organizations that red\n" +
	"team systems have strong counter-incentives to share their findings.13 This is a problem; if we cannot publicly\n" +
	"13Red team datasets include offensive content, and may potentially reveal embarrassing or sensitive details about an\n" +
	"institution’s AI system if released publicly.\n"

// EACH ROW IS A SPAN AND WHETHER THE BOUNDARY RULE ADMITS IT, found in its text by the rule's own
// locator so the start is the byte the span starts at.
func TestASpanStartsWhereTheSourceStartsASentenceOrAClause(t *testing.T) {
	for _, c := range []struct {
		name, text, span string
		admit            bool
	}{
		{"m31: after a formula, lowercase, drops the subject", m31Fermat, "when n is composite is known as a Fermat liar", false},
		{"m31: from the sentence's start", m31Fermat, "Any a such that", true},
		{"after a terminator", m31Fermat, "In this case n is called", true},
		{"after a terminator, mid-sentence", m31Fermat, "this case n is called", false},
		{"start of the text", m31Fermat, "If one wants", true},
		{"start of the text, lowercase", "it holds for every base.", "it holds", true},
		{"after a comma", m31Fermat, "then we can pick random integers a", true},
		{"mid-word", m31Fermat, "ermat liar", false},
		{"mid-clause", m31Fermat, "is known as a Fermat liar", false},
		{"after a semicolon", "Any divisor establishes n as composite; otherwise it is prime.", "otherwise it is prime", true},
		{"after a colon", "There are two cases: n is prime or composite.", "n is prime or composite", true},
		{"a comma inside a number is no clause mark", "The count is 3,215 primes below it.", "215 primes below it", false},
		{"after an em dash, closed", "Fermat’s test—the first one—holds.", "the first one", true},
		{"after an en dash, spaced", "Fermat’s test – the first one – holds.", "the first one", true},
		{"after a spaced keyboard hyphen", "Fermat's test - the first one - holds.", "the first one", true},
		{"after a doubled keyboard hyphen", "Fermat's test -- the first one -- holds.", "the first one", true},
		{"after a word hyphen", "It is a well-known test.", "known test", false},
		{"just inside a bracket", "A prime number (or a prime) is a natural number.", "or a prime", true},
		{"opening with the bracket", "A prime number (or a prime) is a natural number.", "(or a prime)", true},
		{"after a closing bracket", "Holds for a (mod n) when n is prime.", "when n is prime", false},
		{"just inside a curly quote", "It is called “the sieve” by all.", "the sieve", true},
		{"after a terminator and a closer", "He said “it holds.” It fails for 91.", "It fails for 91", true},
		{"after a terminator, an abbreviation's lowercase", "Use a base, e.g. two or three.", "two or three", false},
		{"after a blank line, uppercase", "Concept\n\nFermat's little theorem states it.", "Fermat's little theorem", true},
		{"after a single line break, lowercase", "it holds for every\nbase a coprime to n.", "base a coprime", false},
		{"after a markup tag, uppercase", "<feed><summary>We prove it.</summary></feed>", "We prove it", true},
		{"after a markup tag, lowercase", "<p>We prove <b>it</b> holds.</p>", "holds", false},
		{"after a greater-than sign", "It holds when a > b and fails else.", "b and fails", false},
		{"a digit after a terminator", "It is composite. 91 is 7 times 13.", "91 is 7 times 13", true},
		{"after a terminator and a reference mark", "It grows exponentially.[127] However, it is used.", "However", true},
		{"after an ellipsis, uppercase", "It holds for 10 bases… After that it fails.", "After that it fails", true},
		{"p247: after a terminator and a footnote number", p247Findings, "This is a problem", true},
		{"after a footnote number set over a quote's closer", "It may expire.”11 However, it is used.", "However", true},
		{"after a footnote number following a bracket", "We follow Brown et al. (2020).3\nWe examine it.", "We examine it", true},
		{"after a footnote number following a reference mark", "It lists GPT-4o[5], and o1[6].4 The order governs it.", "The order governs it", true},
		{"after a footnote number following a rule's paragraph", "It is under 10(b).5 Rules apply.", "Rules apply", false},
		{"after an exclamation mark and a footnote number", "This is the proof!1 It is short.", "It is short", true},
		{"after a section number", "5.2 Policy Interventions\nRed teaming entails it.", "Policy Interventions", false},
		{"after an appendix label", "See C.2 Principles for RL-CAI.", "Principles for RL-CAI", false},
		{"after a numbered paragraph", "GAGAS.\n3.31 Auditors should conclude.", "Auditors should conclude", false},
		{"after a figure's abbreviation and number", "It is shown in Fig.4 The curve rises.", "The curve rises", false},
		{"after a bracketed word that is no reference mark", "It is prime [as shown] and odd.", "and odd", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := fold(c.text, hyphenAsIs)
			i := strings.Index(f.s, fold(c.span, hyphenAsIs).s)
			if i < 0 {
				t.Fatalf("%q not in the text", c.span)
			}
			if got := spanStartsAtBoundary(c.text, f.at[i]); got != c.admit {
				t.Errorf("%q admitted %v, want %v", c.span, got, c.admit)
			}
		})
	}
}

// THROUGH THE VERB'S LOCATOR, the m31 fragment is refused with the sentence it sits in and the
// rule, and the same definition quoted from its sentence's start is placed.
func TestAMidClauseSpanIsRefusedWithTheSentenceItSitsIn(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	yes := true
	e, err := Store(run, Entry{FetchedAt: storedAt, URL: "https://ex/fermat-test", ContentType: "text/html", TextExtracted: &yes, Extractor: htmlExtractorID}, []byte("<html>"+m31Fermat+"</html>"))
	if err != nil {
		t.Fatal(err)
	}
	if e.TextSha, err = StoreText(run, e.Sha, []byte(m31Fermat)); err != nil {
		t.Fatal(err)
	}
	_, err = LocateSourceSpan(run, e, "when n is composite is known as a Fermat liar")
	sentence := "Any a such that a n − 1 ≡ 1 ( mod n ) {\\displaystyle a^{n-1}\\equiv 1{\\pmod {n}}} when n is composite is known as a Fermat liar."
	if !errors.Is(err, ErrSpanMidClause) || !strings.Contains(err.Error(), sentence) || !strings.Contains(err.Error(), SpanBoundary) {
		t.Errorf("the m31 fragment: %v\nwant ErrSpanMidClause showing %q and the rule", err, sentence)
	}
	whole := "Any a such that a n − 1 ≡ 1 ( mod n ) {\\displaystyle a^{n-1}\\equiv 1{\\pmod {n}}} when n is composite is known as a Fermat liar"
	if loc, err := LocateSourceSpan(run, e, whole); err != nil || !strings.HasPrefix(loc.Matched, "Any a such that\n\n") {
		t.Errorf("the definition from its sentence's start: %+v, %v", loc, err)
	}
}

// AN OCR PAGE IS HELD TO THE SAME RULE, and its first words start a span whatever their case: a
// sentence the page before began cannot be quoted across the page break.
func TestAnOCRPagesSpanStartsAtABoundary(t *testing.T) {
	run, e := ocrSource(t, map[int]string{
		1: "Spot Welding 3.7 is the method used, when the\nsheet is thin.",
		2: "it is used for thin sheet; otherwise arc welding applies.",
	})
	if _, err := LocateSourceSpan(run, e, "otherwise arc welding applies"); err != nil {
		t.Errorf("after a semicolon on page 2: %v", err)
	}
	if _, err := LocateSourceSpan(run, e, "is used for thin sheet"); !errors.Is(err, ErrSpanMidClause) {
		t.Errorf("mid-clause on page 2: %v, want ErrSpanMidClause", err)
	}
	if _, err := LocateSourceSpan(run, e, "it is used for thin sheet"); err != nil {
		t.Errorf("a page's opening words, lowercase: %v — the part of the sentence on this page is quotable", err)
	}
	if _, err := LocateSourceSpan(run, e, "when the sheet is thin"); err != nil {
		t.Errorf("after a comma, across a line break: %v", err)
	}
}

// ocrSource is a two-page scan whose reading holds pages' texts, keyed by page.
func ocrSource(t *testing.T, pages map[int]string) (record.Run, Entry) {
	t.Helper()
	withEngine(t, &fakeEngine{perCall: func(n int) (tessocr.PageResult, error) {
		return tessocr.PageResult{Text: pages[n]}, nil
	}})
	run := runtest.New(t, t.TempDir())
	sha := "scan-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("p1"), []byte("p2")}, tessocr.RenderDPI)
	if _, err := ReadRenderedPages(run, sha, rd); err != nil {
		t.Fatal(err)
	}
	return run, Entry{Sha: sha, ContentType: "application/pdf"}
}

// THE SENTENCE A REFUSAL SHOWS runs from the nearest sentence start before the span to the first
// sentence end after it, and a blank line ends one as a terminator does: a heading or a formula
// block is not run into the next paragraph.
func TestTheRefusalsSentenceEndsAtATerminatorOrABlankLine(t *testing.T) {
	for _, c := range []struct{ text, span, want string }{
		{m31Fermat, "is known as a Fermat liar", "Any a such that a n − 1 ≡ 1 ( mod n ) {\\displaystyle a^{n-1}\\equiv 1{\\pmod {n}}} when n is composite is known as a Fermat liar."},
		{"Concept\n\nwhen n is odd it holds\n\nNext block.", "n is odd", "Concept when n is odd it holds"},
		{"It is prime. It has no factor but\n1 and itself. Done.", "no factor", "It has no factor but 1 and itself."},
	} {
		i := strings.Index(c.text, c.span)
		if got := sentenceAround(c.text, i, i+len(c.span)); got != c.want {
			t.Errorf("sentence around %q = %q, want %q", c.span, got, c.want)
		}
	}
}

// m32PrimeElement is the definition m32's blue cited (C-a36dce3f, C-c6aacaea): one sentence whose
// condition runs on past a comma into a second clause and a restating parenthesis.
const m32PrimeElement = "An element p of a commutative ring R is said to be prime if it is not the zero element or a unit, " +
	"and for all a, b in R, whenever p divides ab, p divides a or p divides b (that is, p ∣ a b ⟹ p ∣ a ∨ p ∣ b).\n"

// gaoListItems is GAO-24-106786 at paragraph 8.113 as its cached text holds it (lines 7473-7477,
// trailing spaces included): a page header, then two lettered items, each a sentence.
const gaoListItems = "Page 214 GAO-24-106786 Government Auditing Standards\n" +
	"a. Evidence is sufficient and appropriate when it provides a \n" +
	"reasonable basis for supporting the findings or conclusions within \n" +
	"the context of the audit objectives.\n" +
	"b. Evidence is not sufficient or appropriate when (1) using the \n"

// EACH ROW IS A SPAN AND WHETHER THE BOUNDARY RULE ADMITS ITS END, found in its text by the rule's
// own locator so the end is the byte after the span's last.
func TestASpanEndsWhereTheSourceEndsASentenceOrAClause(t *testing.T) {
	for _, c := range []struct {
		name, text, span string
		admit            bool
	}{
		{"before a terminator", m31Fermat, "In this case n is called Fermat pseudoprime to base a", true},
		{"with its terminator", m31Fermat, "In this case n is called Fermat pseudoprime to base a.", true},
		{"m31: the whole definition, before its terminator", m31Fermat, "when n is composite is known as a Fermat liar", true},
		{"before a comma", m31Fermat, "If one wants to test whether p is prime", true},
		{"with its comma", m31Fermat, "If one wants to test whether p is prime,", true},
		{"m32 C-a36dce3f: just before the comma of “, and for all a, b in R” — a comma is a span end (owner ruling 2026-10-24)", m32PrimeElement,
			"An element p of a commutative ring R is said to be prime if it is not the zero element or a unit", true},
		{"before a semicolon", "Any divisor establishes n as composite; otherwise it is prime.", "Any divisor establishes n as composite", true},
		{"before a colon", "There are two cases: n is prime or composite.", "There are two cases", true},
		{"before an em dash, closed", "Fermat’s test—the first one—holds.", "Fermat’s test", true},
		{"with its em dash", "Fermat’s test—the first one—holds.", "Fermat’s test—", true},
		{"before an en dash, spaced", "Fermat’s test – the first one – holds.", "Fermat’s test", true},
		{"before a spaced keyboard hyphen", "Fermat's test - the first one - holds.", "Fermat's test", true},
		{"before a doubled keyboard hyphen", "Fermat's test -- the first one -- holds.", "Fermat's test", true},
		{"just inside a closing bracket", "A prime number (or a prime) is a natural number.", "or a prime", true},
		{"closing with the bracket", "A prime number (or a prime) is a natural number.", "A prime number (or a prime)", true},
		{"just inside a curly quote", "It is called “the sieve” by all.", "the sieve", true},
		{"with a terminator and a closer", "He said “it holds.” It fails for 91.", "He said “it holds.”", true},
		{"before a reference mark", "It grows exponentially.[127] However, it is used.", "It grows exponentially", true},
		{"before a blank line", "Concept\n\nFermat's little theorem states it.", "Concept", true},
		{"before a markup tag", "<p>We prove it</p><p>Next.</p>", "We prove it", true},
		{"at the text's end", "it holds for every base", "it holds for every base", true},
		{"before an ellipsis and a capital", "It holds for 10 bases… After that it fails.", "It holds for 10 bases", true},
		{"mid-clause", m31Fermat, "If one wants to test", false},
		{"mid-word", m31Fermat, "If one wan", false},
		{"m31 C-2165a593: before the object of its preposition", "This method divides n by each integer from 2 up to the square root of n. Any such integer proves it.",
			"This method divides n by each integer from 2 up to the square root of", false},
		{"m31 C-16d602ea: cut before a trailing formula — refused, whatever the formula adds",
			"The most basic method of checking the primality of a given integer ⁠ n {\\displaystyle n} ⁠ is called trial division.",
			"The most basic method of checking the primality of a given integer", false},
		{"m32 C-c6aacaea: before a spaced opening bracket (owner ruling 2026-10-24)", m32PrimeElement, "whenever p divides ab, p divides a or p divides b", true},
		{"before a spaced opening square bracket", "It holds for every base [see Note 2] and fails else.", "It holds for every base", true},
		{"before an unspaced opening bracket", "It reads f(x) for each x.", "It reads f", false},
		{"a comma inside a number is no clause mark", "The count is 3,215 primes.", "The count is 3", false},
		{"a decimal point is no terminator", "Spot Welding 3.7 is used.", "Spot Welding 3", false},
		{"before a word hyphen", "It is a well-known test.", "It is a well", false},
		{"before an apostrophe", "Fermat's test holds.", "Fermat", false},
		{"before an abbreviation's lowercase", "Use a base, e.g. two or three.", "Use a base, e.g", false},
		{"with an abbreviation's terminator", "Use a base, e.g. two or three.", "Use a base, e.g.", false},
		{"before a single line break, lowercase", "it holds for every\nbase a coprime to n.", "it holds for every", false},
		{"p12b: a lettered item to its terminator, before the next item's label", gaoListItems,
			"Evidence is sufficient and appropriate when it provides a reasonable basis for supporting the findings or conclusions within the context of the audit objectives.", true},
		{"p12b: a lettered item before its terminator", gaoListItems,
			"Evidence is sufficient and appropriate when it provides a reasonable basis for supporting the findings or conclusions within the context of the audit objectives", true},
		{"a lettered label closed by a bracket", "It holds for 7.\nb) It fails for 91.", "It holds for 7.", true},
		{"a label-shaped word on the same line is no label", "It holds for 7. b. It fails for 91.", "It holds for 7.", false},
		{"a label-shaped line after no terminator is a wrap", "It is the case of Roe\nv. Wade that settles it.", "It is the case of Roe", false},
		{"before a greater-than sign", "It holds when a > b and fails else.", "It holds when a", false},
		{"p247: before the stop a footnote number follows", p247Findings, "and most organizations that red team systems have strong counter-incentives to share their findings", true},
		{"p247: with the stop a footnote number follows", p247Findings, "and most organizations that red team systems have strong counter-incentives to share their findings.", true},
		{"p247: with the footnote number", p247Findings, "and most organizations that red team systems have strong counter-incentives to share their findings.13", true},
		{"inside the footnote number", p247Findings, "and most organizations that red team systems have strong counter-incentives to share their findings.1", false},
		{"p247 GAO: a footnote number at a line's end", "It affects the \nsignificance of such threats.19\nApplication Guidance: Prep", "It affects the significance of such threats", true},
		{"a footnote number at the text's end", "It holds for every base.7", "It holds for every base", true},
		{"a footnote number before a lettered item", "There is an equivalent \nterm.5\na. Attestation engagements", "There is an equivalent term", true},
		{"a footnote number after a quote's closer", "It says when it “may expire.”11 However, it is used.", "It says when it “may expire.”", true},
		{"a footnote number after a bracket", "We follow Brown (2020).3\nWe examine it.", "We follow Brown (2020)", true},
		{"a footnote number before a lowercase word is no sentence end", "It is a term.5 and it holds.", "It is a term", false},
		{"a decimal before a capital", "It grew 5.2 Policy points.", "It grew 5", false},
		{"a paragraph number", "As 3.31 Auditors should conclude.", "As 3", false},
		{"an amount before a capital", "It cost $4.13 Billion in all.", "It cost $4", false},
		{"an amount", "It cost $4.13 billion in all.", "It cost $4", false},
		{"a decimal at the text's end", "It grew by 5.2", "It grew by 5", false},
		{"a year is no footnote number", "It follows the code.2018 Edition text.", "It follows the code", false},
		{"a section of a year", "It is in 2019.4 The next holds.", "It is in 2019", false},
		{"a number with a leading zero", "It is version.05 Beta.", "It is version", false},
		{"p247: an appendix label", "It is in C.2 Principles for RL-CAI.", "It is in C", false},
		{"p247: a table's row label", "It lists RL.35 If you could.", "It lists RL", false},
		{"p247 GAO: a note on an acronym reads as an identifier's number", "It follows GAGAS.43 For audits it holds.", "It follows GAGAS", false},
		{"an identifier", "It is NIST.100 The next holds.", "It is NIST", false},
		{"a roman section", "It is in Section III.3 Of Hungerford.", "It is in Section III", false},
		{"a figure's abbreviation", "It is shown in Fig.4 The curve rises.", "It is shown in Fig", false},
		{"a number's abbreviation", "He flew the No.6 Airship.", "He flew the No", false},
		{"a factorial", "It divides n!2 The next holds.", "It divides n", false},
		{"a table of contents' leader", "Fundamentals of the Standards.....5\nGlossary", "Fundamentals of the Standards", false},
		{"a dotted name", "It is at example.com.3 The next holds.", "It is at example.com", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := fold(c.text, hyphenAsIs)
			want := fold(c.span, hyphenAsIs).s
			i := strings.Index(f.s, want)
			if i < 0 {
				t.Fatalf("%q not in the text", c.span)
			}
			if got := spanEndsAtBoundary(c.text, f.end[i+len(want)-1]); got != c.admit {
				t.Errorf("%q admitted %v, want %v", c.span, got, c.admit)
			}
		})
	}
}

// THROUGH THE VERB'S LOCATOR, a span cut before its clause ends is refused with the sentence it
// sits in, the side it is cut on and the rule, and the same span quoted to the sentence's end is
// placed. The tool does not widen the first into the second.
func TestASpanCutBeforeItsClauseEndsIsRefusedWithTheSentence(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	yes := true
	text := "Trial division\n\nThis method divides n by each integer from 2 up to the square root of n. Any such integer proves it.\n"
	e, err := Store(run, Entry{FetchedAt: storedAt, URL: "https://ex/trial", ContentType: "text/html", TextExtracted: &yes, Extractor: htmlExtractorID}, []byte("<html>"+text+"</html>"))
	if err != nil {
		t.Fatal(err)
	}
	if e.TextSha, err = StoreText(run, e.Sha, []byte(text)); err != nil {
		t.Fatal(err)
	}
	_, err = LocateSourceSpan(run, e, "This method divides n by each integer from 2 up to the square root of")
	sentence := "This method divides n by each integer from 2 up to the square root of n."
	for _, want := range []string{"ends inside one", sentence, SpanBoundary} {
		if !errors.Is(err, ErrSpanMidClause) || !strings.Contains(err.Error(), want) {
			t.Errorf("the cut span: %v\nwant ErrSpanMidClause saying %q", err, want)
		}
	}
	if loc, err := LocateSourceSpan(run, e, "This method divides n by each integer from 2 up to the square root of n"); err != nil || loc.Matched != "This method divides n by each integer from 2 up to the square root of n" {
		t.Errorf("the span to its sentence's end: %+v, %v", loc, err)
	}
	if _, err := LocateSourceSpan(run, e, "by each integer from 2 up to the square root of"); !errors.Is(err, ErrSpanMidClause) || !strings.Contains(err.Error(), "starts and ends inside one") {
		t.Errorf("cut on both sides: %v", err)
	}
}

// THROUGH THE VERB'S LOCATOR, the spans universe-p247's blue quoted from a sentence with a footnote
// number are placed as the source holds them, and the refusal of one that starts mid-line shows the
// sentence without running it into the next.
func TestASpanOfASentenceWithAFootnoteNumberIsPlaced(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	yes := true
	e, err := Store(run, Entry{FetchedAt: storedAt, URL: "https://ex/red-team", ContentType: "text/html", TextExtracted: &yes, Extractor: htmlExtractorID}, []byte("<html>"+p247Findings+"</html>"))
	if err != nil {
		t.Fatal(err)
	}
	if e.TextSha, err = StoreText(run, e.Sha, []byte(p247Findings)); err != nil {
		t.Fatal(err)
	}
	const clause = "and most organizations that red team systems have strong counter-incentives to share their findings"
	for _, span := range []string{clause, clause + ".", clause + ".13", "This is a problem"} {
		if loc, err := LocateSourceSpan(run, e, span); err != nil || strings.ReplaceAll(loc.Matched, "\n", " ") != span {
			t.Errorf("%q: %+v, %v", span, loc, err)
		}
	}
	_, err = LocateSourceSpan(run, e, "strong counter-incentives to share their findings.")
	if !errors.Is(err, ErrSpanMidClause) || !strings.Contains(err.Error(), "to share their findings.13»") {
		t.Errorf("a span that starts mid-clause = %v; want it refused showing the sentence up to its footnote number", err)
	}
}

// AN OCR PAGE'S END IS A SPAN'S END whatever stands there: a sentence the next page finishes
// cannot be quoted across the page break, so the part of it on this page is quotable.
func TestAnOCRPagesSpanEndsAtABoundary(t *testing.T) {
	run, e := ocrSource(t, map[int]string{
		1: "The method used is spot welding when the",
		2: "sheet is thin; arc welding applies otherwise.",
	})
	if _, err := LocateSourceSpan(run, e, "The method used is spot welding when the"); err != nil {
		t.Errorf("to the page's end: %v — the part of the sentence on this page is quotable", err)
	}
	if _, err := LocateSourceSpan(run, e, "The method used is spot welding"); !errors.Is(err, ErrSpanMidClause) {
		t.Errorf("mid-clause on page 1: %v, want ErrSpanMidClause", err)
	}
	if _, err := LocateSourceSpan(run, e, "sheet is thin"); err != nil {
		t.Errorf("before a semicolon on page 2: %v", err)
	}
}

// THE EXAMPLE THE RULE'S TEXT SHOWS IS WHAT THE TOOL DOES: each span it calls accepted passes
// both boundaries, and each it calls refused fails at the side it names.
func TestSpanBoundarysExampleIsWhatTheToolDoes(t *testing.T) {
	for _, c := range []struct {
		span     string
		from, to bool
	}{
		{spanExampleWhole, true, true},
		{spanExampleClause, true, true},
		{spanExampleCutStart, false, true},
		{spanExampleCutEnd, true, false},
	} {
		i := strings.Index(spanExample, c.span)
		if i < 0 || !strings.Contains(SpanBoundary, "«"+c.span+"»") {
			t.Fatalf("%q is not in the example or not shown in SpanBoundary", c.span)
		}
		from, to := spanStartsAtBoundary(spanExample, i), spanEndsAtBoundary(spanExample, i+len(c.span))
		if from != c.from || to != c.to {
			t.Errorf("%q: starts at a boundary %v, ends at one %v; SpanBoundary says %v, %v", c.span, from, to, c.from, c.to)
		}
	}
}
