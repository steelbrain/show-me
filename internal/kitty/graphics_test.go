package kitty

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestWritePNGSmallPayload(t *testing.T) {
	var out bytes.Buffer

	err := WritePNG(&out, []byte("png"), Placement{})

	if err != nil {
		t.Fatalf("WritePNG returned error: %v", err)
	}

	want := "\x1b_Ga=T,f=100,t=d;cG5n\x1b\\"
	if out.String() != want {
		t.Fatalf("unexpected escape sequence:\nwant %q\n got %q", want, out.String())
	}
}

func TestWritePNGPlacementOptions(t *testing.T) {
	var out bytes.Buffer

	err := WritePNG(&out, []byte("png"), Placement{
		Columns:      24,
		Rows:         8,
		NoCursorMove: true,
	})

	if err != nil {
		t.Fatalf("WritePNG returned error: %v", err)
	}

	want := "\x1b_Ga=T,f=100,t=d,c=24,r=8,C=1;cG5n\x1b\\"
	if out.String() != want {
		t.Fatalf("unexpected escape sequence:\nwant %q\n got %q", want, out.String())
	}
}

func TestWritePNGChunksLargePayload(t *testing.T) {
	var out bytes.Buffer
	payload := bytes.Repeat([]byte{0xab}, 3073)

	err := WritePNG(&out, payload, Placement{Columns: 80})

	if err != nil {
		t.Fatalf("WritePNG returned error: %v", err)
	}

	encoded := base64.StdEncoding.EncodeToString(payload)
	wantFirst := "\x1b_Ga=T,f=100,t=d,c=80,m=1;" + encoded[:4096] + "\x1b\\"
	wantSecond := "\x1b_Gm=0;" + encoded[4096:] + "\x1b\\"
	want := wantFirst + wantSecond

	if out.String() != want {
		t.Fatalf("unexpected chunked escape sequence")
	}
}

func TestWritePNGRejectsEmptyPayload(t *testing.T) {
	var out bytes.Buffer

	err := WritePNG(&out, nil, Placement{})

	if err == nil {
		t.Fatal("expected error for empty payload")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected empty payload error, got %v", err)
	}
}
