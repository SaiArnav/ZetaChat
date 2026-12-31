package settings

import (
	"syscall"
	"unsafe"
)

// Settings, Accessibility, Visual effects, Animation effects.
func calm() bool {
	const getClientAreaAnimation = 0x1042
	on := int32(1)
	ok, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW").Call(getClientAreaAnimation, 0, uintptr(unsafe.Pointer(&on)), 0)
	return ok != 0 && on == 0
}
