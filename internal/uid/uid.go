package uid

import (
	"crypto/rand"
	"encoding/hex"
)

// New generates a short unique identifier (8 hex characters, 4 random bytes).
func New() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic("uid: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}
