package domain

import "strings"

// OpKind is the kind of a diff operation.
type OpKind int

const (
	OpEqual  OpKind = iota // unchanged
	OpDelete               // only in the old text
	OpInsert               // only in the new text
	OpChange               // a line rewritten in place (Segments holds the character diff)
)

// Segment is a run of characters inside a changed line.
type Segment struct {
	Kind OpKind // OpEqual, OpDelete or OpInsert
	Text string
}

// LineOp is one line of a line-level diff. For OpChange both Old and New
// are set and Segments holds the character-level difference.
type LineOp struct {
	Kind     OpKind
	Old      string
	New      string
	Segments []Segment
}

// Hunk is a group of changed lines with surrounding context.
type Hunk struct {
	OldStart, OldLines int // 1-based start line in the old text
	NewStart, NewLines int
	Ops                []LineOp
}

// maxCells bounds the LCS tables so that pathological inputs (whole large
// laws with little in common) stay fast; beyond it the differing middle is
// reported as a block replacement.
const maxCells = 4_000_000

// DiffLines compares two texts line by line and pairs rewritten lines
// with a character-level diff (DESIGN.md 4.6). It is a pure function.
func DiffLines(oldText, newText string) []LineOp {
	a, b := splitLines(oldText), splitLines(newText)
	// Trim the common prefix and suffix; they are the bulk of a law diff.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []LineOp
	for _, l := range a[:pre] {
		ops = append(ops, LineOp{Kind: OpEqual, Old: l, New: l})
	}
	ops = append(ops, pairChanges(lcsLines(a[pre:len(a)-suf], b[pre:len(b)-suf]))...)
	for _, l := range a[len(a)-suf:] {
		ops = append(ops, LineOp{Kind: OpEqual, Old: l, New: l})
	}
	return ops
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// lcsLines returns equal/delete/insert line ops for a and b.
func lcsLines(a, b []string) []LineOp {
	var ops []LineOp
	if (len(a)+1)*(len(b)+1) > maxCells {
		for _, l := range a {
			ops = append(ops, LineOp{Kind: OpDelete, Old: l})
		}
		for _, l := range b {
			ops = append(ops, LineOp{Kind: OpInsert, New: l})
		}
		return ops
	}
	t := lcsTable(len(a), len(b), func(i, j int) bool { return a[i] == b[j] })
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, LineOp{Kind: OpEqual, Old: a[i], New: b[j]})
			i++
			j++
		case j < len(b) && (i == len(a) || t[i][j+1] >= t[i+1][j]):
			ops = append(ops, LineOp{Kind: OpInsert, New: b[j]})
			j++
		default:
			ops = append(ops, LineOp{Kind: OpDelete, Old: a[i]})
			i++
		}
	}
	return ops
}

// lcsTable returns t where t[i][j] is the LCS length of a[i:] and b[j:].
func lcsTable(n, m int, eq func(i, j int) bool) [][]int32 {
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if eq(i, j) {
				t[i][j] = t[i+1][j+1] + 1
			} else if t[i+1][j] >= t[i][j+1] {
				t[i][j] = t[i+1][j]
			} else {
				t[i][j] = t[i][j+1]
			}
		}
	}
	return t
}

// pairChanges turns each block of deletions followed by insertions into
// OpChange lines (pairwise, in order) when the lines are similar enough.
func pairChanges(ops []LineOp) []LineOp {
	var out []LineOp
	for i := 0; i < len(ops); {
		if ops[i].Kind == OpEqual {
			out = append(out, ops[i])
			i++
			continue
		}
		var dels, ins []string
		for ; i < len(ops) && ops[i].Kind != OpEqual; i++ {
			if ops[i].Kind == OpDelete {
				dels = append(dels, ops[i].Old)
			} else {
				ins = append(ins, ops[i].New)
			}
		}
		k := 0
		for ; k < len(dels) && k < len(ins); k++ {
			segs, similar := DiffChars(dels[k], ins[k])
			if !similar {
				break
			}
			out = append(out, LineOp{Kind: OpChange, Old: dels[k], New: ins[k], Segments: segs})
		}
		for _, d := range dels[k:] {
			out = append(out, LineOp{Kind: OpDelete, Old: d})
		}
		for _, n := range ins[k:] {
			out = append(out, LineOp{Kind: OpInsert, New: n})
		}
	}
	return out
}

