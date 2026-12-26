// Command ocrbench reads single-page PDFs the way a fetch of a scan does (NativeDPIs, RenderDPIFor, ReadScanned) and
// writes each reading and its record. A bench on its own branch, never merged.
//
//	go run ./devcmd/ocrbench <pdf dir> <list of relative paths> <out dir> shipped|letter
//
// letter is for a PDF whose page box is one point a pixel, 25 to 50 inches long: it draws the page as an 11-inch
// page at 300 DPI, the size it was printed at, and leaves out every page under 17 inches.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/fetchcache"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

func main() {
	if err := run(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		fmt.Fprintln(os.Stderr, "ocrbench:", err)
		os.Exit(1)
	}
}

type row struct {
	PDF    string                    `json:"pdf"`
	WallS  float64                   `json:"wall_s"`
	Error  string                    `json:"error,omitempty"`
	Record *fetchcache.ReadingRecord `json:"record,omitempty"`
	Page   *tessocr.PageResult       `json:"page,omitempty"`
}

func letter(r record.Run, sha string, body []byte) (*tessocr.PageResult, error) {
	p, _, _, err := fetchcache.RenderOnePage(r, sha, body, 1, fetchcache.AtDPI(72))
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	c, err := png.DecodeConfig(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	long := max(c.Width, c.Height)
	if long < 17*72 {
		return nil, nil
	}
	p, _, _, err = fetchcache.RenderOnePage(r, sha, body, 1, fetchcache.AtDPI(72*3300/float64(long)))
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	res, err := fetchcache.DefaultPageEngine.ReadPage(b, 300)
	return &res, err
}

func run(pdfs, list, out, view string) error {
	runDir, err := os.MkdirTemp("", "ocrbench")
	if err != nil {
		return err
	}
	defer os.RemoveAll(runDir)
	r, err := record.OpenRun(runDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(fetchcache.Dir(r), 0o755); err != nil {
		return err
	}
	names, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var rows []row
	for _, name := range strings.Fields(string(names)) {
		body, err := os.ReadFile(filepath.Join(pdfs, name))
		if err != nil {
			return err
		}
		sha := fetchcache.Sha(body)
		if err := os.WriteFile(fetchcache.Path(r, sha), body, 0o644); err != nil {
			return err
		}
		t := time.Now()
		dst := filepath.Join(out, strings.TrimSuffix(name, ".pdf")+".txt")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if view == "letter" {
			res, err := letter(r, sha, body)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if res != nil {
				if err := os.WriteFile(dst, []byte(res.Text), 0o644); err != nil {
					return err
				}
				res.Evidence = tessocr.PageEvidence{}
				rows = append(rows, row{PDF: name, WallS: time.Since(t).Seconds(), Page: res})
			}
			continue
		}
		rec, err := fetchcache.RenderAndRead{}.ReadScanned(context.Background(), r,
			fetchcache.Entry{Sha: sha, ContentType: "application/pdf", Pages: 1})
		w := row{PDF: name, WallS: time.Since(t).Seconds()}
		if err != nil {
			w.Error = err.Error()
			fmt.Println(name, err)
		} else {
			w.Record = &rec
			text, err := os.ReadFile(fetchcache.PageTextPath(r, sha, 1))
			if err != nil {
				return err
			}
			if err := os.WriteFile(dst, text, 0o644); err != nil {
				return err
			}
		}
		rows = append(rows, w)
	}
	b, err := json.MarshalIndent(rows, "", " ")
	if err != nil {
		return err
	}
	fmt.Println(len(rows), "pages read")
	return os.WriteFile(filepath.Join(out, "run.json"), b, 0o644)
}
