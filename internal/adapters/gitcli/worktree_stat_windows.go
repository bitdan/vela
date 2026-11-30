package gitcli

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

var worktreeFileInformation = jobKernel.NewProc("GetFileInformationByHandleEx")
var reopenWorktreeFile = jobKernel.NewProc("ReOpenFile")
var ntOpenWorktreeFile = syscall.NewLazyDLL("ntdll.dll").NewProc("NtOpenFile")

const worktreeReadAttributes = 0x80 // FILE_READ_ATTRIBUTES

type worktreeBasicInfo struct {
	creationTime, accessTime, writeTime, changeTime int64
	attributes, padding                             uint32
}

func newWorktreeStampReader(dir *os.Root) (worktreeStampReader, func()) {
	anchor, _ := dir.Open(".")
	return func(name string, info os.FileInfo) (worktreeFileStamp, error) {
			if !info.Mode().IsRegular() && !info.IsDir() {
				return worktreeFileStamp{}, nil
			}
			var f *os.File
			if anchor != nil && info.Mode().IsRegular() {
				handle := openWorktreeStat(syscall.Handle(anchor.Fd()), name)
				f = os.NewFile(uintptr(handle), name)
			}
			trustedOpen := f != nil
			if f == nil {
				var err error
				f, err = dir.Open(name)
				if err != nil {
					return worktreeFileStamp{}, err
				}
			}
			defer f.Close()
			opened, err := f.Stat()
			if err != nil {
				return worktreeFileStamp{}, err
			}
			if !sameWorktreeFile(info, opened) {
				return worktreeFileStamp{}, ErrStaleIndex
			}
			return readWindowsWorktreeStamp(syscall.Handle(f.Fd()), info, trustedOpen)
		}, func() {
			if anchor != nil {
				anchor.Close()
			}
		}
}

// FILE_RESERVE_OPFILTER fails if another handle is open, including handles
// opened for attributes alone. We only try this open and never request an oplock.
// NTFS may otherwise keep the same USN over multiple writes until the last close.
func openWorktreeStat(root syscall.Handle, name string) syscall.Handle {
	const (
		caseInsensitive = 0x40   // OBJ_CASE_INSENSITIVE
		dontReparse     = 0x1000 // OBJ_DONT_REPARSE
		nonDirectory    = 0x40   // FILE_NON_DIRECTORY_FILE
		reserveOpfilter = 0x100000
	)
	path, err := syscall.UTF16FromString(name)
	if err != nil || len(path) > 32767 {
		return syscall.InvalidHandle
	}
	objectName := struct {
		length, maxLength uint16
		buffer            *uint16
	}{length: uint16((len(path) - 1) * 2), maxLength: uint16(len(path) * 2), buffer: &path[0]}
	attributes := struct {
		length                  uint32
		root                    syscall.Handle
		name                    unsafe.Pointer
		flags                   uint32
		descriptor, securityQoS uintptr
	}{root: root, name: unsafe.Pointer(&objectName), flags: caseInsensitive | dontReparse}
	attributes.length = uint32(unsafe.Sizeof(attributes))
	var handle syscall.Handle
	var ioStatus [2]uintptr
	status, _, _ := ntOpenWorktreeFile.Call(uintptr(unsafe.Pointer(&handle)), worktreeReadAttributes,
		uintptr(unsafe.Pointer(&attributes)), uintptr(unsafe.Pointer(&ioStatus)),
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nonDirectory|reserveOpfilter)
	if uint32(status) != 0 {
		return syscall.InvalidHandle
	}
	return handle
}

func readWindowsWorktreeStamp(handle syscall.Handle, info os.FileInfo, trustedOpen bool) (worktreeFileStamp, error) {
	var stat syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &stat); err != nil {
		return worktreeFileStamp{}, err
	}
	if stat.LastWriteTime.Nanoseconds() != info.ModTime().UnixNano() ||
		int64(uint64(stat.FileSizeHigh)<<32|uint64(stat.FileSizeLow)) != info.Size() {
		return worktreeFileStamp{}, ErrStaleIndex
	}
	stamp := worktreeFileStamp{
		device: uint64(stat.VolumeSerialNumber), id: uint64(stat.FileIndexHigh)<<32 | uint64(stat.FileIndexLow),
	}
	var basic worktreeBasicInfo
	ok, _, _ := worktreeFileInformation.Call(uintptr(handle), 0, // FileBasicInfo
		uintptr(unsafe.Pointer(&basic)), unsafe.Sizeof(basic))
	if ok == 0 || basic.changeTime <= 0 {
		return stamp, nil
	}
	if basic.writeTime != int64(uint64(stat.LastWriteTime.HighDateTime)<<32|uint64(stat.LastWriteTime.LowDateTime)) {
		return worktreeFileStamp{}, ErrStaleIndex
	}
	changeTime := syscall.Filetime{HighDateTime: uint32(basic.changeTime >> 32), LowDateTime: uint32(basic.changeTime)}
	stamp.changed = time.Unix(0, changeTime.Nanoseconds()).UTC()
	if trustedOpen && stamp.id != 0 {
		stamp.changeID = worktreeFileUSN(handle)
		if stamp.changeID != 0 {
			stamp.window = 250 * time.Millisecond
		}
	}
	return stamp, nil
}

// FILE_BASIC_INFO.ChangeTime is settable. A journaled file change supplies
// separate evidence. If the volume lacks it, always check the raw bytes.
func worktreeFileUSN(handle syscall.Handle) uint64 {
	// The no-other-handle check is separate from writable section objects.
	// Reopening without write sharing excludes an active writable mapping.
	handleValue, _, _ := reopenWorktreeFile.Call(uintptr(handle), syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE, 0)
	if handleValue == uintptr(syscall.InvalidHandle) {
		return 0
	}
	locked := syscall.Handle(handleValue)
	defer syscall.CloseHandle(locked)
	const readFileUSNData = 0x900eb // FSCTL_READ_FILE_USN_DATA
	// The native API requires an aligned buffer. Read the USN_RECORD_V2
	// header and leave space for the remaining fields and filename.
	var record struct {
		length              uint32
		majorVersion, minor uint16
		fileID, parentID    uint64
		usn                 int64
		remainder           [992]byte
	}
	var count uint32
	if err := syscall.DeviceIoControl(locked, readFileUSNData, nil, 0, (*byte)(unsafe.Pointer(&record)), uint32(unsafe.Sizeof(record)), &count, nil); err != nil || count < 32 {
		return 0
	}
	if record.majorVersion != 2 || record.usn <= 0 {
		return 0
	}
	return uint64(record.usn)
}

func openWorktreeContent(dir *os.Root, name string) (*os.File, error) {
	return dir.Open(name)
}
