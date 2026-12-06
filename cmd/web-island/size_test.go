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
// or a whole font again.
const (
	islandMostBytes           = 7_000_000
	islandMostCompressedBytes = 2_000_000 // 1.6 s at 10 Mbit/s
)

// The island's page stays light enough to load quickly: a regression in its size shows here, not
// in a visitor's wait.
func TestTheIslandStaysSmallEnoughToLoadQuickly(test *testing.T) {
	if testing.Short() {
		test.Skip("builds the island for the browser")
	}
	program := islandProgram(test)
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := writer.Write(program); err != nil {
		test.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		test.Fatal(err)
	}
	if len(program) > islandMostBytes || compressed.Len() > islandMostCompressedBytes {
		test.Errorf("the island is %d bytes, %d compressed; at most %d and %d", len(program), compressed.Len(),
			islandMostBytes, islandMostCompressedBytes)
	}
	test.Logf("the island is %d bytes, %d compressed", len(program), compressed.Len())
}
