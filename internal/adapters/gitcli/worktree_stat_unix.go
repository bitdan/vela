//go:build linux || darwin

package gitcli

import (
	"os"
	"syscall"
)

func openWorktreeContent(dir *os.Root, name string) (*os.File, error) {
	// A concurrent replacement with a FIFO must not block before f.Stat.
	return dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
