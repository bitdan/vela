//go:build !windows && !linux && !darwin

package gitcli

import "os"

func newWorktreeStampReader(*os.Root) (worktreeStampReader, func()) {
	return func(string, os.FileInfo) (worktreeFileStamp, error) {
		return worktreeFileStamp{}, nil
	}, func() {}
}

func openWorktreeContent(dir *os.Root, name string) (*os.File, error) {
	return dir.Open(name)
}
