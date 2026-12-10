package gitstore

import (
	"context"
	"testing"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestMemoize(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	l.Memoize = true
	ctx := context.Background()
	s1, err := l.Stamp(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.AddMainCommit(t, "2023-01-01", "2023-01-01")
	if s2, _ := l.Stamp(ctx); s2 != s1 {
		t.Fatal("memoized stamp changed")
	}
	if s3, _ := newLaws(r.Dir).Stamp(ctx); s3 == s1 {
		t.Fatal("unmemoized stamp did not change")
	}
	// Load still finds files in any type directory.
	for _, id := range []domain.LawID{testutil.IDConstitution, testutil.IDPrivacyOrder, testutil.IDPenalCode} {
		if doc, _, err := l.Load(ctx, id, domain.Main()); err != nil || doc.Meta.ID != id {
			t.Fatalf("Load %s: %v", id, err)
		}
	}
}

// BenchmarkHistoryArticle50 measures the reads behind
// `history <LAW> --article N` with 50 amendments (DESIGN.md 6: < 5s).
func BenchmarkHistoryArticle50(b *testing.B) {
	r := testutil.NewFakeRepo(b)
	day := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 50; i++ {
		d := day.AddDate(0, 0, i).Format("2006-01-02")
		r.AddMainCommit(b, d, d)
	}
	l := newLaws(r.Dir)
	l.Memoize = true
	ctx := context.Background()
	ref, _ := domain.ParseArticleRef("199")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		am, err := l.Amendments(ctx, testutil.IDPenalCode, usecase.HistoryQuery{})
		if err != nil || len(am) < 50 {
			b.Fatalf("amendments = %d, %v", len(am), err)
		}
		refs := make([]domain.VersionRef, len(am))
		for j, a := range am {
			refs[j] = a.Ref
		}
		docs, err := l.LoadMany(ctx, testutil.IDPenalCode, refs)
		if err != nil {
			b.Fatal(err)
		}
		for _, d := range docs {
			if _, err := domain.ParseStructure(d.Body).FindArticle(ref, ""); err != nil {
				b.Fatal(err)
			}
		}
	}
}
