package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/fetchcache"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

// A minimal PDF with one image-only page — structurally what a 1998 Acrobat PDFWriter scan
// is, and the document class this whole verb exists for. Built rather than pasted so the
// absence of a text layer is legible in the source.
func scanPDF(t *testing.T) []byte {
	t.Helper()
	const hexPixels = "000000FFFFFF000000FFFFFF>"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 72 90] /Contents 4 0 R " +
			"/Resources << /XObject << /Im1 5 0 R >> >> >>",
		"<< /Length 29 >>\nstream\nq 72 0 0 90 0 0 cm /Im1 Do Q\nendstream",
		"<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB " +
			"/BitsPerComponent 8 /Filter /ASCIIHexDecode /Length 25 >>\nstream\n" + hexPixels + "\nendstream",
	}
	var out strings.Builder
	out.WriteString("%PDF-1.4\n")
	offs := make([]int, 0, len(objs))
	for i, o := range objs {
		offs = append(offs, out.Len())
		out.WriteString(strings.Join([]string{itoa(i + 1), " 0 obj\n", o, "\nendobj\n"}, ""))
	}
	xref := out.Len()
	out.WriteString("xref\n0 " + itoa(len(objs)+1) + "\n0000000000 65535 f \n")
	for _, off := range offs {
		out.WriteString(pad10(off) + " 00000 n \n")
	}
	out.WriteString("trailer\n<< /Size " + itoa(len(objs)+1) + " /Root 1 0 R >>\nstartxref\n" + itoa(xref) + "\n%%EOF\n")
	return []byte(out.String())
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func pad10(n int) string {
	s := itoa(n)
	for len(s) < 10 {
		s = "0" + s
	}
	return s
}

// cacheScan stores a scan in a fresh run's cache and returns the run dir and its sha.
func cacheScan(t *testing.T, textExtracted *bool, contentType string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	run := runtest.New(t, dir)
	e, err := fetchcache.Store(run, fetchcache.Entry{
		FetchedAt:     storedAt,
		URL:           "https://ex/scan.pdf",
		ContentType:   contentType,
		TextExtracted: textExtracted,
	}, scanPDF(t))
	if err != nil {
		t.Fatal(err)
	}
	return dir, e.Sha
}

func TestOCRPagesRendersAScanAndNamesTheImages(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")

	out, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "72", "--run", dir)
	if err != nil {
		t.Fatalf("ocr pages: %v\n%s", err, out)
	}
	for _, want := range []string{"pages: 1", "dpi: 72", "pages_dir:", "first_page:", "renderer:"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
	// NEVER AN IMAGE, NEVER THE DOCUMENT. The summary names files; a seat opens what it needs.
	if strings.Contains(out, "%PDF") || strings.Contains(out, "\x89PNG") {
		t.Error("the summary carried document or image bytes")
	}
}

// THE GUARD THIS VERB IS MOST LIKELY TO NEED. A document whose text was already extracted
// must not be re-read from pixels: OCR re-derives, less accurately, a file that is
// already on disk.
func TestOCRPagesRefusesADocumentThatAlreadyHasText(t *testing.T) {
	yes := true
	dir, sha := cacheScan(t, &yes, "application/pdf")

	out, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err == nil {
		t.Fatalf("a document with an extracted text layer was rendered anyway:\n%s", out)
	}
	msg := err.Error()
	// The refusal must name the remedy and the file, or a seat cannot act on it.
	for _, want := range []string{"already has an extracted text layer", "--force", ".txt"} {
		if !strings.Contains(msg, want) {
			t.Errorf("refusal = %q, want it to mention %q", msg, want)
		}
	}

	// --force is the escape for the real case: a text layer that is present but wrong.
	if out, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "72", "--force", "--run", dir); err != nil {
		t.Errorf("--force did not lift the refusal: %v\n%s", err, out)
	}
}

