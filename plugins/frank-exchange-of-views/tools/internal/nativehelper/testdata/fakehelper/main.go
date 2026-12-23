// Command fakehelper is a native helper written in Go on the Go codec, so the client's tests run
// without a C++ toolchain. Each test builds it with the values it needs:
//
//	-ldflags "-X main.digest=<d> -X main.protocol=<n> -X main.mode=<m> -X main.assets=<a,b>"
//
// assets is the sha256 of each asset it is built to have loaded, comma-separated, in ASSETS order.
// Like a real helper it starts only when its arguments are one <path> <sha256> pair per asset and
// each pair's sha256 is the one it is built for; otherwise it writes the mismatch to the stderr pipe
// and exits 1 before reading a frame.
//
// Like native/frame, it captures each request's diagnostics in the file NATIVE_HELPER_CAPTURE
// names (a temporary file when unset), truncated at the request's start, and answers with that
// file's content bounded by nativehelper.BoundStderr. Its own frame errors go to the stderr pipe.
//
// mode is the misbehaviour, on selftest-stdout and selftest-sleep:
//
//	""             none
//	"crash"        write to the capture, then exit 3
//	"crash-before-capture"
//	               on selftest-sleep, write a line to the stderr pipe and exit 3 before truncating
//	               the capture, so the capture still holds the previous request's diagnostics
//	"flood"        write 1 MiB to the capture, then answer normally
//	"flood-crash"  write 1 MiB to the capture, then a last line to the stderr pipe, then exit 5
//	"garbage"      answer with bytes that are not a frame
//	"wrong-id"     answer with another request id
//	"wrong-op"     answer with another op
//	"no-fields"    answer with no fields
//	"one-field"    answer with the status field alone
//	"empty-status" answer with an empty status field
//	"status-7"     answer with status byte 7
//	"ignore-eof"   keep running after stdin closes
//
// "crash-on-helper-op" exits 3 on any op from nativehelper.FirstHelperOp on, after a good
// handshake: a helper that comes up and then dies on a page.
//
// The handshake is good in every mode but these, each a handshake the client refuses:
//
//	"handshake-no-result"    the status and stderr fields, and no digest
//	"handshake-refused"      status op-error, with the digest as its result
//	"handshake-extra-field"  the digest, then one more field
//
// "refuse-at-start" answers no handshake: it writes its reason to the stderr pipe and exits 1 before
// reading a frame, as a helper that cannot load its model does.
//
// It answers vecembed's embed op as feov-embed's contract states it — one Dim-float32 L2-normalised
// vector per (ids, mask) field pair — with a bag of the text's token ids hashed into the vector, so
// texts sharing words lie close and a ranked search over them has an order to test.
//
// FAKEHELPER_START_LOG, when set, names a file it appends its pid to at each start.
// FAKEHELPER_ARGS_LOG, when set, names a file it writes its arguments to at each start, one a line.
// FAKEHELPER_EMBED_LOG, when set, names a file it appends one line to per embed request: each text's
// token-id count, space-separated, so a test reads how the client cut its batches.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/vecembed"
)

var (
	digest   = "fake"
	protocol = "" // empty: nativehelper.ProtocolVersion. -X sets only a constant-initialised string.
	mode     = ""
	assets   = ""
)

// floodLine is the last line of a flood; the tests look for it.
const floodLine = "fakehelper: the flood's last line\n"

