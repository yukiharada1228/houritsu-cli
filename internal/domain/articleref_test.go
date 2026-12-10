package domain

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseArticleRef(t *testing.T) {
	main := func(n int, br ...int) ArticleRef { return ArticleRef{Scope: ScopeMain, Number: n, Branches: br} }
	tests := []struct {
		in   string
		want ArticleRef
	}{
		{"16", main(16)},
		{"第16条", main(16)},
		{"第十六条", main(16)},
		{"16条", main(16)},
		{"16の2", main(16, 2)},
		{"16-2", main(16, 2)},
		{"第十六条の二", main(16, 2)},
		{"第十六条の二の三", main(16, 2, 3)},
		{"16の2の3", main(16, 2, 3)},
		{"16:2", ArticleRef{Number: 16, Paragraph: 2}},
		{"16条2項", ArticleRef{Number: 16, Paragraph: 2}},
		{"第十六条第二項", ArticleRef{Number: 16, Paragraph: 2}},
		{"16:2:3", ArticleRef{Number: 16, Paragraph: 2, Item: 3}},
		{"16条2項3号", ArticleRef{Number: 16, Paragraph: 2, Item: 3}},
		{"16の2:1", ArticleRef{Number: 16, Branches: []int{2}, Paragraph: 1}},
		{"附則3", ArticleRef{Scope: ScopeSuppl, Number: 3}},
		{"附則第三条", ArticleRef{Scope: ScopeSuppl, Number: 3}},
		{"suppl:3", ArticleRef{Scope: ScopeSuppl, Number: 3}},
		{"SUPPL:3:2", ArticleRef{Scope: ScopeSuppl, Number: 3, Paragraph: 2}},
		{"別表1", ArticleRef{Scope: ScopeAppendix, Number: 1}},
		{"別表第一", ArticleRef{Scope: ScopeAppendix, Number: 1}},
		{"別表", ArticleRef{Scope: ScopeAppendix}},
		{" 199 ", main(199)},
		{"二〇", main(20)},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseArticleRef(tt.in)
			if err != nil {
				t.Fatalf("ParseArticleRef(%q): %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseArticleRef(%q) = %+v; want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseArticleRefInvalid(t *testing.T) {
	for _, in := range []string{"", "abc", "0", "16:0", "第条", "16::2", "16..20", "附則", "別表x", "99999", "16の", "十十"} {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseArticleRef(in); !errors.Is(err, ErrInvalidArticleRef) {
				t.Fatalf("ParseArticleRef(%q) err = %v; want ErrInvalidArticleRef", in, err)
			}
		})
	}
}

func TestArticleRefLabel(t *testing.T) {
	tests := []struct {
		r          ArticleRef
		label, str string
	}{
		{ArticleRef{Number: 16}, "第十六条", "第十六条"},
		{ArticleRef{Number: 16, Branches: []int{2}}, "第十六条の二", "第十六条の二"},
		{ArticleRef{Number: 16, Paragraph: 2, Item: 3}, "第十六条", "第十六条第二項第三号"},
		{ArticleRef{Scope: ScopeSuppl, Number: 7}, "第七条", "附則第七条"},
		{ArticleRef{Scope: ScopeAppendix, Number: 1}, "別表第一", "別表第一"},
		{ArticleRef{Scope: ScopeAppendix}, "別表", "別表"},
	}
	for _, tt := range tests {
		if got := tt.r.Label(); got != tt.label {
			t.Errorf("Label() = %q; want %q", got, tt.label)
		}
		if got := tt.r.String(); got != tt.str {
			t.Errorf("String() = %q; want %q", got, tt.str)
		}
	}
}

func TestSameArticleDistinguishesBranches(t *testing.T) {
	a, _ := ParseArticleRef("16")
	b, _ := ParseArticleRef("16の2")
	c, _ := ParseArticleRef("第十六条第三項")
	if a.SameArticle(b) || b.SameArticle(a) {
		t.Fatal("第十六条 and 第十六条の二 must differ")
	}
	if !a.SameArticle(c) {
		t.Fatal("paragraph should be ignored by SameArticle")
	}
	s, _ := ParseArticleRef("附則16")
	if a.SameArticle(s) {
		t.Fatal("main and suppl must differ")
	}
}

func FuzzParseArticleRef(f *testing.F) {
	for _, s := range []string{"16", "第十六条の二", "16:2:3", "附則3", "suppl:3", "別表第一", "16-2", "16条2項3号"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseArticleRef(s)
		if err != nil {
			return
		}
		if r.Scope != ScopeAppendix && r.Number <= 0 {
			t.Fatalf("%q parsed to non-positive article %+v", s, r)
		}
		// The canonical string must parse back to the same reference.
		canon := r.String()
		back, err := ParseArticleRef(canon)
		if err != nil {
			t.Fatalf("%q -> %+v -> %q failed: %v", s, r, canon, err)
		}
		if !reflect.DeepEqual(back, r) {
			t.Fatalf("%q -> %+v -> %q -> %+v", s, r, canon, back)
		}
	})
}