// DiffChars returns the character-level difference of two lines and
// whether they share enough characters (at least a third of the longer
// line) to be shown as an in-place rewrite.
func DiffChars(oldLine, newLine string) ([]Segment, bool) {
	a, b := []rune(oldLine), []rune(newLine)
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	var segs []Segment
	add := func(k OpKind, r rune) {
		if n := len(segs); n > 0 && segs[n-1].Kind == k {
			segs[n-1].Text += string(r)
			return
		}
		segs = append(segs, Segment{Kind: k, Text: string(r)})
	}
	for _, r := range a[:pre] {
		add(OpEqual, r)
	}
	common := pre + suf
	if (len(ma)+1)*(len(mb)+1) > maxCells {
		for _, r := range ma {
			add(OpDelete, r)
		}
		for _, r := range mb {
			add(OpInsert, r)
		}
	} else {
		t := lcsTable(len(ma), len(mb), func(i, j int) bool { return ma[i] == mb[j] })
		common += int(t[0][0])
		i, j := 0, 0
		for i < len(ma) || j < len(mb) {
			switch {
			case i < len(ma) && j < len(mb) && ma[i] == mb[j]:
				add(OpEqual, ma[i])
				i++
				j++
			case i < len(ma) && (j == len(mb) || t[i+1][j] >= t[i][j+1]):
				add(OpDelete, ma[i])
				i++
			default:
				add(OpInsert, mb[j])
				j++
			}
		}
	}
	for _, r := range a[len(a)-suf:] {
		add(OpEqual, r)
	}
	longer := len(a)
	if len(b) > longer {
		longer = len(b)
	}
	return segs, longer == 0 || common*3 >= longer
}

// InlineDiff renders segments as "[-旧-]{+新+}" (git diff --word-diff=plain).
func InlineDiff(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		switch s.Kind {
		case OpDelete:
			b.WriteString("[-" + s.Text + "-]")
		case OpInsert:
			b.WriteString("{+" + s.Text + "+}")
		default:
			b.WriteString(s.Text)
		}
	}
	return b.String()
}

// HasChanges reports whether ops contain any difference.
func HasChanges(ops []LineOp) bool {
	for _, o := range ops {
		if o.Kind != OpEqual {
			return true
		}
	}
	return false
}

// Hunks groups ops into hunks with up to context unchanged lines around
// each change.
func Hunks(ops []LineOp, context int) []Hunk {
	if context < 0 {
		context = 0
	}
	var hunks []Hunk
	oldLine, newLine := make([]int, len(ops)), make([]int, len(ops))
	o, n := 1, 1
	for i, op := range ops {
		oldLine[i], newLine[i] = o, n
		if op.Kind != OpInsert {
			o++
		}
		if op.Kind != OpDelete {
			n++
		}
	}
	for i := 0; i < len(ops); {
		if ops[i].Kind == OpEqual {
			i++
			continue
		}
		start := i - context
		if start < 0 {
			start = 0
		}
		end := i
		for end < len(ops) {
			if ops[end].Kind != OpEqual {
				end++
				continue
			}
			// Run of equal lines: stop when it exceeds 2*context.
			j := end
			for j < len(ops) && ops[j].Kind == OpEqual {
				j++
			}
			if j == len(ops) || j-end > 2*context {
				end += min(context, j-end)
				break
			}
			end = j
		}
		h := Hunk{OldStart: oldLine[start], NewStart: newLine[start], Ops: ops[start:end]}
		for _, op := range h.Ops {
			if op.Kind != OpInsert {
				h.OldLines++
			}
			if op.Kind != OpDelete {
				h.NewLines++
			}
		}
		hunks = append(hunks, h)
		i = end
	}
	return hunks
}
