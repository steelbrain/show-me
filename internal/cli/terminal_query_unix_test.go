//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package cli

import "testing"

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
