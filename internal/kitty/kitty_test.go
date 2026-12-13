package kitty

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"math/rand"
	"strings"
	"testing"
)

func chunks(t *testing.T, out string) []string {
	t.Helper()
	var parts []string
	for _, c := range strings.Split(out, "\x1b\\") {
		if c != "" {
			parts = append(parts, c)
		}
	}
	return parts
}

func TestTransmit_ChunksAndHeader(t *testing.T) {
	pix := make([]byte, 64*64*4)
	rand.New(rand.NewSource(1)).Read(pix)
	var b bytes.Buffer
	Transmit(&b, pix, 64, 64, Placement{Cols: 8, Rows: 4})
	parts := chunks(t, b.String())
	if len(parts) < 2 {
		t.Fatalf("want >1 chunk, got %d", len(parts))
	}
	if !strings.HasPrefix(parts[0], "\x1b_Ga=T,f=32,o=z,s=64,v=64,i=42,p=1,q=2,c=8,r=4,z=-1,C=1,m=1;") {
		t.Fatalf("bad header %q", parts[0][:80])
	}
	var payload strings.Builder
	for i, p := range parts {
		semi := strings.Index(p, ";")
		ctl, data := p[:semi], p[semi+1:]
		if len(data) > 4096 {
			t.Fatalf("chunk %d payload %d > 4096", i, len(data))
		}
		if i > 0 && ctl != "\x1b_Gm=1" && i < len(parts)-1 {
			t.Fatalf("chunk %d control %q", i, ctl)
		}
		payload.WriteString(data)
	}
	if last := parts[len(parts)-1]; !strings.Contains(last[:strings.Index(last, ";")], "m=0") {
		t.Fatalf("last chunk lacks m=0: %q", last[:20])
	}
	raw, err := base64.StdEncoding.DecodeString(payload.String())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(got, pix) {
		t.Fatalf("roundtrip mismatch err=%v", err)
	}
}

func TestTransmit_VirtualPlacement(t *testing.T) {
	var b bytes.Buffer
	Transmit(&b, make([]byte, 16), 2, 2, Placement{Cols: 1, Rows: 1, Virtual: true})
	s := b.String()
	if !strings.Contains(s, ",U=1,") || strings.Contains(s, "z=-1") {
		t.Fatalf("bad virtual header %q", s)
	}
}

func TestDelete(t *testing.T) {
	var b bytes.Buffer
	Delete(&b)
	if b.String() != "\x1b_Ga=d,d=I,i=42,q=2\x1b\\" {
		t.Fatalf("got %q", b.String())
	}
}

func TestFrame_Direct(t *testing.T) {
	out, err := Frame([]byte("XYZ"), false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b[?2026h\x1b7\x1b[HXYZ\x1b8\x1b[?2026l"; string(out) != want {
		t.Fatalf("got %q", out)
	}
}

func TestFrame_TmuxSinglePassthrough(t *testing.T) {
	cmds := "\x1b_Ga=d\x1b\\"
	out, err := Frame([]byte(cmds), true)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "\x1bPtmux;") || !strings.HasSuffix(s, "\x1b\\") {
		t.Fatalf("bad wrap %q", s)
	}
	if strings.Count(s, "\x1bPtmux;") != 1 {
		t.Fatal("multiple passthroughs")
	}
	mid := s[len("\x1bPtmux;") : len(s)-2]
	if got := strings.ReplaceAll(mid, "\x1b\x1b", "\x1b"); got != "\x1b[?2026h"+cmds+"\x1b[?2026l" {
		t.Fatalf("got %q", got)
	}
}

func TestFrame_TmuxTooLarge(t *testing.T) {
	out, err := Frame(bytes.Repeat([]byte{0x1b}, 600000), true)
	if err != ErrTooLarge || out != nil {
		t.Fatalf("got len=%d err=%v", len(out), err)
	}
}
