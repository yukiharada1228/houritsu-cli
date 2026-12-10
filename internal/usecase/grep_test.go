package usecase_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// grepEnv builds a searcher whose hits are every line of the documents
// containing the pattern, the way git grep reports them.
func grepEnv(docs ...domain.LawDocument) (*usecase.GrepText, *testutil.FakeTextSearcher) {
	e := newEnv()
	ts := &testutil.FakeTextSearcher{}
	e.repo.ByRef = map[string]domain.LawDocument{}
	for _, d := range docs {
		ref := "c:" + d.Meta.Path
		e.repo.ByRef[ref] = d
		file := "---\ntitle: \"" + d.Meta.Title + "\"\n---\n" + d.Body
		for i, l := range strings.Split(file, "\n") {
			ts.Hits = append(ts.Hits, usecase.GrepHit{LawID: d.Meta.ID, Path: d.Meta.Path, Line: i + 1, Text: l, Ref: domain.NewVersionRef(ref)})
		}
	}
	return &usecase.GrepText{Resolver: e.res, Searcher: ts, Laws: e.repo}, ts
}

func withPath(m domain.LawMeta) domain.LawMeta {
	m.Path = "laws/" + m.Type().Dir() + "/" + string(m.ID)[:3] + "/" + string(m.ID) + ".md"
	return m
}

func TestGrepText(t *testing.T) {
	pv := domain.LawDocument{Meta: withPath(privacy), Body: privacyBody}
	order := domain.LawDocument{Meta: withPath(privacyOrder), Body: "# 個人情報の保護に関する法律施行令\n\n### 第一条\n\n附則の語。\n"}
	type want struct {
		units []string // "law_id heading [suppl]"
		total int
		lines int
		note  string
	}
	tests := []struct {
		name string
		in   usecase.GrepInput
		want want
	}{
		{"per article", usecase.GrepInput{Pattern: "本文"},
			want{[]string{"415AC0000000057 第十六条（定義）", "415AC0000000057 第十七条"}, 2, 3, ""}},
		{"suppl articles keep their heading", usecase.GrepInput{Pattern: "改正附則第七条"},
			want{[]string{"415AC0000000057 第七条 附　則（令和二年六月一二日法律第四四号　抄）", "415AC0000000057 第七条 附　則（令和六年六月七日法律第四六号　抄）"}, 2, 2, ""}},
		{"act before cabinet order; frontmatter title", usecase.GrepInput{Pattern: "個人情報の保護に関する法律"},
			want{[]string{"415AC0000000057 （メタデータ）", "415AC0000000057 個人情報の保護に関する法律", "415CO0000000507 （メタデータ）", "415CO0000000507 個人情報の保護に関する法律施行令"}, 4, 4, ""}},
		{"limit adds a note", usecase.GrepInput{Pattern: "本文", Limit: 1},
			want{[]string{"415AC0000000057 第十六条（定義）"}, 2, 3, "全 2 件中 1 件"}},
		{"regex", usecase.GrepInput{Pattern: "第.項", Regex: true},
			want{[]string{"415AC0000000057 第十六条（定義）"}, 1, 1, ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, _ := grepEnv(pv, order)
			r, err := g.Run(context.Background(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, a := range r.Articles {
				u := string(a.Law.ID) + " " + a.Heading
				if a.Suppl != "" {
					u += " " + a.Suppl
				}
				got = append(got, u)
				if len(a.Snippets) == 0 {
					t.Errorf("%s: no snippet", u)
				}
			}
			if strings.Join(got, "|") != strings.Join(tt.want.units, "|") {
				t.Errorf("units = %q; want %q", got, tt.want.units)
			}
			if r.Total != tt.want.total || r.TotalLines != tt.want.lines {
				t.Errorf("total = %d lines = %d; want %d %d", r.Total, r.TotalLines, tt.want.total, tt.want.lines)
			}
			if tt.want.note != "" && !strings.Contains(strings.Join(r.Notes, "\n"), tt.want.note) {
				t.Errorf("notes = %q; want %q", r.Notes, tt.want.note)
			}
		})
	}
}

func TestGrepTextLawFilterAndSnippet(t *testing.T) {
	pv := domain.LawDocument{Meta: withPath(privacy), Body: "# 法\n\n#### 第一条\n\n前文。匿名加工情報を定める。後文。最後。\n\n#### 第二条\n\n同じ行。\n\n#### 第三条\n\n同じ行。\n"}
	other := domain.LawDocument{Meta: withPath(penal), Body: "# 刑法\n\n#### 第一条\n\n匿名加工情報。\n"}
	g, _ := grepEnv(pv, other)
	r, err := g.Run(context.Background(), usecase.GrepInput{Pattern: "匿名加工情報", Law: "個人情報保護法"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Articles) != 1 || r.Articles[0].Snippets[0] != "前文。匿名加工情報を定める。後文。" {
		t.Fatalf("articles = %+v", r.Articles)
	}
	// Identical lines in different articles map to their own article.
	r, err = g.Run(context.Background(), usecase.GrepInput{Pattern: "同じ行"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Articles) != 2 || r.Articles[0].Heading != "第二条" || r.Articles[1].Heading != "第三条" {
		t.Fatalf("articles = %+v", r.Articles)
	}
}

func TestGrepTextFullWidth(t *testing.T) {
	pv := domain.LawDocument{Meta: withPath(privacy), Body: "# 法\n\n#### 第一条\n\nこれをＰＦＩ事業という。\n"}
	g, _ := grepEnv(pv)
	r, err := g.Run(context.Background(), usecase.GrepInput{Pattern: "PFI"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Articles) != 1 || r.Articles[0].Snippets[0] != "これをＰＦＩ事業という。" {
		t.Fatalf("articles = %+v", r.Articles)
	}
	if r, _ := g.Run(context.Background(), usecase.GrepInput{Pattern: "PFI", Regex: true}); len(r.Articles) != 0 {
		t.Fatalf("regex should not add full-width alternatives: %+v", r.Articles)
	}
}

func TestGrepTextErrors(t *testing.T) {
	g, _ := grepEnv()
	for _, in := range []usecase.GrepInput{{}, {Pattern: "(", Regex: true}, {Pattern: "x", Limit: -1}} {
		if _, err := g.Run(context.Background(), in); domain.CodeOf(err) != domain.CodeInvalidArgument {
			t.Errorf("%+v: err = %v", in, err)
		}
	}
	r, err := g.Run(context.Background(), usecase.GrepInput{Pattern: "なし"})
	if err != nil || len(r.Articles) != 0 || r.Total != 0 {
		t.Fatalf("no match: %+v %v", r, err)
	}
}

func TestGrepTextManyLaws(t *testing.T) {
	var docs []domain.LawDocument
	for i := 0; i < usecase.MaxGrepLaws+5; i++ {
		m := lawMeta(fmt.Sprintf("4%02dAC%010d", i%100, i), fmt.Sprintf("法%d", i), "", domain.LawTypeAct)
		docs = append(docs, domain.LawDocument{Meta: withPath(m), Body: "# 法\n\n#### 第一条\n\n語。\n"})
	}
	g, _ := grepEnv(docs...)
	r, err := g.Run(context.Background(), usecase.GrepInput{Pattern: "語", Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Articles) != 3 || r.Total != -1 || r.TotalLaws != len(docs) {
		t.Fatalf("articles %d total %d laws %d", len(r.Articles), r.Total, r.TotalLaws)
	}
	if !strings.Contains(strings.Join(r.Notes, "\n"), "総件数は数えていない") {
		t.Fatalf("notes = %q", r.Notes)
	}
}
