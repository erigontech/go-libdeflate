package libdeflate

import (
	"bytes"
	"math"
	"math/rand"
	"runtime"
	"sync"
	"testing"
)

func setPoolCapacity(t *testing.T, n int) {
	PoolCapacity, poolsOnce = n, sync.Once{}
	t.Cleanup(func() { PoolCapacity, poolsOnce = 0, sync.Once{} })
}

func TestPoolFreesSurplusContexts(t *testing.T) {
	setPoolCapacity(t, 1)

	var cs [3]*Compressor
	var ds [3]*Decompressor
	for i := range cs {
		var err error
		if cs[i], err = getCompressor(DefaultCompression); err != nil {
			t.Fatal(err)
		}
		if ds[i], err = getDecompressor(); err != nil {
			t.Fatal(err)
		}
	}
	for i := range cs {
		putCompressor(DefaultCompression, cs[i])
		putDecompressor(ds[i])
	}

	if n, m := len(compressorPools[DefaultCompression]), len(decompressorPool); n != 1 || m != 1 {
		t.Fatalf("pools keep %d compressors and %d decompressors, want 1 and 1", n, m)
	}
	for i := range cs {
		if pooled := i == 0; (cs[i].c != nil) != pooled || (ds[i].d != nil) != pooled {
			t.Errorf("context %d: want it open: %v", i, pooled)
		}
	}
	for i := 0; i < 2; i++ {
		compressed, err := GzipCompress(testData, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		out, err := GzipDecompress(compressed, len(testData))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, testData) {
			t.Fatal("round-trip mismatch")
		}
	}
}

func TestPoolAutoCapacity(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	for _, tc := range []struct{ procs, capacity int }{{1, 4}, {8, 16}, {64, 32}} {
		runtime.GOMAXPROCS(tc.procs)
		setPoolCapacity(t, 0)
		poolsOnce.Do(initPools)
		if got := cap(decompressorPool); got != tc.capacity {
			t.Errorf("GOMAXPROCS=%d: decompressor pool capacity %d, want %d", tc.procs, got, tc.capacity)
		}
		if got := cap(compressorPools[9]); got != tc.capacity {
			t.Errorf("GOMAXPROCS=%d: level 9 pool capacity %d, want %d", tc.procs, got, tc.capacity)
		}
		if got := cap(compressorPools[10]); got != 4 {
			t.Errorf("GOMAXPROCS=%d: level 10 pool capacity %d, want 4", tc.procs, got)
		}
	}
}

