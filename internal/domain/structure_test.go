package domain

import (
	"errors"
	"strings"
	"testing"
)

const sampleBody = `# 個人情報の保護に関する法律

## 第一章　総則

### 第一条（目的）

この法律は、目的を定める。

## 第二章　定義

### 第一節　通則

#### 第十六条（定義）

この法律において「個人情報」とは、次の各号のいずれかに該当するものをいう。

- 一 氏名

- 二 個人識別符号

２ この法律において「個人識別符号」とは、符号をいう。

- 一 指紋

３　全角空白の第三項。

#### 第十六条の二（基本指針）

国は、基本指針を定める。

##### 第十七条

深い見出しの条。

#### 第十八条から第二十条まで

削除

#### 第二十一条及び第二十二条

削除

### 第二十三条

浅い見出しの条。

## 附　則

### 第一条（施行期日）

原始附則第一条。

### 第三条

原始附則第三条。

## 附　則（令和二年六月一二日法律第四四号　抄）

### 第一条（施行期日）

令和二年改正附則第一条。

### 第七条

令和二年改正附則第七条。

## 附　則（令和六年六月七日法律第四六号　抄）

### 第七条

令和六年改正附則第七条。

## 別表第一（第二条関係）

<table><tr><td>表一</td></tr></table>

## 別表第二

<table><tr><td>表二</td></tr></table>

### 附則別表第一

附則の別表。
`

