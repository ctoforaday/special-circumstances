package vecembed

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

// These run the built feov-embed, found through Require, on models it must refuse at startup
// (plans/feov-embed-litert.md E5): each refusal exits before the handshake with its reason as the
// last line of stderr, and the client's ErrCrashed carries that line. The helper holds the model's
// bytes to the sha256 it is started with before it parses them, so a fixture reaches the check it
// tests only when the helper is started with the fixture's own sha256 (startedOn).

// refusedDir holds the refused-model fixtures and their SHA256SUMS (testdata/refused/README.md).
const refusedDir = "testdata/refused"

// noDelegate is the environment variable under which feov-embed builds its interpreter without the
// default XNNPACK delegate, so its plan check must refuse.
const noDelegate = "NATIVE_HELPER_TEST_NO_DELEGATE"

// refusals is every fixture and the reason the helper must give for it: one property each.
var refusals = map[string]string{
	"dup-length.tflite":             "have the same length 512",
	"max-not-512.tflite":            "the largest signature length is 256, want 512",
	"wrong-input-name.tflite":       "signature L64: no input named input_ids",
	"wrong-output-shape.tflite":     "signature L64: last_hidden_state has shape [1, 64, 128], want [1, 64, 384]",
	"wrong-input-type.tflite":       "signature L64: input_ids has type FLOAT32, want INT32 or INT64",
	"three-inputs.tflite":           "signature L64: 3 inputs, want 2",
	"rank3-input.tflite":            "signature L64: input_ids has shape [1, 1, 64], want [1, L]",
	"wrong-output-name.tflite":      "signature L64: its output is named hidden, want last_hidden_state",
	"wrong-output-type.tflite":      "signature L64: last_hidden_state has type FLOAT16, want FLOAT32",
	"two-outputs.tflite":            "signature L64: 2 outputs, want 1",
	"batch-2.tflite":                "signature L64: input_ids has shape [2, 64], want [1, L]",
	"mask-length.tflite":            "signature L64: attention_mask has length 32 and input_ids 64",
	"bad-signature-subgraph.tflite": "signature L64: its subgraph index 7 is out of range",
	"bad-signature-input.tflite":    "signature L512: input input_ids: its tensor index 999 is out of range",
	"bad-signature-output.tflite":   "signature L512: output last_hidden_state: its tensor index 999 is out of range",
	"buffer-outside.tflite":         "data outside the flatbuffer: buffer 4 sets offset",
	"custom-options-outside.tflite": "data outside the flatbuffer: operator 0 of subgraph 0 sets large_custom_options_offset",
	"external-buffer.tflite":        "data outside the flatbuffer: tensor 10 of subgraph 0 sets external_buffer",
	"no-subgraph.tflite":            "the model has no subgraph",
	"wrong-version.tflite":          "interpreter build failed: Model provided is schema version 4 not equal to supported version 3.",
	"unknown-custom-op.tflite":      "allocation failed: status 7, Node number 6 (feov_unregistered) failed to prepare.",
	"short-output.tflite":           "signature L64: after allocation, last_hidden_state holds 32768 bytes, want 98304",
	"unallocated-output.tflite":     "signature L64: after allocation, last_hidden_state has no data",
	"truncated.tflite":              "the verifying load refused the model: The model is not a valid Flatbuffer buffer",
}

// builtHelper is the path of the built feov-embed a passing handshake proves, and the directory it
// was found in; the test ends, skipping or failing as Require does, when there is none.
func builtHelper(t *testing.T) (exe, dir string) {
	t.Helper()
	c := requireEmbed(t)
	exe, err := c.Locate()
	if err != nil {
		t.Fatal(err)
	}
	return exe, filepath.Dir(exe)
}

