package domain

import (
	"errors"
	"testing"
)

func TestKanjiToInt(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"一", 1}, {"十", 10}, {"十六", 16}, {"二十", 20}, {"百一", 101},
		{"二百三十四", 234}, {"千", 1000}, {"千二", 1002}, {"一千", 1000},
		{"九千九百九十九", 9999}, {"〇", 0}, {"二〇", 20}, {"一〇一", 101},
		{"二三四", 234}, {"百", 100}, {"百十", 110},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := KanjiToInt(tt.in)
			if err != nil || got != tt.want {
				t.Fatalf("KanjiToInt(%q) = %d, %v; want %d", tt.in, got, err, tt.want)
			}
		})
	}
}

func TestKanjiToIntInvalid(t *testing.T) {
	for _, in := range []string{"", "a", "十十", "百千", "二二十", "十〇", "一十", "一二三四五", "16", "第十"} {
		t.Run(in, func(t *testing.T) {
			if _, err := KanjiToInt(in); !errors.Is(err, ErrInvalidNumeral) {
				t.Fatalf("KanjiToInt(%q) err = %v; want ErrInvalidNumeral", in, err)
			}
		})
	}
}

func TestIntToKanjiRoundTrip(t *testing.T) {
	tests := []struct {
		n    int
		want string
		pos  string
	}{
		{1, "一", "一"}, {10, "十", "一〇"}, {16, "十六", "一六"}, {20, "二十", "二〇"},
		{101, "百一", "一〇一"}, {234, "二百三十四", "二三四"}, {1000, "千", "一〇〇〇"}, {0, "〇", "〇"},
	}
	for _, tt := range tests {
		got, err := IntToKanji(tt.n)
		if err != nil || got != tt.want {
			t.Fatalf("IntToKanji(%d) = %q, %v; want %q", tt.n, got, err, tt.want)
		}
		back, err := KanjiToInt(got)
		if err != nil || back != tt.n {
			t.Fatalf("round trip %d -> %q -> %d, %v", tt.n, got, back, err)
		}
		pos, err := IntToKanjiPositional(tt.n)
		if err != nil || pos != tt.pos {
			t.Fatalf("IntToKanjiPositional(%d) = %q; want %q", tt.n, pos, tt.pos)
		}
		back, err = KanjiToInt(pos)
		if err != nil || back != tt.n {
			t.Fatalf("positional round trip %d -> %q -> %d, %v", tt.n, pos, back, err)
		}
	}
	for _, n := range []int{-1, MaxKanjiNumber + 1} {
		if _, err := IntToKanji(n); err == nil {
			t.Fatalf("IntToKanji(%d) should fail", n)
		}
	}
}

func TestIntToKanjiAllRoundTrip(t *testing.T) {
	for n := 0; n <= MaxKanjiNumber; n++ {
		k, err := IntToKanji(n)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := KanjiToInt(k); err != nil || back != n {
			t.Fatalf("%d -> %q -> %d, %v", n, k, back, err)
		}
	}
}

func FuzzKanjiToInt(f *testing.F) {
	for _, s := range []string{"一", "十六", "二百三十四", "〇", "一〇一", "千", "十十"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := KanjiToInt(s)
		if err != nil {
			return
		}
		if n < 0 || n > MaxKanjiNumber {
			t.Fatalf("KanjiToInt(%q) = %d out of range", s, n)
		}
		k, err := IntToKanji(n)
		if err != nil {
			t.Fatalf("IntToKanji(%d): %v", n, err)
		}
		if back, err := KanjiToInt(k); err != nil || back != n {
			t.Fatalf("canonical round trip failed: %q -> %d -> %q -> %d", s, n, k, back)
		}
	})
}
