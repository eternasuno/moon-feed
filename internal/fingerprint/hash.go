// Package fingerprint hashes sequences of optional strings.
package fingerprint

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

// Hash returns the SHA-256 digest of the framed values as lowercase hex.
func Hash(values ...*string) string {
	digest := sha256.New()
	var frame [9]byte
	for _, value := range values {
		if value == nil {
			frame[0] = 0
			_, _ = digest.Write(frame[:1])

			continue
		}

		frame[0] = 1
		binary.BigEndian.PutUint64(frame[1:], uint64(len(*value)))
		_, _ = digest.Write(frame[:])
		_, _ = digest.Write([]byte(*value))
	}

	return hex.EncodeToString(digest.Sum(nil))
}
