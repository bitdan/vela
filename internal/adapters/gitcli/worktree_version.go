package gitcli

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

var errWorktreeChangedDuringHash = errors.New("worktree changed during content hashing")

func (g *Executor) worktreeVersion(ctx context.Context, root string) (string, error) {
	files, err := g.readRepositoryFiles(ctx, root)
	if err != nil {
		return "", err
	}
	version, err := g.worktreeVersionWithFiles(ctx, root, files)
	if err == errWorktreeChangedDuringHash {
		return "", ErrStaleIndex
	}
	return version, err
}

func (g *Executor) worktreeVersionWithFiles(ctx context.Context, root string, files repositoryFiles) (string, error) {
	gitlinks, err := g.worktreeGitlinks(ctx, root, files.index)
	if err != nil {
		return "", err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	rootInfo, err := dir.Stat(".")
	if err != nil {
		return "", err
	}
	stamp, closeStampReader := newWorktreeStampReader(dir)
	defer closeStampReader()
	open := func(name string) (worktreeContentFile, error) { return openWorktreeContent(dir, name) }
	if g.openWorktreeFile != nil {
		open = func(name string) (worktreeContentFile, error) { return g.openWorktreeFile(dir, name) }
	}
	scan := worktreeScan{dir: dir, stamp: stamp, open: open}
	previous := g.worktreeFingerprints.load(rootInfo)
	fingerprint, version, err := scan.fingerprint(ctx, files.paths, gitlinks, time.Now(), previous)
	if err != nil {
		return "", err
	}
	fingerprint.root = rootInfo
	g.worktreeFingerprints.store(fingerprint)
	return version, nil
}

// A gitlink's checked-out commit and dirty state need Git's view of the
// submodule. Ordinary paths are covered by the rooted filesystem scan.
func (g *Executor) worktreeGitlinks(ctx context.Context, root, index string) (string, error) {
	args := []string{"--literal-pathspecs", "-c", "core.fsmonitor=false", "diff", "--no-ext-diff", "--no-textconv",
		"--no-renames", "--submodule=short", "--ignore-submodules=none", "--"}
	var paths []string
	var state strings.Builder
	var pathBytes int
	flush := func() error {
		diff, err := g.read(ctx, root, append(args, paths...)...)
		state.WriteString(diff)
		paths, pathBytes = paths[:0], 0
		return err
	}
	for entry := range strings.SplitSeq(index, "\x00") {
		if !strings.HasPrefix(entry, "160000 ") {
			continue
		}
		_, path, _ := strings.Cut(entry, "\t")
		if len(paths) > 0 && pathBytes+len(path) > 8192 {
			if err := flush(); err != nil {
				return "", err
			}
		}
		paths = append(paths, path)
		pathBytes += len(path) + 1
	}
	if len(paths) > 0 {
		if err := flush(); err != nil {
			return "", err
		}
	}
	return state.String(), nil
}

type worktreeFingerprint struct {
	root               os.FileInfo
	started, reference time.Time
	metadata, racy     [sha256.Size]byte
	settled            bool
}

// A bounded, in-process record of the last scan for each recent worktree.
// It keeps an unchanged tree's digest stable as its racy files age out.
type worktreeFingerprints struct {
	mu   sync.Mutex
	last []worktreeFingerprint
}

func (f *worktreeFingerprints) load(root os.FileInfo) worktreeFingerprint {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, entry := range f.last {
		if os.SameFile(entry.root, root) {
			return entry
		}
	}
	return worktreeFingerprint{}
}

func (f *worktreeFingerprints) store(next worktreeFingerprint) {
	const maxWorktrees = 32
	f.mu.Lock()
	defer f.mu.Unlock()
	oldest := 0
	for index, previous := range f.last {
		if os.SameFile(previous.root, next.root) {
			if !previous.started.After(next.started) {
				f.last[index] = next
			}
			return
		}
		if previous.started.Before(f.last[oldest].started) {
			oldest = index
		}
	}
	if len(f.last) < maxWorktrees {
		f.last = append(f.last, next)
	} else {
		f.last[oldest] = next
	}
}

type worktreeFileStamp struct {
	changed    time.Time
	device, id uint64
	changeID   uint64
	window     time.Duration // zero means the stat data alone is insufficient
}

type worktreeStampReader func(name string, info os.FileInfo) (worktreeFileStamp, error)

type worktreeFileEntry struct {
	name  string
	info  os.FileInfo
	stamp worktreeFileStamp
}

func (e worktreeFileEntry) racy(reference time.Time) bool {
	cutoff := reference.Add(-e.stamp.window)
	return !e.info.ModTime().Before(cutoff) || !e.stamp.changed.Before(cutoff)
}

type worktreeScan struct {
	dir   *os.Root
	stamp worktreeStampReader
	open  func(string) (worktreeContentFile, error)
}

type worktreeContentFile interface {
	io.ReadCloser
	Stat() (os.FileInfo, error)
}

func (s worktreeScan) fingerprint(ctx context.Context, paths, gitlinks string, started time.Time, previous worktreeFingerprint) (worktreeFingerprint, string, error) {
	next := worktreeFingerprint{started: started, reference: started, settled: true}
	earliest := started
	clockBack := !previous.started.IsZero() && started.Round(0).Before(previous.started.Round(0))
	if clockBack {
		earliest = time.Time{}
		next.reference = earliest
	} else if !previous.started.IsZero() {
		next.reference = previous.started
		earliest = previous.reference
	}

	metadata := sha256.New()
	writeFingerprintText(metadata, gitlinks)
	directories := make(map[string]bool)
	var candidates []worktreeFileEntry
	for path := range strings.SplitSeq(strings.TrimSuffix(paths, "\x00"), "\x00") {
		if path == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return next, "", err
		}
		writeFingerprintText(metadata, path)
		name := filepath.FromSlash(strings.TrimSuffix(path, "/"))
		if !filepath.IsLocal(name) {
			return next, "", fmt.Errorf("invalid worktree path %q", path)
		}
		insideDirectory, err := worktreeDirectory(s.dir, filepath.Dir(name), directories)
		if err != nil {
			return next, "", err
		}
		if !insideDirectory {
			metadata.Write([]byte{0})
			continue
		}
		info, err := s.dir.Lstat(name)
		if missingWorktreePath(err) {
			metadata.Write([]byte{0})
			continue
		}
		if err != nil {
			return next, "", err
		}
		stamp, err := s.stamp(name, info)
		if err != nil {
			return next, "", err
		}
		entry := worktreeFileEntry{name: name, info: info, stamp: stamp}
		entry.writeStat(metadata)
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := s.dir.Readlink(name)
			if err != nil {
				return next, "", err
			}
			writeFingerprintText(metadata, target)
		} else if info.Mode().IsRegular() && (stamp.window == 0 || entry.racy(earliest)) {
			candidates = append(candidates, entry)
		}
	}
	metadata.Sum(next.metadata[:0])
	unchangedStat := !clockBack && next.metadata == previous.metadata
	if unchangedStat {
		next.reference = previous.reference
	}

	// A recent entry can have different bytes with exactly the same stat.
	// Reuse its digest only after it was read once with its timestamps
	// already outside the window, and only if the new stat still matches.
	racy, fallback := sha256.New(), sha256.New()
	var buffer []byte
	for _, entry := range candidates {
		var digest hash.Hash
		switch {
		case entry.stamp.window == 0:
			digest = fallback
		case entry.racy(next.reference) && !(unchangedStat && previous.settled):
			digest = racy
			next.settled = next.settled && !entry.racy(started)
		default:
			continue
		}
		if buffer == nil {
			buffer = make([]byte, 32*1024)
		}
		if err := s.hashContent(ctx, digest, entry, buffer); err != nil {
			if err == ErrStaleIndex {
				if err := ctx.Err(); err != nil {
					return next, "", err
				}
				return next, "", errWorktreeChangedDuringHash
			}
			return next, "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return next, "", err
	}
	if unchangedStat && previous.settled {
		next.racy = previous.racy
	} else {
		racy.Sum(next.racy[:0])
	}
	var identity [3 * sha256.Size]byte
	copy(identity[:], next.metadata[:])
	copy(identity[sha256.Size:], next.racy[:])
	fallback.Sum(identity[2*sha256.Size : 2*sha256.Size])
	version := sha256.Sum256(identity[:])
	return next, hex.EncodeToString(version[:]), nil
}

