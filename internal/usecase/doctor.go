package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// IndexState describes the freshness of the law index.
type IndexState string

const (
	IndexFresh       IndexState = "fresh"
	IndexStale       IndexState = "stale"
	IndexMissing     IndexState = "missing"
	IndexUnavailable IndexState = "unavailable" // no index implementation wired
)

// DoctorReport is the output DTO of Doctor. It carries no commit ids.
type DoctorReport struct {
	GitAvailable    bool
	GitVersion      string
	RepoPath        string
	RepoFound       bool
	PartialClone    bool
	Shallow         bool
	LastFetched     time.Time
	MainEnforced    domain.Enforced
	UpcomingPresent bool
	LawCount        int
	MissingFiles    int
	IndexLocked     bool
	Index           IndexState
	Problems        []string
	Notes           []string
}

// Healthy reports whether every required component is present.
func (r DoctorReport) Healthy() bool { return r.GitAvailable && r.RepoFound && r.MissingFiles == 0 }

// Doctor inspects git, the data repository and the index.
type Doctor struct {
	Repo  RepoSyncer
	Index LawIndex // optional
}

// Run builds the report. A missing repository is reported in the report
// and returned as *domain.RepoNotFoundError so callers can set the exit code.
func (d *Doctor) Run(ctx context.Context) (DoctorReport, error) {
	st, err := d.Repo.Status(ctx)
	r := DoctorReport{
		GitAvailable: st.GitAvailable, GitVersion: st.GitVersion,
		RepoPath: st.Path, RepoFound: st.Found,
		PartialClone: st.PartialClone, Shallow: st.Shallow, LastFetched: st.LastFetched,
		MainEnforced: st.MainEnforced, UpcomingPresent: st.UpcomingPresent, LawCount: st.LawCount,
		MissingFiles: st.MissingFiles, IndexLocked: st.IndexLocked,
		Index: IndexUnavailable,
	}
	if err != nil {
		r.Problems = append(r.Problems, "リポジトリの状態を読めない: "+err.Error())
		return r, err
	}
	if !st.GitAvailable {
		r.Problems = append(r.Problems, "git が見つからない。git をインストールする")
		return r, nil
	}
	if !st.Found {
		r.Problems = append(r.Problems, "データリポジトリがない。`houritsu sync` で取得する（約 500MB）")
		return r, &domain.RepoNotFoundError{Path: st.Path}
	}
	if st.MissingFiles > 0 {
		r.Problems = append(r.Problems, fmt.Sprintf("作業ツリーが不完全（%d ファイルが欠けている。clone・checkout が途中で止まった可能性）。`houritsu sync` で修復する", st.MissingFiles))
	}
	if st.IndexLocked {
		r.Notes = append(r.Notes, ".git/index.lock がある（git が実行中か、途中で止まった）。止まったものなら `houritsu sync` が 10 分以上古いロックを取り除いて修復する")
	}
	if st.PartialClone {
		r.Notes = append(r.Notes, "partial clone のため、過去の版の本文は初回参照時に取得する（初回の history・diff・amendment・--at は 10 秒以上かかることがある。2 回目以降は速い）。完全な clone が要るなら `houritsu sync --full --repo <新しいパス>` で取得し直す")
	}
	if st.Shallow {
		r.Notes = append(r.Notes, "shallow clone のため過去の版を参照できない（history・diff・amendment・--at は境界コミット以降しか扱えない。現行版の参照には影響しない。houritsu sync で完全な履歴を取得できる）")
	}
	if !st.UpcomingPresent {
		r.Notes = append(r.Notes, "origin/upcoming がないため info の「未施行の改正」が「不明」になる。`houritsu sync` で取得できる（現行版の参照には影響しない）")
	}
	if d.Index != nil {
		stamp, err := d.Index.Stamp(ctx)
		switch {
		case err != nil || stamp == "":
			r.Index = IndexMissing
		case stamp == st.Stamp:
			r.Index = IndexFresh
		default:
			r.Index = IndexStale
		}
		if r.Index != IndexFresh {
			r.Notes = append(r.Notes, "インデックスは次回の検索時に自動で再構築される")
		}
	}
	return r, nil
}
