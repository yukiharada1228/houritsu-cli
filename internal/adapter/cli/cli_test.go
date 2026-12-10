package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

type fakePresenter struct{ json bool }

func (f fakePresenter) Doctor(w io.Writer, r usecase.DoctorReport) error {
	_, err := io.WriteString(w, "doctor "+r.RepoPath+"\n")
	return err
}
func (f fakePresenter) Sync(w io.Writer, r usecase.SyncResult) error {
	_, err := io.WriteString(w, "sync "+r.RepoPath+"\n")
	return err
}
func (f fakePresenter) Error(w io.Writer, _ string, err error) int {
	_, _ = io.WriteString(w, "error "+string(domain.CodeOf(err))+"\n")
	if domain.CodeOf(err) == domain.CodeInvalidArgument {
		return 2
	}
	return 1
}

func (f fakePresenter) ExitCode(err error) int {
	if domain.CodeOf(err) == domain.CodeRepoNotFound {
		return 5
	}
	return 1
}

func deps(st usecase.RepoStatus, seen *Options) Deps {
	f := &testutil.FakeRepoSyncer{StatusValue: st, SyncValue: st}
	return Deps{
		Doctor: func(o Options) *usecase.Doctor { *seen = o; return &usecase.Doctor{Repo: f} },
		Sync: func(o Options) *usecase.SyncRepo {
			*seen = o
			return &usecase.SyncRepo{Repo: f, Clock: &testutil.FakeClock{}}
		},
		Presenter: func(o Options) Presenter { return fakePresenter{json: o.JSON} },
	}
}

func TestRun(t *testing.T) {
	ok := usecase.RepoStatus{Path: "/r", Found: true, GitAvailable: true}
	tests := []struct {
		name string
		args []string
		st   usecase.RepoStatus
		code int
		out  string
		opts Options
	}{
		{"doctor ok", []string{"doctor", "--repo", "/r", "--json"}, ok, 0, "doctor /r", Options{Repo: "/r", JSON: true}},
		{"doctor missing repo", []string{"doctor"}, usecase.RepoStatus{Path: "/m", GitAvailable: true}, 5, "doctor /m", Options{}},
		{"doctor no git", []string{"doctor"}, usecase.RepoStatus{Path: "/m"}, 1, "doctor /m", Options{}},
		{"sync", []string{"sync", "--full"}, ok, 0, "sync /r", Options{}},
		{"unknown command", []string{"nope"}, ok, 2, "", Options{}},
		{"extra arg", []string{"doctor", "x"}, ok, 2, "", Options{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			var seen Options
			code := Run(context.Background(), tt.args, &out, &errb, deps(tt.st, &seen))
			if code != tt.code {
				t.Fatalf("code = %d; want %d (stdout %q stderr %q)", code, tt.code, out.String(), errb.String())
			}
			if !strings.Contains(out.String(), tt.out) {
				t.Fatalf("stdout = %q", out.String())
			}
			if tt.out != "" && seen != tt.opts {
				t.Fatalf("options = %+v; want %+v", seen, tt.opts)
			}
		})
	}
}

func TestHelpHasExamples(t *testing.T) {
	for _, c := range []string{"doctor", "sync"} {
		var out bytes.Buffer
		var seen Options
		if code := Run(context.Background(), []string{c, "--help"}, &out, &out, deps(usecase.RepoStatus{}, &seen)); code != 0 {
			t.Fatalf("%s --help exit %d", c, code)
		}
		if !strings.Contains(out.String(), "Examples:") {
			t.Fatalf("%s --help lacks examples:\n%s", c, out.String())
		}
	}
}
