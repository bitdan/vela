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
		// ctime still helps detect replacements and metadata changes. It
		// does not establish that the bytes of a writable mapping are stable.
		return worktreeFileStamp{
			changed: time.Unix(stat.Ctimespec.Unix()).UTC(), device: uint64(stat.Dev), id: stat.Ino,
		}, nil
	}, func() {}
}
