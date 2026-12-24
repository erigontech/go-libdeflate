//go:build libdeflate_vendor

package libdeflate

import (
	_ "github.com/erigontech/go-libdeflate/libdeflate"
	_ "github.com/erigontech/go-libdeflate/libdeflate/lib"
	_ "github.com/erigontech/go-libdeflate/libdeflate/lib/arm"
	_ "github.com/erigontech/go-libdeflate/libdeflate/lib/riscv"
	_ "github.com/erigontech/go-libdeflate/libdeflate/lib/x86"
)
