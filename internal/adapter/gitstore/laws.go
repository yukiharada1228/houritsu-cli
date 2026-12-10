package gitstore

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// DocParser parses one law file (implemented by adapter/mdparser and
// injected by cmd/houritsu, because adapters do not import each other).
type DocParser func(path string, data []byte) (domain.LawDocument, error)

// MetaParser parses only the frontmatter of a law file.
type MetaParser func(path string, data []byte) (domain.LawMeta, error)

// Laws implements usecase.LawRepository and usecase.LawCatalog on a Store.
type Laws struct {
	Store     *Store
	ParseDoc  DocParser
	ParseMeta MetaParser
	// Memoize caches repository-wide reads (the stamp of main and the
	// shallow boundary) for the lifetime of the value. It suits a
	// single-shot CLI process, where the resolver, the repository and the
	// history reader would otherwise repeat the same git calls; a
	// long-lived process must leave it off to see sync updates.
	Memoize bool

	mu      sync.Mutex
	stamp   string
	shallow map[string]bool
}

var (
	_ usecase.LawRepository = (*Laws)(nil)
	_ usecase.LawCatalog    = (*Laws)(nil)
)

func (l *Laws) notFound(ctx context.Context, err error) error {
	if !l.Store.isRepo(ctx) {
		return &domain.RepoNotFoundError{Path: l.Store.Path}
	}
	return err
}

// Stamp implements usecase.LawCatalog: the tree of main (opaque, never printed).
func (l *Laws) Stamp(ctx context.Context) (string, error) {
	if l.Memoize {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.stamp != "" {
			return l.stamp, nil
		}
	}
	out, err := l.Store.git(ctx, "rev-parse", "--verify", "-q", BranchMain+"^{tree}")
	if err != nil {
		return "", l.notFound(ctx, err)
	}
	if l.Memoize {
		l.stamp = out
	}
	return out, nil
}

