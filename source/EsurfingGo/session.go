package main

import (
	"esurfing/cipher"
	"fmt"
	"github.com/google/uuid"
	"strings"
)

// Only the authentication loop owns the cipher. Exit checks never access it.
type Session struct {
	cipher cipher.Cipher
	algoID string
}

const windowsObservedID = "0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64"
const windowsLongFieldID = "D245DD7B-900F-456C-9ED5-8C094E8E240C"

type negotiationFrame struct {
	candidate                bool
	profile, version, reason string
	keyBytes, size           int
}

func (f negotiationFrame) windowsFamily(legacy bool) bool {
	return f.version == "001" || (legacy && f.version != "")
}

func (f negotiationFrame) supportedWindowsEnvelope(legacy bool) bool {
	// parseNegotiation already validated the declared field bounds and
	// canonical UUID. In the explicit legacy dialect, the first field is
	// opaque metadata, not an input to the locally mapped cipher.
	return f.windowsFamily(legacy) && (legacy || f.keyBytes == 64)
}

// parseNegotiation follows the old bounded Pascal field layout, not a free
// search for an identifier inside a downloaded container or error document.
func parseNegotiation(zsm []byte, legacy bool) negotiationFrame {
	f := negotiationFrame{size: len(zsm), reason: "short_header"}
	if len(zsm) < 4 {
		return f
	}
	if zsm[0] >= '0' && zsm[0] <= '9' && zsm[1] >= '0' && zsm[1] <= '9' && zsm[2] >= '0' && zsm[2] <= '9' {
		f.version = string(zsm[:3])
	}
	f.keyBytes = int(zsm[3])
	end := 4 + f.keyBytes
	if end > len(zsm) {
		f.reason = "first_field_truncated"
		return f
	}
	if end < len(zsm) && zsm[end] == 36 && len(zsm) >= end+37 {
		if id, ok := canonicalProfile(zsm[end+1 : end+37]); ok {
			f.profile, f.reason = id, ""
			return f
		}
	}
	// The historical parser accepts a UUID in its first Pascal field.
	// Reuse only for versioned legacy frames; do not override a malformed
	// declared second UUID or weaken the standard Windows profile boundary.
	if legacy && f.windowsFamily(true) && f.keyBytes == 36 &&
		(end == len(zsm) || zsm[end] != 36) {
		if id, ok := canonicalProfile(zsm[4:end]); ok {
			f.profile, f.reason = id, ""
			return f
		}
	}
	switch {
	case end == len(zsm) || zsm[end] != 36:
		f.reason = "missing_uuid_field"
	case len(zsm) < end+37:
		f.reason = "uuid_truncated"
	default:
		f.reason = "invalid_uuid"
	}
	return f
}

func canonicalProfile(raw []byte) (string, bool) {
	if len(raw) != 36 || uuid.Validate(string(raw)) != nil {
		return "", false
	}
	return strings.ToUpper(string(raw)), true
}

// Initialize retains the default HTTPS and anonymous probe behavior.
func (s *Session) Initialize(zsm []byte) {
	s.initialize(zsm, false)
}

func (s *Session) initialize(zsm []byte, legacy bool) negotiationFrame {
	s.Free()
	f := parseNegotiation(zsm, legacy)
	if f.reason != "" {
		return f
	}
	if cipher.IsWindowsProfile(f.profile) && !f.supportedWindowsEnvelope(legacy) {
		f.reason = "unsupported_windows_frame"
		return f
	}
	c, err := cipher.NewCipher(f.profile)
	if err != nil && legacy {
		c, err = cipher.WindowsCandidate(f.profile, zsm)
		f.candidate = err == nil
	}
	if err != nil {
		if f.supportedWindowsEnvelope(legacy) {
			f.reason = "unmapped_profile"
		} else {
			f.reason = "unsupported_frame_family"
		}
		return f
	}
	s.cipher, s.algoID = c, f.profile
	return f
}

func (s *Session) IsInitialized() bool {
	return s.cipher != nil
}

func (s *Session) Encrypt(text string) (string, error) {
	if s.cipher == nil {
		return "", fmt.Errorf("cipher not initialized")
	}
	out := s.cipher.Encrypt(text)
	if out == "" {
		return "", fmt.Errorf("cipher returned empty Encrypt output")
	}
	return out, nil
}

func (s *Session) Decrypt(hexStr string) (string, error) {
	if s.cipher == nil {
		return "", fmt.Errorf("cipher not initialized")
	}
	out := s.cipher.Decrypt(hexStr)
	if out == "" {
		return "", fmt.Errorf("cipher returned empty Decrypt output")
	}
	return out, nil
}

func (s *Session) GetAlgoID() string {
	return s.algoID
}

func (s *Session) Free() {
	s.algoID = ""
	s.cipher = nil
}
