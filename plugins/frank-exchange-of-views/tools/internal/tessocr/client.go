package tessocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

const (
	kPageTSV             nativehelper.Op = 16
	kRotatedBand         nativehelper.Op = 17
	kGridStats           nativehelper.Op = 18
	kGridLines           nativehelper.Op = 19
	kRepairedRules       nativehelper.Op = 20
	kInk                 nativehelper.Op = 21
	kSelftestTraineddata nativehelper.Op = 22
	kSelftestLibc        nativehelper.Op = 23
)

// Ops is the client's op table: every feov-ocr op this package sends, by name.
// TestEveryOpFitsTheDeadline walks it, so an op added here without a
// largest-request case fails that test.
var Ops = map[nativehelper.Op]string{
	kPageTSV:             "tsv",
	kRotatedBand:         "rot_band",
	kGridStats:           "grid_stats",
	kGridLines:           "grid_lines",
	kRepairedRules:       "repaired_rules",
	kInk:                 "ink",
	kSelftestTraineddata: "selftest-traineddata",
	kSelftestLibc:        "selftest-libc",
}

// maxAtOnce is how many pages a command reads at once on a machine with the CPUs for it. Each is a
// feov-ocr process of about 200 MB; past eight, making the page images is what takes the time.
const maxAtOnce = 4

// AtOnce is how many pages a command reads at once, each on an engine of its own.
func AtOnce() int { return min(maxAtOnce, runtime.GOMAXPROCS(0)) }

// Engine is one feov-ocr process and what it says about the page it is reading. One goroutine uses it
// at a time: pages read at once are read by as many engines.
type Engine struct {
	c *nativehelper.Client
	// diag is the stderr of the requests made since the page being read began. It belongs to the engine,
	// so a page's log never holds the lines of a page read beside it.
	diag   bytes.Buffer
	closed bool
}

// New starts a feov-ocr process of the engine's own.
func New() (*Engine, error) {
	c, err := nativehelper.New("feov-ocr")
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return &Engine{c: c}, nil
}

// Close ends the engine's helper through nativehelper's Close: stdin closes, the helper has two
// seconds to exit, then it is killed. It reports a helper that did not exit cleanly. A later
// engine spawns a fresh helper. Safe to call twice.
func (en *Engine) Close() error {
	if en.closed {
		return nil
	}
	en.closed = true
	if en.c == nil {
		return nil
	}
	return en.c.Close()
}

// do sends one request and keeps the helper's stderr for the page being read.
func (en *Engine) do(op nativehelper.Op, fields ...[]byte) (nativehelper.Response, error) {
	if en.closed {
		return nativehelper.Response{}, errors.New("tessocr: engine is closed")
	}
	resp, err := en.c.Do(op, fields...)
	en.diag.Write(resp.Stderr)
	return resp, err
}

// KillHelperForTest kills the running helper process without clearing the client, simulating a crash.
func (en *Engine) KillHelperForTest() {
	if en.c != nil {
		en.c.KillProcessForTest()
	}
}

// SelftestTraineddata queries the helper for the sha256 of its embedded eng.traineddata.
func (en *Engine) SelftestTraineddata() (string, error) {
	resp, err := en.do(kSelftestTraineddata)
	if err != nil {
		return "", opError("selftest-traineddata", err)
	}
	if len(resp.Result) == 0 {
		return "", errors.New("tessocr: selftest-traineddata returned no result")
	}
	return string(resp.Result[0]), nil
}

// SelftestLibc runs libc self-test probes in the helper (Linux only).
func (en *Engine) SelftestLibc() error {
	if _, err := en.do(kSelftestLibc); err != nil {
		return opError("selftest-libc", err)
	}
	return nil
}

func putU32(v uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b
}

