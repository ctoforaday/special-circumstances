package tessocr

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

// The embedded traineddata must be the pinned bytes — the pin in feov-ocr/PINS.txt is the record,
// and an embed that drifted from it would ship an engine whose Identity() attests to
// language data it does not carry.
func TestEmbeddedTraineddataPin(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()

	got, err := en.SelftestTraineddata()
	if err != nil {
		t.Fatalf("SelftestTraineddata: %v", err)
	}
	want := nativehelper.OCREngine.EngTraineddata
	if got != want {
		t.Fatalf("embedded traineddata sha256 = %s, want %s", got, want)
	}
}

// TestSelftestLibc exercises libc symbols inside feov-ocr on Linux.
func TestSelftestLibc(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("selftest-libc is Linux only")
	}
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()

	if err := en.SelftestLibc(); err != nil {
		t.Fatalf("SelftestLibc failed: %v", err)
	}
}

// The one real image in the tree, end to end through the helper pixel path: a 2180x800 crop
// of p0054's ruled grid, row labels included (105 KB — the boundary set proper is tested
// over recorded counts, which is why eleven full-page scans are not checked in). The
// counts are pinned exactly: the morphology is deterministic, so any drift is a change in
// the shim or the libraries, not noise.
func TestDetectGridOnRealCrop(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()
	png, err := os.ReadFile(filepath.Join("testdata", "gridcrop.png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := en.DetectGrid(png, Grid300)
	if err != nil {
		t.Fatalf("DetectGrid: %v", err)
	}
	// MOVED BY #1032, and the direction is the point: background normalization runs before the
	// detector binarizes, so a rule that was greyer than the fixed threshold now survives it.
	// 23375/21440/367 was this crop before that change; more rule pixels is what recovering a
	// faint rule LOOKS like, and the verdict below is unchanged.
	want := GridStats{HPix: 32364, VPix: 25284, Intersections: 594}
	if got != want {
		t.Errorf("DetectGrid = %+v, want %+v (measured at SEL=151 on the normalized page)", got, want)
	}
	if !Grid300.Table(got) {
		t.Errorf("the grid crop must clear the 300-DPI thresholds")
	}
}

func TestDetectGridRefusesBrokenImage(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()
	// A failed decode is an ERROR, never a page measuring zero — zero is what a clean
	// prose page legitimately measures.
	if _, err := en.DetectGrid([]byte("not a png"), Grid300); err == nil {
		t.Fatal("DetectGrid on garbage bytes returned no error")
	}
	if _, err := en.DetectGrid(nil, Grid300); err == nil {
		t.Fatal("DetectGrid on an empty image returned no error")
	}
}

// OCR of the real crop through the embedded-traineddata engine. Asserted loosely on
// CONTENT (row labels that are unmistakably on the crop) rather than pinned bytes: OCR
// output is deterministic for one build of feov-ocr, but the exact text is the
// stack's fact, not this package's, and pinning it would fail every legitimate library
// bump with a wall of diff.
func TestEngineOCRRealCrop(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer en.Close()

	png, err := os.ReadFile(filepath.Join("testdata", "gridcrop.png"))
	if err != nil {
		t.Fatal(err)
	}
	tsvText, err := en.PageTSV(png, PSMAuto)
	if err != nil {
		t.Fatalf("PageTSV: %v", err)
	}
	text, _ := plainReading(tsvText)
	if len(text) < 100 {
		t.Fatalf("the plain reading is %d bytes — the crop carries a header band and rows", len(text))
	}
	for _, wantWord := range []string{"Database", "Analysis"} {
		if !strings.Contains(text, wantWord) {
			t.Errorf("the plain reading lacks %q; got:\n%s", wantWord, text)
		}
	}

	tsv, err := en.PageTSV(png, PSMAuto)
	if err != nil {
		t.Fatalf("PageTSV: %v", err)
	}
	if MarkTokenCount(tsv) == 0 {
		t.Errorf("PageTSV under PSMAuto found no mark tokens on the grid crop")
	}
}

func TestEngineRefusalsAfterClose(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !en.c.Running() {
		t.Fatal("New returned an engine with no helper running")
	}
	if err := en.Close(); err != nil {
		t.Fatalf("Close: the helper did not exit cleanly on stdin EOF: %v", err)
	}
	if en.c.Running() {
		t.Fatal("Close left the engine's helper running")
	}
	if err := en.Close(); err != nil { // double-close is safe by contract
		t.Fatalf("a second Close: %v", err)
	}
	if _, err := en.PageTSV([]byte{1}, PSMAuto); err == nil {
		t.Fatal("PageTSV on a closed engine returned no error")
	}
}

// THE INK MEASUREMENT IS THE PIXELS', NOT THE READ'S (#1029). A white page measures exactly no ink
// and reads as empty text; a page of print measures ink, and ReadPage carries the same number the
// measurement alone returns — so a recognition that came back empty could not have moved it.
func TestInkFractionMeasuresThePixelsAndReadPageCarriesIt(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()

	for _, bad := range [][]byte{nil, []byte("not a png")} {
		if _, err := en.InkFraction(bad); err == nil {
			t.Errorf("InkFraction(%q) returned no error — a broken image would read as a blank page", bad)
		}
	}

	var buf bytes.Buffer
	white := image.NewGray(image.Rect(0, 0, 850, 1100))
	for i := range white.Pix {
		white.Pix[i] = 0xff
	}
	if err := png.Encode(&buf, white); err != nil {
		t.Fatal(err)
	}
	blank, err := en.ReadPage(buf.Bytes(), Grid300)
	if err != nil {
		t.Fatal(err)
	}
	if blank.InkFraction != 0 || strings.TrimSpace(blank.Text) != "" {
		t.Errorf("a white page read as ink %v, text %q — want 0 and empty", blank.InkFraction, blank.Text)
	}

	prose, err := os.ReadFile(filepath.Join("testdata", "prosepage.png"))
	if err != nil {
		t.Fatal(err)
	}
	alone, err := en.InkFraction(prose)
	if err != nil {
		t.Fatal(err)
	}
	read, err := en.ReadPage(prose, Grid300)
	if err != nil {
		t.Fatal(err)
	}
	if alone <= 0 || read.InkFraction != alone {
		t.Errorf("prose page: InkFraction alone %v, on the reading %v — want the same positive number", alone, read.InkFraction)
	}
}

// The full per-page pipeline against the real corpus — env-gated because the corpus
// (~80 pages of 300-DPI scans) lives outside the repo. Point TESSOCR_CORPUS_DIR at a
// .pages directory to run it; CI and clean checkouts skip, and the skip is visible in
// verbose output rather than folded into a pass.
func TestEndToEndCorpus(t *testing.T) {
	dir := os.Getenv("TESSOCR_CORPUS_DIR")
	if dir == "" {
		t.Skip("TESSOCR_CORPUS_DIR not set; end-to-end corpus check skipped")
	}
	nativehelper.Require(t, "feov-ocr")
	en, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer en.Close()

	// p0010: the prose benchmark page. No grid, plain text.
	prose, err := os.ReadFile(filepath.Join(dir, "p0010.png"))
	if err != nil {
		t.Fatal(err)
	}
	gs, err := en.DetectGrid(prose, Grid300)
	if err != nil {
		t.Fatal(err)
	}
	if Grid300.Table(gs) {
		t.Errorf("p0010 measured %+v — the prose page must not fire", gs)
	}
	proseTSV, err := en.PageTSV(prose, PSMAuto)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := plainReading(proseTSV)
	t.Logf("p0010: grid=%+v table=false text=%d bytes", gs, len(text))
	if len(text) < 2000 {
		t.Errorf("p0010 text is %d bytes; the page carries ~500 words", len(text))
	}

	// p0054: the table benchmark page, through the WHOLE pipeline — ReadPage runs detect,
	// the two TSV passes, the DERIVED rotated-band recovery and reconstruction — asserted
	// at the Wave 0 measurements. Driving ReadPage rather than the components is the
	// point: it proves the band derivation lands where the hand-tuned rectangle did.
	tablePng, err := os.ReadFile(filepath.Join(dir, "p0054.png"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := en.ReadPage(tablePng, Grid300)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Table || res.RotatedPage {
		t.Fatalf("p0054 = table:%v rotated:%v, want a portrait table page", res.Table, res.RotatedPage)
	}
	if res.Fallback != "" {
		t.Fatalf("p0054 fell back (%q); Wave 0 reconstructed it at 380/385", res.Fallback)
	}
	st := *res.Reconstruction
	t.Logf("p0054: grid=%+v stats=%+v expected_intersections=%d text_bytes=%d",
		res.Grid, st, st.ExpectedIntersections(), len(res.Text))
	if st.HeaderNamesFound != 11 {
		t.Errorf("derived band recovered %d headers, want 11 (Wave 0: all 11 verbatim)", st.HeaderNamesFound)
	}
	if st.ColumnsFound != 11 || st.RowsFound != 35 {
		t.Errorf("reconstruction found %dx%d, want 11 columns x 35 rows", st.ColumnsFound, st.RowsFound)
	}
	if st.MarksPlaced < 185 {
		t.Errorf("marks placed = %d, Wave 0 measured 189/191", st.MarksPlaced)
	}

	// p0051: the whole-page ROTATED table (plan §VI amendment a) — the pipeline must
	// probe, rotate, and reconstruct 10 columns via the Levels anchors.
	rotPng, err := os.ReadFile(filepath.Join(dir, "p0051.png"))
	if err != nil {
		t.Fatal(err)
	}
	rres, err := en.ReadPage(rotPng, Grid300)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("p0051: table=%v rotated=%v fallback=%q recon=%+v", rres.Table, rres.RotatedPage, rres.Fallback, rres.Reconstruction)
	if !rres.Table || !rres.RotatedPage {
		t.Errorf("p0051 = table:%v rotated:%v, want the rotation recovered", rres.Table, rres.RotatedPage)
	}
	if rres.Reconstruction != nil && rres.Fallback == "" && rres.Reconstruction.ColumnsFound != 10 {
		t.Errorf("p0051 reconstruction found %d columns, Wave 0 measured 10/10", rres.Reconstruction.ColumnsFound)
	}
}
