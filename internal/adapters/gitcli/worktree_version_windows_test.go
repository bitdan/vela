package gitcli

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWorktreeFingerprintRechecksNTFSFileWithOpenHandle(t *testing.T) {
	t.Parallel()
	const name = "held.txt"
	root := t.TempDir()
	writeWorktreeTestFile(t, root, name, "base\n", time.Now().Add(-time.Hour))
	dir, reads, scan := countedWorktreeScan(t, root)
	info, err := dir.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := scan.stamp(name, info)
	if err != nil {
		t.Fatal(err)
	}
	if stamp.window == 0 {
		t.Skip("test volume does not provide an NTFS change sequence")
	}
	path := filepath.Join(root, name)
	widePath, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	held, err := syscall.CreateFile(widePath, worktreeReadAttributes,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(held)
	started := time.Now().Add(time.Minute)
	// With the extra handle held, NTFS can reuse the same USN for both edits.
	writeWithNTFSTimes(t, path, "left\n", info.ModTime(), stamp.changed)
	first, before := readTestWorktreeFingerprint(t, scan, name, started, worktreeFingerprint{})
	writeWithNTFSTimes(t, path, "edit\n", info.ModTime(), stamp.changed)
	second, after := readTestWorktreeFingerprint(t, scan, name, started.Add(time.Second), first)
	if second.metadata != first.metadata || before == after || reads[name] != 2 {
		t.Fatalf("held-handle edit: reads %v, matching stat %t, matching version %t", reads, second.metadata == first.metadata, before == after)
	}
}

func writeWithNTFSTimes(t *testing.T, path, text string, modified, changed time.Time) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	filetime := func(stamp time.Time) int64 {
		value := syscall.NsecToFiletime(stamp.UnixNano())
		return int64(value.HighDateTime)<<32 | int64(value.LowDateTime)
	}
	basic := worktreeBasicInfo{writeTime: filetime(modified), changeTime: filetime(changed)}
	setFileInformation := jobKernel.NewProc("SetFileInformationByHandle")
	ok, _, err := setFileInformation.Call(f.Fd(), 0, uintptr(unsafe.Pointer(&basic)), unsafe.Sizeof(basic))
	if ok == 0 {
		t.Fatal(err)
	}
}
