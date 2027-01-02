package local

import "golang.org/x/sys/windows"

// freeSpace is how much this user can still store where dir is.
func freeSpace(dir string) (n uint64, err error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err == nil {
		err = windows.GetDiskFreeSpaceEx(p, &n, nil, nil)
	}
	return n, err
}