// A CONTENT TYPE THAT DOES NOT RASTERISE IS NAMED, not silently skipped. An HTML page has no
// pages, and "nothing rendered" would read like a document with zero of them.
func TestOCRPagesRefusesANonPDF(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "text/html")
	_, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err == nil {
		t.Fatal("text/html was accepted for rasterisation")
	}
	if !strings.Contains(err.Error(), "text/html") || !strings.Contains(err.Error(), "application/pdf") {
		t.Errorf("refusal = %q, want it to name both what it got and what it needs", err)
	}
}

// AN UNKNOWN SHA NAMES THE CACHE. A seat reaches this by mistyping a hash out of a fetch
// summary, and a bare "not found" leaves it guessing whether the document, the run or the
// hash is wrong.
func TestOCRPagesRefusesAShaTheCacheDoesNotHold(t *testing.T) {
	dir := t.TempDir()
	_, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", "deadbeef", "--run", dir)
	if err == nil {
		t.Fatal("an uncached sha was accepted")
	}
	for _, want := range []string{"deadbeef", "fetch"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal = %q, want it to mention %q", err, want)
		}
	}
}

// A SECOND RUN AT THE SAME RESOLUTION REUSES THE RENDER and says so — re-rasterising 80 pages
// because a seat ran the verb twice is waste it should be able to see it avoided.
func TestOCRPagesReusesAnExistingRenderAtTheSameResolution(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")

	if out, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "72", "--run", dir); err != nil {
		t.Fatalf("first render: %v\n%s", err, out)
	}
	out, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "72", "--run", dir)
	if err != nil {
		t.Fatalf("second render: %v\n%s", err, out)
	}
	if !strings.Contains(out, "reused: true") {
		t.Errorf("a repeat render at the same dpi did not report reuse:\n%s", out)
	}
	// A DIFFERENT resolution is a different rendering and must not be served from the old one.
	out, err = run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "150", "--run", dir)
	if err != nil {
		t.Fatalf("re-render at a new dpi: %v\n%s", err, out)
	}
	if !strings.Contains(out, "reused: false") || !strings.Contains(out, "dpi: 150") {
		t.Errorf("a render at a new dpi was served from the old one:\n%s", out)
	}
}

// stubCLIEngine answers without the helper. Every `ocr read` test uses one — what is
// under test here is the verb's plumbing, and the real engine's behaviour belongs to
// internal/tessocr's own suite.
type stubCLIEngine struct {
	perCall func(n int) (string, error)
	n       int
}

func (s *stubCLIEngine) Identity() string { return "fake@test" }
func (s *stubCLIEngine) AtOnce() int      { return 1 }
func (s *stubCLIEngine) Close()           {}

func (s *stubCLIEngine) ReadPage(_ []byte, _ int) (tessocr.PageResult, error) {
	s.n++
	t, err := s.perCall(s.n)
	return tessocr.PageResult{Text: t}, err
}

func withCLIEngine(t *testing.T, fn func(n int) (string, error)) {
	t.Helper()
	prev := fetchcache.DefaultPageEngine
	fetchcache.DefaultPageEngine = &stubCLIEngine{perCall: fn}
	t.Cleanup(func() { fetchcache.DefaultPageEngine = prev })
}

