//go:build windows

package tui

import (
	"os"
	"syscall"
	"unsafe"
)

// Ancestor process names via Toolhelp snapshot, pure syscall, no cgo.
// WT_SESSION/WT_PROFILE_ID do not always reach the exe (launcher hops,
// stripped env), but WindowsTerminal.exe/OpenConsole.exe in the parent
// chain is definitive.
func ancestorNames() []string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	create := kernel32.NewProc("CreateToolhelp32Snapshot")
	first := kernel32.NewProc("Process32FirstW")
	next := kernel32.NewProc("Process32NextW")
	closeH := kernel32.NewProc("CloseHandle")
	const th32csSnapProcess = 0x00000002
	h, _, _ := create.Call(th32csSnapProcess, 0)
	if h == uintptr(^uintptr(0)) || h == 0 {
		return nil
	}
	defer closeH.Call(h)
	type entry struct {
		Size            uint32
		Usage           uint32
		ProcessID       uint32
		DefaultHeapID   uintptr
		ModuleID        uint32
		Threads         uint32
		ParentProcessID uint32
		PriorityClass   int32
		Flags           uint32
		ExeFile         [260]uint16
	}
	procs := map[uint32]entry{}
	var e entry
	e.Size = uint32(unsafe.Sizeof(e))
	r, _, _ := first.Call(h, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		procs[e.ProcessID] = e
		e = entry{Size: uint32(unsafe.Sizeof(e))}
		r, _, _ = next.Call(h, uintptr(unsafe.Pointer(&e)))
	}
	var names []string
	pid := uint32(os.Getpid())
	for i := 0; i < 16; i++ {
		cur, ok := procs[pid]
		if !ok || cur.ParentProcessID == 0 || cur.ParentProcessID == pid {
			break
		}
		pid = cur.ParentProcessID
		parent, ok := procs[pid]
		if !ok {
			break
		}
		names = append(names, syscall.UTF16ToString(parent.ExeFile[:]))
	}
	return names
}
