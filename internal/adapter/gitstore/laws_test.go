package gitstore

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/adapter/mdparser"
	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
)

// Test-only wiring: production code receives the parser from cmd/houritsu.
func newLaws(path string) *Laws {
	return &Laws{Store: newStore(path), ParseDoc: mdparser.Parse, ParseMeta: mdparser.ParseFrontmatterOnly}
}

func TestLawsLoad(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()

	doc, v, err := l.Load(ctx, testutil.IDPrivacy, domain.Main())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Meta.ID != testutil.IDPrivacy || !strings.Contains(doc.Body, "第十六条の二") || v.Ref.IsZero() {
		t.Fatalf("doc = %+v", doc.Meta)
	}
	if v.RevisionID != "415AC0000000057_20201212_502AC0000000044" || v.Upcoming {
		t.Fatalf("version = %+v", v)
	}

	up, v, err := l.Load(ctx, testutil.IDPrivacy, domain.Upcoming())
	if err != nil || !v.Upcoming || !strings.Contains(up.Body, "政令で定める符号") {
		t.Fatalf("upcoming = %v %+v", err, v)
	}

	at, _ := domain.At("2018-01-01")
	old, _, err := l.Load(ctx, testutil.IDPrivacy, at)
	if err != nil || strings.Contains(old.Body, "第十六条の二") {
		t.Fatalf("at 2018: %v", err)
	}

	before, _ := domain.At("2000-01-01")
	if _, _, err := l.Load(ctx, testutil.IDPrivacy, before); !errors.Is(err, domain.ErrNotInForceAt) {
		t.Fatalf("at 2000: %v", err)
	}
	if _, _, err := l.Load(ctx, testutil.IDRepealed, domain.Main()); !errors.Is(err, domain.ErrNotInForceAt) {
		t.Fatalf("repealed on main: %v", err)
	}

	docs, err := l.LoadMany(ctx, testutil.IDPrivacy, []domain.VersionRef{v.Ref})
	if err != nil || len(docs) != 1 || docs[0].Meta.ID != testutil.IDPrivacy {
		t.Fatalf("LoadMany = %v, %v", docs, err)
	}
}

func TestLawsCatalog(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()
	stamp, err := l.Stamp(ctx)
	if err != nil || len(stamp) == 0 {
		t.Fatalf("Stamp = %q, %v", stamp, err)
	}
	metas, err := l.ListMeta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[domain.LawID]string{}
	for _, m := range metas {
		got[m.ID] = m.Title
	}
	if len(got) != 4 || got[testutil.IDPenalCode] != "刑法" || got[testutil.IDPrivacy] == "" {
		t.Fatalf("ListMeta = %v", got)
	}

	r.AddMainCommit(t, "2023-01-01", "2023-01-01")
	if s2, _ := l.Stamp(ctx); s2 == stamp {
		t.Fatal("stamp did not change after a new commit")
	}
}

func TestLawsRepoMissing(t *testing.T) {
	l := newLaws(filepath.Join(t.TempDir(), "none"))
	ctx := context.Background()
	if _, err := l.Stamp(ctx); !errors.Is(err, domain.ErrRepoNotFound) {
		t.Fatalf("Stamp: %v", err)
	}
	if _, _, err := l.Load(ctx, testutil.IDPrivacy, domain.Main()); !errors.Is(err, domain.ErrRepoNotFound) {
		t.Fatalf("Load: %v", err)
	}
	if _, err := l.ListMeta(ctx); !errors.Is(err, domain.ErrRepoNotFound) {
		t.Fatalf("ListMeta: %v", err)
	}
}
