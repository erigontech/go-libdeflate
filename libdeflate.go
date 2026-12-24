// Package libdeflate provides Go bindings for the libdeflate C library.
// The C sources are bundled in this module — no system libdeflate.so required.
//
// libdeflate is a heavily optimized library for DEFLATE/zlib/gzip compression
// and decompression. See: https://github.com/ebiggers/libdeflate
package libdeflate

/*
#cgo CFLAGS: -I./libdeflate
#cgo CFLAGS: -I./libdeflate/lib
#cgo CFLAGS: -std=gnu11

#include "libdeflate/libdeflate.h"
#include <stdlib.h>

typedef struct {
	enum libdeflate_result result;
	size_t in, out;
} decompress_result;

#define DECOMPRESS_HELPER(format) \
static inline decompress_result \
decompress_##format(struct libdeflate_decompressor *d, \
		    const void *in, size_t in_len, void *out, size_t out_len) \
{ \
	decompress_result r = { 0 }; \
\
	r.result = libdeflate_##format##_decompress_ex(d, in, in_len, out, out_len, &r.in, &r.out); \
	return r; \
}

DECOMPRESS_HELPER(gzip)
DECOMPRESS_HELPER(zlib)
DECOMPRESS_HELPER(deflate)
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"
)

// DefaultCompression is the default compression level (6).
const DefaultCompression = 6

// MaxCompression is the maximum compression level (12).
const MaxCompression = 12

// Compressor wraps a libdeflate_compressor.
type Compressor struct {
	c *C.struct_libdeflate_compressor
}

// Decompressor wraps a libdeflate_decompressor.
type Decompressor struct {
	d *C.struct_libdeflate_decompressor
}

// NewCompressor allocates a new compressor with the given compression level (1-12).
// Use DefaultCompression (6) for a balanced trade-off.
func NewCompressor(level int) (*Compressor, error) {
	if level < 1 || level > 12 {
		return nil, fmt.Errorf("libdeflate: compression level must be between 1 and 12, got %d", level)
	}
	c := C.libdeflate_alloc_compressor(C.int(level))
	if c == nil {
		return nil, errors.New("libdeflate: failed to allocate compressor")
	}
	return &Compressor{c: c}, nil
}

// Close frees the compressor.
func (c *Compressor) Close() {
	if c.c != nil {
		C.libdeflate_free_compressor(c.c)
		c.c = nil
	}
}

// NewDecompressor allocates a new decompressor.
func NewDecompressor() (*Decompressor, error) {
	d := C.libdeflate_alloc_decompressor()
	if d == nil {
		return nil, errors.New("libdeflate: failed to allocate decompressor")
	}
	return &Decompressor{d: d}, nil
}

// Close frees the decompressor.
func (d *Decompressor) Close() {
	if d.d != nil {
		C.libdeflate_free_decompressor(d.d)
		d.d = nil
	}
}

var (
	emptyBuf  [1]byte
	errClosed = errors.New("libdeflate: context is closed")
)

func nonEmpty(b []byte) []byte {
	if len(b) == 0 {
		return emptyBuf[:]
	}
	return b
}

// --- Deflate (raw) ---

// CompressDeflate compresses src into dst using raw DEFLATE format.
// dst must be large enough; use DeflateCompressBound to get the upper bound.
// Returns the number of bytes written, or an error if dst is too small.
//
// An empty src is compressed to a valid (non-empty) empty DEFLATE stream, not
// to zero bytes — zero bytes is not a decodable DEFLATE stream.
func (c *Compressor) CompressDeflate(dst, src []byte) (int, error) {
	if c.c == nil {
		return 0, errClosed
	}
	if len(dst) == 0 {
		return 0, errors.New("libdeflate: deflate compress failed: output buffer too small")
	}
	n := C.libdeflate_deflate_compress(
		c.c,
		unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
		unsafe.Pointer(&dst[0]), C.size_t(len(dst)),
	)
	if n == 0 {
		return 0, errors.New("libdeflate: deflate compress failed: output buffer too small")
	}
	return int(n), nil
}

// DeflateCompressBound returns the maximum compressed size for srcLen bytes.
func (c *Compressor) DeflateCompressBound(srcLen int) int {
	return int(C.libdeflate_deflate_compress_bound(c.c, C.size_t(srcLen)))
}

// DecompressDeflate decompresses a raw DEFLATE stream.
// Returns actual bytes written.
func (d *Decompressor) DecompressDeflate(dst []byte, src []byte) (int, error) {
	if d.d == nil {
		return 0, errClosed
	}
	r := C.decompress_deflate(
		d.d,
		unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
		unsafe.Pointer(&nonEmpty(dst)[0]), C.size_t(len(dst)),
	)
	if r.result != C.LIBDEFLATE_SUCCESS {
		return 0, fmt.Errorf("libdeflate: deflate decompress failed: %d", int(r.result))
	}
	if int(r.in) != len(src) {
		return 0, errors.New("libdeflate: deflate decompress failed: trailing bytes after the stream")
	}
	return int(r.out), nil
}

// --- Gzip ---

// CompressGzip compresses src into dst using the gzip format.
//
// An empty src is compressed to a valid (non-empty) gzip stream, not to zero
// bytes — a standard gzip decoder rejects zero bytes as truncated input.
func (c *Compressor) CompressGzip(dst, src []byte) (int, error) {
	if c.c == nil {
		return 0, errClosed
	}
	if len(dst) == 0 {
		return 0, errors.New("libdeflate: gzip compress failed: output buffer too small")
	}
	n := C.libdeflate_gzip_compress(
		c.c,
		unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
		unsafe.Pointer(&dst[0]), C.size_t(len(dst)),
	)
	if n == 0 {
		return 0, errors.New("libdeflate: gzip compress failed: output buffer too small")
	}
	return int(n), nil
}

// GzipCompressBound returns the maximum gzip-compressed size for srcLen bytes.
func (c *Compressor) GzipCompressBound(srcLen int) int {
	return int(C.libdeflate_gzip_compress_bound(c.c, C.size_t(srcLen)))
}

// DecompressGzip decompresses a gzip stream.
// Returns actual bytes written.
func (d *Decompressor) DecompressGzip(dst []byte, src []byte) (int, error) {
	if d.d == nil {
		return 0, errClosed
	}
	written := 0
	for {
		out := dst[written:]
		member := C.decompress_gzip(
			d.d,
			unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
			unsafe.Pointer(&nonEmpty(out)[0]), C.size_t(len(out)),
		)
		if member.result == C.LIBDEFLATE_INSUFFICIENT_SPACE {
			return 0, errGzipSpace
		}
		if member.result != C.LIBDEFLATE_SUCCESS {
			return 0, fmt.Errorf("libdeflate: gzip decompress failed: %d", int(member.result))
		}
		written += int(member.out)
		src = src[member.in:]
		if len(src) == 0 {
			return written, nil
		}
	}
}

// --- Zlib ---

// CompressZlib compresses src into dst using the zlib format.
//
// An empty src is compressed to a valid (non-empty) zlib stream, not to zero
// bytes — a standard zlib decoder rejects zero bytes as truncated input.
func (c *Compressor) CompressZlib(dst, src []byte) (int, error) {
	if c.c == nil {
		return 0, errClosed
	}
	if len(dst) == 0 {
		return 0, errors.New("libdeflate: zlib compress failed: output buffer too small")
	}
	n := C.libdeflate_zlib_compress(
		c.c,
		unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
		unsafe.Pointer(&dst[0]), C.size_t(len(dst)),
	)
	if n == 0 {
		return 0, errors.New("libdeflate: zlib compress failed: output buffer too small")
	}
	return int(n), nil
}

// ZlibCompressBound returns the maximum zlib-compressed size for srcLen bytes.
func (c *Compressor) ZlibCompressBound(srcLen int) int {
	return int(C.libdeflate_zlib_compress_bound(c.c, C.size_t(srcLen)))
}

// DecompressZlib decompresses a zlib stream.
// Returns actual bytes written.
func (d *Decompressor) DecompressZlib(dst []byte, src []byte) (int, error) {
	if d.d == nil {
		return 0, errClosed
	}
	r := C.decompress_zlib(
		d.d,
		unsafe.Pointer(&nonEmpty(src)[0]), C.size_t(len(src)),
		unsafe.Pointer(&nonEmpty(dst)[0]), C.size_t(len(dst)),
	)
	if r.result != C.LIBDEFLATE_SUCCESS {
		return 0, fmt.Errorf("libdeflate: zlib decompress failed: %d", int(r.result))
	}
	if int(r.in) != len(src) {
		return 0, errors.New("libdeflate: zlib decompress failed: trailing bytes after the stream")
	}
	return int(r.out), nil
}

// --- Convenience helpers ---

const (
	gzipMinSize     = 18
	maxDeflateRatio = 1032
)

var (
	errGzipSpace     = errors.New("libdeflate: gzip decompress failed: output buffer too small")
	errNegativeLimit = errors.New("libdeflate: negative maxOutLen")
)

func maxDecodedSize(src []byte, maxOutLen int) int {
	if len(src) < maxOutLen/maxDeflateRatio {
		return maxDeflateRatio * len(src)
	}
	return maxOutLen
}

// GzipCompress compresses src and returns the gzip-compressed bytes.
func GzipCompress(src []byte, level int) ([]byte, error) {
	c, err := getCompressor(level)
	if err != nil {
		return nil, err
	}
	defer putCompressor(level, c)
	dst := make([]byte, c.GzipCompressBound(len(src)))
	n, err := c.CompressGzip(dst, src)
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
}

// GzipDecompress decompresses a gzip stream, assuming the uncompressed size
// is at most maxOutLen bytes.
func GzipDecompress(src []byte, maxOutLen int) ([]byte, error) {
	if maxOutLen < 0 {
		return nil, errNegativeLimit
	}
	d, err := getDecompressor()
	if err != nil {
		return nil, err
	}
	defer putDecompressor(d)
	limit := maxDecodedSize(src, maxOutLen)
	size := limit
	if len(src) >= gzipMinSize {
		if trailer := binary.LittleEndian.Uint32(src[len(src)-4:]); int64(trailer) <= int64(limit/2) {
			size = int(trailer)
		}
	}
	dst := make([]byte, size)
	n, err := d.DecompressGzip(dst, src)
	if errors.Is(err, errGzipSpace) && size < limit {
		dst = make([]byte, limit)
		n, err = d.DecompressGzip(dst, src)
	}
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
}

// ZlibCompress compresses src and returns the zlib-compressed bytes.
func ZlibCompress(src []byte, level int) ([]byte, error) {
	c, err := getCompressor(level)
	if err != nil {
		return nil, err
	}
	defer putCompressor(level, c)
	dst := make([]byte, c.ZlibCompressBound(len(src)))
	n, err := c.CompressZlib(dst, src)
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
}

// ZlibDecompress decompresses a zlib stream.
func ZlibDecompress(src []byte, maxOutLen int) ([]byte, error) {
	if maxOutLen < 0 {
		return nil, errNegativeLimit
	}
	d, err := getDecompressor()
	if err != nil {
		return nil, err
	}
	defer putDecompressor(d)
	dst := make([]byte, maxDecodedSize(src, maxOutLen))
	n, err := d.DecompressZlib(dst, src)
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
}
