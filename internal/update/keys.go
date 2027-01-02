package update

import (
	"crypto/ed25519"
	"encoding/base64"
)

// publicKeys check the list of checksums of a release. The first belongs to
// the key that GitHub signs with, the second to a spare that lies offline.
// `go run ./cmd/release key FILE` makes one and prints the line for here.
//
// While there is none, this copy installs no updates, and the release
// workflow refuses to build.
var publicKeys = []string{}

// Keys are the built-in public keys.
func Keys() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, s := range publicKeys {
		if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == ed25519.PublicKeySize {
			out = append(out, b)
		}
	}
	return out
}

// Signed says whether one of the keys made this signature.
func Signed(keys []ed25519.PublicKey, text, sig []byte) bool {
	raw, err := base64.StdEncoding.DecodeString(string(trim(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return false
	}
	for _, k := range keys {
		if ed25519.Verify(k, text, raw) {
			return true
		}
	}
	return false
}
