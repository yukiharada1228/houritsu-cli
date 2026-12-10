package testutil

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var (
	_ usecase.Clock         = (*FakeClock)(nil)
	_ usecase.RepoSyncer    = (*FakeRepoSyncer)(nil)
	_ usecase.LawIndex      = (*FakeLawIndex)(nil)
	_ usecase.LawRepository = (*FakeLawRepository)(nil)
	_ usecase.HistoryReader = (*FakeHistoryReader)(nil)
	_ usecase.TextSearcher  = (*FakeTextSearcher)(nil)
	_ usecase.LawCatalog    = (*FakeLawCatalog)(nil)
)

// FakeLawCatalog serves a fixed list of laws and counts ListMeta calls.
type FakeLawCatalog struct {
	Laws      []domain.LawMeta
	StampVal  string
	Err       error
	ListCalls int
}

// Stamp implements usecase.LawCatalog.
func (f *FakeLawCatalog) Stamp(context.Context) (string, error) { return f.StampVal, f.Err }

// ListMeta implements usecase.LawCatalog.
func (f *FakeLawCatalog) ListMeta(context.Context) ([]domain.LawMeta, error) {
	f.ListCalls++
	return append([]domain.LawMeta(nil), f.Laws...), f.Err
}

// FakeClock returns Times in order; the last value repeats.
type FakeClock struct {
	mu    sync.Mutex
	Times []time.Time
}

// Now implements usecase.Clock.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.Times) == 0 {
		return time.Time{}
	}
	t := c.Times[0]
	if len(c.Times) > 1 {
		c.Times = c.Times[1:]
	}
	return t
}

// FakeRepoSyncer returns fixed values and records calls.
type FakeRepoSyncer struct {
	StatusValue usecase.RepoStatus
	StatusErr   error
	SyncValue   usecase.RepoStatus
	SyncErr     error
	SyncCalls   []usecase.SyncOptions
}

// Status implements usecase.RepoSyncer.
func (f *FakeRepoSyncer) Status(context.Context) (usecase.RepoStatus, error) {
	return f.StatusValue, f.StatusErr
}

// Sync implements usecase.RepoSyncer.
func (f *FakeRepoSyncer) Sync(_ context.Context, o usecase.SyncOptions) (usecase.RepoStatus, error) {
	f.SyncCalls = append(f.SyncCalls, o)
	return f.SyncValue, f.SyncErr
}

// FakeLawIndex ranks exact alias matches before substring matches.
type FakeLawIndex struct {
	Laws     []domain.LawMeta
	StampVal string
	Err      error
}

