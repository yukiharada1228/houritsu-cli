package sqliteindex

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func meta(id, title, kana, num string, typ domain.LawType, abbrevs ...string) domain.LawMeta {
	m := domain.LawMeta{ID: domain.LawID(id), Title: title, TitleKana: kana, LawNum: num,
		Types: []domain.LawType{typ}, Abbrevs: abbrevs, Category: "憲法",
		Source: "https://laws.e-gov.go.jp/law/" + id, Path: "laws/x/" + id + ".md",
		Amendment: domain.AmendmentRef{LawID: "508AC0000000062", LawNum: "令和八年法律第六十二号", Enforced: "2026-11-02"}}
	m.Aliases = []domain.Alias{{Text: title, Kind: domain.AliasTitle}, {Text: kana, Kind: domain.AliasKana}, {Text: num, Kind: domain.AliasLawNum}}
	for _, a := range abbrevs {
		m.Aliases = append(m.Aliases, domain.Alias{Text: a, Kind: domain.AliasAbbrev})
	}
	return m
}

func corpus() []domain.LawMeta {
	repealed := meta("411AC0000000087", "廃止される法律", "はいしされるほうりつ", "平成十一年法律第八十七号", domain.LawTypeAct)
	repealed.Repealed = &domain.Repealed{Date: "2022-04-01", Status: "Repeal"}
	return []domain.LawMeta{
		meta("415CO0000000507", "個人情報の保護に関する法律施行令", "こじんじょうほうのほごにかんするほうりつしこうれい", "平成十五年政令第五百七号", domain.LawTypeCabinetOrder),
		meta("415AC0000000057", "個人情報の保護に関する法律", "こじんじょうほうのほごにかんするほうりつ", "平成十五年法律第五十七号", domain.LawTypeAct, "個人情報保護法"),
		meta("140AC0000000045", "刑法", "けいほう", "明治四十年法律第四十五号", domain.LawTypeAct),
		meta("323AC0000000131", "刑事訴訟法", "けいじそしょうほう", "昭和二十三年法律第百三十一号", domain.LawTypeAct),
		meta("411AC0000000117", "民間資金等の活用による公共施設等の整備等の促進に関する法律", "みんかんしきん", "平成十一年法律第百十七号", domain.LawTypeAct, "PFI法", "PFI推進法"),
		repealed,
	}
}

func ids(ms []domain.LawMeta) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = string(m.ID)
	}
	return out
}

func TestIndex(t *testing.T) {
	ctx := context.Background()
	x := New(filepath.Join(t.TempDir(), "sub", "index.sqlite"))
	defer func() { _ = x.Close() }()

	if s, err := x.Stamp(ctx); err != nil || s != "" {
		t.Fatalf("Stamp before build = %q, %v", s, err)
	}
	if got, err := x.Lookup(ctx, usecase.LookupQuery{Text: "刑法"}); err != nil || len(got) != 0 {
		t.Fatalf("Lookup before build = %v, %v", got, err)
	}
	if err := x.Rebuild(ctx, corpus(), "stamp-1"); err != nil {
		t.Fatal(err)
	}
	if s, _ := x.Stamp(ctx); s != "stamp-1" {
		t.Fatalf("Stamp = %q", s)
	}

	tests := []struct {
		name string
		q    usecase.LookupQuery
		want []string
	}{
		{"abbrev exact first", usecase.LookupQuery{Text: "個人情報保護法"}, []string{"415AC0000000057"}},
		{"title exact before substring", usecase.LookupQuery{Text: "刑法"}, []string{"140AC0000000045"}},
		{"prefix then type order", usecase.LookupQuery{Text: "個人情報の保護"}, []string{"415AC0000000057", "415CO0000000507"}},
		{"exact beats prefix", usecase.LookupQuery{Text: "個人情報の保護に関する法律"}, []string{"415AC0000000057", "415CO0000000507"}},
		{"exact only", usecase.LookupQuery{Text: "個人情報の保護に関する法律", ExactOnly: true}, []string{"415AC0000000057"}},
		{"law id", usecase.LookupQuery{Text: "140AC0000000045", ExactOnly: true}, []string{"140AC0000000045"}},
		{"law num", usecase.LookupQuery{Text: "平成十五年法律第五十七号"}, []string{"415AC0000000057"}},
		{"kana", usecase.LookupQuery{Text: "けいほう"}, []string{"140AC0000000045"}},
		{"second abbrev", usecase.LookupQuery{Text: "PFI推進法"}, []string{"411AC0000000117"}},
		{"type filter", usecase.LookupQuery{Text: "個人情報", Types: []domain.LawType{domain.LawTypeCabinetOrder}}, []string{"415CO0000000507"}},
		{"category filter", usecase.LookupQuery{Text: "個人情報", Category: "刑事"}, []string{}},
		{"repealed hidden", usecase.LookupQuery{Text: "廃止される法律"}, []string{}},
		{"repealed included", usecase.LookupQuery{Text: "廃止される法律", IncludeRepealed: true}, []string{"411AC0000000087"}},
		{"limit", usecase.LookupQuery{Text: "法", Limit: 2}, []string{"140AC0000000045", "411AC0000000117"}}, // shorter alias first,
		{"trigram fuzzy", usecase.LookupQuery{Text: "個人情報保護に関する法律"}, []string{"415AC0000000057", "415CO0000000507"}},
		{"no match", usecase.LookupQuery{Text: "存在しない名前"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := x.Lookup(ctx, tt.q)
			if err != nil {
				t.Fatal(err)
			}
			g := ids(got)
			if len(g) != len(tt.want) {
				t.Fatalf("got %v; want %v", g, tt.want)
			}
			for i := range g {
				if g[i] != tt.want[i] {
					t.Fatalf("got %v; want %v", g, tt.want)
				}
			}
		})
	}

	got, _ := x.Lookup(ctx, usecase.LookupQuery{Text: "415AC0000000057", ExactOnly: true})
	m := got[0]
	if m.Title != "個人情報の保護に関する法律" || m.LawNum != "平成十五年法律第五十七号" || m.Abbrevs[0] != "個人情報保護法" ||
		m.Amendment.LawNum != "令和八年法律第六十二号" || m.Amendment.Enforced != "2026-11-02" || m.Type() != domain.LawTypeAct || m.Source == "" {
		t.Fatalf("round trip lost fields: %+v", m)
	}

	// Rebuild replaces everything.
	if err := x.Rebuild(ctx, corpus()[:1], "stamp-2"); err != nil {
		t.Fatal(err)
	}
	if got, _ := x.Lookup(ctx, usecase.LookupQuery{Text: "刑法"}); len(got) != 0 {
		t.Fatalf("stale rows after rebuild: %v", ids(got))
	}
	// Reopen from disk.
	_ = x.Close()
	y := New(x.Path)
	defer func() { _ = y.Close() }()
	if s, _ := y.Stamp(ctx); s != "stamp-2" {
		t.Fatalf("reopened stamp = %q", s)
	}
}

func TestLocate(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := Locate("/data/houritsu/repo", get); got != "/data/houritsu/index.sqlite" {
		t.Fatalf("default = %q", got)
	}
	env[EnvIndex] = "/tmp/x/i.sqlite"
	if got := Locate("/data/houritsu/repo", get); got != "/tmp/x/i.sqlite" {
		t.Fatalf("env = %q", got)
	}
}
