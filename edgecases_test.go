package libdeflate

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"io"
	"testing"
)

// Compressing empty input must yield a valid, decodable stream — not zero
// bytes. Previously the compress methods short-circuited empty input to
// (0, nil), so GzipCompress(nil) returned an empty slice that a standard gzip
// decoder rejects as truncated. We decode with the stdlib here specifically to
// prove the output is a conformant stream, not just something this library can
// read back.
func TestEmptyGzipIsValidStandardStream(t *testing.T) {
	compressed, err := GzipCompress(nil, DefaultCompression)
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if len(compressed) == 0 {
		t.Fatal("empty input compressed to zero bytes; not a valid gzip stream")
	}
	r, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("stdlib gzip.NewReader rejected our output: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib gzip read: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("decoded %d bytes, want 0", len(got))
	}
}

func TestEmptyZlibIsValidStandardStream(t *testing.T) {
	compressed, err := ZlibCompress(nil, DefaultCompression)
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if len(compressed) == 0 {
		t.Fatal("empty input compressed to zero bytes; not a valid zlib stream")
	}
	r, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("stdlib zlib.NewReader rejected our output: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib zlib read: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("decoded %d bytes, want 0", len(got))
	}
}

func TestEmptyDeflateIsValidStandardStream(t *testing.T) {
	c, err := NewCompressor(DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	dst := make([]byte, c.DeflateCompressBound(0))
	n, err := c.CompressDeflate(dst, nil)
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if n == 0 {
		t.Fatal("empty input compressed to zero bytes; not a valid DEFLATE stream")
	}
	r := flate.NewReader(bytes.NewReader(dst[:n]))
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib flate read rejected our output: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("decoded %d bytes, want 0", len(got))
	}
}

// An empty dst is too small for any output except the empty stream's.
func TestZeroLengthDst(t *testing.T) {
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
		helper     func(src []byte, maxOutLen int) ([]byte, error)
	}{
		{"gzip", c.GzipCompressBound, c.CompressGzip, d.DecompressGzip, GzipDecompress},
		{"zlib", c.ZlibCompressBound, c.CompressZlib, d.DecompressZlib, ZlibDecompress},
		{"deflate", c.DeflateCompressBound, c.CompressDeflate, d.DecompressDeflate, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, src := range [][]byte{nil, testData} {
				if _, err := tc.compress(nil, src); err == nil {
					t.Errorf("compress %d bytes: expected error, got nil", len(src))
				}
				compressed := make([]byte, tc.bound(len(src)))
				n, err := tc.compress(compressed, src)
				if err != nil {
					t.Fatal(err)
				}
				compressed = compressed[:n]

				n, err = tc.decompress(nil, compressed)
				if wantErr := len(src) > 0; n != 0 || (err != nil) != wantErr {
					t.Errorf("decompress to %d bytes: got (%d, %v), want error: %v", len(src), n, err, wantErr)
				}
				if tc.helper == nil {
					continue
				}
				out, err := tc.helper(compressed, 0)
				if wantErr := len(src) > 0; len(out) != 0 || (err != nil) != wantErr {
					t.Errorf("helper to %d bytes: got (%d, %v), want error: %v", len(src), len(out), err, wantErr)
				}
			}
		})
	}
}

func TestBufferInsideStructWithPointers(t *testing.T) {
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

	type record struct {
		next *record
		buf  [512]byte
	}
	for _, tc := range []struct {
		name       string
		compress   func(dst, src []byte) (int, error)
		decompress func(dst, src []byte) (int, error)
	}{
		{"gzip", c.CompressGzip, d.DecompressGzip},
		{"zlib", c.CompressZlib, d.DecompressZlib},
		{"deflate", c.CompressDeflate, d.DecompressDeflate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain, compressed, out := &record{next: &record{}}, &record{next: &record{}}, &record{next: &record{}}
			copy(plain.buf[:], testData)
			n, err := tc.compress(compressed.buf[:], plain.buf[:len(testData)])
			if err != nil {
				t.Fatal(err)
			}
			n, err = tc.decompress(out.buf[:], compressed.buf[:n])
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out.buf[:n], testData) {
				t.Fatal("round-trip mismatch")
			}
		})
	}
}

