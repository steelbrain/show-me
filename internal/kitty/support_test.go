package kitty

import "testing"

func TestSupportQuery(t *testing.T) {
	got := SupportQuery(31)
	want := "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c"

	if got != want {
		t.Fatalf("unexpected support query:\nwant %q\n got %q", want, got)
	}
}

func TestSupportQueryReplacesZeroID(t *testing.T) {
	got := SupportQuery(0)
	want := "\x1b_Gi=1,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c"

	if got != want {
		t.Fatalf("unexpected support query:\nwant %q\n got %q", want, got)
	}
}

func TestSupportResponseSeen(t *testing.T) {
	response := []byte("noise\x1b_Gi=31;OK\x1b\\\x1b[?62;22;52c")

	if !SupportResponseSeen(response, 31) {
		t.Fatal("expected Kitty support response")
	}
}

func TestSupportResponseSeenAcceptsErrorResponse(t *testing.T) {
	response := []byte("\x1b_Gi=31;EINVAL: bad query\x1b\\")

	if !SupportResponseSeen(response, 31) {
		t.Fatal("expected Kitty support response")
	}
}

func TestSupportResponseSeenRejectsPartialAndWrongID(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		id   uint32
	}{
		{name: "partial", data: []byte("\x1b_Gi=31;OK"), id: 31},
		{name: "wrong id", data: []byte("\x1b_Gi=32;OK\x1b\\"), id: 31},
		{name: "zero id", data: []byte("\x1b_Gi=1;OK\x1b\\"), id: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if SupportResponseSeen(tt.data, tt.id) {
				t.Fatal("unexpected Kitty support response")
			}
		})
	}
}

func TestPrimaryDeviceAttributesSeen(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "xterm style", data: []byte("\x1b[?62;22;52c")},
		{name: "plain", data: []byte("prefix\x1b[1;2c")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !PrimaryDeviceAttributesSeen(tt.data) {
				t.Fatal("expected primary device attributes response")
			}
		})
	}
}

func TestPrimaryDeviceAttributesSeenRejectsOtherCSI(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "cursor position", data: []byte("\x1b[24;80R")},
		{name: "incomplete", data: []byte("\x1b[?62;22;52")},
		{name: "too long", data: append([]byte("\x1b["), append(make([]byte, 65), 'c')...)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if PrimaryDeviceAttributesSeen(tt.data) {
				t.Fatal("unexpected primary device attributes response")
			}
		})
	}
}
