package libdeflate

import (
	"fmt"
	"runtime"
	"sync"
)

// PoolCapacity is the max number of idle contexts that the convenience helpers
// keep per pool. There is one pool per compression level and one for decompressors.
// Idle contexts are never freed. Zero or less means auto: 2*GOMAXPROCS clamped to
// [4, 32], and 4 for levels 10-12, where one compressor takes about 9 MB.
// It is read once, so set it before the first call of a helper.
var PoolCapacity int

var (
	poolsOnce        sync.Once
	compressorPools  [MaxCompression + 1]chan *Compressor
	decompressorPool chan *Decompressor
)

func initPools() {
	capacity := PoolCapacity
	if PoolCapacity <= 0 {
		capacity = min(max(2*runtime.GOMAXPROCS(0), 4), 32)
	}
	decompressorPool = make(chan *Decompressor, capacity)
	for level := range compressorPools {
		if PoolCapacity <= 0 && level >= 10 {
			capacity = 4
		}
		compressorPools[level] = make(chan *Compressor, capacity)
	}
}

func getCompressor(level int) (*Compressor, error) {
	if level < 1 || level > MaxCompression {
		return nil, fmt.Errorf("libdeflate: compression level must be between 1 and %d, got %d", MaxCompression, level)
	}
	poolsOnce.Do(initPools)
	select {
	case c := <-compressorPools[level]:
		return c, nil
	default:
		return NewCompressor(level)
	}
}

func putCompressor(level int, c *Compressor) {
	select {
	case compressorPools[level] <- c:
	default:
		c.Close()
	}
}

func getDecompressor() (*Decompressor, error) {
	poolsOnce.Do(initPools)
	select {
	case d := <-decompressorPool:
		return d, nil
	default:
		return NewDecompressor()
	}
}

func putDecompressor(d *Decompressor) {
	select {
	case decompressorPool <- d:
	default:
		d.Close()
	}
}
