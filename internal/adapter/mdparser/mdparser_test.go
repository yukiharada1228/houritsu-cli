package mdparser

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

const sample = `---
law_id: "415AC0000000057"
law_num: "平成十五年法律第五十七号"
title: "個人情報の保護に関する法律"
title_kana: "こじんじょうほうのほごにかんするほうりつ"
abbrev: "個人情報保護法"
law_type: "Act"
category: "憲法"
revision_id: "415AC0000000057_20261102_508AC0000000062"
amendment:
  law_id: "508AC0000000062"
  law_num: "令和八年法律第六十二号"
  title: "防災庁設置法の施行に伴う関係法律の整備等に関する法律"
  promulgated: 2026-07-17
  enforced: 2026-11-02
source: "https://laws.e-gov.go.jp/law/415AC0000000057"
---

# 個人情報の保護に関する法律

## 第一章　総則

### 第一条（目的）

本文。

２　第二項。
`

func TestParse(t *testing.T) {
	doc, err := Parse("laws/act/415/415AC0000000057.md", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	m := doc.Meta
	if m.ID != "415AC0000000057" || m.Title != "個人情報の保護に関する法律" || m.Type() != domain.LawTypeAct {
		t.Fatalf("meta = %+v", m)
	}
	if m.Amendment.Promulgated != "2026-07-17" || m.Amendment.Enforced != "2026-11-02" || m.Amendment.LawID != "508AC0000000062" {
		t.Fatalf("amendment = %+v", m.Amendment)
	}
	if !reflect.DeepEqual(m.Abbrevs, []string{"個人情報保護法"}) || m.Repealed != nil || m.Extract {
		t.Fatalf("abbrev/repealed/extract = %v %v %v", m.Abbrevs, m.Repealed, m.Extract)
	}
	if !strings.HasPrefix(doc.Body, "# 個人情報の保護に関する法律\n") {
		t.Fatalf("body starts with %q", doc.Body[:40])
	}
	// Body keeps full-width markers untouched (structure depends on them).
	if !strings.Contains(doc.Body, "## 第一章　総則") || !strings.Contains(doc.Body, "２　第二項。") {
		t.Fatal("body was normalized")
	}
}

func TestParseVariants(t *testing.T) {
	tests := []struct {
		name  string
		yaml  string
		check func(t *testing.T, m domain.LawMeta)
	}{
		{"multiple abbrevs", `abbrev: "ＰＦＩ法,ＰＦＩ推進法"`, func(t *testing.T, m domain.LawMeta) {
			if !reflect.DeepEqual(m.Abbrevs, []string{"ＰＦＩ法", "ＰＦＩ推進法"}) {
				t.Fatalf("abbrevs = %v", m.Abbrevs)
			}
			want := []domain.Alias{{Text: "PFI法", Kind: domain.AliasAbbrev}, {Text: "PFI推進法", Kind: domain.AliasAbbrev}}
			for _, w := range want {
				if !containsAlias(m.Aliases, w) {
					t.Fatalf("aliases %v missing %v", m.Aliases, w)
				}
			}
		}},
		{"null abbrev", `abbrev: null`, func(t *testing.T, m domain.LawMeta) {
			if m.Abbrevs != nil {
				t.Fatalf("abbrevs = %v", m.Abbrevs)
			}
		}},
		{"repealed and extract", "extract: true\nrepealed:\n  date: 2012-04-01\n  status: \"Expire\"", func(t *testing.T, m domain.LawMeta) {
			if !m.Extract || m.Repealed == nil || m.Repealed.Date != "2012-04-01" || m.Repealed.Status != "Expire" {
				t.Fatalf("extract=%v repealed=%+v", m.Extract, m.Repealed)
			}
		}},
		{"combined type", `law_type: "Act,CabinetOrder"`, func(t *testing.T, m domain.LawMeta) {
			if len(m.Types) != 2 || m.Type() != domain.LawTypeAct {
				t.Fatalf("types = %v", m.Types)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "---\nlaw_id: \"415AC0000000057\"\ntitle: \"Ｔ　法\"\n" + tt.yaml + "\n---\n\n# x\n"
			doc, err := Parse("p.md", []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if !containsAlias(doc.Meta.Aliases, domain.Alias{Text: "T法", Kind: domain.AliasTitle}) {
				t.Fatalf("title alias not normalized: %v", doc.Meta.Aliases)
			}
			tt.check(t, doc.Meta)
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want error
	}{
		{"no frontmatter", "# x\n", ErrNoFrontmatter},
		{"unterminated", "---\nlaw_id: \"415AC0000000057\"\n", ErrNoFrontmatter},
		{"bad id", "---\nlaw_id: \"x\"\n---\n", nil},
		{"bad yaml", "---\nlaw_id: [\n---\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse("p.md", []byte(tt.src))
			if err == nil {
				t.Fatal("expected error")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("err = %v; want %v", err, tt.want)
			}
		})
	}
}

func TestCRLFAndBOM(t *testing.T) {
	src := "\ufeff" + strings.ReplaceAll(sample, "\n", "\r\n")
	doc, err := Parse("p.md", []byte(src))
	if err != nil || doc.Meta.ID != "415AC0000000057" {
		t.Fatalf("doc=%+v err=%v", doc.Meta, err)
	}
	m, err := ParseFrontmatterOnly("p.md", []byte(sample))
	if err != nil || m.Title != doc.Meta.Title {
		t.Fatal("frontmatter-only mismatch")
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"平成１５年法律第５７号": "平成15年法律第57号",
		"個人情報　保護 法":   "個人情報保護法",
		"ＰＦＩ法":        "PFI法",
		"":            "",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q; want %q", in, got, want)
		}
	}
}

func containsAlias(as []domain.Alias, a domain.Alias) bool {
	for _, x := range as {
		if x == a {
			return true
		}
	}
	return false
}
