package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestDoctor(t *testing.T) {
	healthy := usecase.RepoStatus{Path: "/r", Found: true, GitAvailable: true, GitVersion: "2.50.0",
		MainEnforced: domain.ParseEnforced("2026-12-03"), UpcomingPresent: true, LawCount: 9011, Stamp: "s1"}
	shallow := healthy
	shallow.Shallow, shallow.UpcomingPresent = true, false
	partial := healthy
	partial.PartialClone = true
	incomplete := healthy
	incomplete.MissingFiles = 120
	tests := []struct {
		name      string
		st        usecase.RepoStatus
		statusErr error
		index     usecase.LawIndex
		wantErr   error
		wantIdx   usecase.IndexState
		healthy   bool
		problems  int
		notes     int
	}{
		{"healthy no index", healthy, nil, nil, nil, usecase.IndexUnavailable, true, 0, 0},
		{"fresh index", healthy, nil, &testutil.FakeLawIndex{StampVal: "s1"}, nil, usecase.IndexFresh, true, 0, 0},
		{"stale index", healthy, nil, &testutil.FakeLawIndex{StampVal: "old"}, nil, usecase.IndexStale, true, 0, 1},
		{"missing index", healthy, nil, &testutil.FakeLawIndex{}, nil, usecase.IndexMissing, true, 0, 1},
		{"shallow without upcoming", shallow, nil, nil, nil, usecase.IndexUnavailable, true, 0, 2},
		{"partial clone", partial, nil, nil, nil, usecase.IndexUnavailable, true, 0, 1},
		{"incomplete work tree", incomplete, nil, nil, nil, usecase.IndexUnavailable, false, 1, 0},
		{"no repo", usecase.RepoStatus{Path: "/r", GitAvailable: true}, nil, nil, domain.ErrRepoNotFound, usecase.IndexUnavailable, false, 1, 0},
		{"no git", usecase.RepoStatus{Path: "/r"}, nil, nil, nil, usecase.IndexUnavailable, false, 1, 0},
		{"status error", healthy, errors.New("boom"), nil, nil, usecase.IndexUnavailable, true, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &usecase.Doctor{Repo: &testutil.FakeRepoSyncer{StatusValue: tt.st, StatusErr: tt.statusErr}, Index: tt.index}
			r, err := d.Run(context.Background())
			switch {
			case tt.statusErr != nil:
				if err == nil {
					t.Fatal("expected error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v; want %v", err, tt.wantErr)
				}
			case err != nil:
				t.Fatalf("unexpected err %v", err)
			}
			if r.Index != tt.wantIdx || r.Healthy() != tt.healthy || len(r.Problems) != tt.problems || len(r.Notes) != tt.notes {
				t.Fatalf("report = %+v", r)
			}
		})
	}
}

func TestSyncRepo(t *testing.T) {
	t0 := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	f := &testutil.FakeRepoSyncer{SyncValue: usecase.RepoStatus{Path: "/r", Found: true, LawCount: 3, PartialClone: true,
		MainEnforced: domain.ParseEnforced("2026-12-03")}}
	s := &usecase.SyncRepo{Repo: f, Clock: &testutil.FakeClock{Times: []time.Time{t0, t0.Add(42 * time.Second)}}}
	res, err := s.Run(context.Background(), usecase.SyncOptions{Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Elapsed != 42*time.Second || res.LawCount != 3 || res.MainEnforced.Date != "2026-12-03" || !res.PartialClone {
		t.Fatalf("result = %+v", res)
	}
	if len(f.SyncCalls) != 1 || !f.SyncCalls[0].Full {
		t.Fatalf("calls = %+v", f.SyncCalls)
	}
	f.SyncErr = errors.New("network")
	if _, err := s.Run(context.Background(), usecase.SyncOptions{}); err == nil {
		t.Fatal("expected error")
	}
}
