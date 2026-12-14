package lava

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func TestBlobsStayOnScreen(t *testing.T) {
	s := New(80, 24, rand.New(rand.NewPCG(3, 4)))
	for range 3000 {
		s.Step(dt)
		for _, b := range s.Blobs() {
			if b.X < 0 || b.X > 80 || b.Y < 0 || b.Y > 24 {
				t.Fatalf("blob escaped: %+v", b)
			}
		}
	}
}

func TestBlobCount(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		s := New(100, 30, rand.New(rand.NewPCG(seed, seed)))
		if n := len(s.Blobs()); n < MinBlobs || n > MaxBlobs {
			t.Fatalf("%d blobs", n)
		}
	}
}

func TestResizeAndTiny(t *testing.T) {
	s := New(80, 24, rand.New(rand.NewPCG(1, 2)))
	for _, sz := range [][2]int{{200, 60}, {1, 1}, {0, 0}, {0, 10}, {10, 0}, {-1, -1}, {40, 12}} {
		s.Resize(sz[0], sz[1])
		s.Step(dt)
		if w, h := s.Size(); w != max(sz[0], 0) || h != max(sz[1], 0) {
			t.Fatalf("size %d,%d after resize to %v", w, h, sz)
		}
		s.Field(3.5, 2.5)
	}
}

func TestFieldLoneBlob(t *testing.T) {
	s := New(200, 60, rand.New(rand.NewPCG(1, 2)))
	s.SetBlobs([]Blob{{X: 80, Y: 20, R: 5}})
	// At distance r (rows) from the centre the field is exactly the threshold.
	if f := s.Field(160, 20*4+5*4); math.Abs(float64(f)-Threshold) > 1e-4 {
		t.Fatalf("field at the rim = %v, want %v", f, Threshold)
	}
	// The same distance sideways: x is stretched by Aspect.
	if f := s.Field(160+2*Aspect*5, 80); math.Abs(float64(f)-Threshold) > 1e-4 {
		t.Fatalf("field at the side rim = %v, want %v", f, Threshold)
	}
	if f := s.Field(160, 80+5*4*Reach+1); f != 0 {
		t.Fatalf("field beyond reach = %v, want 0", f)
	}
}

// TestAddFieldMatchesField pins the bulk form to the point sampler.
func TestAddFieldMatchesField(t *testing.T) {
	s := New(40, 12, rand.New(rand.NewPCG(5, 6)))
	for range 50 {
		s.Step(dt)
	}
	dw, dh := 80, 48
	grid := make([]float32, dw*dh)
	for _, b := range s.Blobs() {
		AddField(grid, dw, dh, b)
	}
	for y := range dh {
		for x := range dw {
			if want, got := s.Field(float64(x)+0.5, float64(y)+0.5), grid[y*dw+x]; want != got {
				t.Fatalf("dot (%d,%d): Field %v, AddField %v", x, y, want, got)
			}
		}
	}
}