// READING REQUIRES RENDERED PAGES, and says which verb makes them. A seat that reaches this
// has the sha but not the images, and "no render record" alone leaves it guessing.
func TestOCRReadRefusesWhenNothingIsRendered(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")
	_, err := run(t, "ocr", "read", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err == nil {
		t.Fatal("read ran against a document with no rendered pages")
	}
	if !strings.Contains(err.Error(), "ocr pages") {
		t.Errorf("refusal = %q, want it to name the verb that renders", err)
	}
}

func TestOCRReadRecordsTheReadingAndMarksItOCRDerived(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")
	// Rendered at the default, the floor of the band read accepts.
	if _, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--run", dir); err != nil {
		t.Fatal(err)
	}
	withCLIEngine(t, func(int) (string, error) { return "IEEE Std 1012-1998", nil })

	out, err := run(t, "ocr", "read", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err != nil {
		t.Fatalf("ocr read: %v\n%s", err, out)
	}
	// ocr_derived is the field that keeps a machine's reading distinguishable from an author's
	// text, and it is stated rather than left to be inferred from the verb that wrote the file.
	if !strings.Contains(out, "ocr_derived: true") {
		t.Errorf("summary does not state ocr_derived:\n%s", out)
	}
	for _, want := range []string{"engine:", "text_path:", "text_sha:", "dpi:"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
	// NEVER THE TEXT ITSELF. The summary names a path, exactly as fetch does.
	if strings.Contains(out, "IEEE Std 1012-1998") {
		t.Error("the summary carried the reading instead of naming the file")
	}
}

// A RENDER AT ANOTHER RESOLUTION IS REFUSED BY NAME: the engine's constants are per-DPI,
// and reading 72-DPI pixels with the 300-DPI tune would misdetect quietly.
func TestOCRReadRefusesARenderAtAnotherResolution(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")
	if _, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--dpi", "72", "--run", dir); err != nil {
		t.Fatal(err)
	}
	withCLIEngine(t, func(int) (string, error) { return "x", nil })

	_, err := run(t, "ocr", "read", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err == nil {
		t.Fatal("a 72-DPI render was read, and 72 is below the band the constants are derived over")
	}
	for _, want := range []string{"72", "derived over", "re-render"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal = %q, want it to mention %q", err, want)
		}
	}
}

// A SECOND READ OF THE SAME IMAGES IS REUSED. Re-deriving is cheap now, but silently
// replacing a record a seat may already have cited from is not a side effect of
// re-running a verb — --force is the deliberate lever.
func TestOCRReadReusesAnExistingReadingOfTheSameImages(t *testing.T) {
	no := false
	dir, sha := cacheScan(t, &no, "application/pdf")
	if _, err := run(t, "ocr", "pages", "--seat-id", "operator", "--sha", sha, "--run", dir); err != nil {
		t.Fatal(err)
	}
	calls := 0
	withCLIEngine(t, func(int) (string, error) { calls++; return "once", nil })

	if _, err := run(t, "ocr", "read", "--seat-id", "operator", "--sha", sha, "--run", dir); err != nil {
		t.Fatal(err)
	}
	first := calls
	out, err := run(t, "ocr", "read", "--seat-id", "operator", "--sha", sha, "--run", dir)
	if err != nil {
		t.Fatal(err)
	}
	if calls != first {
		t.Errorf("a second read ran the engine %d more times; want the existing reading reused", calls-first)
	}
	if !strings.Contains(out, "reused: true") {
		t.Errorf("the reuse was not reported:\n%s", out)
	}
}

// `ocr read`'s summary carries the same table fact as fetch's — including on the reuse
// path, where a stored record's grid pages must still reach a summary-only reader — and
// omits it when prose-only, which is what keeps the assertions above true.
func TestOCRReadSummaryCountsTablePages(t *testing.T) {
	tabled := ocrReadSummary{Sha: "s", Engine: "e", Pages: 3, DPILow: 300, DPIHigh: 300, TextPath: "p", TextSha: "t", OCRDerived: true, TablePages: 2}
	if out := tabled.render(); !strings.Contains(out, "table_pages: 2") {
		t.Errorf("render does not count the table pages:\n%s", out)
	}
	clean := ocrReadSummary{Sha: "s", Engine: "e", Pages: 3, DPILow: 300, DPIHigh: 300, TextPath: "p", TextSha: "t", OCRDerived: true}
	if out := clean.render(); strings.Contains(out, "table_pages") {
		t.Errorf("a prose-only render printed a table count:\n%s", out)
	}
}
