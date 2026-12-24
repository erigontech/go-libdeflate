//go:build go1.24

package libdeflate

import (
	"bytes"
	"testing"
)

func TestDecompressNoAllocs(t *testing.T) {
	c, err := NewCompressor(DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d, err := NewDecompressor()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	for _, tc := range []struct {
		name       string
		bound      func(int) int
		compress   func(dst, src []byte) (int, error)
		decompress func(dst, src []byte) (int, error)
	}{
		{"gzip", c.GzipCompressBound, c.CompressGzip, d.DecompressGzip},
		{"zlib", c.ZlibCompressBound, c.CompressZlib, d.DecompressZlib},
		{"deflate", c.DeflateCompressBound, c.CompressDeflate, d.DecompressDeflate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compressed := make([]byte, tc.bound(len(testData)))
			n, err := tc.compress(compressed, testData)
			if err != nil {
				t.Fatal(err)
			}
			compressed = compressed[:n]
			out := make([]byte, len(testData))
			allocs := testing.AllocsPerRun(100, func() { n, err = tc.decompress(out, compressed) })
			if err != nil || !bytes.Equal(out[:n], testData) {
				t.Fatalf("got (%d, %v), want %d bytes", n, err, len(testData))
			}
			if allocs != 0 {
				t.Errorf("%v allocations per call, want 0", allocs)
			}
		})
	}
}