// lawPaths lists law files on rev, keyed by law ID.
func (l *Laws) lawPaths(ctx context.Context, rev string) ([]string, error) {
	out, err := l.Store.git(ctx, "ls-tree", "-r", "--name-only", rev, "--", "laws")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\n") {
		if strings.HasSuffix(p, ".md") {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// ListMeta implements usecase.LawCatalog. It reads the frontmatter of every
// law file on main through git cat-file --batch.
func (l *Laws) ListMeta(ctx context.Context) ([]domain.LawMeta, error) {
	paths, err := l.lawPaths(ctx, BranchMain)
	if err != nil {
		return nil, l.notFound(ctx, err)
	}
	objs := make([]string, len(paths))
	for i, p := range paths {
		objs[i] = BranchMain + ":" + p
	}
	out := make([]domain.LawMeta, 0, len(paths))
	err = l.Store.catFile(ctx, objs, func(i int, data []byte) error {
		m, err := l.ParseMeta(paths[i], frontmatterOnly(data))
		if err != nil {
			return nil // skip malformed files rather than failing the whole index
		}
		out = append(out, m)
		return nil
	})
	return out, err
}

// frontmatterOnly trims data after the closing --- so that parsing the
// metadata does not depend on the body.
func frontmatterOnly(data []byte) []byte {
	if i := bytes.Index(data, []byte("\n---\n")); i >= 0 {
		return data[:i+5]
	}
	return data
}

func (l *Laws) revFor(ctx context.Context, at domain.PointInTime) (string, error) {
	switch at.Kind {
	case domain.PointUpcoming:
		if _, err := l.Store.git(ctx, "rev-parse", "--verify", "-q", RefUpcoming); err != nil {
			return "", fmt.Errorf("origin/upcoming is not available; run `houritsu sync`")
		}
		return RefUpcoming, nil
	case domain.PointAt:
		if at.NeedsTrailerScan() {
			return l.scanEnforced(ctx, at)
		}
		before := at.Date.Format("2006-01-02") + "T23:59:59+09:00"
		out, err := l.Store.git(ctx, "rev-list", "-1", "--before="+before, BranchMain)
		if err != nil {
			return "", err
		}
		return out, nil
	}
	return BranchMain, nil
}

// Load implements usecase.LawRepository.
func (l *Laws) Load(ctx context.Context, id domain.LawID, at domain.PointInTime) (domain.LawDocument, domain.Version, error) {
	if _, err := l.Stamp(ctx); err != nil {
		return domain.LawDocument{}, domain.Version{}, err
	}
	rev, err := l.revFor(ctx, at)
	if err != nil {
		return domain.LawDocument{}, domain.Version{}, err
	}
	notIn := &domain.NotInForceAtError{ID: id, Point: at, Note: domain.CoverageNote}
	if at.Kind == domain.PointAt && len(l.shallowCommits(ctx)) > 0 {
		notIn.Note += "。データリポジトリが浅いクローン（shallow）のため古い版を取得していない可能性がある（houritsu sync で完全な履歴を取得できる）"
	}
	// On a shallow clone, a date before the boundary commit can still be
	// answered by the boundary version when that version's own enforcement
	// date is on or before it (the file was in force from then until the
	// boundary).
	fromBoundary := false
	if rev == "" && at.Kind == domain.PointAt && len(l.shallowCommits(ctx)) > 0 {
		if out, err := l.Store.git(ctx, "rev-list", "--max-parents=0", BranchMain); err == nil && out != "" {
			lines := strings.Split(out, "\n")
			rev, fromBoundary = lines[len(lines)-1], true
		}
	}
	if rev == "" {
		return domain.LawDocument{}, domain.Version{}, notIn
	}
	commit, err := l.Store.git(ctx, "rev-parse", "--verify", "-q", rev+"^{commit}")
	if err != nil {
		return domain.LawDocument{}, domain.Version{}, err
	}
	// Read the file in one cat-file call by asking for every possible
	// type directory; the absent ones are reported missing.
	cands := candidatePaths(id)
	objs := make([]string, len(cands))
	for i, p := range cands {
		objs[i] = commit + ":" + p
	}
	var (
		doc  domain.LawDocument
		path string
	)
	err = l.Store.catFileOpt(ctx, objs, true, func(i int, data []byte) error {
		if data == nil || path != "" {
			return nil
		}
		path = cands[i]
		var perr error
		doc, perr = l.ParseDoc(path, data)
		return perr
	})
	if err != nil {
		return domain.LawDocument{}, domain.Version{}, err
	}
	if path == "" {
		return domain.LawDocument{}, domain.Version{}, notIn
	}
	v := domain.Version{
		Ref:        domain.NewVersionRef(commit),
		Point:      at,
		Enforced:   domain.ParseEnforced(doc.Meta.Amendment.Enforced),
		Amendment:  doc.Meta.Amendment,
		RevisionID: doc.Meta.RevisionID,
		Upcoming:   at.Kind == domain.PointUpcoming,
	}
	if v.Enforced.Status == domain.EnforcedUnknown && v.Amendment.LawNum == "" {
		// No amendment in the frontmatter: fall back to the commit that last
		// changed the file.
		if out, err := l.Store.git(ctx, "log", "-1", "--format=%B", commit, "--", path); err == nil && out != "" {
			a := parseBody(out)
			v.Enforced, v.Amendment = a.Enforced, a.Law
		}
	}
	if fromBoundary && (v.Enforced.Status != domain.EnforcedDate || v.Enforced.Date > at.Date.Format("2006-01-02")) {
		return domain.LawDocument{}, domain.Version{}, notIn
	}
	return doc, v, nil
}

// scanEnforced resolves a date before 1970-01-02, where upstream clamps
// commit dates, by reading the Enforced trailers of the clamped commits
// (DESIGN.md 3.3). It returns "" when nothing was in force yet.
func (l *Laws) scanEnforced(ctx context.Context, at domain.PointInTime) (string, error) {
	before := domain.EpochFloor.Format("2006-01-02") + "T23:59:59+09:00"
	out, err := l.Store.git(ctx, "log", "--first-parent", "--before="+before,
		"--format=%H%x00%(trailers:key=Enforced,valueonly,separator=%x2c)", BranchMain, "--")
	if err != nil {
		return "", err
	}
	want := at.Date.Format("2006-01-02")
	for _, line := range strings.Split(out, "\n") {
		commit, enf, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		e := domain.ParseEnforced(strings.TrimSpace(enf))
		if e.Status == domain.EnforcedDate && e.Date <= want {
			return commit, nil // newest first: the first one in force wins
		}
	}
	return "", nil
}

var lawTypeDirs = []string{"act", "cabinet-order", "constitution", "imperial-order", "ministerial-ordinance", "rule"}

// candidatePaths lists laws/<type>/<id[:3]>/<id>.md for every type.
func candidatePaths(id domain.LawID) []string {
	if len(id) < 3 || strings.ContainsAny(string(id), "/:\n") {
		return nil
	}
	out := make([]string, len(lawTypeDirs))
	for i, t := range lawTypeDirs {
		out[i] = "laws/" + t + "/" + string(id)[:3] + "/" + string(id) + ".md"
	}
	return out
}

// findPath locates laws/<type>/<id[:3]>/<id>.md in commit.
func (l *Laws) findPath(ctx context.Context, commit string, id domain.LawID) (string, error) {
	if len(id) < 3 {
		return "", nil
	}
	args := []string{"ls-tree", "-r", "--name-only", commit, "--"}
	for _, t := range lawTypeDirs {
		args = append(args, "laws/"+t+"/"+string(id)[:3]+"/"+string(id)+".md")
	}
	out, err := l.Store.git(ctx, args...)
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

// LoadMany implements usecase.LawRepository. Refs produced by the history
// reader carry the blob path; all versions are read in one cat-file batch.
func (l *Laws) LoadMany(ctx context.Context, id domain.LawID, versions []domain.VersionRef) ([]domain.LawDocument, error) {
	objs := make([]string, len(versions))
	paths := make([]string, len(versions))
	for i, v := range versions {
		commit, p, ok := strings.Cut(v.Internal(), ":")
		if !ok {
			var err error
			if p, err = l.findPath(ctx, commit, id); err != nil {
				return nil, err
			}
			if p == "" {
				return nil, &domain.NotInForceAtError{ID: id, Note: domain.CoverageNote}
			}
		}
		objs[i], paths[i] = commit+":"+p, p
	}
	out := make([]domain.LawDocument, 0, len(versions))
	err := l.Store.catFile(ctx, objs, func(i int, data []byte) error {
		d, perr := l.ParseDoc(paths[i], data)
		out = append(out, d)
		return perr
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// catFile streams the objects through one git cat-file --batch process and
// calls fn with each blob's content in order.
func (s *Store) catFile(ctx context.Context, objs []string, fn func(i int, data []byte) error) error {
	return s.catFileOpt(ctx, objs, false, fn)
}

// catFileOpt is catFile; with allowMissing, a missing object calls fn
// with nil data instead of failing.
func (s *Store) catFileOpt(ctx context.Context, objs []string, allowMissing bool, fn func(i int, data []byte) error) error {
	if len(objs) == 0 {
		return nil
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if len(objs) > 100 {
		timeout = s.SyncTimeout
		if timeout <= 0 {
			timeout = DefaultSyncTimeout
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.gitBin(), "-C", s.Path, "cat-file", "--batch")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, s.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return ErrGitNotFound
		}
		return err
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		w := bufio.NewWriter(stdin)
		for _, o := range objs {
			_, _ = w.WriteString(o + "\n")
		}
		_ = w.Flush()
		_ = stdin.Close()
	}()
	r := bufio.NewReaderSize(stdout, 1<<16)
	var ferr error
	for i := range objs {
		header, err := r.ReadString('\n')
		if err != nil {
			ferr = fmt.Errorf("git cat-file: %w: %s", err, strings.TrimSpace(stderr.String()))
			break
		}
		f := strings.Fields(header)
		if len(f) >= 2 && f[len(f)-1] == "missing" && allowMissing {
			if err := fn(i, nil); err != nil {
				ferr = err
				break
			}
			continue
		}
		if len(f) == 2 && f[1] == "missing" {
			ferr = fmt.Errorf("git cat-file: object missing for %s", filepath.Base(objs[i]))
			break
		}
		if len(f) != 3 {
			ferr = fmt.Errorf("git cat-file: unexpected header %q", strings.TrimSpace(header))
			break
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			ferr = err
			break
		}
		buf := make([]byte, n+1) // content + trailing LF
		if _, err := io.ReadFull(r, buf); err != nil {
			ferr = err
			break
		}
		if err := fn(i, buf[:n]); err != nil {
			ferr = err
			break
		}
	}
	if ferr != nil {
		cancel()
	}
	_, _ = io.Copy(io.Discard, r)
	wg.Wait()
	werr := cmd.Wait()
	if ferr != nil {
		return ferr
	}
	if werr != nil && ctx.Err() != nil {
		return fmt.Errorf("git cat-file: timed out after %s", timeout)
	}
	return werr
}
