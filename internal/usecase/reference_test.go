package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func lawMeta(id, title, num string, typ domain.LawType, abbrevs ...string) domain.LawMeta {
	m := domain.LawMeta{ID: domain.LawID(id), Title: title, LawNum: num, Types: []domain.LawType{typ}, Abbrevs: abbrevs,
		RevisionID: id + "_main", Amendment: domain.AmendmentRef{LawNum: "令和二年法律第四十四号", Enforced: "2020-12-12"}}
	m.Aliases = []domain.Alias{{Text: title, Kind: domain.AliasTitle}, {Text: num, Kind: domain.AliasLawNum}}
	for _, a := range abbrevs {
		m.Aliases = append(m.Aliases, domain.Alias{Text: a, Kind: domain.AliasAbbrev})
	}
	return m
}

var (
	privacy      = lawMeta("415AC0000000057", "個人情報の保護に関する法律", "平成十五年法律第五十七号", domain.LawTypeAct, "個人情報保護法")
	privacyOrder = lawMeta("415CO0000000507", "個人情報の保護に関する法律施行令", "平成十五年政令第五百七号", domain.LawTypeCabinetOrder)
	penal        = lawMeta("140AC0000000045", "刑法", "明治四十年法律第四十五号", domain.LawTypeAct)
	penalProc    = lawMeta("323AC0000000131", "刑事訴訟法", "昭和二十三年法律第百三十一号", domain.LawTypeAct)
)

const privacyBody = `# 個人情報の保護に関する法律

## 第一章　総則

### 第一条（目的）

目的。

## 第二章　定義

#### 第十六条（定義）

定義本文。

２ 第二項本文。

#### 第十六条の二（基本指針）

指針。

##### 第十七条

十七条本文。

## 附　則

### 第一条

原始附則。

## 附　則（令和二年六月一二日法律第四四号　抄）

### 第七条

令和二年改正附則第七条。

## 附　則（令和六年六月七日法律第四六号　抄）

### 第七条

令和六年改正附則第七条。
`

type env struct {
	idx  *testutil.FakeLawIndex
	cat  *testutil.FakeLawCatalog
	repo *testutil.FakeLawRepository
	res  *usecase.LawResolver
}

func newEnv() *env {
	laws := []domain.LawMeta{privacy, privacyOrder, penal, penalProc}
	e := &env{
		idx: &testutil.FakeLawIndex{},
		cat: &testutil.FakeLawCatalog{Laws: laws, StampVal: "s1"},
		repo: &testutil.FakeLawRepository{
			Docs: map[domain.LawID]map[string]domain.LawDocument{
				privacy.ID: {"main": {Meta: privacy, Body: privacyBody}},
				penal.ID:   {"main": {Meta: penal, Body: "# 刑法\n\n#### 第百九十九条（殺人）\n\n人を殺した者は、死刑に処する。\n"}},
			},
			Versions: map[domain.LawID]map[string]domain.Version{
				privacy.ID: {"main": {RevisionID: privacy.RevisionID, Enforced: domain.ParseEnforced("2020-12-12"), Amendment: privacy.Amendment}},
			},
		},
	}
	e.res = &usecase.LawResolver{Index: e.idx, Catalog: e.cat}
	return e
}