func TestDecompressEmptySrc(t *testing.T) {
	d, err := NewDecompressor()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, tc := range []struct {
		name       string
		decompress func(dst, src []byte) (int, error)
	}{
		{"gzip", d.DecompressGzip},
		{"zlib", d.DecompressZlib},
		{"deflate", d.DecompressDeflate},
	} {
		for _, dst := range [][]byte{nil, make([]byte, 100)} {
			if n, err := tc.decompress(dst, nil); err == nil {
				t.Errorf("%s into %d bytes: got (%d, nil), want an error", tc.name, len(dst), n)
			}
		}
	}
}

func TestDecompressTrailingBytes(t *testing.T) {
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

	src := []byte("hello")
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
			stream := make([]byte, tc.bound(len(src)))
			n, err := tc.compress(stream, src)
			if err != nil {
				t.Fatal(err)
			}
			for _, tail := range []string{"\x00", "garbage", "\x1f\x8b"} {
				got, err := tc.decompress(make([]byte, 64), append(stream[:n:n], tail...))
				if err == nil {
					t.Errorf("tail %q: got (%d, nil), want an error", tail, got)
				}
			}
		})
	}

	t.Run("ZlibDecompress", func(t *testing.T) {
		compressed, err := ZlibCompress(src, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := ZlibDecompress(append(compressed, "garbage"...), 64); err == nil {
			t.Errorf("got (%q, nil), want an error", out)
		}
	})
}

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

func TestGzipDecompressMembers(t *testing.T) {
	member := func(s string) string {
		out, err := GzipCompress([]byte(s), DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	first, second, empty := member("first "), member("second"), member("")
	for _, tc := range []struct {
		name, src string
	}{
		{"one", first},
		{"two", first + second},
		{"empty between", first + empty + second},
		{"empty last", first + empty},
		{"garbage after", first + "garbage after the member"},
		{"zeros after", first + string(make([]byte, 32))},
		{"cut second", first + second[:len(second)-1]},
		{"cut header", first + second[:1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want []byte
			r, wantErr := gzip.NewReader(bytes.NewReader([]byte(tc.src)))
			if wantErr == nil {
				want, wantErr = io.ReadAll(r)
			}
			got, err := GzipDecompress([]byte(tc.src), len("first second"))
			if (err != nil) != (wantErr != nil) {
				t.Fatalf("got (%q, %v), compress/gzip gives (%q, %v)", got, err, want, wantErr)
			}
			if err == nil && !bytes.Equal(got, want) {
				t.Fatalf("got %q, compress/gzip gives %q", got, want)
			}
		})
	}
	if out, err := GzipDecompress([]byte(first+second), len("first secon")); err == nil {
		t.Errorf("short dst: got (%q, nil), want an error", out)
	}
}

func TestUseAfterClose(t *testing.T) {
	c, err := NewCompressor(DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewDecompressor()
	if err != nil {
		t.Fatal(err)
	}
	compressed := func(compress func(dst, src []byte) (int, error)) []byte {
		dst := make([]byte, 1024)
		n, err := compress(dst, testData)
		if err != nil {
			t.Fatal(err)
		}
		return dst[:n]
	}
	gzipped, zlibbed, deflated := compressed(c.CompressGzip), compressed(c.CompressZlib), compressed(c.CompressDeflate)
	c.Close()
	c.Close()
	d.Close()
	d.Close()

	for _, tc := range []struct {
		name string
		call func(dst, src []byte) (int, error)
		src  []byte
	}{
		{"CompressGzip", c.CompressGzip, testData},
		{"CompressZlib", c.CompressZlib, testData},
		{"CompressDeflate", c.CompressDeflate, testData},
		{"DecompressGzip", d.DecompressGzip, gzipped},
		{"DecompressZlib", d.DecompressZlib, zlibbed},
		{"DecompressDeflate", d.DecompressDeflate, deflated},
	} {
		if _, err := tc.call(make([]byte, 1024), tc.src); err != errClosed {
			t.Errorf("%s: got error %v, want %v", tc.name, err, errClosed)
		}
	}
}
