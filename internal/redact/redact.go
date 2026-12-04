// Package redact hides record paths and identifiers in reports when configured.
package redact

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Modes.
const (
	Keep   = "keep"
	Hash   = "hash"
	Remove = "remove"
)

// Removed is the placeholder for removed values.
const Removed = "[redacted]"

// Redactor applies a mode to values. With a key, hashes are HMAC-SHA256 and
// cannot be reversed by guessing; without one they are plain SHA-256, which a
// reader can confirm by hashing a guessed value.
type Redactor struct {
	mode string
	key  []byte
}

// New returns a redactor. An empty mode means Keep.
func New(mode string, key []byte) Redactor {
	if mode == "" {
		mode = Keep
	}
	return Redactor{mode: mode, key: key}
}

// Mode returns the mode.
func (r Redactor) Mode() string { return r.mode }

// Keyed reports whether hashes use a secret key.
func (r Redactor) Keyed() bool { return r.mode == Hash && len(r.key) > 0 }

// Apply returns the value as the report may show it. Empty values stay empty.
func (r Redactor) Apply(value string) string {
	if value == "" {
		return ""
	}
	switch r.mode {
	case Remove:
		return Removed
	case Hash:
		var sum []byte
		if len(r.key) > 0 {
			mac := hmac.New(sha256.New, r.key)
			mac.Write([]byte(value))
			sum = mac.Sum(nil)
		} else {
			s := sha256.Sum256([]byte(value))
			sum = s[:]
		}
		return "h:" + hex.EncodeToString(sum[:8])
	default:
		return value
	}
}