// The pooled convenience helpers must stay correct under concurrent use across
// multiple compression levels: each goroutine must get a compressor/decompressor
// it alone owns for the duration of the call, and round-trips must match.
func TestConvenienceHelpersConcurrent(t *testing.T) {
	data := bytes.Repeat(testData, 4)
	levels := []int{1, DefaultCompression, MaxCompression}

	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			level := levels[g%len(levels)]
			for i := 0; i < 200; i++ {
				comp, err := GzipCompress(data, level)
				if err != nil {
					t.Errorf("compress: %v", err)
					return
				}
				out, err := GzipDecompress(comp, len(data))
				if err != nil {
					t.Errorf("decompress: %v", err)
					return
				}
				if !bytes.Equal(out, data) {
					t.Error("round-trip mismatch")
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

func BenchmarkGzipCompressOneShotSerial(b *testing.B) {
	data := bytes.Repeat(testData, 8)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := GzipCompress(data, DefaultCompression); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGzipCompressOneShotParallel(b *testing.B) {
	data := bytes.Repeat(testData, 8)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := GzipCompress(data, DefaultCompression); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestOneShotDecompressAllocatesDecodedSize(t *testing.T) {
	for _, tc := range []struct {
		name       string
		compress   func(src []byte, level int) ([]byte, error)
		decompress func(src []byte, maxOutLen int) ([]byte, error)
		maxCap     int
	}{
		{"gzip", GzipCompress, GzipDecompress, len(testData)},
		{"zlib", ZlibCompress, ZlibDecompress, maxDeflateRatio * 256},
	} {
		compressed, err := tc.compress(testData, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		out, err := tc.decompress(compressed, 64<<20)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, testData) {
			t.Fatalf("%s: round-trip mismatch", tc.name)
		}
		if cap(out) > tc.maxCap {
			t.Errorf("%s: %d bytes decoded into a buffer of %d, want at most %d", tc.name, len(out), cap(out), tc.maxCap)
		}
	}
}

func TestOneShotDecompressMaxRatio(t *testing.T) {
	zeros := make([]byte, 1<<20)
	for _, tc := range []struct {
		name       string
		compress   func(src []byte, level int) ([]byte, error)
		decompress func(src []byte, maxOutLen int) ([]byte, error)
	}{
		{"gzip", GzipCompress, GzipDecompress},
		{"zlib", ZlibCompress, ZlibDecompress},
	} {
		compressed, err := tc.compress(zeros, MaxCompression)
		if err != nil {
			t.Fatal(err)
		}
		out, err := tc.decompress(compressed, 2*len(zeros))
		if err != nil || !bytes.Equal(out, zeros) {
			t.Errorf("%s: %d bytes from %d, error %v, want %d bytes", tc.name, len(out), len(compressed), err, len(zeros))
		}
		if _, err := tc.decompress(compressed, len(zeros)-1); err == nil {
			t.Errorf("%s: want an error when maxOutLen is one byte short", tc.name)
		}
	}
}

func TestGzipDecompressSmallLastMember(t *testing.T) {
	big, err := GzipCompress(bytes.Repeat(testData, 100), DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	small, err := GzipCompress([]byte("x"), DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	src, want := append(big, small...), append(bytes.Repeat(testData, 100), 'x')
	for _, maxOutLen := range []int{1 << 20, math.MaxInt} {
		out, err := GzipDecompress(src, maxOutLen)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, want) {
			t.Fatalf("got %d bytes, want the %d bytes of both members", len(out), len(want))
		}
	}
}

func TestOneShotDecompressExtremeLimits(t *testing.T) {
	for _, tc := range []struct {
		name       string
		compress   func(src []byte, level int) ([]byte, error)
		decompress func(src []byte, maxOutLen int) ([]byte, error)
	}{
		{"gzip", GzipCompress, GzipDecompress},
		{"zlib", ZlibCompress, ZlibDecompress},
	} {
		compressed, err := tc.compress(testData, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		empty, err := tc.compress(nil, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		for _, src := range [][]byte{compressed, empty} {
			if _, err := tc.decompress(src, -1); err == nil {
				t.Errorf("%s: want an error for a negative maxOutLen and %d bytes of input", tc.name, len(src))
			}
		}
		if out, err := tc.decompress(compressed, math.MaxInt); err != nil || !bytes.Equal(out, testData) {
			t.Errorf("%s: %d bytes, error %v with maxOutLen MaxInt", tc.name, len(out), err)
		}
		if _, err := tc.decompress(make([]byte, 18), math.MaxInt); err == nil {
			t.Errorf("%s: want an error for bad data with maxOutLen MaxInt", tc.name)
		}
	}
}

func TestGzipDecompressAllocationBound(t *testing.T) {
	member := func(src []byte) []byte {
		out, err := GzipCompress(src, DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const limit = 1 << 20
	random := make([]byte, limit-1)
	rand.New(rand.NewSource(1)).Read(random)
	badChecksum := member(random[:limit/4])
	badChecksum[len(badChecksum)-8] ^= 1

	for _, tc := range []struct {
		name    string
		src     []byte
		wantErr bool
		max     uint64
	}{
		{"bad checksum", badChecksum, true, limit / 2},
		{"last member almost fills the limit", append(member([]byte("x")), member(random)...), false, limit * 5 / 4},
	} {
		if _, err := GzipDecompress(tc.src, limit); (err != nil) != tc.wantErr {
			t.Errorf("%s: got error %v, want an error: %v", tc.name, err, tc.wantErr)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		GzipDecompress(tc.src, limit) //nolint:errcheck
		runtime.ReadMemStats(&after)
		if got := after.TotalAlloc - before.TotalAlloc; got > tc.max {
			t.Errorf("%s: allocated %d bytes, want at most %d", tc.name, got, tc.max)
		}
	}
}
