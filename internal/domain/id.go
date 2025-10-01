package domain

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

func NewID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)

	ts := time.Now().UTC().Format("20060102t150405")
	return ts + "-" + hex.EncodeToString(b)
}
