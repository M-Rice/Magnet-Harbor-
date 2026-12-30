//go:build windows

package disk

import (
	"golang.org/x/sys/windows"
)

// Free returns bytes available to this user on the target filesystem.
func Free(path string) (uint64, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, e
	}
	var free uint64
	e = windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	return free, e
}