func main() {
	if log := os.Getenv("FAKEHELPER_START_LOG"); log != "" {
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, os.Getpid())
			f.Close()
		}
	}
	v, err := int(nativehelper.ProtocolVersion), error(nil)
	if protocol != "" {
		v, err = strconv.Atoi(protocol)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakehelper: bad protocol version", protocol)
		os.Exit(2)
	}
	if log := os.Getenv("FAKEHELPER_ARGS_LOG"); log != "" {
		if err := os.WriteFile(log, []byte(strings.Join(os.Args[1:], "\n")+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fakehelper: writing the args log:", err)
			os.Exit(2)
		}
	}
	if mode == "refuse-at-start" {
		fmt.Fprintln(os.Stderr, "fakehelper: refusing to start, as built to")
		os.Exit(1)
	}
	if why := checkArgs(os.Args[1:]); why != "" {
		fmt.Fprintln(os.Stderr, "fakehelper:", why)
		os.Exit(1)
	}
	capture, err := openCapture()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakehelper: opening the capture file:", err)
		os.Exit(2)
	}
	for {
		req, err := nativehelper.ReadFrame(os.Stdin)
		if err == io.EOF {
			if mode == "ignore-eof" {
				time.Sleep(time.Hour)
			}
			os.Exit(0)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakehelper:", err)
			os.Exit(4)
		}
		if mode == "crash-before-capture" && req.Op == nativehelper.OpSelftestSleep {
			fmt.Fprintln(os.Stderr, "fakehelper: dying before the capture, as built to")
			os.Exit(3)
		}
		if err := capture.Truncate(0); err != nil {
			fmt.Fprintln(os.Stderr, "fakehelper: truncating the capture file:", err)
			os.Exit(4)
		}
		if _, err := capture.Seek(0, io.SeekStart); err != nil {
			fmt.Fprintln(os.Stderr, "fakehelper: rewinding the capture file:", err)
			os.Exit(4)
		}
		resp := answer(req, capture)
		if resp == nil {
			continue
		}
		if err := nativehelper.WriteFrame(os.Stdout, nativehelper.Frame{Version: uint16(v), Op: req.Op + opShift(req.Op), ID: req.ID + idShift(req.Op), Fields: resp}); err != nil {
			fmt.Fprintln(os.Stderr, "fakehelper: writing a frame:", err)
			os.Exit(5)
		}
	}
}

// checkArgs is why args are not one <path> <sha256> pair per built-in asset sha256, each pair's
// sha256 the one it is built for, or "" when they are.
func checkArgs(args []string) string {
	var want []string
	if assets != "" {
		want = strings.Split(assets, ",")
	}
	if len(args) != 2*len(want) {
		return fmt.Sprintf("%d arguments, want a <path> <sha256> pair for each of %d assets", len(args), len(want))
	}
	for i, sha := range want {
		if got := args[2*i+1]; got != sha {
			return fmt.Sprintf("%s has sha256 %s, and the client pins %s", args[2*i], sha, got)
		}
	}
	return ""
}

