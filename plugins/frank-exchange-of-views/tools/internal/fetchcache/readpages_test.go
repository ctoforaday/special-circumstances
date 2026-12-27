package fetchcache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativehelpertest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

// manyEngine reads atOnce pages at a time and knows a page by its image, so a test can say what each
// page does while others are read.
type manyEngine struct {
	atOnce int
	pages  map[string]int // an image's sha to its page
	read   func(page int) error

	mu           sync.Mutex
	running, max int
	asked        []int // the pages read, in the order they were asked for
}

func (e *manyEngine) Identity() string { return "fake@many" }
func (e *manyEngine) AtOnce() int      { return e.atOnce }
func (e *manyEngine) Close()           {}

func (e *manyEngine) ReadPage(png []byte, _ int) (tessocr.PageResult, error) {
	page, ok := e.pages[Sha(png)]
	if !ok {
		return tessocr.PageResult{}, fmt.Errorf("an image of no page")
	}
	e.mu.Lock()
	e.running++
	e.max = max(e.max, e.running)
	e.asked = append(e.asked, page)
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.running--
		e.mu.Unlock()
	}()
	if err := e.read(page); err != nil {
		return tessocr.PageResult{}, err
	}
	return tessocr.PageResult{Text: fmt.Sprintf("the text of page %d", page)}, nil
}

// manyPagesPDF is a scan of n pages at one resolution, the image a little further right on each.
func manyPagesPDF(n int) []byte {
	const hexPixels = "000000FFFFFF000000FFFFFF>"
	kids := make([]string, n)
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB "+
			"/BitsPerComponent 8 /Filter /ASCIIHexDecode /Length %d >>\nstream\n%s\nendstream", len(hexPixels), hexPixels)}
	for i := range n {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
		objs = append(objs,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R "+
				"/Resources << /XObject << /Im1 3 0 R >> >> >>", 5+2*i),
			stream(fmt.Sprintf("q 300 0 0 700 %d 0 cm /Im1 Do Q", 20*i)))
	}
	objs[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n)
	return buildPDF(objs, false)
}

// manyPages is a document of n pages for each of the two readers: what reads it, the run and sha it
// lands under, and which page an image is.
func manyPages(t *testing.T, reader string, n int) (read func() (ReadingRecord, error), run record.Run, sha string, pages map[string]int) {
	t.Helper()
	run, pages = runtest.New(t, t.TempDir()), map[string]int{}
	if reader == "ocr read" {
		sha = "doc-under-test"
		images := make([][]byte, n)
		for i := range images {
			images[i] = fmt.Appendf(nil, "image %d", i+1)
			pages[Sha(images[i])] = i + 1
		}
		rd := fakeRender(t, run, sha, images, tessocr.RenderDPI)
		return func() (ReadingRecord, error) { return ReadRenderedPages(run, sha, rd) }, run, sha, pages
	}
	body, no := manyPagesPDF(n), false
	e, err := Store(run, Entry{FetchedAt: storedAt, URL: "https://ex/many.pdf", ContentType: "application/pdf",
		TextExtracted: &no, TextReason: "no text layer", Pages: n}, body)
	if err != nil {
		t.Fatal(err)
	}
	// Rendering is deterministic, so a render elsewhere says which image each page will be.
	natives, err := NativeDPIs(run, body)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := RenderPages(runtest.New(t, t.TempDir()), e.Sha, body, RenderDPIFor(natives[0]))
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range rd.Shas() {
		pages[s] = i + 1
	}
	if len(pages) != n {
		t.Fatalf("the %d pages render to %d different images", n, len(pages))
	}
	return func() (ReadingRecord, error) {
		return (RenderAndRead{}).ReadScanned(context.Background(), run, e)
	}, run, e.Sha, pages
}

var bothReaders = []string{"fetch", "ocr read"}

// within fails a wait that would otherwise hang the suite.
func within(c <-chan struct{}, what string) error {
	select {
	case <-c:
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("no %s within 30 s", what)
	}
}

