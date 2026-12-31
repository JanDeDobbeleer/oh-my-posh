package gitstatus

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

type indexEntryRef struct {
	entry *indexEntry
	seen  bool
}

const (
	goosWindows = "windows"
	gitDirName  = ".git"
)

// statInWalk selects the tracked-file stat strategy. On Windows, directory
// enumeration returns size+mtime for free, so entries are compared during
// the walk. Elsewhere ReadDir yields names only and every DirEntry.Info()
// is an lstat syscall — a flat worker pool over the index entries (git's
// preload_index equivalent) parallelizes those far better than the
// per-directory walk can.
var statInWalk = runtime.GOOS == goosWindows

// scanner holds the shared, read-mostly state of one parallel worktree walk.
// Counters are atomics; every index entry has a unique path so each
// indexEntryRef is only ever touched by one goroutine.
type scanner struct {
	indexModTime     time.Time
	lowerEntries     map[string]*indexEntryRef
	unmerged         map[string]bool
	sem              chan struct{}
	entries          map[string]*indexEntryRef
	untrackedMode    string
	repoRoot         string
	sortedPaths      []string
	lowerSortedPaths []string
	unmergedSorted   []string
	wg               sync.WaitGroup
	untracked        atomic.Int64
	modified         atomic.Int64
	added            atomic.Int64
	deleted          atomic.Int64
	caseInsensitive  bool
	fileMode         bool
	ignoreCase       bool
}

// scanWorktree compares every tracked entry against the on-disk state and
// collects untracked files/directories, filling in result.Working.
func scanWorktree(opts Options, idx *gitIndex, indexModTime time.Time, untrackedMode string, fileMode, ignoreCase bool, basePatterns []gitignore.Pattern, result *Result) {
	s := &scanner{
		entries:       make(map[string]*indexEntryRef, len(idx.Entries)),
		unmerged:      map[string]bool{},
		sem:           make(chan struct{}, runtime.NumCPU()),
		untrackedMode: untrackedMode,
		repoRoot:      opts.RepoRoot,
		indexModTime:  indexModTime,
		fileMode:      fileMode,
		ignoreCase:    ignoreCase,
		// Case-insensitive filesystems can report a tracked path back with
		// different casing than the index stores, which would otherwise look
		// like an untracked file paired with a deleted one.
		caseInsensitive: runtime.GOOS == goosWindows || runtime.GOOS == "darwin",
	}

	for i := range idx.Entries {
		e := &idx.Entries[i]
		if e.Stage != 0 {
			s.unmerged[e.Name] = true
			continue
		}
		s.entries[e.Name] = &indexEntryRef{entry: e}
		s.sortedPaths = append(s.sortedPaths, e.Name)
	}
	sort.Strings(s.sortedPaths)

	if s.caseInsensitive {
		s.lowerEntries = make(map[string]*indexEntryRef, len(s.entries))
		s.lowerSortedPaths = make([]string, 0, len(s.sortedPaths))
		for path, ref := range s.entries {
			s.lowerEntries[strings.ToLower(path)] = ref
		}
		for _, p := range s.sortedPaths {
			s.lowerSortedPaths = append(s.lowerSortedPaths, strings.ToLower(p))
		}
		sort.Strings(s.lowerSortedPaths)
	}

	s.unmergedSorted = slices.Sorted(maps.Keys(s.unmerged))
	result.Staging.Unmerged = len(s.unmerged)
	result.Working.Unmerged = len(s.unmerged)

	if !statInWalk {
		s.statTrackedEntries()
	}

	// with the flat pool active and untracked detection off, the walk has
	// nothing left to contribute
	if statInWalk || untrackedMode != "no" {
		s.walk(opts.RepoRoot, "", basePatterns)
	}
	s.wg.Wait()

	result.Working.Untracked += int(s.untracked.Load())
	result.Working.Modified += int(s.modified.Load())
	result.Working.Added += int(s.added.Load())
	result.Working.Deleted += int(s.deleted.Load())

	if statInWalk {
		for _, p := range s.sortedPaths {
			ref := s.entries[p]
			if !ref.seen && !ref.entry.skipWorktreeCheck() {
				result.Working.Deleted++
			}
		}
	}
}