func getU32(b []byte) uint32 {
	if len(b) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func getU64(b []byte) uint64 {
	if len(b) < 8 {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func opError(op string, err error) error {
	var oe *nativehelper.OpError
	if errors.As(err, &oe) {
		return fmt.Errorf("tessocr: %s", oe.Message)
	}
	return err
}

// PageTSV OCRs a PNG page to level-5 word TSV under the given segmentation mode.
func (en *Engine) PageTSV(png []byte, psm PSM) (string, error) {
	if len(png) == 0 {
		return "", errors.New("tessocr: empty image")
	}
	resp, err := en.do(kPageTSV, png, putU32(uint32(psm)))
	if err != nil {
		return "", opError("tsv", err)
	}
	if len(resp.Result) == 0 {
		return "", errors.New("tessocr: tsv failed (image did not decode or OCR returned nothing)")
	}
	return string(resp.Result[0]), nil
}

// RotatedBand crops (x,y,w,h), rotates 90 degrees clockwise, and OCRs it.
func (en *Engine) RotatedBand(png []byte, x, y, w, h int) (string, error) {
	if len(png) == 0 {
		return "", errors.New("tessocr: empty image")
	}
	resp, err := en.do(kRotatedBand, png, putU32(uint32(x)), putU32(uint32(y)), putU32(uint32(w)), putU32(uint32(h)))
	if err != nil {
		return "", opError("rotated band", err)
	}
	if len(resp.Result) == 0 {
		return "", errors.New("tessocr: rotated band failed (image did not decode or OCR returned nothing)")
	}
	return string(resp.Result[0]), nil
}

// DetectGrid measures rule pixels on a page.
func (en *Engine) DetectGrid(png []byte, t GridThresholds) (GridStats, error) {
	if len(png) == 0 {
		return GridStats{}, errors.New("tessocr: empty image")
	}
	resp, err := en.do(kGridStats, png, putU32(uint32(t.SEL)))
	if err != nil {
		return GridStats{}, opError("grid detection", err)
	}
	if len(resp.Result) < 3 {
		return GridStats{}, errors.New("tessocr: grid detection returned insufficient fields")
	}
	h := int(getU32(resp.Result[0]))
	v := int(getU32(resp.Result[1]))
	ix := int(getU32(resp.Result[2]))
	return GridStats{HPix: h, VPix: v, Intersections: ix}, nil
}

// InkFraction measures the share of a page's pixels that are ink.
func (en *Engine) InkFraction(png []byte) (float64, error) {
	if len(png) == 0 {
		return 0, errors.New("tessocr: empty image")
	}
	resp, err := en.do(kInk, png)
	if err != nil {
		return 0, opError("ink measurement", err)
	}
	if len(resp.Result) < 2 {
		return 0, errors.New("tessocr: ink measurement returned insufficient fields")
	}
	dark := getU64(resp.Result[0])
	total := getU64(resp.Result[1])
	if total == 0 {
		return 0, errors.New("tessocr: ink measurement over an image with no pixels")
	}
	return float64(dark) / float64(total), nil
}

// GridLines returns the rule geometry bounding boxes.
func (en *Engine) GridLines(png []byte, t GridThresholds) (Lattice, error) {
	if len(png) == 0 {
		return Lattice{}, errors.New("tessocr: empty image")
	}
	resp, err := en.do(kGridLines, png, putU32(uint32(t.SEL)))
	if err != nil {
		return Lattice{}, opError("grid geometry", err)
	}
	if len(resp.Result) == 0 {
		return Lattice{}, errors.New("tessocr: grid geometry failed (decode, binarize or open)")
	}
	return ParseLattice(string(resp.Result[0])), nil
}

// RepairedRules returns rule geometry for rules drawn as dashes.
func (en *Engine) RepairedRules(png []byte, t GridThresholds) (Lattice, error) {
	if len(png) == 0 {
		return Lattice{}, errors.New("tessocr: empty image")
	}
	resp, err := en.do(kRepairedRules, png, putU32(uint32(t.DashGap)), putU32(uint32(t.DashGap)), putU32(uint32(t.SEL)))
	if err != nil {
		return Lattice{}, opError("repaired rule geometry", err)
	}
	if len(resp.Result) == 0 {
		return Lattice{}, errors.New("tessocr: repaired rule geometry failed (decode, binarize, close or open)")
	}
	return ParseLattice(string(resp.Result[0])), nil
}

// IsAbsent reports whether err indicates the OCR helper was absent or failed to start.
func IsAbsent(err error) bool {
	return nativehelper.IsAbsent(err)
}
