package store

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// NewID returns a random UUID-like identifier.
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[0:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:16])
}

// Now returns the current time formatted as RFC3339 UTC.
func Now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
