package gitstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestLocate(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	tests := []struct {
		name string
		flag string
		env  map[string]string
		want string
		src  Source
	}{
		{"flag wins", "/a/repo", map[string]string{EnvRepo: "/b"}, "/a/repo", SourceFlag},
		{"env", "", map[string]string{EnvRepo: "/b/repo/"}, "/b/repo", SourceEnv},
		{"xdg", "", map[string]string{"XDG_DATA_HOME": "/x"}, "/x/houritsu/repo", SourceDefault},
		{"home", "", map[string]string{}, "/home/u/.local/share/houritsu/repo", SourceDefault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, src := Locate(tt.flag, env(tt.env), "/home/u")
			if got != filepath.FromSlash(tt.want) || src != tt.src {
				t.Fatalf("Locate = %q, %s; want %q, %s", got, src, tt.want, tt.src)
			}
		})
	}
}

func newStore(path string) *Store {
	return &Store{Path: path, Env: testutil.GitEnv("")}
}

func TestStatusOnFakeRepo(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	st, err := newStore(r.Dir).Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.GitAvailable || st.GitVersion == "" || !st.Found {
		t.Fatalf("status = %+v", st)
	}
	if st.MainEnforced.String() != "2022-04-01" || !st.UpcomingPresent || st.LawCount != 4 {
		t.Fatalf("status = %+v", st)
	}
	if st.PartialClone || st.Shallow || st.Stamp == "" {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusMissing(t *testing.T) {
	for _, p := range []string{filepath.Join(t.TempDir(), "nope"), t.TempDir()} {
		st, err := newStore(p).Status(context.Background())
		if err != nil || st.Found || !st.GitAvailable {
			t.Fatalf("Status(%s) = %+v, %v", p, st, err)
		}
	}
	// A subdirectory of some other repository is not the data repository.
	r := testutil.NewFakeRepo(t)
	st, err := newStore(filepath.Join(r.Dir, "laws")).Status(context.Background())
	if err != nil || st.Found {
		t.Fatalf("subdir status = %+v, %v", st, err)
	}
}

func TestStatusNoGit(t *testing.T) {
	s := &Store{Path: t.TempDir(), Git: "houritsu-no-such-git-binary"}
	st, err := s.Status(context.Background())
	if err != nil || st.GitAvailable || st.Found {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

func TestSyncCloneAndForcePush(t *testing.T) {
	ctx := context.Background()
	up := testutil.NewFakeRepo(t)
	dst := filepath.Join(t.TempDir(), "data", "repo")
	s := newStore(dst)
	s.Upstream = up.URL()

	st, err := s.Sync(ctx, usecase.SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !st.Found || !st.PartialClone || !st.UpcomingPresent || st.LawCount != 4 {
		t.Fatalf("after clone: %+v", st)
	}

	// Upstream rewrites history (daily force-push) and adds a commit.
	up.Git(t, "reset", "-q", "--hard", "main~1")
	up.AddMainCommit(t, "2025-04-01", "2025-04-01")
	st, err = s.Sync(ctx, usecase.SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if st.MainEnforced.String() != "2025-04-01" {
		t.Fatalf("after force-push sync: %+v", st)
	}
	// Repealed law existed in the dropped commit's parent → present again.
	if st.LawCount != 5 {
		t.Fatalf("law count after rewrite = %d", st.LawCount)
	}
	local := strings.TrimSpace(gitOut(t, dst, "rev-parse", "main"))
	remote := strings.TrimSpace(gitOut(t, up.Dir, "rev-parse", "main"))
	if local != remote {
		t.Fatal("local main does not match upstream main")
	}
	if !st.LastFetched.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("LastFetched = %v", st.LastFetched)
	}
}

func TestSyncFullClone(t *testing.T) {
	up := testutil.NewFakeRepo(t)
	s := newStore(filepath.Join(t.TempDir(), "repo"))
	s.Upstream = up.URL()
	st, err := s.Sync(context.Background(), usecase.SyncOptions{Full: true})
	if err != nil || st.PartialClone || !st.Found {
		t.Fatalf("full clone: %+v, %v", st, err)
	}
}

func TestSyncRefusesDirtyTree(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	if err := os.WriteFile(filepath.Join(r.Dir, filepath.FromSlash(testutil.PathPenalCode)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newStore(r.Dir)
	s.Upstream = r.URL()
	if _, err := s.Sync(context.Background(), usecase.SyncOptions{}); !errors.Is(err, ErrDirtyWorktree) {
		t.Fatalf("err = %v; want ErrDirtyWorktree", err)
	}
}

func TestSyncRefusesNonEmptyDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s := newStore(dir)
	s.Upstream = "file:///nonexistent"
	if _, err := s.Sync(context.Background(), usecase.SyncOptions{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestTimeout(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	s := newStore(r.Dir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.git(ctx, "status"); err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	s := newStore(dir)
	out, err := s.git(context.Background(), args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
