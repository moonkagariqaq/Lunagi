package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestObservedWindowsProfileFrame(t *testing.T) {
	// Header shape from the field record, with manufactured key bytes,
	// no recorded module, real device identifiers, credentials or ticket.
	const id = "0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64"
	frame := append([]byte{'0', '0', '1', 64}, make([]byte, 64)...)
	frame = append(frame, 36)
	frame = append(frame, id...)
	s := new(Session)
	s.Initialize(frame)
	if !s.IsInitialized() || s.GetAlgoID() != id {
		t.Fatal("the observed frame shape did not select the sole new profile")
	}
	out, err := s.Encrypt("MOONLITE")
	if err != nil || out != "4A5C92527350E036" {
		t.Fatal("the selected profile did not match the offline C reference")
	}
	invalidHeader := append([]byte(nil), frame...)
	invalidHeader[2] = '2'
	s.Initialize(invalidHeader)
	if s.IsInitialized() {
		t.Fatal("new profile accepted outside the observed frame family")
	}
	s.Initialize(frame)
	s.Initialize(frame[:len(frame)-1])
	if s.IsInitialized() || s.GetAlgoID() != "" {
		t.Fatal("truncated negotiation reused a stale profile")
	}
	if _, err := s.Encrypt("MOONLITE"); err == nil {
		t.Fatal("invalid negotiation allowed a later encrypted request")
	}
}

func TestLegacyNegotiationEnvelope(t *testing.T) {
	const oldID = "CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E"
	alternate := []byte(fakeFrame())
	alternate[2] = '2' // Synthetic alternate numeric tag, not a field capture.
	first := append([]byte{'0', '0', '1', 36}, oldID...)
	for _, test := range []struct {
		name       string
		body       []byte
		legacy     bool
		id, reason string
	}{
		{"alternate_legacy", alternate, true, observedID, ""},
		{"unchanged_default", alternate, false, "", "unsupported_windows_frame"},
		{"first_pascal_legacy", first, true, oldID, ""},
		{"first_pascal_default", first, false, "", "missing_uuid_field"},
		{"arbitrary_tail_rejected", []byte("<html>error " + observedID), true, "", "first_field_truncated"},
		{"truncated_uuid", alternate[:len(alternate)-1], true, "", "uuid_truncated"},
		{"non_numeric_windows_header", append([]byte("bad"), alternate[3:]...), true, "", "unsupported_windows_frame"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := new(Session)
			s.Initialize([]byte(fakeFrame()))
			frame := s.initialize(test.body, test.legacy)
			if s.GetAlgoID() != test.id || s.IsInitialized() != (test.id != "") || frame.reason != test.reason {
				t.Fatalf("id=%q reason=%q, want %q %q", s.GetAlgoID(), frame.reason, test.id, test.reason)
			}
		})
	}
}

// Field sizes and UUID from the on-campus 3e73fb4 log. The hardware,
// envelope data and 24 KiB suffix here are fabricated, not a captured module.
func syntheticD245Frame() []byte {
	frame := make([]byte, 24770)
	copy(frame, []byte{'0', '0', '1', 128})
	frame[132] = 36
	copy(frame[133:], windowsLongFieldID)
	return frame
}

func TestWuyiD245LongFieldMatchesExistingCipher(t *testing.T) {
	s := new(Session)
	frame := syntheticD245Frame()
	f := s.initialize(frame, true)
	if f.reason != "" || s.GetAlgoID() != windowsLongFieldID {
		t.Fatalf("not recognized: %+v", f)
	}
	const want = "4471712246507C4D4923757679642E445BC1F2A4792CC71384AB9BAADAC1B5DA0AA0605B58858CF226D3E7CA161A48D9"
	got, err := s.Encrypt("MOONLITE")
	if got != want || err != nil {
		t.Fatal("does not match the existing independent C vector")
	}
	s.Initialize(frame)
	if s.IsInitialized() {
		t.Fatal("default mode must stay unchanged")
	}
	copy(frame[133:], observedID)
	if f = s.initialize(frame, true); f.reason != "" || s.GetAlgoID() != observedID {
		t.Fatal("a structurally valid declared length must not depend on the static profile ID")
	}
	if f = s.initialize(frame[:145], true); f.reason != "uuid_truncated" || s.IsInitialized() {
		t.Fatal("truncated UUID accepted")
	}
}

func TestLegacyWindowsEnvelopesAllStaticVectors(t *testing.T) {
	vectors, err := os.Open("cipher/testdata/windows.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer vectors.Close()
	scanner := bufio.NewScanner(vectors)
	profiles := map[string]bool{}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 3 || len(fields[0]) != 36 {
			continue
		}
		id, plain, expected := fields[0], fields[1], fields[2]
		profiles[id] = true
		for _, n := range []int{0, 1, 64, 128, 255} {
			frame := make([]byte, 4+n, 4+n+37)
			copy(frame, []byte{'0', '0', '1', byte(n)})
			frame = append(frame, 36)
			frame = append(frame, id...)
			s := new(Session)
			f := s.initialize(frame, true)
			got, err := s.Encrypt(plain)
			if f.reason != "" || s.GetAlgoID() != id || err != nil || got != expected {
				t.Fatalf("profile %s, first field %d: incompatible known answer", id, n)
			}
			if n != 64 {
				s.Initialize(frame)
				if s.IsInitialized() {
					t.Fatalf("changed default envelope for %s/%d", id, n)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 25 {
		t.Fatalf("expected all 25 mapped Windows profiles, got %d", len(profiles))
	}
}

func TestLegacyVariableLengthUnknownStillBlocked(t *testing.T) {
	frame := syntheticD245Frame()
	copy(frame[133:], "DF4FF2CD-3387-4377-9A91-E90E05081073")
	s := new(Session)
	s.Initialize([]byte(fakeFrame()))
	if f := s.initialize(frame, true); f.reason != "unmapped_profile" || s.IsInitialized() || s.GetAlgoID() != "" {
		t.Fatal("an unknown profile must not enable a cipher or reuse a stale one")
	}
	// A clean UUID in the first field doesn't excuse a truncated second.
	ambiguous := append([]byte{'0', '0', '1', 36}, windowsLongFieldID...)
	ambiguous = append(ambiguous, 36, 'x')
	if f := s.initialize(ambiguous, true); f.reason != "uuid_truncated" || s.IsInitialized() {
		t.Fatal("malformed second field used a fallback")
	}
}
