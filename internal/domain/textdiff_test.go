package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// rebuild reconstructs both sides from ops.
func rebuild(ops []LineOp) (string, string) {
	var a, b []string
	for _, o := range ops {
		if o.Kind != OpInsert {
			a = append(a, o.Old)
		}
		if o.Kind != OpDelete {
			b = append(b, o.New)
		}
	}
	return strings.Join(a, "\n"), strings.Join(b, "\n")
}

func segSides(segs []Segment) (string, string) {
	var a, b strings.Builder
	for _, s := range segs {
		if s.Kind != OpInsert {
			a.WriteString(s.Text)
		}
		if s.Kind != OpDelete {
			b.WriteString(s.Text)
		}
	}
	return a.String(), b.String()
}

func TestDiffLines(t *testing.T) {
	tests := []struct {
		name, old, new string
		kinds          []OpKind
		inline         string // InlineDiff of the first OpChange
	}{
		{"same", "a\nb", "a\nb", []OpKind{OpEqual, OpEqual}, ""},
		{"empty both", "", "", nil, ""},
		{"insert line", "a\nc", "a\nb\nc", []OpKind{OpEqual, OpInsert, OpEqual}, ""},
		{"delete line", "a\nb\nc", "a\nc", []OpKind{OpEqual, OpDelete, OpEqual}, ""},
		{"from empty", "", "x", []OpKind{OpInsert}, ""},
		{"char change", "この法律において「個人識別符号」とは、符号をいう。",
			"この法律において「個人識別符号」とは、政令で定める符号をいう。",
			[]OpKind{OpChange}, "この法律において「個人識別符号」とは、{+政令で定める+}符号をいう。"},
		{"replace word", "五年以上の懲役", "五年以上の拘禁刑", []OpKind{OpChange}, "五年以上の[-懲役-]{+拘禁刑+}"},
		{"dissimilar lines are delete+insert", "あいうえお", "かきくけこさしすせそ", []OpKind{OpDelete, OpInsert}, ""},
		{"trailing newline ignored", "a\n", "a", []OpKind{OpEqual}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ops := DiffLines(tt.old, tt.new)
			var kinds []OpKind
			for _, o := range ops {
				kinds = append(kinds, o.Kind)
			}
			if len(kinds) != len(tt.kinds) {
				t.Fatalf("kinds = %v, want %v", kinds, tt.kinds)
			}
			for i := range kinds {
				if kinds[i] != tt.kinds[i] {
					t.Fatalf("kinds = %v, want %v", kinds, tt.kinds)
				}
			}
			if tt.inline != "" {
				for _, o := range ops {
					if o.Kind == OpChange {
						if got := InlineDiff(o.Segments); got != tt.inline {
							t.Errorf("inline = %q, want %q", got, tt.inline)
						}
						break
					}
				}
			}
			if HasChanges(ops) != (strings.TrimSuffix(tt.old, "\n") != strings.TrimSuffix(tt.new, "\n")) {
				t.Errorf("HasChanges mismatch")
			}
		})
	}
}

func TestHunks(t *testing.T) {
	old := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10"
	nw := "1\n2\nX\n4\n5\n6\n7\n8\nY\n10"
	hs := Hunks(DiffLines(old, nw), 1)
	if len(hs) != 2 {
		t.Fatalf("hunks = %d, want 2", len(hs))
	}
	if hs[0].OldStart != 2 || hs[0].OldLines != 3 || hs[1].OldStart != 8 || hs[1].NewLines != 3 {
		t.Errorf("hunks = %+v", hs)
	}
	if hs := Hunks(DiffLines(old, nw), 3); len(hs) != 1 {
		t.Errorf("context 3: hunks = %d, want 1 (merged)", len(hs))
	}
	if hs := Hunks(DiffLines(old, old), 3); len(hs) != 0 {
		t.Errorf("no change: hunks = %d", len(hs))
	}
}

func FuzzDiffLines(f *testing.F) {
	f.Add("a\nb\nc", "a\nx\nc")
	f.Add("第十六条\n個人情報", "第十六条\n個人情報等")
	f.Add("", "x")
	f.Fuzz(func(t *testing.T, a, b string) {
		if !utf8.ValidString(a) || !utf8.ValidString(b) {
			t.Skip("domain inputs are valid UTF-8 (mdparser output)")
		}
		ops := DiffLines(a, b)
		ga, gb := rebuild(ops)
		if ga != strings.Join(splitLines(a), "\n") || gb != strings.Join(splitLines(b), "\n") {
			t.Fatalf("rebuild mismatch: %q %q -> %q %q", a, b, ga, gb)
		}
		for _, o := range ops {
			if o.Kind == OpChange {
				sa, sb := segSides(o.Segments)
				if sa != o.Old || sb != o.New {
					t.Fatalf("segments mismatch for %q -> %q", o.Old, o.New)
				}
			}
		}
		total := 0
		for _, h := range Hunks(ops, 2) {
			for _, o := range h.Ops {
				if o.Kind != OpEqual {
					total++
				}
			}
		}
		changed := 0
		for _, o := range ops {
			if o.Kind != OpEqual {
				changed++
			}
		}
		if total != changed {
			t.Fatalf("hunks cover %d changes, want %d", total, changed)
		}
	})
}