// Lookup implements usecase.LawIndex.
func (f *FakeLawIndex) Lookup(_ context.Context, q usecase.LookupQuery) ([]domain.LawMeta, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	var exact, partial []domain.LawMeta
	for _, m := range f.Laws {
		if m.Repealed != nil && !q.IncludeRepealed {
			continue
		}
		hit := 0
		if string(m.ID) == q.Text {
			hit = 2
		}
		for _, a := range m.Aliases {
			if hit == 2 {
				break
			}
			if a.Text == q.Text {
				hit = 2
				break
			}
			if strings.Contains(a.Text, q.Text) {
				hit = 1
			}
		}
		switch {
		case hit == 2:
			exact = append(exact, m)
		case hit == 1 && !q.ExactOnly:
			partial = append(partial, m)
		}
	}
	out := append(exact, partial...)
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

// Rebuild implements usecase.LawIndex.
func (f *FakeLawIndex) Rebuild(_ context.Context, src []domain.LawMeta, stamp string) error {
	if f.Err != nil {
		return f.Err
	}
	f.Laws, f.StampVal = append([]domain.LawMeta(nil), src...), stamp
	return nil
}

// Stamp implements usecase.LawIndex.
func (f *FakeLawIndex) Stamp(context.Context) (string, error) { return f.StampVal, f.Err }

// FakeLawRepository serves documents keyed by law ID and PointInTime.Ref().
type FakeLawRepository struct {
	Docs     map[domain.LawID]map[string]domain.LawDocument
	Versions map[domain.LawID]map[string]domain.Version
	ByRef    map[string]domain.LawDocument // keyed by VersionRef.Internal()
}

// Load implements usecase.LawRepository.
func (f *FakeLawRepository) Load(_ context.Context, id domain.LawID, at domain.PointInTime) (domain.LawDocument, domain.Version, error) {
	d, ok := f.Docs[id][at.Ref()]
	if !ok {
		return domain.LawDocument{}, domain.Version{}, &domain.NotInForceAtError{ID: id, Point: at, Note: domain.CoverageNote}
	}
	return d, f.Versions[id][at.Ref()], nil
}

// LoadMany implements usecase.LawRepository.
func (f *FakeLawRepository) LoadMany(_ context.Context, id domain.LawID, refs []domain.VersionRef) ([]domain.LawDocument, error) {
	out := make([]domain.LawDocument, 0, len(refs))
	for _, r := range refs {
		d, ok := f.ByRef[r.Internal()]
		if !ok {
			return nil, &domain.NotInForceAtError{ID: id}
		}
		out = append(out, d)
	}
	return out, nil
}

// FakeHistoryReader serves amendments from memory.
type FakeHistoryReader struct {
	ByLaw       map[domain.LawID][]domain.Amendment
	ByAmendment map[domain.LawID][]domain.Amendment
	LawNums     map[string]domain.LawID // amending law number -> ID
	Err         error
}

// AmendmentLawID implements usecase.HistoryReader.
func (f *FakeHistoryReader) AmendmentLawID(_ context.Context, lawNum string, _ bool) (domain.LawID, error) {
	return f.LawNums[lawNum], f.Err
}

// Amendments implements usecase.HistoryReader.
func (f *FakeHistoryReader) Amendments(_ context.Context, id domain.LawID, q usecase.HistoryQuery) ([]domain.Amendment, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	var out []domain.Amendment
	for _, a := range f.ByLaw[id] {
		if a.Upcoming && !q.IncludeUpcoming {
			continue
		}
		d := a.Enforced.Date
		if (q.Since != "" && d < q.Since) || (q.Until != "" && d > q.Until) {
			continue
		}
		out = append(out, a)
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
	}
	return out, nil
}

// ByAmendmentLaw implements usecase.HistoryReader.
func (f *FakeHistoryReader) ByAmendmentLaw(_ context.Context, id domain.LawID, includeUpcoming bool) ([]domain.Amendment, error) {
	var out []domain.Amendment
	for _, a := range f.ByAmendment[id] {
		if !a.Upcoming || includeUpcoming {
			out = append(out, a)
		}
	}
	return out, nil
}

// FakeTextSearcher returns hits whose text contains (or, with Regex,
// matches) the pattern, restricted to q.LawIDs when given.
type FakeTextSearcher struct {
	Hits []usecase.GrepHit
}

// Grep implements usecase.TextSearcher.
func (f *FakeTextSearcher) Grep(_ context.Context, q usecase.GrepQuery) ([]usecase.GrepHit, error) {
	var out []usecase.GrepHit
	ids := map[domain.LawID]bool{}
	for _, id := range q.LawIDs {
		ids[id] = true
	}
	for _, h := range f.Hits {
		if len(ids) > 0 && !ids[h.LawID] {
			continue
		}
		match := strings.Contains(h.Text, q.Pattern)
		for _, a := range q.Alternatives {
			match = match || strings.Contains(h.Text, a)
		}
		if q.Regex {
			re, err := regexp.Compile(q.Pattern)
			if err != nil {
				return nil, err
			}
			match = re.MatchString(h.Text)
		}
		if match {
			out = append(out, h)
		}
	}
	return out, nil
}
