package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// DefaultUpstream is the upstream houritsu data repository.
const DefaultUpstream = "https://github.com/Kohei-Wada/houritsu"

// Default timeouts.
const (
	DefaultTimeout     = 30 * time.Second
	DefaultSyncTimeout = 2 * time.Hour
)

// cloneSuffix names the temporary sibling directory a first clone is made
// in; it is renamed to Path only after clone and checkout both succeed.
const cloneSuffix = ".houritsu-clone-tmp"

// Branch and remote-tracking refs used by the store.
const (
	BranchMain  = "main"
	RefUpcoming = "refs/remotes/origin/upcoming"
	RefOrigMain = "refs/remotes/origin/main"
)

// ErrDirtyWorktree is returned by Sync when the data repository has local
// modifications; sync resets hard and must not destroy them silently.
var ErrDirtyWorktree = errors.New("data repository has local changes; refusing to reset")

// ErrGitNotFound is returned when the git binary is not available.
var ErrGitNotFound = errors.New("git command not found")

// Store is the git-backed data repository.
type Store struct {
	Path        string
	Upstream    string        // clone source; DefaultUpstream when empty
	Git         string        // git binary; "git" when empty
	Timeout     time.Duration // per-command timeout for reads
	SyncTimeout time.Duration // per-command timeout for clone/fetch; DefaultSyncTimeout when zero
	Env         []string      // extra environment (appended to os.Environ)
}

var _ usecase.RepoSyncer = (*Store)(nil)

// New returns a Store for path with default settings.
func New(path string) *Store { return &Store{Path: path} }

func (s *Store) gitBin() string {
	if s.Git != "" {
		return s.Git
	}
	return "git"
}