func TestFindArticle(t *testing.T) {
	s := ParseStructure(sampleBody)
	tests := []struct {
		name, ref, suppl string
		wantHead         string
		wantSuppl        string
		contains         []string
		excludes         []string
	}{
		{"depth4", "16", "", "第十六条（定義）", "", []string{"個人識別符号", "全角空白の第三項"}, []string{"第十六条の二", "基本指針"}},
		{"branch", "16の2", "", "第十六条の二（基本指針）", "", []string{"基本指針を定める"}, []string{"第十七条"}},
		{"depth5", "17", "", "第十七条", "", []string{"深い見出し"}, []string{"削除"}},
		{"depth3", "23", "", "第二十三条", "", []string{"浅い見出し"}, []string{"附"}},
		{"depth3 first", "1", "", "第一条（目的）", "", []string{"目的を定める"}, []string{"施行期日"}},
		{"original suppl preferred", "附則1", "", "第一条（施行期日）", "附　則", []string{"原始附則第一条"}, nil},
		{"suppl only original", "附則3", "", "第三条", "附　則", []string{"原始附則第三条"}, nil},
		{"suppl wareki arabic", "附則7", "令和2年", "第七条", "附　則（令和二年六月一二日法律第四四号　抄）", []string{"令和二年改正附則第七条"}, nil},
		{"suppl seireki", "附則7", "2024年", "第七条", "附　則（令和六年六月七日法律第四六号　抄）", []string{"令和六年改正附則第七条"}, nil},
		{"suppl law num", "7", "令和2年法律第44号", "第七条", "附　則（令和二年六月一二日法律第四四号　抄）", nil, nil},
		{"suppl kanji", "附則1", "令和二年法律第四十四号", "第一条（施行期日）", "附　則（令和二年六月一二日法律第四四号　抄）", []string{"令和二年改正附則第一条"}, nil},
		{"appendix", "別表1", "", "別表第一（第二条関係）", "", []string{"表一"}, []string{"表二"}},
		{"appendix kanji", "別表第二", "", "別表第二", "", []string{"表二"}, []string{"附則の別表"}},
		{"paragraph 1", "16:1", "", "第十六条（定義）", "", []string{"氏名"}, []string{"指紋"}},
		{"paragraph 2", "16:2", "", "第十六条（定義）", "", []string{"指紋"}, []string{"氏名", "第三項"}},
		{"paragraph 3 fullwidth space", "16条3項", "", "第十六条（定義）", "", []string{"第三項"}, []string{"指紋"}},
		{"item", "16:1:2", "", "第十六条（定義）", "", []string{"個人識別符号"}, []string{"氏名"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, err := ParseArticleRef(tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			a, err := s.FindArticle(ref, tt.suppl)
			if err != nil {
				t.Fatalf("FindArticle: %v", err)
			}
			if a.Heading != tt.wantHead || a.Suppl != tt.wantSuppl {
				t.Fatalf("got %q in %q; want %q in %q", a.Heading, a.Suppl, tt.wantHead, tt.wantSuppl)
			}
			if !strings.Contains(a.Text, tt.wantHead) {
				t.Errorf("text lacks heading: %q", a.Text)
			}
			for _, c := range tt.contains {
				if !strings.Contains(a.Text, c) {
					t.Errorf("text lacks %q:\n%s", c, a.Text)
				}
			}
			for _, c := range tt.excludes {
				if strings.Contains(a.Text, c) {
					t.Errorf("text contains %q:\n%s", c, a.Text)
				}
			}
		})
	}
}

func TestFindArticleErrors(t *testing.T) {
	s := ParseStructure(sampleBody)
	tests := []struct {
		name, ref, suppl string
		target           error
		deleted          string
		nearby           []string
		candidates       int
	}{
		{"deleted range", "19", "", ErrArticleNotFound, "第十八条から第二十条まで", nil, 0},
		{"deleted range branch", "18の2", "", ErrArticleNotFound, "第十八条から第二十条まで", nil, 0},
		{"deleted list", "22", "", ErrArticleNotFound, "第二十一条及び第二十二条", nil, 0},
		{"missing with nearby", "15", "", ErrArticleNotFound, "", []string{"第一条", "第十六条"}, 0},
		{"missing paragraph", "16:9", "", ErrArticleNotFound, "", nil, 0},
		{"missing item", "16:2:5", "", ErrArticleNotFound, "", nil, 0},
		{"ambiguous suppl", "附則7", "", ErrAmbiguousArticle, "", nil, 2},
		{"suppl no match", "附則7", "平成10年", ErrArticleNotFound, "", nil, 0},
		{"appendix missing", "別表9", "", ErrArticleNotFound, "", []string{"別表第一（第二条関係）", "別表第二"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, err := ParseArticleRef(tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.FindArticle(ref, tt.suppl)
			if !errors.Is(err, tt.target) {
				t.Fatalf("err = %v; want %v", err, tt.target)
			}
			var nf *ArticleNotFoundError
			if errors.As(err, &nf) {
				if nf.DeletedRange != tt.deleted {
					t.Errorf("DeletedRange = %q; want %q", nf.DeletedRange, tt.deleted)
				}
				if tt.nearby != nil && strings.Join(nf.Nearby, ",") != strings.Join(tt.nearby, ",") {
					t.Errorf("Nearby = %v; want %v", nf.Nearby, tt.nearby)
				}
			}
			var amb *AmbiguousArticleError
			if errors.As(err, &amb) && len(amb.Candidates) != tt.candidates {
				t.Errorf("candidates = %v", amb.Candidates)
			}
		})
	}
}

func TestTOC(t *testing.T) {
	s := ParseStructure(sampleBody)
	toc := s.TOC(2)
	var got []string
	for _, e := range toc {
		got = append(got, string(e.Kind)+":"+e.Heading)
	}
	want := []string{
		"sho:第一章　総則", "sho:第二章　定義", "suppl:附　則",
		"suppl:附　則（令和二年六月一二日法律第四四号　抄）", "suppl:附　則（令和六年六月七日法律第四六号　抄）",
		"appendix:別表第一（第二条関係）", "appendix:別表第二",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("TOC(2) =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	all := s.TOC(0)
	kinds := map[NodeKind]int{}
	for _, e := range all {
		kinds[e.Kind]++
	}
	if kinds[KindArticle] != 5 || kinds[KindArticleRange] != 2 || kinds[KindSetsu] != 1 || kinds[KindTitle] != 0 {
		t.Fatalf("TOC(0) kinds = %v", kinds)
	}
}

func TestArticlesBetween(t *testing.T) {
	s := ParseStructure(sampleBody)
	from, to, isRange, err := ParseArticleRange("16..23")
	if err != nil || !isRange {
		t.Fatal(err)
	}
	var got []string
	for _, r := range s.ArticlesBetween(from, to) {
		got = append(got, r.Label())
	}
	if strings.Join(got, ",") != "第十六条,第十六条の二,第十七条,第二十三条" {
		t.Fatalf("got %v", got)
	}
}

func TestParseArticleRange(t *testing.T) {
	tests := []struct {
		in      string
		isRange bool
		ok      bool
	}{
		{"16", false, true},
		{"16-2", false, true},
		{"16..20", true, true},
		{"第十六条..第二十条", true, true},
		{"20..16", true, false},
		{"附則1..3", true, false},
		{"16:2..20", true, false},
		{"16..x", true, false},
	}
	for _, tt := range tests {
		_, _, isRange, err := ParseArticleRange(tt.in)
		if isRange != tt.isRange || (err == nil) != tt.ok {
			t.Errorf("ParseArticleRange(%q) = range %v err %v", tt.in, isRange, err)
		}
	}
}

func TestCompareRefs(t *testing.T) {
	order := []ArticleRef{{Number: 16}, {Number: 16, Branches: []int{2}}, {Number: 16, Branches: []int{2, 1}}, {Number: 16, Branches: []int{3}}, {Number: 17}}
	for i := range order {
		for j := range order {
			if got := CompareRefs(order[i], order[j]); got != cmpInt(i, j) {
				t.Errorf("CompareRefs(%v,%v) = %d", order[i], order[j], got)
			}
		}
	}
}

func TestMatchSuppl(t *testing.T) {
	h := "附　則（令和二年六月一二日法律第四四号　抄）"
	tests := []struct {
		q    string
		want bool
	}{
		{"令和2年", true},
		{"令和二年", true},
		{"2020年", true},
		{"令和2年法律第44号", true},
		{"令和二年法律第四十四号", true},
		{"令和2年6月12日", true},
		{"令和2年6月13日", false},
		{"法律第44号", true},
		{"令和3年", false},
		{"平成32年", true}, // same western year
		{"", false},
	}
	for _, tt := range tests {
		if got := MatchSuppl(h, tt.q); got != tt.want {
			t.Errorf("MatchSuppl(%q) = %v; want %v", tt.q, got, tt.want)
		}
	}
	if !MatchSuppl("附　則（平成一五年五月三〇日法律第六一号　抄）", "平成15年法律第61号") {
		t.Error("positional kanji")
	}
	if !MatchSuppl("附　則（令和元年五月三一日法律第一六号　抄）", "令和元年") {
		t.Error("元年")
	}
}

func TestCanonicalLawNum(t *testing.T) {
	tests := map[string]string{
		"平成15年法律第57号":    "平成十五年法律第五十七号",
		"平成15年政令第507号":   "平成十五年政令第五百七号",
		"令和元年法律第1号":      "令和元年法律第一号",
		"平成十五年法律第五十七号":   "平成十五年法律第五十七号",
		"個人情報保護法":        "個人情報保護法",
		"令和6年法律第46号":     "令和六年法律第四十六号",
		"令和６年法律第４６号":     "令和六年法律第四十六号",
		"令和1年法律第1号":      "令和元年法律第一号",
		"令和01年法律第3号":     "令和元年法律第三号",
		"令和一年法律第一号":      "令和元年法律第一号",
		"令和6年法律第四十六号":    "令和六年法律第四十六号",
		" 平成15年法律第57号 ":  "平成十五年法律第五十七号",
		"昭和22年厚生省令第1号":   "昭和二十二年厚生省令第一号",
		"平成15年法律第57号の改正": "平成15年法律第57号の改正",
		"2020年法律第44号":    "2020年法律第44号",
	}
	for in, want := range tests {
		got := CanonicalLawNum(in)
		if got != want {
			t.Errorf("CanonicalLawNum(%q) = %q; want %q", in, got, want)
		}
		if IsLawNum(got) != (got != "個人情報保護法" && got != "平成15年法律第57号の改正" && got != "2020年法律第44号") {
			t.Errorf("IsLawNum(%q) = %v", got, IsLawNum(got))
		}
	}
}

func TestSelectParagraph(t *testing.T) {
	text := "#### 第一条\n\n本文。\n\n２　第二項。\n\n- 一 号一\n\n- 二 号二\n\n３ 第三項。"
	tests := []struct {
		para, item int
		want       string
		ok         bool
	}{
		{1, 0, "#### 第一条\n\n本文。", true},
		{2, 0, "#### 第一条\n\n２　第二項。\n\n- 一 号一\n\n- 二 号二", true},
		{2, 2, "#### 第一条\n\n- 二 号二", true},
		{3, 0, "#### 第一条\n\n３ 第三項。", true},
		{4, 0, "", false},
		{1, 1, "", false},
	}
	for _, tt := range tests {
		got, ok := SelectParagraph(text, tt.para, tt.item)
		if ok != tt.ok || got != tt.want {
			t.Errorf("SelectParagraph(%d,%d) = %q,%v; want %q,%v", tt.para, tt.item, got, ok, tt.want, tt.ok)
		}
	}
}

func FuzzParseStructure(f *testing.F) {
	f.Add(sampleBody, "16")
	f.Add("# t\n## 附　則\n### 第一条\nx", "附則1")
	f.Add("#### 第七条から第二十条まで\n", "8")
	f.Add("## 別表\n", "別表")
	f.Fuzz(func(t *testing.T, body, ref string) {
		s := ParseStructure(body)
		for _, n := range s.Nodes {
			if n.start > n.end || n.end > len(body) {
				t.Fatalf("bad range %d..%d", n.start, n.end)
			}
			if !strings.HasPrefix(s.Text(n), "#") {
				t.Fatalf("text does not start with heading: %q", s.Text(n))
			}
		}
		_ = s.TOC(2)
		if r, err := ParseArticleRef(ref); err == nil {
			a, err := s.FindArticle(r, "")
			if err == nil && !strings.HasPrefix(a.Text, "#") {
				t.Fatalf("article text without heading: %q", a.Text)
			}
		}
	})
}

func TestHeadingChangeNote(t *testing.T) {
	older := ParseStructure("#### 第二条（定義）\n\n旧定義\n\n#### 第十六条（利用目的による制限）\n\n旧\n")
	newer := ParseStructure("#### 第十六条（定義）\n\n新\n\n#### 第十八条（利用目的による制限）\n\n新\n")
	ref, _ := ParseArticleRef("16")
	n := HeadingChangeNote(ref, "利用目的による制限", "定義", older, newer)
	for _, want := range []string{"見出しが変わっている", "条番号の移動の可能性", "新しい版では第十八条", "古い版では第二条"} {
		if !strings.Contains(n, want) {
			t.Errorf("note %q lacks %q", n, want)
		}
	}
	if n := HeadingChangeNote(ref, "定義", "定義", older, newer); n != "" {
		t.Errorf("same caption: %q", n)
	}
	if n := HeadingChangeNote(ref, "", "定義", older, newer); n != "" {
		t.Errorf("missing caption: %q", n)
	}
	if n := HeadingChangeNote(ref, "利用目的による制限", "定義", nil, nil); !strings.Contains(n, "移動の可能性") || strings.Contains(n, "候補") {
		t.Errorf("no structures: %q", n)
	}
}