// refusal starts feov-embed from dir and returns the last non-empty line of the stderr its
// ErrCrashed carries, failing the test unless the helper died during its handshake.
func refusal(t *testing.T, dir string) string {
	t.Helper()
	t.Setenv(nativehelper.EnvDir, dir)
	c, err := nativehelper.New(HelperName)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	err = c.Start()
	var he *nativehelper.Error
	if !errors.As(err, &he) || !errors.Is(err, nativehelper.ErrCrashed) || he.Op != nativehelper.OpHandshake {
		t.Fatalf("the helper started, or failed otherwise: %v; want it to exit during its handshake", err)
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(he.Stderr), "\r\n", "\n"), "\n"), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(err.Error(), last) {
		t.Errorf("the client's error does not carry the helper's last stderr line %q:\n%v", last, err)
	}
	return last
}

// startedOn starts the helper at exe as the client does, with model and the sha256 pin, and an
// empty stdin, and returns the last non-empty line of its stderr, failing the test unless it
// exited 1: a helper that came up would read the empty stdin and exit 0.
func startedOn(t *testing.T, exe string, args ...string) string {
	t.Helper()
	cmd := exec.Command(exe, args...)
	var out, errb bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(""), &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("the helper on %q ended with %v, want exit status 1; stderr:\n%s", args, err, errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("the helper wrote %d bytes to the frame stream before refusing", out.Len())
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(errb.String(), "\r\n", "\n"), "\n"), "\n")
	return lines[len(lines)-1]
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TestEveryRefusedModelNamesItsReason: feov-embed, started on each fixture of testdata/refused with
// the fixture's own sha256, refuses it at startup, before it reads a frame, with the property the
// fixture breaks as the last line of its stderr. The fixtures are held to their SHA256SUMS, and a
// fixture without a reason here, or a reason without a fixture, fails.
func TestEveryRefusedModelNamesItsReason(t *testing.T) {
	exe, _ := builtHelper(t)
	sums, err := os.ReadFile(filepath.Join(refusedDir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			listed[f[1]] = f[0]
		} else if len(f) != 0 {
			t.Fatalf("SHA256SUMS line %q is not <sha256> <file>", line)
		}
	}
	entries, err := os.ReadDir(refusedDir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tflite") {
			files = append(files, e.Name())
		}
	}
	for name := range refusals {
		if !slices.Contains(files, name) {
			t.Errorf("%s has a reason here and no file in %s", name, refusedDir)
		}
	}
	for _, name := range files {
		t.Run(strings.TrimSuffix(name, ".tflite"), func(t *testing.T) {
			want, ok := refusals[name]
			if !ok {
				t.Fatalf("%s has no reason in this test", name)
			}
			model := filepath.Join(refusedDir, name)
			b, err := os.ReadFile(model)
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256Hex(b); sum != listed[name] {
				t.Fatalf("%s's sha256 is %s; SHA256SUMS lists %q", name, sum, listed[name])
			}
			last := startedOn(t, exe, model, listed[name])
			if !strings.HasPrefix(last, `feov-embed: "`) || !strings.Contains(last, want) {
				t.Errorf("the helper's last stderr line is %q; want feov-embed: \"%s…\"", last, want)
			}
		})
	}
}

// TestTheDelegateKnobIsRefused: with NATIVE_HELPER_TEST_NO_DELEGATE=1, feov-embed builds its
// interpreter without the XNNPACK delegate, and its startup plan check refuses the real model,
// naming the first heavy op left outside the delegate (plans/feov-embed-litert.md F-a).
func TestTheDelegateKnobIsRefused(t *testing.T) {
	_, dir := builtHelper(t)
	t.Setenv(noDelegate, "1")
	last := refusal(t, dir)
	if !strings.HasPrefix(last, `feov-embed: "signature `) || !strings.Contains(last, "runs outside the XNNPACK delegate") {
		t.Fatalf("the helper's last stderr line is %q; want the plan check's refusal", last)
	}
	heavy := false
	for _, op := range []string{"FULLY_CONNECTED", "BATCH_MATMUL", "QUANTIZE", "DEQUANTIZE"} {
		heavy = heavy || strings.Contains(last, ": "+op+" (node ")
	}
	if !heavy {
		t.Errorf("the refusal %q names no heavy op", last)
	}
	t.Logf("knob target=%s %s", runtime.GOOS+"-"+runtime.GOARCH, last)
}