// A tracked descendant is absent from the worktree when a parent is replaced
// by a symlink, even if that link leads to the same inode inside os.Root.
func worktreeDirectory(dir *os.Root, name string, seen map[string]bool) (bool, error) {
	if name == "." {
		return true, nil
	}
	if parent, ok := seen[name]; ok {
		return parent, nil
	}
	within, err := worktreeDirectory(dir, filepath.Dir(name), seen)
	if !within || err != nil {
		return false, err
	}
	info, err := dir.Lstat(name)
	if err != nil && !missingWorktreePath(err) {
		return false, err
	}
	seen[name] = info != nil && info.IsDir()
	return seen[name], nil
}

func missingWorktreePath(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func writeFingerprintText(h hash.Hash, value string) {
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(value)))
	h.Write(size[:])
	io.WriteString(h, value)
}

func (e worktreeFileEntry) writeStat(h hash.Hash) {
	modified, changed := e.info.ModTime(), e.stamp.changed
	var record [1 + 9*8]byte
	stat := record[:1]
	stat[0] = 1 // present
	for _, field := range [...]uint64{
		uint64(e.info.Mode()), uint64(e.info.Size()), uint64(modified.Unix()), uint64(modified.Nanosecond()),
		uint64(changed.Unix()), uint64(changed.Nanosecond()), e.stamp.device, e.stamp.id, e.stamp.changeID,
	} {
		stat = binary.LittleEndian.AppendUint64(stat, field)
	}
	h.Write(stat)
	if e.stamp.window == 0 {
		h.Write([]byte{0})
	} else {
		h.Write([]byte{1})
	}
}

func sameWorktreeFile(expected, actual os.FileInfo) bool {
	return expected.Mode() == actual.Mode() && expected.Size() == actual.Size() &&
		expected.ModTime().Equal(actual.ModTime()) && os.SameFile(expected, actual)
}

func (s worktreeScan) hashContent(ctx context.Context, h hash.Hash, entry worktreeFileEntry, buffer []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := s.open(entry.name)
	if err != nil {
		return err
	}
	opened, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if !sameWorktreeFile(entry.info, opened) {
		f.Close()
		return ErrStaleIndex
	}
	writeFingerprintText(h, entry.name)
	size, copyErr := io.CopyBuffer(h, contextFileReader{ctx, io.LimitReader(f, entry.info.Size()+1)}, buffer)
	if err := errors.Join(copyErr, f.Close()); err != nil {
		return err
	}
	info, err := s.dir.Lstat(entry.name)
	if err != nil {
		return err
	}
	if size != entry.info.Size() || !sameWorktreeFile(entry.info, info) {
		return ErrStaleIndex
	}
	stamp, err := s.stamp(entry.name, info)
	if err != nil {
		return err
	}
	if stamp != entry.stamp {
		return ErrStaleIndex
	}
	return nil
}

type contextFileReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextFileReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
