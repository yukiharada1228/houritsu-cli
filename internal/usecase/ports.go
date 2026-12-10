// Package usecase holds the application logic. It depends only on domain;
// all I/O goes through the interfaces declared in this file.
package usecase

import (
	"context"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// LawRepository reads law documents from the data repository.
type LawRepository interface {
	// Load returns the document in force at the point. When the law file did
	// not exist at that point it returns *domain.NotInForceAtError.
	Load(ctx context.Context, id domain.LawID, at domain.PointInTime) (domain.LawDocument, domain.Version, error)
	// LoadMany reads several versions at once (used by history and grep).
	// Refs that carry their own path (from HistoryReader or TextSearcher)
	// may belong to different laws; id is used only for refs without one.
	LoadMany(ctx context.Context, id domain.LawID, versions []domain.VersionRef) ([]domain.LawDocument, error)
}

// HistoryQuery narrows an amendment history.
type HistoryQuery struct {
	Since           string // YYYY-MM-DD, inclusive; empty = no bound
	Until           string // YYYY-MM-DD, inclusive; empty = no bound
	IncludeUpcoming bool
	Limit           int // 0 = no limit
}

// HistoryReader reads amendment history from commit metadata. Results are
// newest first; Amendment.Ref of an entry that did not delete the file can
// be passed to LawRepository.LoadMany.
type HistoryReader interface {
	Amendments(ctx context.Context, id domain.LawID, q HistoryQuery) ([]domain.Amendment, error)
	ByAmendmentLaw(ctx context.Context, amendmentID domain.LawID, includeUpcoming bool) ([]domain.Amendment, error)
	// AmendmentLawID finds the ID of an amending law from its law number
	// (kanji spelling, as in the 改正法令: line). It returns "" when no
	// revision names it.
	AmendmentLawID(ctx context.Context, lawNum string, includeUpcoming bool) (domain.LawID, error)
}

// GrepQuery is a full-text search request.
type GrepQuery struct {
	Pattern string
	// Alternatives are further fixed strings matched like Pattern (a line
	// matching any of them is a hit). Ignored when Regex is set.
	Alternatives []string
	Regex        bool
	LawIDs       []domain.LawID   // empty = all laws
	Types        []domain.LawType // empty = all types
	At           domain.PointInTime
	Limit        int // maximum number of lines returned; 0 = no limit
}

// GrepHit is one matching line. The usecase groups hits per article.
type GrepHit struct {
	LawID domain.LawID
	Path  string
	Line  int    // 1-based line in the file (frontmatter included)
	Text  string // the whole line, without the newline
	// Ref is the version the line was found in; it can be passed to
	// LawRepository.LoadMany.
	Ref domain.VersionRef
}

// TextSearcher runs full-text search. It is separate from HistoryReader
// because searching text and reading history are different concerns.
type TextSearcher interface {
	Grep(ctx context.Context, q GrepQuery) ([]GrepHit, error)
}

// LookupQuery is a law name lookup. Text is already NFKC-normalized.
type LookupQuery struct {
	Text            string
	Types           []domain.LawType
	Category        string
	IncludeRepealed bool
	ExactOnly       bool // only exact matches of law_id or an alias
	Limit           int
}

// LawIndex finds laws by name. Results are ranked:
// exact > prefix > substring > trigram; ties are broken by law type
// (憲法 > 法律 > 政令 > 府省令 > 規則). A Text equal to a law_id is an exact match.
type LawIndex interface {
	Lookup(ctx context.Context, q LookupQuery) ([]domain.LawMeta, error)
	Rebuild(ctx context.Context, src []domain.LawMeta, stamp string) error
	// Stamp returns the data stamp the index was built from ("" if never built).
	Stamp(ctx context.Context) (string, error)
}

// LawCatalog lists the laws on main so that the index can be rebuilt.
type LawCatalog interface {
	// Stamp is an opaque freshness token of main (never shown to users).
	// It returns *domain.RepoNotFoundError when the repository is missing.
	Stamp(ctx context.Context) (string, error)
	// ListMeta reads the frontmatter of every law file on main.
	ListMeta(ctx context.Context) ([]domain.LawMeta, error)
}

// RepoStatus describes the local data repository. It never carries a
// commit id; Stamp is an opaque freshness token for the index.
type RepoStatus struct {
	Path            string
	Found           bool
	GitAvailable    bool
	GitVersion      string
	PartialClone    bool
	Shallow         bool
	LastFetched     time.Time // zero when unknown
	MainEnforced    domain.Enforced
	UpcomingPresent bool
	LawCount        int
	// MissingFiles counts tracked files absent from the work tree (an
	// interrupted clone or checkout). `houritsu sync` restores them.
	MissingFiles int
	// IndexLocked is true when .git/index.lock exists (a git process is
	// running, or one was killed mid-checkout).
	IndexLocked bool
	Stamp       string
}

// SyncOptions controls RepoSyncer.Sync.
type SyncOptions struct {
	Full bool // normal clone instead of --filter=blob:none
}

// RepoSyncer locates, clones and updates the data repository.
type RepoSyncer interface {
	Status(ctx context.Context) (RepoStatus, error)
	Sync(ctx context.Context, opt SyncOptions) (RepoStatus, error)
}

// Clock abstracts the current time for testability.
type Clock interface {
	Now() time.Time
}
