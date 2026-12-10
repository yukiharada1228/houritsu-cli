package gitstore

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var _ usecase.TextSearcher = (*Laws)(nil)

// Grep implements usecase.TextSearcher with git grep on the tree of the
// requested point in time. Fixed strings are the default; Regex uses
// POSIX extended regular expressions (git grep -E).
func (l *Laws) Grep(ctx context.Context, q usecase.GrepQuery) ([]usecase.GrepHit, error) {
	if _, err := l.Stamp(ctx); err != nil {
		return nil, err
	}
	rev, err := l.revFor(ctx, q.At)
	if err != nil {
		return nil, err
	}
	if rev == "" {
		// No commit on or before the date: say so rather than reporting
		// "no match" (on a shallow clone the history is cut off).
		e := &domain.NotInForceAtError{ID: "the data", Point: q.At, Note: domain.CoverageNote}
		if len(l.shallowCommits(ctx)) > 0 {
			e.Note += "。データリポジトリが浅いクローン（shallow）のため古い版を取得していない（houritsu sync で完全な履歴を取得できる）"
		}
		return nil, e
	}
	commit, err := l.Store.git(ctx, "rev-parse", "--verify", "-q", rev+"^{commit}")
	if err != nil {
		return nil, err
	}
	args := []string{"-C", l.Store.Path, "grep", "-I", "-n", "-z", "--no-color", "--full-name"}
	if q.Regex {
		args = append(args, "-E")
	} else {
		args = append(args, "-F")
	}
	args = append(args, "-e", q.Pattern)
	if !q.Regex {
		for _, a := range q.Alternatives {
			args = append(args, "-e", a)
		}
	}
	args = append(args, commit, "--")
	args = append(args, grepPathspecs(q)...)

	timeout := l.Store.SyncTimeout
	if timeout <= 0 {
		timeout = DefaultSyncTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, l.Store.gitBin(), args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, l.Store.Env...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrGitNotFound
		}
		return nil, err
	}
	hits, perr := parseGrep(bufio.NewReaderSize(stdout, 1<<16), commit, q.Limit)
	if perr != nil || (q.Limit > 0 && len(hits) >= q.Limit) {
		cancel() // enough lines (or a parse error): stop git early
	}
	werr := cmd.Wait()
	if perr != nil {
		return nil, perr
	}
	if q.Limit > 0 && len(hits) >= q.Limit {
		return hits, nil
	}
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) && ee.ExitCode() == 1 && stderr.Len() == 0 {
			return nil, nil // no match
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git grep: timed out after %s", timeout)
		}
		return nil, fmt.Errorf("git grep: %w: %s", werr, strings.TrimSpace(stderr.String()))
	}
	return hits, nil
}

func grepPathspecs(q usecase.GrepQuery) []string {
	var specs []string
	for _, id := range q.LawIDs {
		if len(id) >= 3 {
			specs = append(specs, ":(glob)laws/*/"+string(id)[:3]+"/"+string(id)+".md")
		}
	}
	if len(specs) > 0 {
		return specs // a law already fixes its type
	}
	for _, t := range q.Types {
		if d := t.Dir(); d != "" {
			specs = append(specs, "laws/"+d+"/")
		}
	}
	if len(specs) == 0 {
		specs = []string{"laws/"}
	}
	return specs
}

// parseGrep reads `git grep -n -z <commit>` output records:
// <commit>:<path> NUL <line> NUL <text> LF.
func parseGrep(r *bufio.Reader, commit string, limit int) ([]usecase.GrepHit, error) {
	var hits []usecase.GrepHit
	prefix := commit + ":"
	for limit <= 0 || len(hits) < limit {
		rec, err := r.ReadString('\n')
		if rec == "" && err != nil {
			break
		}
		rec = strings.TrimSuffix(rec, "\n")
		name, rest, ok1 := strings.Cut(rec, "\x00")
		num, text, ok2 := strings.Cut(rest, "\x00")
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("git grep: unexpected output %q", truncateForError(rec))
		}
		path := strings.TrimPrefix(name, prefix)
		n, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("git grep: bad line number %q", num)
		}
		base := path[strings.LastIndexByte(path, '/')+1:]
		hits = append(hits, usecase.GrepHit{
			LawID: domain.LawID(strings.TrimSuffix(base, ".md")),
			Path:  path, Line: n, Text: strings.TrimSuffix(text, "\r"),
			Ref: domain.NewVersionRef(commit + ":" + path),
		})
	}
	return hits, nil
}

func truncateForError(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}
