package presenter

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s mismatch\n--- got\n%s\n--- want\n%s", name, got, want)
	}
	if regexp.MustCompile(`[0-9a-f]{40}`).Match(got) {
		t.Fatalf("%s contains a sha", name)
	}
}

func report() usecase.DoctorReport {
	return usecase.DoctorReport{
		GitAvailable: true, GitVersion: "2.50.1", RepoPath: "/data/houritsu/repo", RepoFound: true,
		PartialClone: true, LastFetched: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
		MainEnforced: domain.ParseEnforced("2026-12-03"), UpcomingPresent: true, LawCount: 9011,
		Index: usecase.IndexUnavailable, Notes: []string{"note a"},
	}
}

func TestDoctorGolden(t *testing.T) {
	for _, js := range []bool{false, true} {
		var b bytes.Buffer
		if err := (Presenter{JSON: js}).Doctor(&b, report()); err != nil {
			t.Fatal(err)
		}
		golden(t, fmt.Sprintf("doctor_json_%v.golden", js), b.Bytes())
	}
	missing := usecase.DoctorReport{GitAvailable: true, GitVersion: "2.50.1", RepoPath: "/x", Index: usecase.IndexUnavailable, Problems: []string{"no repo"}}
	var b bytes.Buffer
	_ = (Presenter{}).Doctor(&b, missing)
	golden(t, "doctor_missing.golden", b.Bytes())
}

func TestSyncGolden(t *testing.T) {
	r := usecase.SyncResult{RepoPath: "/r", MainEnforced: domain.ParseEnforced("2026-12-03"), LawCount: 9011, PartialClone: true, Elapsed: 1500 * time.Millisecond}
	for _, js := range []bool{false, true} {
		var b bytes.Buffer
		if err := (Presenter{JSON: js}).Sync(&b, r); err != nil {
			t.Fatal(err)
		}
		golden(t, fmt.Sprintf("sync_json_%v.golden", js), b.Bytes())
	}
}

func TestErrorAndExitCodes(t *testing.T) {
	amb := domain.NewAmbiguousLawError("個人情報", []domain.LawMeta{{ID: "415AC0000000057", Title: "個人情報の保護に関する法律", LawNum: "平成十五年法律第五十七号"}})
	tests := []struct {
		err  error
		code int
	}{
		{nil, ExitOK},
		{errors.New("x"), ExitError},
		{&domain.InvalidArgumentError{Msg: "bad"}, ExitUsage},
		{&domain.LawNotFoundError{Query: "q"}, ExitNotFound},
		{&domain.ArticleNotFoundError{}, ExitNotFound},
		{&domain.NotInForceAtError{}, ExitNotFound},
		{amb, ExitAmbiguous},
		{&domain.AmbiguousArticleError{Candidates: []string{"a"}}, ExitAmbiguous},
		{&domain.RepoNotFoundError{Path: "/r"}, ExitRepoMissing},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("ExitCode(%v) = %d; want %d", tt.err, got, tt.code)
		}
	}
	for _, js := range []bool{false, true} {
		var b bytes.Buffer
		if code := (Presenter{JSON: js}).Error(&b, "article", amb); code != ExitAmbiguous {
			t.Fatalf("code = %d", code)
		}
		golden(t, fmt.Sprintf("error_ambiguous_json_%v.golden", js), b.Bytes())
	}
}
