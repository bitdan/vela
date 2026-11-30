package gitcli

import (
	"os"
	"syscall"
	"time"
)

func newWorktreeStampReader(*os.Root) (worktreeStampReader, func()) {
	return func(_ string, info os.FileInfo) (worktreeFileStamp, error) {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return worktreeFileStamp{}, nil
		}
		// A long-lived shared mapping can write after its first timestamp
		// update. Keep hashing until there is a reliable data-change marker.
		return worktreeFileStamp{
			changed: time.Unix(stat.Ctim.Unix()).UTC(), device: uint64(stat.Dev), id: uint64(stat.Ino),
		}, nil
	}, func() {}
}
