//go:build !js

package main

import (
	"bytes"
	"compress/gzip"
	"testing"
)

// The most the island's program may weigh, built as the web guide builds it. The guide promises a
// page that arrives in under two seconds on a 10 Mbit/s line once a host compresses it; these
// leave room for the program to grow a little and fail when a change drags in a large dependency
// or a whole font again. Go 1.27's runtime made every WebAssembly program about 14 % larger than
// 1.26's, with no change of ours, so the limits rose from 7 000 000 and 2 000 000 with it.
const (
	islandMostBytes           = 8_000_000
	islandMostCompressedBytes = 2_200_000 // 1.76 s at 10 Mbit/s
)

// The island's page stays light enough to load quickly: a regression in its size shows here, not
// in a visitor's wait.
func TestTheIslandStaysSmallEnoughToLoadQuickly(test *testing.T) {
	if testing.Short() {
		test.Skip("builds the island for the browser")
	}
	program, compressed := islandSizes(test)
	if program > islandMostBytes || compressed > islandMostCompressedBytes {
		test.Errorf("the island is %d bytes, %d compressed; at most %d and %d", program, compressed,
			islandMostBytes, islandMostCompressedBytes)
	}
	test.Logf("the island is %d bytes, %d compressed", program, compressed)
}

// islandSizes are the island's size in bytes, built as the web guide builds it, and compressed
// as a host compresses it with gzip.
func islandSizes(test *testing.T) (program, compressed int) {
	test.Helper()
	built := islandProgram(test)
	return len(built), compressedSize(test, built)
}

// compressedSize is a program's size compressed as a host compresses it, with gzip.
func compressedSize(test *testing.T, built []byte) int {
	test.Helper()
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := writer.Write(built); err != nil {
		test.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		test.Fatal(err)
	}
	return packed.Len()
}