// run executes git with args. dir == "" runs without -C.
func (s *Store) run(ctx context.Context, timeout time.Duration, dir string, args ...string) (string, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	full := args
	if dir != "" {
		full = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, s.gitBin(), full...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, s.Env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", ErrGitNotFound
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("git %s: timed out after %s", args[0], timeout)
		}
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (s *Store) syncTimeout() time.Duration {
	if s.SyncTimeout > 0 {
		return s.SyncTimeout
	}
	return DefaultSyncTimeout
}

func (s *Store) git(ctx context.Context, args ...string) (string, error) {
	return s.run(ctx, s.Timeout, s.Path, args...)
}

// isRepo reports whether Path is a git work tree root with a main branch.
func (s *Store) isRepo(ctx context.Context) bool {
	if fi, err := os.Stat(s.Path); err != nil || !fi.IsDir() {
		return false
	}
	top, err := s.git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	a, err1 := filepath.EvalSymlinks(top)
	b, err2 := filepath.EvalSymlinks(s.Path)
	return err1 == nil && err2 == nil && a == b
}

// Status implements usecase.RepoSyncer. A missing repository is reported
// with Found=false, not as an error.
func (s *Store) Status(ctx context.Context) (usecase.RepoStatus, error) {
	st := usecase.RepoStatus{Path: s.Path}
	v, err := s.run(ctx, s.Timeout, "", "--version")
	if err != nil {
		if errors.Is(err, ErrGitNotFound) {
			return st, nil
		}
		return st, err
	}
	st.GitAvailable = true
	st.GitVersion = strings.TrimPrefix(v, "git version ")
	if !s.isRepo(ctx) {
		return st, nil
	}
	st.Found = true

	if p, _ := s.git(ctx, "config", "--get", "remote.origin.promisor"); p == "true" {
		st.PartialClone = true
	} else if f, _ := s.git(ctx, "config", "--get", "remote.origin.partialclonefilter"); f != "" {
		st.PartialClone = true
	}
	if sh, _ := s.git(ctx, "rev-parse", "--is-shallow-repository"); sh == "true" {
		st.Shallow = true
	}
	if gd, err := s.git(ctx, "rev-parse", "--absolute-git-dir"); err == nil {
		for _, f := range []string{"FETCH_HEAD", "packed-refs"} {
			if fi, err := os.Stat(filepath.Join(gd, f)); err == nil {
				st.LastFetched = fi.ModTime()
				break
			}
		}
	}
	if enf, err := s.git(ctx, "log", "-1", "--format=%(trailers:key=Enforced,valueonly)", BranchMain, "--"); err == nil {
		st.MainEnforced = domain.ParseEnforced(firstLine(enf))
	} else {
		return st, fmt.Errorf("reading main: %w", err)
	}
	if _, err := s.git(ctx, "rev-parse", "--verify", "-q", RefUpcoming); err == nil {
		st.UpcomingPresent = true
	}
	if n, err := s.countLaws(ctx, BranchMain); err == nil {
		st.LawCount = n
	} else {
		return st, err
	}
	if tree, err := s.git(ctx, "rev-parse", BranchMain+"^{tree}"); err == nil {
		st.Stamp = tree
	}
	// An interrupted checkout leaves tracked files missing from the work
	// tree. Reads use git objects, but report it so sync can repair it.
	// Compare with HEAD so that deletions recorded in the index (a checkout
	// that stopped before writing the index fully) are counted too.
	if lock, _ := s.indexLock(ctx); lock != "" {
		st.IndexLocked = true
	}
	if del, err := s.git(ctx, "diff", "--name-only", "--no-renames", "--diff-filter=D", "HEAD"); err == nil && del != "" {
		st.MissingFiles = strings.Count(del, "\n") + 1
	}
	return st, nil
}

func (s *Store) countLaws(ctx context.Context, rev string) (int, error) {
	out, err := s.git(ctx, "ls-tree", "-r", "--name-only", rev, "--", "laws")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, l := range strings.Split(out, "\n") {
		if strings.HasSuffix(l, ".md") {
			n++
		}
	}
	return n, nil
}

// Sync implements usecase.RepoSyncer (DESIGN.md 2.2). It clones when the
// repository is missing, otherwise force-fetches main and upcoming and
// resets main hard to origin/main to follow upstream force-pushes.
func (s *Store) Sync(ctx context.Context, opt usecase.SyncOptions) (usecase.RepoStatus, error) {
	if s.isRepo(ctx) {
		if err := s.update(ctx); err != nil {
			return usecase.RepoStatus{Path: s.Path}, err
		}
	} else if err := s.clone(ctx, opt); err != nil {
		return usecase.RepoStatus{Path: s.Path}, err
	}
	return s.Status(ctx)
}

func (s *Store) upstream() string {
	if s.Upstream != "" {
		return s.Upstream
	}
	return DefaultUpstream
}

func (s *Store) clone(ctx context.Context, opt usecase.SyncOptions) error {
	if entries, err := os.ReadDir(s.Path); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s exists and is not a houritsu repository", s.Path)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	// Clone into a sibling temporary directory and rename it into place
	// only when clone and checkout both finished, so a timeout or an
	// interruption never leaves a half-checked-out repository at Path.
	// A leftover from an earlier interrupted run is discarded first.
	tmp := filepath.Clean(s.Path) + cloneSuffix
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	args := []string{"clone", "-q", "--branch", BranchMain}
	if !opt.Full {
		args = append(args, "--filter=blob:none")
	}
	args = append(args, s.upstream(), tmp)
	if _, err := s.run(ctx, s.syncTimeout(), "", args...); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	// clone fetches all branches, so origin/upcoming is already present.
	if err := os.Remove(s.Path); err != nil && !os.IsNotExist(err) {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

// staleLockAge is how old .git/index.lock must be before sync treats it
// as left behind by a killed git (an interrupted clone or checkout).
const staleLockAge = 10 * time.Minute

// indexLock returns the path and age of .git/index.lock, or "" if absent.
func (s *Store) indexLock(ctx context.Context) (string, time.Duration) {
	gd, err := s.git(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", 0
	}
	p := filepath.Join(gd, "index.lock")
	fi, err := os.Stat(p)
	if err != nil {
		return "", 0
	}
	return p, time.Since(fi.ModTime())
}

func (s *Store) update(ctx context.Context) error {
	if lock, age := s.indexLock(ctx); lock != "" {
		if age < staleLockAge {
			return fmt.Errorf("%s exists: another git process may be running in the data repository; retry later, or remove the file if no git process is running", lock)
		}
		if err := os.Remove(lock); err != nil {
			return err
		}
	}
	// Only missing files (an interrupted checkout) are repaired by the
	// hard reset below; real modifications are never discarded.
	dirty, err := s.git(ctx, "diff", "--name-only", "--diff-filter=d", "HEAD")
	if err != nil {
		return err
	}
	if dirty != "" {
		return ErrDirtyWorktree
	}
	fetch := []string{"fetch", "-q", "--force", "origin",
		"+refs/heads/main:" + RefOrigMain,
		"+refs/heads/upcoming:" + RefUpcoming}
	if _, err := s.run(ctx, s.syncTimeout(), s.Path, fetch...); err != nil {
		return err
	}
	// checkout and reset may download many blobs in a partial clone.
	if _, err := s.run(ctx, s.syncTimeout(), s.Path, "checkout", "-q", "-f", "-B", BranchMain, RefOrigMain); err != nil {
		return err
	}
	_, err = s.run(ctx, s.syncTimeout(), s.Path, "reset", "-q", "--hard", RefOrigMain)
	return err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