func openCapture() (*os.File, error) {
	if p := os.Getenv(nativehelper.EnvCapture); p != "" {
		return os.OpenFile(p, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	}
	return os.CreateTemp("", "fakehelper-capture-")
}

func idShift(op nativehelper.Op) uint32 {
	if mode == "wrong-id" && op != nativehelper.OpHandshake {
		return 1
	}
	return 0
}

func opShift(op nativehelper.Op) nativehelper.Op {
	if mode == "wrong-op" && op != nativehelper.OpHandshake {
		return 1
	}
	return 0
}

// answer runs one request with diag as its stderr and returns the response's fields, or nil
// when the mode writes something other than a frame.
func answer(req nativehelper.Frame, diag *os.File) [][]byte {
	status, result := byte(nativehelper.StatusOK), [][]byte{}
	if mode == "crash-on-helper-op" && req.Op >= nativehelper.FirstHelperOp {
		fmt.Fprintln(diag, "fakehelper: crashing on a helper op as built to")
		os.Exit(3)
	}
	misbehave := req.Op == nativehelper.OpSelftestStdout || req.Op == nativehelper.OpSelftestSleep
	if misbehave {
		switch mode {
		case "crash":
			fmt.Fprintln(diag, "fakehelper: crashing as built to")
			os.Exit(3)
		case "flood", "flood-crash":
			line := strings.Repeat("x", 1023) + "\n"
			diag.WriteString(strings.Repeat(line, 1024))
			diag.WriteString(floodLine)
			if mode == "flood-crash" {
				fmt.Fprintln(os.Stderr, "fakehelper: writing a frame failed, as built to")
				os.Exit(5)
			}
		case "garbage":
			os.Stdout.Write([]byte("this is not a frame header"))
			return nil
		case "no-fields":
			return [][]byte{}
		case "one-field":
			return [][]byte{{byte(nativehelper.StatusOK)}}
		case "empty-status":
			return [][]byte{{}, {}}
		case "status-7":
			return [][]byte{{7}, {}}
		}
	}
	switch req.Op {
	case nativehelper.OpHandshake:
		result = [][]byte{[]byte(digest)}
		switch mode {
		case "handshake-no-result":
			result = nil
		case "handshake-refused":
			status = byte(nativehelper.StatusOpError)
		case "handshake-extra-field":
			result = append(result, []byte("extra"))
		}
	case nativehelper.OpSelftestStdout:
		fmt.Fprint(diag, "printf\ncout\nfwrite\nwrite1\n")
		all := make([]byte, 256)
		for i := range all {
			all[i] = byte(i)
		}
		result = [][]byte{all}
	case nativehelper.OpSelftestSleep:
		if len(req.Fields) != 1 || len(req.Fields[0]) != 4 {
			status, result = byte(nativehelper.StatusOpError), [][]byte{[]byte("selftest-sleep takes one 4-byte field")}
			break
		}
		time.Sleep(time.Duration(binary.LittleEndian.Uint32(req.Fields[0])) * time.Millisecond)
	case vecembed.OpEmbed:
		if len(req.Fields)%2 != 0 {
			status, result = byte(nativehelper.StatusOpError), [][]byte{[]byte("embed takes (ids, mask) field pairs")}
			break
		}
		logEmbed(req.Fields)
		for i := 0; i < len(req.Fields); i += 2 {
			result = append(result, embed(req.Fields[i]))
		}
	default:
		status, result = byte(nativehelper.StatusUnknownOp), [][]byte{[]byte(req.Op.String())}
	}
	return append([][]byte{{status}, captured(diag)}, result...)
}

// logEmbed appends the request's per-text id counts to FAKEHELPER_EMBED_LOG, when set.
func logEmbed(fields [][]byte) {
	p := os.Getenv("FAKEHELPER_EMBED_LOG")
	if p == "" {
		return
	}
	counts := make([]string, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		counts = append(counts, strconv.Itoa(len(fields[i])/8))
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakehelper: opening the embed log:", err)
		os.Exit(4)
	}
	fmt.Fprintln(f, strings.Join(counts, " "))
	f.Close()
}

// captured is the request's capture, bounded as native/frame bounds it.
func captured(diag *os.File) []byte {
	if _, err := diag.Seek(0, io.SeekStart); err != nil {
		return []byte("fakehelper: rewinding the capture file: " + err.Error())
	}
	var b bytes.Buffer
	if _, err := io.Copy(&b, diag); err != nil {
		return []byte("fakehelper: reading the capture file: " + err.Error())
	}
	return nativehelper.BoundStderr(b.Bytes(), 0)
}

// embed is one text's vector: its little-endian int64 token ids hashed into vecembed.Dim buckets,
// skipping the [CLS] and [SEP] every text carries, L2-normalised.
func embed(ids []byte) []byte {
	v := make([]float64, vecembed.Dim)
	for j := 0; j+8 <= len(ids); j += 8 {
		id := binary.LittleEndian.Uint64(ids[j:])
		if id == 101 || id == 102 {
			continue
		}
		v[(id*2654435761)%uint64(vecembed.Dim)]++
	}
	var n float64
	for _, x := range v {
		n += x * x
	}
	n = math.Sqrt(n)
	out := make([]byte, 4*vecembed.Dim)
	for d, x := range v {
		if n > 0 {
			x /= n
		}
		binary.LittleEndian.PutUint32(out[4*d:], math.Float32bits(float32(x)))
	}
	return out
}
