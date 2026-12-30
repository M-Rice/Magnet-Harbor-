//go:build linux || darwin || freebsd

package disk

import (
	"golang.org/x/sys/unix"
)

// Free returns bytes available to this user on the target filesystem.
func Free(path string) (uint64, error) {
	var st unix.Statfs_t
	e := unix.Statfs(path, &st)
	return uint64(st.Bavail) * uint64(st.Bsize), e
}
