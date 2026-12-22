//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package cli

import (
	"os"
	"testing"
	"time"
)

func TestKittySupportProbeStateWaitsForDAAfterSupport(t *testing.T) {
	var state kittySupportProbeState
	state.append([]byte("\x1b_Gi=31;OK\x1b\\"))

	supported, done := state.result()
	if !supported {
		t.Fatal("expected Kitty support response")
	}
	if done {
		t.Fatal("probe should wait to consume DA after Kitty support response")
	}

	state.append([]byte("\x1b[?62;22;52c"))

	supported, done = state.result()
	if !supported || !done {
		t.Fatalf("result = (%v, %v), want supported and done", supported, done)
	}
}

func TestKittySupportProbeStateHandlesSplitResponse(t *testing.T) {
	var state kittySupportProbeState
	state.append([]byte("\x1b"))
	state.append([]byte("_Gi=31;OK\x1b\\"))
	state.append([]byte("\x1b[?62;22;52c"))

	supported, done := state.result()
	if !supported || !done {
		t.Fatalf("result = (%v, %v), want supported and done", supported, done)
	}
}

func TestKittySupportProbeStateDetectsUnsupportedWithDA(t *testing.T) {
	var state kittySupportProbeState
	state.append([]byte("\x1b[?62;22;52c"))

	supported, done := state.result()
	if supported || !done {
		t.Fatalf("result = (%v, %v), want unsupported and done", supported, done)
	}
}

func TestReadKittySupportProbe(t *testing.T) {
	tests := []struct {
		name          string
		response      string
		wantSupported bool
		wantDetected  bool
	}{
		{name: "supported", response: "\x1b_Gi=31;OK\x1b\\\x1b[?62;c", wantSupported: true, wantDetected: true},
		{name: "unsupported", response: "\x1b[?62;c", wantDetected: true},
		{name: "supported without device attributes", response: "\x1b_Gi=31;OK\x1b\\", wantSupported: true, wantDetected: true},
		{name: "silent"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader, writer := probePipe(t)
			if _, err := writer.WriteString(tt.response); err != nil {
				t.Fatalf("write response: %v", err)
			}

			supported, detected, err := readKittySupportProbe(int(reader.Fd()), 50*time.Millisecond)
			if err != nil {
				t.Fatalf("readKittySupportProbe returned error: %v", err)
			}
			if supported != tt.wantSupported || detected != tt.wantDetected {
				t.Fatalf("result = (%v, %v), want (%v, %v)", supported, detected, tt.wantSupported, tt.wantDetected)
			}
		})
	}
}

func TestReadKittySupportProbeStopsWhenTerminalCloses(t *testing.T) {
	reader, writer := probePipe(t)
	writer.Close()

	start := time.Now()
	_, _, err := readKittySupportProbe(int(reader.Fd()), 10*time.Second)
	if err == nil {
		t.Fatal("expected closed terminal error")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("probe took %v after the terminal closed", elapsed)
	}
}

func probePipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}
	t.Cleanup(func() {
		reader.Close()
		writer.Close()
	})
	return reader, writer
}