// statTrackedEntries fans a worker pool out over the tracked entries,
// comparing each against one direct lstat. Runs concurrently with the
// untracked walk; the two share only atomic counters.
func (s *scanner) statTrackedEntries() {
	if len(s.sortedPaths) == 0 {
		return
	}

	workers := runtime.NumCPU()
	chunk := (len(s.sortedPaths) + workers - 1) / workers

	for start := 0; start < len(s.sortedPaths); start += chunk {
		end := min(start+chunk, len(s.sortedPaths))

		s.wg.Add(1)
		go func(paths []string) {
			defer s.wg.Done()
			for _, p := range paths {
				s.statEntry(s.entries[p].entry)
			}
		}(s.sortedPaths[start:end])
	}
}

func (e *indexEntry) skipWorktreeCheck() bool {
	return e.SkipWorktree || e.AssumeValid
}

func (s *scanner) statEntry(e *indexEntry) {
	if e.skipWorktreeCheck() {
		return
	}

	fullPath := filepath.Join(s.repoRoot, filepath.FromSlash(e.Name))

	info, err := os.Lstat(fullPath)
	if err != nil {
		s.deleted.Add(1)
		return
	}

	// tracked file replaced by a directory: porcelain reports the file as
	// deleted and hides the directory's contents
	if info.IsDir() && e.Mode != modeSymlink {
		s.deleted.Add(1)
		return
	}

	s.compareEntry(e, fullPath, info)
}

// compareEntry applies the stat-cache comparison shared by both strategies:
// intent-to-add, symlinks, type changes, the executable bit, size, mtime,
// and the racy-index rehash.
func (s *scanner) compareEntry(e *indexEntry, fullPath string, info os.FileInfo) {
	if e.IntentToAdd {
		s.added.Add(1)
		return
	}

	onDiskSymlink := info.Mode()&fs.ModeSymlink != 0

	// file<->symlink type change: porcelain reports T, which the segment's
	// counting ignores — count nothing, mirroring the exec path
	if (e.Mode == modeSymlink) != onDiskSymlink {
		return
	}

	if e.Mode == modeSymlink {
		if !symlinkMatches(fullPath, e.Hash) {
			s.modified.Add(1)
		}
		return
	}

	// executable-bit change; only when the filesystem records one
	// (core.filemode), like git's trust_executable_bit
	if s.fileMode && (uint32(info.Mode().Perm())^e.Mode)&0o100 != 0 {
		s.modified.Add(1)
		return
	}

	if uint32(info.Size()) != e.Size {
		s.modified.Add(1)
		return
	}

	mt := info.ModTime()
	sec, nsec := mt.Unix(), mt.Nanosecond()
	clean := sec == int64(e.MtimeSec) && (uint32(nsec) == e.MtimeNsec || e.MtimeNsec == 0)
	// Racy check: an index entry recorded at or after the index file's own
	// mtime can't be trusted from stat comparison alone (the file could
	// have changed again within the same timestamp tick), so force a
	// rehash even though the stat matched.
	racy := !entryTimeBefore(e, s.indexModTime)
	if clean && !racy {
		return
	}

	if !blobMatches(fullPath, e.Hash) {
		s.modified.Add(1)
	}
}

func entryTimeBefore(e *indexEntry, t time.Time) bool {
	sec := int64(e.MtimeSec)
	if sec != t.Unix() {
		return sec < t.Unix()
	}
	return int64(e.MtimeNsec) < int64(t.Nanosecond())
}

func (s *scanner) lookup(rel string) (*indexEntryRef, bool) {
	if ref, ok := s.entries[rel]; ok {
		return ref, true
	}
	if !s.caseInsensitive {
		return nil, false
	}
	ref, ok := s.lowerEntries[strings.ToLower(rel)]
	return ref, ok
}

func (s *scanner) hasTrackedPrefix(dirSlash string) bool {
	if hasSortedPrefix(s.unmergedSorted, dirSlash) {
		return true
	}

	// on case-insensitive platforms the folded list covers exact hits too
	if s.caseInsensitive {
		return hasSortedPrefix(s.lowerSortedPaths, strings.ToLower(dirSlash))
	}

	return hasSortedPrefix(s.sortedPaths, dirSlash)
}

func hasSortedPrefix(sorted []string, prefix string) bool {
	i := sort.SearchStrings(sorted, prefix)
	return i < len(sorted) && strings.HasPrefix(sorted[i], prefix)
}

// descend walks a subdirectory, on its own goroutine when the concurrency
// budget allows, inline otherwise.
func (s *scanner) descend(dir, name, childRel string, patterns []gitignore.Pattern) {
	sub := filepath.Join(dir, name)
	select {
	case s.sem <- struct{}{}:
		s.wg.Go(func() {
			defer func() { <-s.sem }()
			s.walk(sub, childRel, patterns)
		})
	default:
		s.walk(sub, childRel, patterns)
	}
}

