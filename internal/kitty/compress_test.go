package kitty

import (
	"bytes"
	"compress/zlib"
	stdadler "hash/adler32"
	"io"
	"math/rand"
	"testing"
)

// sparse returns n bytes that are mostly zero runs, with random bytes
// between them, like a transparent frame with a few things drawn on it.
func sparse(rng *rand.Rand, n int) []byte {
	p := make([]byte, n)
	for i := 0; i < n; {
		run := rng.Intn(20000)
		i += run
		for k := rng.Intn(300); k > 0 && i < n; k-- {
			p[i] = byte(rng.Intn(256))
			i++
		}
	}
	return p
}

func inputs() [][]byte {
	rng := rand.New(rand.NewSource(1))
	rnd := make([]byte, 100003)
	rng.Read(rnd)
	ones := bytes.Repeat([]byte{255}, 70001)
	var in [][]byte
	in = append(in, nil, []byte{0}, []byte{7}, make([]byte, 5551), make([]byte, 5553), rnd, ones)
	for _, n := range []int{1, 7, 8, 9, 5552, 5560, 1 << 20, 1600 * 960 * 4} {
		in = append(in, sparse(rng, n))
	}
	return in
}

func TestAdler32_MatchesHashAdler32(t *testing.T) {
	for i, p := range inputs() {
		if got, want := adler32(p), stdadler.Checksum(p); got != want {
			t.Errorf("input %d (%d bytes): %08x, want %08x", i, len(p), got, want)
		}
	}
}

func TestCompress_MatchesZlib(t *testing.T) {
	for i, p := range inputs() {
		if len(p) > segment {
			continue // deflated in segments: see TestCompress_SegmentsInflate
		}
		var want bytes.Buffer
		zw, _ := zlib.NewWriterLevel(&want, zlib.BestSpeed)
		zw.Write(p)
		zw.Close()
		if got := compress(p); !bytes.Equal(got, want.Bytes()) {
			t.Errorf("input %d (%d bytes): compressed bytes differ from compress/zlib", i, len(p))
		}
	}
}

func TestCompress_SegmentsInflate(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	rnd := make([]byte, 3*segment+123)
	rng.Read(rnd)
	for i, p := range append(inputs(), make([]byte, 2*segment), make([]byte, 2*segment+1), rnd) {
		zr, err := zlib.NewReader(bytes.NewReader(compress(p)))
		if err != nil {
			t.Fatalf("input %d: %v", i, err)
		}
		got, err := io.ReadAll(zr) // checks the adler32 too
		if err != nil {
			t.Fatalf("input %d (%d bytes): %v", i, len(p), err)
		}
		if !bytes.Equal(got, p) {
			t.Errorf("input %d (%d bytes) does not round-trip", i, len(p))
		}
	}
}
