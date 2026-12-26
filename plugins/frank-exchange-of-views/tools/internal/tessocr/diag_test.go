package tessocr

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

// Tesseract's diagnostics reach the result, per page, and not stderr; and a grid page keeps
// the word boxes its reconstruction was built from. The fixture is a real 300-DPI grid crop
// of IEEE 1012, on which tesseract states its resolution estimate once per pass (#644: the
// estimate exists nowhere else). A uniform blank page will not do — tesseract returns before
// saying anything. The second read proves the capture is per page, not cumulative.
func TestReadPageCapturesDiagnosticsAndEvidence(t *testing.T) {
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

	first, err := en.ReadPage(png, Grid300)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Table {
		t.Fatal("gridcrop.png no longer fires the grid detector; the evidence half of this test needs a grid page")
	}
	if !strings.Contains(first.Diagnostics, "Estimating resolution as") {
		t.Errorf("diagnostics = %q, want tesseract's resolution estimate", first.Diagnostics)
	}
	if first.Evidence.PortraitTSV == "" || first.Evidence.SparseTSV == "" {
		t.Errorf("grid page evidence missing: portrait %d bytes, sparse %d bytes",
			len(first.Evidence.PortraitTSV), len(first.Evidence.SparseTSV))
	}

	second, err := en.ReadPage(png, Grid300)
	if err != nil {
		t.Fatalf("second capture: %v", err)
	}
	if second.Diagnostics != first.Diagnostics {
		t.Errorf("the same page captured %q then %q — the capture is not per page", first.Diagnostics, second.Diagnostics)
	}
}

// TestDiagnosticsStayWithTheirPage: a page's log is its own engine's, whatever is read beside it. The
// two pages say different things alone, so a line that crosses shows in both.
func TestDiagnosticsStayWithTheirPage(t *testing.T) {
	nativehelper.Require(t, "feov-ocr")
	var engines [2]*Engine
	var pages [2][]byte
	var alone [2]string
	for i, name := range []string{"gridcrop.png", "prosepage.png"} {
		en, err := New()
		if err != nil {
			t.Fatal(err)
		}
		defer en.Close()
		engines[i] = en
		if pages[i], err = os.ReadFile(filepath.Join("testdata", name)); err != nil {
			t.Fatal(err)
		}
		res, err := en.ReadPage(pages[i], Grid300)
		if err != nil {
			t.Fatal(err)
		}
		alone[i] = res.Diagnostics
	}
	if alone[0] == alone[1] || alone[0] == "" || alone[1] == "" {
		t.Fatalf("the two pages log %q and %q; this test needs two that say something and differ", alone[0], alone[1])
	}

	var wg sync.WaitGroup
	for i := range engines {
		wg.Go(func() {
			for n := range 5 {
				res, err := engines[i].ReadPage(pages[i], Grid300)
				if err != nil {
					t.Errorf("page %d, read %d: %v", i, n, err)
					return
				}
				if res.Diagnostics != alone[i] {
					t.Errorf("page %d, read %d, beside the other page: diagnostics %q, alone %q", i, n, res.Diagnostics, alone[i])
				}
			}
		})
	}
	wg.Wait()
}