func TestResolve(t *testing.T) {
	tests := []struct {
		q      string
		want   domain.LawID
		target error
		cands  int
	}{
		{"個人情報保護法", privacy.ID, nil, 0},
		{"415AC0000000057", privacy.ID, nil, 0},
		{"平成十五年法律第五十七号", privacy.ID, nil, 0},
		{"平成15年法律第57号", privacy.ID, nil, 0},
		{"刑法", penal.ID, nil, 0},
		{"刑事訴訟", penalProc.ID, nil, 0},
		{"個人情報", "", domain.ErrAmbiguousLaw, 2},
		{"存在しない", "", domain.ErrLawNotFound, 0},
		{"", "", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			e := newEnv()
			m, _, err := e.res.Resolve(context.Background(), tt.q)
			if tt.q == "" {
				if domain.CodeOf(err) != domain.CodeInvalidArgument {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if tt.target != nil {
				if !errors.Is(err, tt.target) {
					t.Fatalf("err = %v; want %v", err, tt.target)
				}
				var amb *domain.AmbiguousLawError
				if errors.As(err, &amb) && len(amb.Candidates) != tt.cands {
					t.Fatalf("candidates = %d", len(amb.Candidates))
				}
				return
			}
			if err != nil || m.ID != tt.want {
				t.Fatalf("Resolve = %s, %v; want %s", m.ID, err, tt.want)
			}
		})
	}
}

func TestEnsureIndexRebuildsOnlyWhenStale(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	note, err := e.res.EnsureIndex(ctx)
	if err != nil || note == "" || e.cat.ListCalls != 1 {
		t.Fatalf("first: %q %v calls=%d", note, err, e.cat.ListCalls)
	}
	if note, _ := e.res.EnsureIndex(ctx); note != "" || e.cat.ListCalls != 1 {
		t.Fatalf("fresh index rebuilt: %q", note)
	}
	e.cat.StampVal = "s2"
	if note, _ := e.res.EnsureIndex(ctx); note == "" || e.cat.ListCalls != 2 {
		t.Fatal("stale index not rebuilt")
	}
	e.cat.Err = &domain.RepoNotFoundError{Path: "/x"}
	if _, err := e.res.EnsureIndex(ctx); !errors.Is(err, domain.ErrRepoNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestSearchLaws(t *testing.T) {
	e := newEnv()
	s := &usecase.SearchLaws{Resolver: e.res}
	ctx := context.Background()
	r, err := s.Run(ctx, usecase.SearchInput{Query: "個人情報保護法"})
	if err != nil || len(r.Laws) == 0 || r.Laws[0].ID != privacy.ID {
		t.Fatalf("search = %+v %v", r, err)
	}
	r, _ = s.Run(ctx, usecase.SearchInput{Query: "法", Limit: 1})
	if len(r.Laws) != 1 || !strings.Contains(strings.Join(r.Notes, ""), "--limit") {
		t.Fatalf("limit: %+v", r)
	}
	r, _ = s.Run(ctx, usecase.SearchInput{Query: "存在しない"})
	if len(r.Laws) != 0 || len(r.Notes) == 0 {
		t.Fatalf("empty: %+v", r)
	}
	if _, err := s.Run(ctx, usecase.SearchInput{}); domain.CodeOf(err) != domain.CodeInvalidArgument {
		t.Fatalf("empty query: %v", err)
	}
}

func TestLawNumberQueries(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.res.Amendments = &testutil.FakeHistoryReader{LawNums: map[string]domain.LawID{"令和六年法律第四十六号": "506AC0000000046"}}
	s := &usecase.SearchLaws{Resolver: e.res}
	tests := []struct {
		q       string
		want    domain.LawID
		noteHas string
	}{
		{"平成15年法律第57号", privacy.ID, ""},
		{"平成１５年法律第５７号", privacy.ID, ""},
		{"令和6年法律第46号", "", "houritsu amendment 令和六年法律第四十六号"},
		// A different number must not fuzzy-match 平成十五年法律第五十七号.
		{"平成15年法律第5号", "", "法令はない"},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			r, err := s.Run(ctx, usecase.SearchInput{Query: tt.q})
			if err != nil {
				t.Fatal(err)
			}
			notes := strings.Join(r.Notes, "\n")
			if tt.want != "" {
				if len(r.Laws) != 1 || r.Laws[0].ID != tt.want {
					t.Fatalf("search = %+v", r)
				}
			} else if len(r.Laws) != 0 || !strings.Contains(notes, tt.noteHas) {
				t.Fatalf("search = %+v", r)
			}
			m, rn, err := e.res.Resolve(ctx, tt.q)
			if tt.want != "" {
				if err != nil || m.ID != tt.want {
					t.Fatalf("Resolve = %s, %v", m.ID, err)
				}
				return
			}
			if !errors.Is(err, domain.ErrLawNotFound) {
				t.Fatalf("Resolve err = %v", err)
			}
			if tt.q == "令和6年法律第46号" && !strings.Contains(strings.Join(rn, ""), "改正法令") {
				t.Fatalf("resolve notes = %v", rn)
			}
		})
	}
}

func TestGetArticle(t *testing.T) {
	tests := []struct {
		name     string
		in       usecase.ArticleInput
		heads    []string
		contains string
		excludes string
		trunc    bool
		code     domain.ErrorCode
	}{
		{"single", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"16"}}, []string{"第十六条（定義）"}, "定義本文", "指針", false, ""},
		{"branch", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"16-2"}}, []string{"第十六条の二（基本指針）"}, "指針", "十七条本文", false, ""},
		{"multiple", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"1", "17"}}, []string{"第一条（目的）", "第十七条"}, "", "", false, ""},
		{"range", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"16..17"}}, []string{"第十六条（定義）", "第十六条の二（基本指針）", "第十七条"}, "", "", false, ""},
		{"paragraph", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"16:2"}}, []string{"第十六条（定義）"}, "第二項本文", "定義本文", false, ""},
		{"suppl original", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"附則1"}}, []string{"第一条"}, "原始附則", "", false, ""},
		{"suppl selected", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"附則7"}, Suppl: "令和6年"}, []string{"第七条"}, "令和六年改正附則", "", false, ""},
		{"truncate", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"16"}, MaxChars: 5}, []string{"第十六条（定義）"}, "", "定義本文", true, ""},
		{"truncate drops later", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"1", "17"}, MaxChars: 30}, nil, "", "十七条本文", true, ""},
		{"suppl ambiguous", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"附則7"}}, nil, "", "", false, domain.CodeAmbiguousArticle},
		{"missing", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"99"}}, nil, "", "", false, domain.CodeArticleNotFound},
		{"ambiguous law", usecase.ArticleInput{Law: "個人情報", Articles: []string{"1"}}, nil, "", "", false, domain.CodeAmbiguousLaw},
		{"no article", usecase.ArticleInput{Law: "個人情報保護法"}, nil, "", "", false, domain.CodeInvalidArgument},
		{"bad article", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"x"}}, nil, "", "", false, domain.CodeInvalidArgument},
		{"bad max", usecase.ArticleInput{Law: "個人情報保護法", Articles: []string{"1"}, MaxChars: -1}, nil, "", "", false, domain.CodeInvalidArgument},
		{"not loaded", usecase.ArticleInput{Law: "刑事訴訟法", Articles: []string{"1"}}, nil, "", "", false, domain.CodeNotInForceAt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			g := &usecase.GetArticle{Resolver: e.res, Laws: e.repo}
			r, err := g.Run(context.Background(), tt.in)
			if tt.code != "" {
				if domain.CodeOf(err) != tt.code {
					t.Fatalf("err = %v; want %s", err, tt.code)
				}
				if len(r.Articles) != 0 {
					t.Fatalf("body returned with error: %+v", r.Articles)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var heads []string
			var text strings.Builder
			for _, a := range r.Articles {
				heads = append(heads, a.Heading)
				text.WriteString(a.Text)
			}
			if tt.heads != nil && strings.Join(heads, "|") != strings.Join(tt.heads, "|") {
				t.Fatalf("heads = %v; want %v", heads, tt.heads)
			}
			if tt.contains != "" && !strings.Contains(text.String(), tt.contains) {
				t.Errorf("text lacks %q: %s", tt.contains, text.String())
			}
			if tt.excludes != "" && strings.Contains(text.String(), tt.excludes) {
				t.Errorf("text contains %q: %s", tt.excludes, text.String())
			}
			if r.Truncated != tt.trunc {
				t.Errorf("truncated = %v", r.Truncated)
			}
			if tt.in.MaxChars > 0 && len([]rune(text.String())) > tt.in.MaxChars {
				t.Errorf("text longer than max: %d", len([]rune(text.String())))
			}
			if r.Law.ID != privacy.ID || r.Version.RevisionID == "" {
				t.Errorf("law/version missing: %+v", r.Version)
			}
		})
	}
}