// isTrackableFile reports whether git lists a non-directory entry at all.
// Named pipes, sockets, devices and irregular entries stay invisible to
// git status, so counting them reports a clean worktree as dirty.
func isTrackableFile(mode fs.FileMode) bool {
	return mode.IsRegular() || mode&fs.ModeSymlink != 0
}

func (s *scanner) walk(dir, rel string, patterns []gitignore.Pattern) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	if ps := readIgnoreFile(filepath.Join(dir, ".gitignore"), rel, s.ignoreCase); ps != nil {
		// Full-capacity reslice: appending copies into a new backing
		// array instead of sharing one with sibling goroutines.
		patterns = append(slices.Clip(patterns), ps...)
	}

	matcher := gitignore.NewMatcher(patterns)
	match := func(childRel string, isDir bool) bool {
		return matcher.Match(splitPath(childRel, s.ignoreCase), isDir)
	}

	for _, de := range des {
		name := de.Name()
		if name == gitDirName {
			continue
		}

		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}

		// Checked before de.IsDir(): a tracked symlink-to-directory can
		// be reported as a directory by ReadDir (Windows junctions), in
		// which case it must still be treated as the tracked file it
		// is, not descended into.
		if ref, tracked := s.lookup(childRel); tracked {
			if statInWalk {
				s.walkCompare(dir, name, ref, de)
			}
			continue
		}

		if s.unmerged[childRel] {
			continue
		}

		if de.IsDir() {
			s.walkDir(dir, name, childRel, patterns, match)
			continue
		}

		if !isTrackableFile(de.Type()) {
			continue
		}

		if s.untrackedMode == "no" {
			continue
		}
		if match(childRel, false) {
			continue
		}
		s.untracked.Add(1)
	}
}

// walkCompare resolves a tracked entry during the walk (Windows strategy).
// Every index entry has a unique path, so exactly one goroutine ever visits
// a given ref; writing ref.seen here needs no synchronization, only the
// wg.Wait() happens-before edge before it's read back on the caller side.
func (s *scanner) walkCompare(dir, name string, ref *indexEntryRef, de os.DirEntry) {
	ref.seen = true
	e := ref.entry

	if e.skipWorktreeCheck() {
		return
	}

	if de.IsDir() && e.Mode != modeSymlink {
		// tracked file replaced by a directory: porcelain reports the file
		// as deleted (via the unseen pass) and hides the directory's
		// contents
		ref.seen = false
		return
	}

	info, err := de.Info()
	if err != nil {
		return
	}

	s.compareEntry(e, filepath.Join(dir, name), info)
}

// walkDir handles a directory entry that holds no tracked file itself:
// descend when tracked files live beneath it, otherwise apply the untracked
// mode.
func (s *scanner) walkDir(dir, name, childRel string, patterns []gitignore.Pattern, match func(string, bool) bool) {
	if s.hasTrackedPrefix(childRel + "/") {
		s.descend(dir, name, childRel, patterns)
		return
	}

	if s.untrackedMode == "no" {
		return
	}

	if match(childRel, true) {
		return
	}

	// git never looks inside a nested repository, not even in "all" mode
	if s.untrackedMode == "all" && !isNestedRepo(filepath.Join(dir, name)) {
		s.descend(dir, name, childRel, patterns)
		return
	}

	// collapse to one untracked entry iff the directory is a repository or
	// contains at least one non-ignored file.
	if dirHasVisibleFile(filepath.Join(dir, name), childRel, patterns, s.ignoreCase) {
		s.untracked.Add(1)
	}
}

func symlinkMatches(path string, want plumbing.Hash) bool {
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	// git stores link targets with forward slashes; Windows reads them back with backslashes
	return blobSHA([]byte(filepath.ToSlash(target))) == want
}

// blobMatches hashes the file as a git blob and compares. Falls back to a
// CRLF-normalized hash to absorb autocrlf checkouts.
func blobMatches(path string, want plumbing.Hash) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	if blobSHA(data) == want {
		return true
	}

	if bytes.Contains(data, []byte("\r\n")) {
		normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		return blobSHA(normalized) == want
	}

	return false
}

func blobSHA(data []byte) plumbing.Hash {
	h := plumbing.NewHasher(plumbing.BlobObject, int64(len(data)))
	h.Write(data)
	return h.Sum()
}
