package usecase

import (
	"context"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// SyncResult is the output DTO of SyncRepo.
type SyncResult struct {
	RepoPath     string
	MainEnforced domain.Enforced
	LawCount     int
	PartialClone bool
	Elapsed      time.Duration
}

// SyncRepo clones or updates the data repository and reports what was fetched.
type SyncRepo struct {
	Repo  RepoSyncer
	Clock Clock
}

// Run performs the sync.
func (s *SyncRepo) Run(ctx context.Context, opt SyncOptions) (SyncResult, error) {
	start := s.Clock.Now()
	st, err := s.Repo.Sync(ctx, opt)
	if err != nil {
		return SyncResult{RepoPath: st.Path}, err
	}
	return SyncResult{
		RepoPath:     st.Path,
		MainEnforced: st.MainEnforced,
		LawCount:     st.LawCount,
		PartialClone: st.PartialClone,
		Elapsed:      s.Clock.Now().Sub(start),
	}, nil
}
