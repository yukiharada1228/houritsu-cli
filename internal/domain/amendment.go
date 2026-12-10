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
	Upcoming        bool
	LinesChanged    int
}

// HasSkippedRevision reports whether the diff also contains changes from
// revisions that have no text on e-Gov.
func (a Amendment) HasSkippedRevision() bool { return len(a.SkippedRevision) > 0 }