func TestGetTOC(t *testing.T) {
	e := newEnv()
	g := &usecase.GetTOC{Resolver: e.res, Laws: e.repo}
	r, err := g.Run(context.Background(), usecase.TOCInput{Law: "個人情報保護法", Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, en := range r.Entries {
		got = append(got, en.Heading)
	}
	if strings.Join(got, "|") != "第一章　総則|第二章　定義|附　則|附　則（令和二年六月一二日法律第四四号　抄）|附　則（令和六年六月七日法律第四六号　抄）" {
		t.Fatalf("toc = %v", got)
	}
	if _, err := g.Run(context.Background(), usecase.TOCInput{Law: "個人情報保護法", Depth: -1}); domain.CodeOf(err) != domain.CodeInvalidArgument {
		t.Fatalf("negative depth: %v", err)
	}
	if _, err := g.Run(context.Background(), usecase.TOCInput{Law: "個人情報"}); domain.CodeOf(err) != domain.CodeAmbiguousLaw {
		t.Fatalf("ambiguous: %v", err)
	}
}

func TestGetInfo(t *testing.T) {
	e := newEnv()
	g := &usecase.GetInfo{Resolver: e.res, Laws: e.repo}
	r, err := g.Run(context.Background(), "個人情報保護法")
	if err != nil {
		t.Fatal(err)
	}
	if r.Law.ID != privacy.ID || len(r.Related) != 1 || r.Related[0].ID != privacyOrder.ID {
		t.Fatalf("info = %+v", r)
	}
	if r.UpcomingAvailable || len(r.Notes) == 0 {
		t.Fatalf("upcoming should be reported unavailable: %+v", r)
	}

	e.repo.Docs[privacy.ID]["upcoming"] = domain.LawDocument{Meta: privacy, Body: privacyBody}
	e.repo.Versions[privacy.ID]["upcoming"] = domain.Version{RevisionID: "415AC0000000057_20270401", Enforced: domain.ParseEnforced("2027-04-01"), Upcoming: true}
	r, err = g.Run(context.Background(), "個人情報保護法")
	if err != nil || !r.UpcomingAvailable || r.Upcoming == nil || r.Upcoming.Enforced.Date != "2027-04-01" {
		t.Fatalf("upcoming: %+v %v", r.Upcoming, err)
	}
}
