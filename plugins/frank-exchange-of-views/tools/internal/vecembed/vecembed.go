package vecembed

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

const (
	// HelperName is the binary name of the embedding native helper.
	HelperName = "feov-embed"
	// OpEmbed is the op code for vector embedding.
	OpEmbed nativehelper.Op = 16
	// Dim is the embedding dimension of gte-small.
	Dim = 384
	// MaxIDs bounds one text's token ids, [CLS] and [SEP] included: gte-small's position table.
	// A request carries one text, so it bounds the largest request, which TestEveryEmbedOpFitsTheDeadline
	// times.
	MaxIDs = 512
)

// Ops is the client's op table: every feov-embed op this package sends, by name.
// TestEveryEmbedOpFitsTheDeadline walks it, so an op added here without a largest-request case fails
// that test.
var Ops = map[nativehelper.Op]string{
	OpEmbed: "embed",
}

// Embedder computes dense vector representations of texts.
type Embedder interface {
	Embed(texts []string) ([][]float32, error)
	ModelID() string
	Close() error
}

// ClientEmbedder drives the feov-embed native helper executable.
type ClientEmbedder struct {
	client  *nativehelper.Client
	tok     *Tokenizer
	modelID string
}

// New creates a new ClientEmbedder backed by the feov-embed native helper.
func New() (*ClientEmbedder, error) {
	client, err := nativehelper.New(HelperName)
	if err != nil {
		return nil, err
	}
	digest := nativehelper.HelperDigest(HelperName)
	return &ClientEmbedder{
		client:  client,
		tok:     DefaultTokenizer(),
		modelID: ModelIDFor(digest, runtime.GOOS, runtime.GOARCH),
	}, nil
}

// NewWithClient creates a ClientEmbedder from an already initialized nativehelper.Client.
func NewWithClient(client *nativehelper.Client) *ClientEmbedder {
	digest := nativehelper.HelperDigest(HelperName)
	return &ClientEmbedder{
		client:  client,
		tok:     DefaultTokenizer(),
		modelID: ModelIDFor(digest, runtime.GOOS, runtime.GOARCH),
	}
}

// ModelIDFor is the model id of gte-small int8 run by the feov-embed build whose digest is digest,
// on goos-goarch. The target is part of it because each architecture runs its own XNNPACK kernels
// over the one model file, so the same text need not embed to the same bytes on two targets, and a
// vector cache carried between them is another model's.
func ModelIDFor(digest, goos, goarch string) string {
	return "gte-small-int8@" + digest + "+target@" + goos + "-" + goarch
}

// Default returns the default Embedder backed by the feov-embed native helper.
func Default() (Embedder, error) {
	return New()
}

// ModelID is the id a vector cache is keyed by: the model, the helper build, and the target.
func (c *ClientEmbedder) ModelID() string {
	return c.modelID
}

// Close lets go of the helper: a private child ends, and a shared helper stays for the next command
// (nativehelper's shared.go).
func (c *ClientEmbedder) Close() error {
	return c.client.Close()
}

// Embed encodes texts into L2-normalized 384-dimensional float32 vectors. It sends one text per request:
// other commands wait for the same shared helper, and a search is to wait for a text of each and not for
// a document.
func (c *ClientEmbedder) Embed(texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([][]float32, 0, len(texts))
	for i, text := range texts {
		ids := c.tok.Encode(text)
		idsBytes := make([]byte, len(ids)*8)
		maskBytes := make([]byte, len(ids)*8)
		for j, id := range ids {
			binary.LittleEndian.PutUint64(idsBytes[j*8:(j+1)*8], uint64(id))
			binary.LittleEndian.PutUint64(maskBytes[j*8:(j+1)*8], 1)
		}
		res, err := c.client.Do(OpEmbed, idsBytes, maskBytes)
		if err != nil {
			return nil, err
		}
		if len(res.Result) != 1 {
			return nil, fmt.Errorf("vecembed: helper returned %d fields for text %d, want 1", len(res.Result), i)
		}
		r := res.Result[0]
		if len(r) != Dim*4 {
			return nil, fmt.Errorf("vecembed: text %d result has length %d bytes, want %d", i, len(r), Dim*4)
		}
		vec := make([]float32, Dim)
		for d := range vec {
			vec[d] = math.Float32frombits(binary.LittleEndian.Uint32(r[d*4 : (d+1)*4]))
		}
		out = append(out, vec)
	}
	return out, nil
}

// Cosine computes the cosine similarity between two L2-normalized vectors.
func Cosine(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot float32
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}
