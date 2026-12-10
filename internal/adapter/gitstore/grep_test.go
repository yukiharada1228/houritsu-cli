package gitstore

import (
	"context"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestGrep(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	ctx := context.Background()
	at2018, _ := domain.At("2018-01-01")
	at1960, _ := domain.At("1960-01-01")

	tests := []struct {
		name  string
		q     usecase.GrepQuery
		paths []string
	}{
		{"fixed string, all laws", usecase.GrepQuery{Pattern: "個人識別符号"}, []string{testutil.PathPrivacy, testutil.PathPrivacy}},
		{"type filter excludes", usecase.GrepQuery{Pattern: "本文", Types: []domain.LawType{domain.LawTypeCabinetOrder}}, []string{testutil.PathPrivacyOrder}},
		{"law filter", usecase.GrepQuery{Pattern: "の", LawIDs: []domain.LawID{testutil.IDPenalCode}}, []string{testutil.PathPenalCode, testutil.PathPenalCode}},
		{"regex", usecase.GrepQuery{Pattern: "殺(人|害)", Regex: true}, []string{testutil.PathPenalCode, testutil.PathPenalCode}},
		{"fixed string is not a regex", usecase.GrepQuery{Pattern: "殺(人|害)"}, nil},
		{"at a past date", usecase.GrepQuery{Pattern: "個人識別符号", At: at2018}, nil},
		{"repealed law at a past date", usecase.GrepQuery{Pattern: "廃止前の本文", At: at2018}, []string{testutil.PathRepealed}},
		{"repealed law on main", usecase.GrepQuery{Pattern: "廃止前の本文"}, nil},
		{"upcoming", usecase.GrepQuery{Pattern: "政令で定める符号", At: domain.Upcoming()}, []string{testutil.PathPrivacy}},
		{"before 1970", usecase.GrepQuery{Pattern: "天皇", At: at1960}, []string{testutil.PathConstitution, testutil.PathConstitution}},
		{"alternatives", usecase.GrepQuery{Pattern: "存在しない語", Alternatives: []string{"個人識別符号"}}, []string{testutil.PathPrivacy, testutil.PathPrivacy}},
		{"alternatives ignored for regex", usecase.GrepQuery{Pattern: "存在しない語", Regex: true, Alternatives: []string{"個人識別符号"}}, nil},
		{"limit", usecase.GrepQuery{Pattern: "の", Limit: 2}, []string{"*", "*"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hits, err := l.Grep(ctx, tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if len(hits) != len(tt.paths) {
				t.Fatalf("hits = %+v; want %d", hits, len(tt.paths))
			}
			for i, h := range hits {
				if tt.paths[i] != "*" && h.Path != tt.paths[i] {
					t.Errorf("hit %d path = %s; want %s", i, h.Path, tt.paths[i])
				}
				if h.Line < 1 || h.Ref.IsZero() || !strings.HasSuffix(h.Path, string(h.LawID)+".md") {
					t.Errorf("hit %d = %+v", i, h)
				}
			}
		})
	}
	if _, err := newLaws(t.TempDir()).Grep(ctx, usecase.GrepQuery{Pattern: "x"}); domain.CodeOf(err) != domain.CodeRepoNotFound {
		t.Fatalf("missing repo: %v", err)
	}
	at1940, _ := domain.At("1940-01-01")
	if _, err := l.Grep(ctx, usecase.GrepQuery{Pattern: "天皇", At: at1940}); domain.CodeOf(err) != domain.CodeNotInForceAt {
		t.Fatalf("before any version: %v", err)
	}
	if _, err := l.Grep(ctx, usecase.GrepQuery{Pattern: "(", Regex: true}); err == nil {
		t.Fatal("invalid regex: want error")
	}
}

// TestGrepTextOnRepo runs the usecase on the git adapter: line numbers of
// real files (frontmatter included) must map to the right articles.
func TestGrepTextOnRepo(t *testing.T) {
	r := testutil.NewFakeRepo(t)
	l := newLaws(r.Dir)
	g := &usecase.GrepText{Searcher: l, Laws: l}
	res, err := g.Run(context.Background(), usecase.GrepInput{Pattern: "符号"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Articles) != 1 || res.Articles[0].Heading != "第十六条（定義）" || res.Articles[0].Lines != 2 || res.TotalLines != 2 {
		t.Fatalf("result = %+v", res)
	}
	res, err = g.Run(context.Background(), usecase.GrepInput{Pattern: "施行期日", At: domain.Upcoming()})
	if err != nil {
		t.Fatal(err)
	}
	// 原始附則 and the amending 附則 both have a 第一条（施行期日）.
	if len(res.Articles) != 2 || res.Articles[0].Suppl != "附　則" || !strings.Contains(res.Articles[1].Suppl, "令和二年") {
		t.Fatalf("suppl result = %+v", res)
	}
}
