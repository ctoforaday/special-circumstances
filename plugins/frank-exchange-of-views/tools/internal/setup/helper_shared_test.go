//go:build unix

package setup

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/sharetest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// TestSetupSaysWhyAHelperIsNotShared: where commands share helpers and cannot share this one, its preflight
// line ends with the reason. A helper that is never shared says nothing of it.
func TestSetupSaysWhyAHelperIsNotShared(t *testing.T) {
	cfg, _ := runCfg(t, reports(strconv.Itoa(record.EventSchema)))
	for _, h := range nativehelper.Helpers() {
		buildFakeHelper(t, cfg.BinDir, h, nativehelper.HelperDigest(h))
	}
	sharetest.Home(t, sharetest.Limits{NoHelper: true})
	t.Setenv("NATIVE_HELPER_SHARE", "off")
	var out, errb bytes.Buffer
	if code := Run(cfg, &out, &errb); code != 0 {
		t.Fatalf("Run exited with %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errb.String())
	}
	for _, want := range []string{
		"  feov-embed: available; not shared: NATIVE_HELPER_SHARE is set\n",
		"  feov-ocr: available\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout lacks the line %q:\n%s", want, out.String())
		}
	}
}