// TestPagesAreReadAtOnce: a page's read ends only when four are in progress, so the document is read
// only if they are, and never are more.
//
//racescope:covers internal/fetchcache/pageread.go:readPages
func TestPagesAreReadAtOnce(t *testing.T) {
	for _, reader := range bothReaders {
		t.Run(reader, func(t *testing.T) {
			read, _, _, pages := manyPages(t, reader, 12)
			var mu sync.Mutex
			waiting, full := 0, make(chan struct{})
			eng := &manyEngine{atOnce: 4, pages: pages, read: func(int) error {
				mu.Lock()
				waiting++
				all := full
				if waiting == 4 {
					close(full)
					waiting, full = 0, make(chan struct{})
				}
				mu.Unlock()
				return within(all, "fourth page in progress")
			}}
			withEngine(t, eng)
			if _, err := read(); err != nil {
				t.Fatal(err)
			}
			if eng.max != 4 {
				t.Errorf("%d pages were read at once, want 4", eng.max)
			}
		})
	}
}

// TestOneImageWaitsForAPlace: while four pages are read, the fifth's image is made and no other's.
func TestOneImageWaitsForAPlace(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	if err := os.MkdirAll(PagesDir(run, "doc"), 0o755); err != nil {
		t.Fatal(err)
	}
	image := func(i int) []byte { return fmt.Appendf(nil, "image %d", i) }
	pages := map[string]int{}
	for i := range 12 {
		pages[Sha(image(i+1))] = i + 1
	}
	synctest.Test(t, func(t *testing.T) {
		made, release := 0, make(chan struct{})
		withEngine(t, &manyEngine{atOnce: 4, pages: pages, read: func(int) error { <-release; return nil }})
		done := make(chan error, 1)
		go func() {
			_, err := readPages(run, "doc", 12, func(i int) ([]byte, float64, error) {
				made++
				return image(i), DefaultRenderDPI, nil
			})
			done <- err
		}()
		synctest.Wait()
		if made != 5 {
			t.Errorf("%d images were made with four pages being read, want 5", made)
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

// TestPagesComeBackInPageOrder: each page of a four ends after the next one, and the record and the
// text are those of a serial read.
func TestPagesComeBackInPageOrder(t *testing.T) {
	for _, reader := range bothReaders {
		t.Run(reader, func(t *testing.T) {
			const n = 12
			var images map[string]int
			one := func(atOnce int, readPage func(int) error) (ReadingRecord, string) {
				read, run, sha, pages := manyPages(t, reader, n)
				images = pages
				withEngine(t, &manyEngine{atOnce: atOnce, pages: pages, read: readPage})
				rec, err := read()
				if err != nil {
					t.Fatal(err)
				}
				text, err := os.ReadFile(OCRTextPath(run, sha))
				if err != nil {
					t.Fatal(err)
				}
				rec.ReadAt = time.Time{}
				return rec, string(text)
			}
			serial, serialText := one(1, func(int) error { return nil })
			ended := make([]chan struct{}, n+1)
			for i := range ended {
				ended[i] = make(chan struct{})
			}
			got, text := one(4, func(page int) error {
				defer close(ended[page])
				if page%4 == 0 {
					return nil
				}
				return within(ended[page+1], "end of the next page")
			})
			if !reflect.DeepEqual(got, serial) || text != serialText {
				t.Errorf("read four at a time:\n%+v\n%s\nread one at a time:\n%+v\n%s", got, text, serial, serialText)
			}
			if len(got.RenderShas) != n || len(got.Pages) != n {
				t.Fatalf("the record holds %d images and %d pages of %d", len(got.RenderShas), len(got.Pages), n)
			}
			for i, p := range got.Pages {
				if images[got.RenderShas[i]] != i+1 {
					t.Errorf("image %d of the record is page %d's", i+1, images[got.RenderShas[i]])
				}
				if want := fmt.Sprintf("the text of page %d", i+1); p.Page != i+1 || p.TextSha != Sha([]byte(tessocr.NormalizeReading(want))) {
					t.Errorf("row %d is page %d with another page's text", i+1, p.Page)
				}
			}
		})
	}
}

// TestAFailingPageKeepsTheOthers: page 4 fails, then page 2, while 1 and 3 are read. The error is page
// 2's, 1 and 3 keep what they read, no other page is started, and the next attempt reads the rest.
func TestAFailingPageKeepsTheOthers(t *testing.T) {
	read, run, sha, pages := manyPages(t, "ocr read", 8)
	synctest.Test(t, func(t *testing.T) {
		var failed4, failed2 = make(chan struct{}), make(chan struct{})
		ended3 := make(chan struct{})
		eng := &manyEngine{atOnce: 4, pages: pages, read: func(page int) error {
			// synctest.Wait returns once the failure before it has been acted on.
			switch page {
			case 1:
				<-ended3
			case 2:
				<-failed4
				synctest.Wait()
				close(failed2)
				return errors.New("page 2 is broken")
			case 3:
				<-failed2
				synctest.Wait()
				close(ended3)
			case 4:
				synctest.Wait()
				close(failed4)
				return errors.New("page 4 is broken")
			}
			return nil
		}}
		withEngine(t, eng)
		_, err := read()
		if err == nil || !strings.HasPrefix(err.Error(), "page 2: ") || !strings.Contains(err.Error(), "page 2 is broken") {
			t.Errorf("err = %v, want page 2's", err)
		}
		slices.Sort(eng.asked)
		if !slices.Equal(eng.asked, []int{1, 2, 3, 4}) {
			t.Errorf("pages %v were read, want 1 to 4", eng.asked)
		}
	})
	for page := 1; page <= 8; page++ {
		_, ok, err := readReceipt(run, sha, page)
		if err != nil || ok != (page == 1 || page == 3) {
			t.Errorf("page %d has a receipt: %v (%v)", page, ok, err)
		}
		if _, err := os.Stat(PageTextPath(run, sha, page)); (err == nil) != ok {
			t.Errorf("page %d has a text: %v, and a receipt: %v", page, err == nil, ok)
		}
	}
	for _, p := range []string{OCRTextPath(run, sha), readingRecordPath(run, sha)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s exists after a failed read: %v", filepath.Base(p), err)
		}
	}

	again := &manyEngine{atOnce: 4, pages: pages, read: func(int) error { return nil }}
	withEngine(t, again)
	if _, err := read(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(again.asked)
	if !slices.Equal(again.asked, []int{2, 4, 5, 6, 7, 8}) {
		t.Errorf("the second attempt read pages %v, want those without a receipt", again.asked)
	}
}

// TestTheErrorIsTheLowestPages: page 4's image cannot be made while page 2 is read, and then page 2
// fails. A serial read would stop at page 2, and so does this one.
func TestTheErrorIsTheLowestPages(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	if err := os.MkdirAll(PagesDir(run, "doc"), 0o755); err != nil {
		t.Fatal(err)
	}
	image := func(i int) []byte { return fmt.Appendf(nil, "image %d", i) }
	synctest.Test(t, func(t *testing.T) {
		unmade := make(chan struct{})
		withEngine(t, &manyEngine{atOnce: 4, pages: map[string]int{Sha(image(1)): 1, Sha(image(2)): 2, Sha(image(3)): 3},
			read: func(page int) error {
				if page != 2 {
					return nil
				}
				<-unmade
				synctest.Wait()
				return errors.New("page 2 is broken")
			}})
		_, err := readPages(run, "doc", 6, func(i int) ([]byte, float64, error) {
			if i == 4 {
				close(unmade)
				return nil, 0, errors.New("page 4 of 6: no image")
			}
			return image(i), DefaultRenderDPI, nil
		})
		if err == nil || !strings.Contains(err.Error(), "page 2 is broken") {
			t.Errorf("err = %v, want page 2's", err)
		}
	})
}

// enginesUnder points the page engine at a stand-in feov-ocr that logs each start, and returns how many
// have started and how many still have their temporary directory. The stand-in refuses every op, so a
// page's read fails at once; the pool counts and keeps an engine whatever its page came to.
func enginesUnder(t *testing.T) (started, left func() int) {
	t.Helper()
	dir := t.TempDir()
	nativehelpertest.Install(t, dir, "feov-ocr", nativehelpertest.Spec{Digest: nativehelper.HelperDigest("feov-ocr")})
	t.Setenv(nativehelper.EnvDir, dir)
	log := filepath.Join(t.TempDir(), "starts")
	t.Setenv("FAKEHELPER_START_LOG", log)
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	return func() int {
			b, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			return strings.Count(string(b), "\n")
		}, func() int {
			dirs, err := filepath.Glob(filepath.Join(tmp, "nativehelper-*"))
			if err != nil {
				t.Fatal(err)
			}
			return len(dirs)
		}
}

func readRefused(t *testing.T, eng *TessocrPageEngine) {
	t.Helper()
	if _, err := eng.ReadPage([]byte("a page"), DefaultRenderDPI); err == nil || nativehelper.IsAbsent(err) || errors.Is(err, nativehelper.ErrCrashed) {
		t.Errorf("err = %v, want the stand-in's refusal of the op", err)
	}
}

// TestAnEngineIsReplacedAfterItsPages: 60 pages one after another are read by three processes, never two
// at once, and Close leaves none. A client ends its process before it removes its directory.
func TestAnEngineIsReplacedAfterItsPages(t *testing.T) {
	started, left := enginesUnder(t)
	eng := &TessocrPageEngine{}
	for page := 1; page <= 60; page++ {
		readRefused(t, eng)
		if want := (page-1)/pagesPerEngine + 1; started() != want {
			t.Fatalf("after %d pages %d processes have started, want %d", page, started(), want)
		}
		if n := left(); n > 1 {
			t.Fatalf("after %d pages %d processes are there, want one at most", page, n)
		}
	}
	if left() != 1 {
		t.Fatalf("%d processes are there after 60 pages, want the third", left())
	}
	eng.Close()
	if n := left(); n != 0 {
		t.Errorf("%d processes are there after Close", n)
	}
	readRefused(t, eng)
	if started() != 4 {
		t.Errorf("%d processes have started, want a fourth for a page after Close", started())
	}
	eng.Close()
}

// TestThePoolStartsNoMoreThanItsPlaces: however many ask at once, AtOnce processes read their pages. There is
// one page fewer than a process reads, so none is replaced, however the pages fall.
func TestThePoolStartsNoMoreThanItsPlaces(t *testing.T) {
	started, _ := enginesUnder(t)
	eng := &TessocrPageEngine{}
	defer eng.Close()
	if eng.AtOnce() != tessocr.AtOnce() {
		t.Errorf("AtOnce is %d, and the package's is %d", eng.AtOnce(), tessocr.AtOnce())
	}
	var wg sync.WaitGroup
	for range pagesPerEngine - 1 {
		wg.Go(func() { readRefused(t, eng) })
	}
	wg.Wait()
	if n := started(); n > tessocr.AtOnce() {
		t.Errorf("%d processes were started for %d places", n, tessocr.AtOnce())
	}
}

// TestReadPagesClosesItsEngine: the helpers end with the document, not with the command.
func TestReadPagesClosesItsEngine(t *testing.T) {
	started, left := enginesUnder(t)
	withEngine(t, &TessocrPageEngine{})
	run, sha, rd := threePageRender(t)
	if _, err := ReadRenderedPages(run, sha, rd); err == nil {
		t.Fatal("the stand-in refuses every op, and the read succeeded")
	}
	if started() == 0 || left() != 0 {
		t.Errorf("%d processes started and %d are there after the document", started(), left())
	}
}
