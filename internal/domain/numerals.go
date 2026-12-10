package domain

import (
	"errors"
	"strings"
)

// ErrInvalidNumeral is returned when a string is not a valid kanji numeral.
var ErrInvalidNumeral = errors.New("invalid kanji numeral")

// MaxKanjiNumber is the largest value handled by the place-value notation
// (十・百・千). Article numbers in Japanese statutes stay far below this.
const MaxKanjiNumber = 9999

var kanjiDigits = map[rune]int{
	'〇': 0, '一': 1, '二': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
}

var kanjiUnits = map[rune]int{'十': 10, '百': 100, '千': 1000}

const digitRunes = "〇一二三四五六七八九"

// KanjiToInt converts a kanji numeral to an integer.
//
// Two notations are accepted:
//   - place-value: 十, 十六, 二百三十四, 千 (units 十・百・千)
//   - positional with 〇: 二〇, 一〇一 (each rune is one decimal digit)
//
// The input must already be normalized (no surrounding spaces).
func KanjiToInt(s string) (int, error) {
	if s == "" {
		return 0, ErrInvalidNumeral
	}
	hasUnit := false
	for _, r := range s {
		if _, ok := kanjiUnits[r]; ok {
			hasUnit = true
			continue
		}
		if _, ok := kanjiDigits[r]; !ok {
			return 0, ErrInvalidNumeral
		}
	}
	if !hasUnit {
		return positional(s)
	}
	return placeValue(s)
}

func positional(s string) (int, error) {
	rs := []rune(s)
	if len(rs) > 4 {
		return 0, ErrInvalidNumeral
	}
	n := 0
	for _, r := range rs {
		n = n*10 + kanjiDigits[r]
	}
	return n, nil
}

func placeValue(s string) (int, error) {
	total := 0
	lastUnit := 10000 // units must strictly decrease
	pending := -1     // digit waiting for a unit; -1 = none
	for _, r := range s {
		if d, ok := kanjiDigits[r]; ok {
			if pending != -1 || d == 0 {
				// two digits in a row, or 〇 mixed into place-value notation
				return 0, ErrInvalidNumeral
			}
			pending = d
			continue
		}
		u := kanjiUnits[r]
		if u >= lastUnit {
			return 0, ErrInvalidNumeral
		}
		if pending == -1 {
			pending = 1
		} else if pending == 1 {
			// "一十" / "一百" is not used in statutes; "一千" is tolerated.
			if u != 1000 {
				return 0, ErrInvalidNumeral
			}
		}
		total += pending * u
		lastUnit = u
		pending = -1
	}
	if pending != -1 {
		total += pending
	}
	return total, nil
}

// IntToKanji converts 0..MaxKanjiNumber to place-value kanji (e.g. 234 → 二百三十四).
// Zero is rendered as 〇.
func IntToKanji(n int) (string, error) {
	if n < 0 || n > MaxKanjiNumber {
		return "", ErrInvalidNumeral
	}
	if n == 0 {
		return "〇", nil
	}
	var b strings.Builder
	digits := []rune(digitRunes)
	for _, p := range []struct {
		v int
		u string
	}{{1000, "千"}, {100, "百"}, {10, "十"}} {
		d := n / p.v
		n %= p.v
		if d == 0 {
			continue
		}
		if d > 1 {
			b.WriteRune(digits[d])
		}
		b.WriteString(p.u)
	}
	if n > 0 {
		b.WriteRune(digits[n])
	}
	return b.String(), nil
}

// IntToKanjiPositional renders n with one kanji per decimal digit (e.g. 101 → 一〇一).
func IntToKanjiPositional(n int) (string, error) {
	if n < 0 || n > MaxKanjiNumber {
		return "", ErrInvalidNumeral
	}
	digits := []rune(digitRunes)
	var out []rune
	for _, c := range itoa(n) {
		out = append(out, digits[c-'0'])
	}
	return string(out), nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
