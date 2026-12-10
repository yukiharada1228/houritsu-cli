package presenter

import (
	"bytes"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var amendSample = domain.Amendment{
	Ref:      domain.NewVersionRef("0123456789abcdef0123456789abcdef01234567:laws/act/415/415AC0000000057.md"),
	Enforced: domain.ParseEnforced("2027-04-01"), Upcoming: true, LinesChanged: 4,
	Law:  domain.AmendmentRef{LawID: "506AC0000000005", LawNum: "令和六年法律第五号", Title: "個人情報の保護に関する法律の一部を改正する法律", Promulgated: "2024-06-07"},
	Bill: "閣法 第213回国会 第10号", BillSubmitter: "内閣", BillURL: "https://example.invalid/bill",
	SkippedRevision: []string{"415AC0000000057_20260401_506AC0000000004"},
	ChangedLaws:     []string{"個人情報の保護に関する法律（平成十五年法律第五十七号）"},
	ChangedLawIDs:   []domain.LawID{"415AC0000000057", "999AC0000000001"},
}

func TestHistoryGolden(t *testing.T) {
	r := usecase.HistoryResult{Law: privacyMeta, Article: "第十六条", Entries: []usecase.HistoryEntry{
		{Amendment: amendSample, Change: usecase.ArticleChanged},
	}, Notes: []string{domain.CoverageHistoryNote}}
	render(t, "history", func(p Presenter, b *bytes.Buffer) error { return p.History(b, r) })
}

func TestDiffGolden(t *testing.T) {
	ops := domain.DiffLines("#### 第十六条（定義）\n\n２　符号をいう。\n削る行", "#### 第十六条（定義）\n\n２　政令で定める符号をいう。")
	r := usecase.DiffResult{Law: privacyMeta, Article: "第十六条",
		From:  usecase.DiffSide{Label: "at:2020-01-01", Version: privacyVer},
		To:    usecase.DiffSide{Label: "upcoming", Version: domain.Version{Ref: privacyVer.Ref, Enforced: domain.ParseEnforced("2027-04-01"), Amendment: amendSample.Law, Upcoming: true}},
		Hunks: domain.Hunks(ops, 1), Changed: true}
	render(t, "diff", func(p Presenter, b *bytes.Buffer) error { return p.Diff(b, r, FormatUnified) })
	var b bytes.Buffer
	if err := (Presenter{}).Diff(&b, r, FormatSide); err != nil {
		t.Fatal(err)
	}
	golden(t, "diff_side.golden", b.Bytes())
}

func TestAmendmentGolden(t *testing.T) {
	r := usecase.AmendmentResult{LawID: "506AC0000000005", LawNum: "令和六年法律第五号", Title: amendSample.Law.Title,
		Entries: []usecase.AmendmentEntry{{Amendment: amendSample, Laws: []usecase.AmendedLaw{{Meta: privacyMeta}, {Meta: domain.LawMeta{ID: "999AC0000000001"}}}}}}
	render(t, "amendment", func(p Presenter, b *bytes.Buffer) error { return p.Amendment(b, r) })
}

func TestErrorNotInForceAtNote(t *testing.T) {
	err := &domain.NotInForceAtError{ID: "415AC0000000057", What: "令和二年法律第四十四号 の直前", Note: domain.CoverageNote}
	for _, js := range []bool{false, true} {
		var b bytes.Buffer
		if code := (Presenter{JSON: js}).Error(&b, "diff", err); code != ExitNotFound {
			t.Fatalf("code = %d", code)
		}
		if !bytes.Contains(b.Bytes(), []byte(domain.CoverageNote)) || !bytes.Contains(b.Bytes(), []byte("の直前")) {
			t.Fatalf("json=%v output lacks the note:\n%s", js, b.String())
		}
	}
}
