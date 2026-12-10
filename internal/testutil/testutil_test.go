package testutil

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestFakeRepoLayout(t *testing.T) {
	r := NewFakeRepo(t)
	if got := r.Git(t, "rev-list", "--count", "main"); got != "4" {
		t.Fatalf("main commits = %s", got)
	}
	if got := r.Git(t, "rev-list", "--count", "main..origin/upcoming"); got != "1" {
		t.Fatalf("upcoming-only commits = %s", got)
	}
	first := r.Git(t, "log", "--reverse", "--format=%(trailers:key=Enforced,valueonly)", "main")
	if !strings.HasPrefix(first, "1947-05-03") {
		t.Fatalf("first Enforced = %q", first)
	}
	oldest := strings.Fields(r.Git(t, "log", "--reverse", "--format=%cI", "main"))[0]
	if oldest != "1970-01-02T00:00:00+09:00" {
		t.Fatalf("oldest commit date = %s", oldest)
	}
	files := r.Git(t, "ls-tree", "-r", "--name-only", "main")
	if strings.Contains(files, IDRepealed) || !strings.Contains(files, PathPrivacy) {
		t.Fatalf("main tree = %s", files)
	}
	if !strings.Contains(r.Git(t, "ls-tree", "-r", "--name-only", "main~1"), PathRepealed) {
		t.Fatal("repealed law should exist before the repeal commit")
	}
	if tr := r.Git(t, "log", "-1", "--format=%(trailers:key=Bill,valueonly)", "upcoming"); tr == "" {
		t.Fatal("upcoming commit lacks Bill trailer")
	}
}

func TestFakes(t *testing.T) {
	ctx := context.Background()
	c := &FakeClock{Times: []time.Time{time.Unix(1, 0), time.Unix(2, 0)}}
	if c.Now().Unix() != 1 || c.Now().Unix() != 2 || c.Now().Unix() != 2 {
		t.Fatal("clock order")
	}
	idx := &FakeLawIndex{}
	laws := []domain.LawMeta{
		{ID: "415AC0000000057", Aliases: []domain.Alias{{Text: "個人情報保護法", Kind: domain.AliasAbbrev}}},
		{ID: "415CO0000000507", Aliases: []domain.Alias{{Text: "個人情報保護法施行令", Kind: domain.AliasAbbrev}}},
		{ID: "411AC0000000087", Repealed: &domain.Repealed{}, Aliases: []domain.Alias{{Text: "個人情報保護法旧", Kind: domain.AliasAbbrev}}},
	}
	if err := idx.Rebuild(ctx, laws, "s1"); err != nil {
		t.Fatal(err)
	}
	got, _ := idx.Lookup(ctx, usecase.LookupQuery{Text: "個人情報保護法"})
	if len(got) != 2 || got[0].ID != "415AC0000000057" {
		t.Fatalf("lookup = %+v", got)
	}
	got, _ = idx.Lookup(ctx, usecase.LookupQuery{Text: "個人情報保護法", IncludeRepealed: true, Limit: 5})
	if len(got) != 3 {
		t.Fatalf("lookup incl. repealed = %d", len(got))
	}
	if s, _ := idx.Stamp(ctx); s != "s1" {
		t.Fatal("stamp")
	}
	repo := &FakeLawRepository{}
	if _, _, err := repo.Load(ctx, "415AC0000000057", domain.Main()); domain.CodeOf(err) != domain.CodeNotInForceAt {
		t.Fatalf("missing doc err = %v", err)
	}
	h := &FakeHistoryReader{ByLaw: map[domain.LawID][]domain.Amendment{"x": {
		{Enforced: domain.ParseEnforced("2027-01-01"), Upcoming: true},
		{Enforced: domain.ParseEnforced("2020-01-01")},
		{Enforced: domain.ParseEnforced("2017-01-01")},
	}}}
	as, _ := h.Amendments(ctx, "x", usecase.HistoryQuery{Since: "2018-01-01"})
	if len(as) != 1 {
		t.Fatalf("history = %d", len(as))
	}
}