// TestAModelThatIsNotThePinIsNotParsed: the client starts feov-embed with the pinned sha256 of its
// model, and a model file of other bytes beside it is refused for its sha256, before it is parsed:
// truncated.tflite, which the verifying load would refuse for itself, is refused naming both
// sha256s and not by the load. The client's ErrCrashed carries the refusal.
func TestAModelThatIsNotThePinIsNotParsed(t *testing.T) {
	exe, _ := builtHelper(t)
	pins := nativehelper.HelperAssets(HelperName)
	if len(pins) != 1 {
		t.Fatalf("feov-embed carries %d asset pins for %s, want one", len(pins), runtime.GOARCH)
	}
	b, err := os.ReadFile(filepath.Join(refusedDir, "truncated.tflite"))
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(exe)), helper, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gte-small.int8.tflite"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	last := refusal(t, dir)
	want := "has sha256 " + sha256Hex(b) + ", and the client pins " + pins[0] + "; the model is not parsed"
	if !strings.HasPrefix(last, `feov-embed: "`) || !strings.Contains(last, want) {
		t.Errorf("the helper's last stderr line is %q; want the sha256 refusal %q", last, want)
	}
	if strings.Contains(last, refusals["truncated.tflite"]) {
		t.Errorf("the model was parsed before its sha256 was checked: %q", last)
	}
}

// TestTheModelIsHashedAsSHA256: feov-embed's own SHA-256 (native/feov-embed/sha256.h) agrees with
// crypto/sha256 on inputs of every padding case: lengths either side of the 55- and 64-byte
// boundaries, past one and two blocks, and the released model. An input started with its Go sha256
// gets past the check (the toy inputs to the verifying load's refusal), and with the pin's last hex
// digit changed it is refused by the check.
func TestTheModelIsHashedAsSHA256(t *testing.T) {
	exe, dir := builtHelper(t)
	tmp := t.TempDir()
	for _, n := range []int{1, 3, 55, 56, 57, 63, 64, 65, 119, 120, 128, 1000} {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i*7 + n)
		}
		model := filepath.Join(tmp, "in"+strconv.Itoa(n))
		if err := os.WriteFile(model, b, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256Hex(b)
		if last := startedOn(t, exe, model, sum); !strings.Contains(last, "the verifying load refused the model") {
			t.Errorf("%d bytes started with their sha256 %s: %q; want the load's refusal, past the check", n, sum, last)
		}
		flipped := []byte(sum)
		flipped[63] = "10"[min(1, int(flipped[63]-'0'))] // another hex digit: 0 for any but 0, 1 for 0
		if last := startedOn(t, exe, model, string(flipped)); !strings.Contains(last, "has sha256 "+sum+", and the client pins "+string(flipped)) {
			t.Errorf("%d bytes started with another sha256: %q; want the check's refusal naming %s", n, last, sum)
		}
	}
	// The released model under its pin: the helper comes up, so the client's own start is the check.
	t.Setenv(nativehelper.EnvDir, dir)
	c, err := nativehelper.New(HelperName)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Start(); err != nil {
		t.Fatalf("the released model under its pin: %v", err)
	}
}

// TestTheHelperRefusesItsStartArguments: feov-embed started without the model's path and pin, or
// with a pin that is not 64 lowercase hex, refuses before it reads anything.
func TestTheHelperRefusesItsStartArguments(t *testing.T) {
	exe, dir := builtHelper(t)
	model := filepath.Join(dir, "gte-small.int8.tflite")
	pin := strings.Repeat("a", 64)
	for _, tc := range []struct {
		args []string
		says string
	}{
		{nil, "started with 0 arguments"},
		{[]string{model}, "started with 1 arguments"},
		{[]string{model, pin, "extra"}, "started with 3 arguments"},
		{[]string{model, strings.ToUpper(pin)}, "is not 64 lowercase hex digits"},
		{[]string{model, pin[:63]}, "is not 64 lowercase hex digits"},
		{[]string{filepath.Join(dir, "no-such-model"), pin}, "could not read the model"},
	} {
		if last := startedOn(t, exe, tc.args...); !strings.Contains(last, tc.says) {
			t.Errorf("started with %q: %q; want a refusal saying %q", tc.args, last, tc.says)
		}
	}
}
