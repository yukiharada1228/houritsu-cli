package presenter

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var (
	privacyMeta = domain.LawMeta{ID: "415AC0000000057", Title: "個人情報の保護に関する法律", LawNum: "平成十五年法律第五十七号",
		TitleKana: "こじんじょうほうのほごにかんするほうりつ", Abbrevs: []string{"個人情報保護法"}, Types: []domain.LawType{domain.LawTypeAct},
		Category: "憲法", Source: "https://laws.e-gov.go.jp/law/415AC0000000057"}
	privacyVer = domain.Version{Ref: domain.NewVersionRef("0123456789abcdef0123456789abcdef01234567"), Point: domain.Main(),
		Enforced: domain.ParseEnforced("2026-11-02"), RevisionID: "415AC0000000057_20261102_508AC0000000062",
		Amendment: domain.AmendmentRef{LawID: "508AC0000000062", LawNum: "令和八年法律第六十二号", Title: "防災庁設置法の施行に伴う関係法律の整備等に関する法律"}}
	orderMeta = domain.LawMeta{ID: "415CO0000000507", Title: "個人情報の保護に関する法律施行令", LawNum: "平成十五年政令第五百七号", Types: []domain.LawType{domain.LawTypeCabinetOrder}}
)

func render(t *testing.T, name string, f func(p Presenter, b *bytes.Buffer) error) {
	t.Helper()
	for _, js := range []bool{false, true} {
		var b bytes.Buffer
		if err := f(Presenter{JSON: js}, &b); err != nil {
			t.Fatal(err)
		}
		golden(t, fmt.Sprintf("%s_json_%v.golden", name, js), b.Bytes())
	}
}

func TestSearchGolden(t *testing.T) {
	r := usecase.SearchResult{Query: "個人情報保護法", Laws: []domain.LawMeta{privacyMeta, orderMeta}, Notes: []string{"法令インデックスを再構築した（2 件）"}}
	render(t, "search", func(p Presenter, b *bytes.Buffer) error { return p.Search(b, r) })
}

func TestInfoGolden(t *testing.T) {
	up := privacyVer
	up.Enforced, up.Upcoming = domain.ParseEnforced("2027-04-01"), true
	up.Amendment.LawNum = "令和九年法律第一号"
	r := usecase.InfoResult{Law: privacyMeta, Version: privacyVer, Upcoming: &up, UpcomingAvailable: true, Related: []domain.LawMeta{orderMeta}}
	render(t, "info", func(p Presenter, b *bytes.Buffer) error { return p.Info(b, r) })
}

func TestTOCGolden(t *testing.T) {
	r := usecase.TOCResult{Law: privacyMeta, Version: privacyVer, Entries: []domain.TOCEntry{
		{Kind: domain.KindSho, Level: 2, Heading: "第一章　総則"},
		{Kind: domain.KindArticle, Level: 3, Heading: "第一条（目的）"},
		{Kind: domain.KindSuppl, Level: 2, Heading: "附　則"},
	}}
	render(t, "toc", func(p Presenter, b *bytes.Buffer) error { return p.TOC(b, r) })
}

func TestArticleGolden(t *testing.T) {
	r := usecase.ArticleResult{Law: privacyMeta, Version: privacyVer, Articles: []domain.Article{
		{Ref: domain.ArticleRef{Number: 16}, Heading: "第十六条（定義）", Caption: "定義", Text: "#### 第十六条（定義）\n\nこの章において…"},
		{Ref: domain.ArticleRef{Scope: domain.ScopeSuppl, Number: 7}, Suppl: "附　則（令和六年六月七日法律第四六号　抄）", Heading: "第七条", Text: "### 第七条\n\n経過措置。"},
	}, Truncated: true, Notes: []string{"本文を 8000 文字で切り詰めた"}}
	render(t, "article", func(p Presenter, b *bytes.Buffer) error { return p.Article(b, r) })
}

func TestErrorTextHints(t *testing.T) {
	var b bytes.Buffer
	code := Presenter{}.Error(&b, "article", &domain.AmbiguousArticleError{Ref: domain.ArticleRef{Scope: domain.ScopeSuppl, Number: 7}, Candidates: []string{"附　則（a）", "附　則（b）"}})
	if code != ExitAmbiguous || !bytes.Contains(b.Bytes(), []byte("--suppl")) || !bytes.Contains(b.Bytes(), []byte("附　則（b）")) {
		t.Fatalf("code %d out %s", code, b.String())
	}
}

func TestFullTextGolden(t *testing.T) {
	r := usecase.FullTextResult{Law: privacyMeta, Version: privacyVer, Text: "#### 第一条（目的）\n\nこの法律は、…\n", Offset: 0,
		TotalChars: 120, NextOffset: 22, Truncated: true, Notes: []string{"全文 120 文字のうち 0〜22 文字目を表示した。続きは --offset 22"}}
	render(t, "fulltext", func(p Presenter, b *bytes.Buffer) error { return p.FullText(b, r) })
}
