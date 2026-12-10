package domain

// Amendment is one commit of the data repository: the enforcement of one
// amending law (DESIGN.md 2.3, 4.5).
type Amendment struct {
	Ref             VersionRef
	Enforced        Enforced
	Law             AmendmentRef // the amending law
	Bill            string
	BillSubmitter   string
	BillURL         string
	SkippedRevision []string // revisions without e-Gov text folded into this diff
	ChangedLaws     []string // 変更された法令 lines from the commit body
	ChangedLawIDs   []LawID  // law files touched by the commit
	Upcoming        bool
	LinesChanged    int  // added + deleted lines (of the law file for a law history)
	Removed         bool // the law file was deleted by this commit (廃止・失効)
	// Cutoff marks the oldest commit of a shallow clone: its diff is the
	// whole file, not a real amendment of this law.
	Cutoff bool
}

// CutoffNote explains Amendment.Cutoff.
const CutoffNote = "データリポジトリが浅いクローン（shallow）のため履歴が途中で切れている。cutoff の項目は実際の改正ではなく、それ以前の履歴は取得されていない（houritsu sync で完全な履歴を取得できる）"

// CoverageHistoryNote must accompany every amendment history (DESIGN.md 4.5).
const CoverageHistoryNote = "履歴は e-Gov の収録範囲（主に 2015 年頃以降）に限られる。最古の項目は制定ではなく収録開始を意味しうる"

// SkippedRevisionNote explains Amendment.SkippedRevision.
const SkippedRevisionNote = "この差分は e-Gov に本文がない版の変更も含む"

// HasSkippedRevision reports whether the diff also contains changes from
// revisions that have no text on e-Gov.
func (a Amendment) HasSkippedRevision() bool { return len(a.SkippedRevision) > 0 }
