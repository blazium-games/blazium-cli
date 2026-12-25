//go:build !windows

package upgrade

import (
	"os"
	"syscall"
)

// takeOwner gives path the owner of like. Only root can do that, and only root needs it.
func takeOwner(path, like string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	info, err := os.Stat(like)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return os.Chown(path, int(st.Uid), int(st.Gid))
}
