package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const locateBody = "# 法\n\n## 第一章　総則\n\n#### 第一条（目的）\n\nこの法律は匿名加工情報を定める。\n\n#### 第二条\n\n匿名加工情報とは、次をいう。\n\n## 附　則\n\n#### 第一条\n\n匿名加工情報に関する経過措置。\n\n## 別表第一（第二条関係）\n\n匿名加工情報の表\n"

func TestNodeAtLine(t *testing.T) {
	s := ParseStructure(locateBody)
	tests := []struct {
		line          int
		heading, supp string
		kind          NodeKind
		ok            bool
	}{
		{0, "", "", "", false},
		{1, "法", "", KindTitle, true},
		{4, "第一章　総則", "", KindSho, true},
		{7, "第一条（目的）", "", KindArticle, true},
		{11, "第二条", "", KindArticle, true},
		{17, "第一条", "附　則", KindArticle, true},
		{21, "別表第一（第二条関係）", "", KindAppendix, true},
		{999, "", "", "", false},
	}
	for _, tt := range tests {
		n, ok := s.NodeAtLine(tt.line)
		if ok != tt.ok || n.Heading != tt.heading || n.Suppl != tt.supp || n.Kind != tt.kind {
			t.Errorf("line %d: got (%q %q %q %v); want (%q %q %q %v)", tt.line, n.Heading, n.Suppl, n.Kind, ok, tt.heading, tt.supp, tt.kind, tt.ok)
		}
	}
}

func TestLineOfOccurrence(t *testing.T) {
	body := "a\nx\nb\nx\nx"
	for _, tt := range []struct {
		text      string
		nth, want int
	}{{"x", 0, 2}, {"x", 1, 4}, {"x", 2, 5}, {"x", 3, 0}, {"a", 0, 1}, {"zz", 0, 0}} {
		if got := LineOfOccurrence(body, tt.text, tt.nth); got != tt.want {
			t.Errorf("LineOfOccurrence(%q, %d) = %d; want %d", tt.text, tt.nth, got, tt.want)
		}
	}
}

func TestSentenceWindow(t *testing.T) {
	line := "一文目。二文目に語がある。三文目。四文目。"
	at := strings.Index(line, "語")
	tests := []struct {
		name       string
		line       string
		start, end int
		want       string
	}{
		{"middle", line, at, at + len("語"), "一文目。二文目に語がある。三文目。"},
		{"first", line, 0, 3, "一文目。二文目に語がある。"},
		{"last", line, strings.Index(line, "四"), strings.Index(line, "四") + 3, "三文目。四文目。"},
		{"no match", line, -1, -1, "一文目。二文目に語がある。"},
		{"spans sentences", line, at, strings.Index(line, "三") + 3, "一文目。二文目に語がある。三文目。四文目。"},
		{"no period", "　語のみ", 3, 6, "語のみ"},
		{"empty", "", 0, 0, ""},
		{"period in brackets", "前文。号（限る。以下「語」という。）又は後半。次文。末文。", len("前文。号（限る。以下「"), len("前文。号（限る。以下「語"), "前文。号（限る。以下「語」という。）又は後半。次文。"},
	}
	for _, tt := range tests {
		if got := SentenceWindow(tt.line, tt.start, tt.end); got != tt.want {
			t.Errorf("%s: got %q; want %q", tt.name, got, tt.want)
		}
	}
	long := strings.Repeat("あ", 500) + "語" + strings.Repeat("い", 500)
	got := SentenceWindow(long, 1500, 1503)
	if !strings.Contains(got, "語") || utf8.RuneCountInString(got) > MaxSnippetRunes+2 || !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Errorf("long line window = %q", got)
	}
}

func FuzzSentenceWindow(f *testing.F) {
	f.Add("一文目。二文目に語がある。三文目。", 12, 15)
	f.Add("", 0, 0)
	f.Add("。。。", 3, 1)
	f.Fuzz(func(t *testing.T, line string, start, end int) {
		got := SentenceWindow(line, start, end)
		if utf8.ValidString(line) && !utf8.ValidString(got) {
			t.Fatalf("invalid UTF-8 from valid input: %q", got)
		}
		if utf8.RuneCountInString(got) > MaxSnippetRunes+2 {
			t.Fatalf("too long: %d runes", utf8.RuneCountInString(got))
		}
	})
}

func FuzzNodeAtLine(f *testing.F) {
	f.Add(locateBody, 7)
	f.Add("", 1)
	f.Fuzz(func(t *testing.T, body string, line int) {
		s := ParseStructure(body)
		n, ok := s.NodeAtLine(line)
		if ok && (n.Line < 1 || n.Line > line) {
			t.Fatalf("node line %d for line %d", n.Line, line)
		}
	})
}

func TestFullWidthASCII(t *testing.T) {
	for in, want := range map[string]string{"PFI法": "ＰＦＩ法", "第2項 a~": "第２項\u3000ａ～", "": "", "漢字": "漢字"} {
		if got := FullWidthASCII(in); got != want {
			t.Errorf("FullWidthASCII(%q) = %q; want %q", in, got, want)
		}
	}
}
