package vault

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dpapi lets Windows encrypt for the account that is signed in.
type dpapi struct{}

func system() (sealer, error) {
	b, err := dpapi{}.seal([]byte("try"))
	if err == nil {
		_, err = dpapi{}.open(b)
	}
	if err != nil {
		return nil, err
	}
	return dpapi{}, nil
}

func (dpapi) name() string { return "encrypted for your Windows account" }

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func take(b windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return append([]byte{}, unsafe.Slice(b.Data, b.Size)...)
}

func (dpapi) seal(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(b), nil, blob(magic), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func (dpapi) open(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(b), nil, blob(magic), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, errors.Join(ErrLost, err)
	}
	return take(out), nil
}
