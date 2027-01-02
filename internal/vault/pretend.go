package vault

import "slices"

// Pretend encrypts, for the tests of other packages. It is no protection.
func Pretend(t interface{ Cleanup(func()) }) {
	mu.Lock()
	with, why = mirror{}, nil
	mu.Unlock()
	t.Cleanup(Forget)
}

// Forget ends encryption, as if the keyring had gone away.
func Forget() {
	mu.Lock()
	defer mu.Unlock()
	with = nil
}

type mirror struct{}

func (mirror) name() string { return "pretend" }
func (mirror) seal(b []byte) ([]byte, error) {
	b = slices.Clone(b)
	slices.Reverse(b)
	return b, nil
}
func (m mirror) open(b []byte) ([]byte, error) { return m.seal(b) }
