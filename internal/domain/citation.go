package domain

import (
	"regexp"
	"strconv"
	"strings"
)

var eraBase = map[string]int{"明治": 1868, "大正": 1912, "昭和": 1926, "平成": 1989, "令和": 2019}

var (
	reKanjiRun  = regexp.MustCompile(`[〇一二三四五六七八九十百千]+`)
	reDigitRun  = regexp.MustCompile(`[0-9]+`)
	reEraYear   = regexp.MustCompile(`(明治|大正|昭和|平成|令和)([0-9]+|元)年`)
	reMonthDay  = regexp.MustCompile(`[0-9]+月[0-9]+日`)
	reLawNumArb = regexp.MustCompile(`^(明治|大正|昭和|平成|令和)([0-9]+|元)年.*第[0-9]+号$`)
)

// canonDate rewrites numerals and era years so that 和暦/西暦 and
// 漢数字/算用数字 spellings compare equal: "令和二年六月一二日法律第四四号"
// and "2020年6月12日法律第44号" both become "2020年6月12日法律第44号".
func canonDate(s string) string {
	s = compact(s)
	s = reKanjiRun.ReplaceAllStringFunc(s, func(k string) string {
		if strings.ContainsAny(k, "十百千") {
			if n, err := KanjiToInt(k); err == nil {
				return strconv.Itoa(n)
			}
			return k
		}
		var b strings.Builder
		for _, r := range k {
			b.WriteByte(byte('0' + kanjiDigits[r]))
		}
		return b.String()
	})
	s = reDigitRun.ReplaceAllStringFunc(s, func(d string) string {
		n, err := strconv.Atoi(d)
		if err != nil {
			return d
		}
		return strconv.Itoa(n)
	})
	return reEraYear.ReplaceAllStringFunc(s, func(m string) string {
		p := reEraYear.FindStringSubmatch(m)
		y := 1
		if p[2] != "元" {
			y, _ = strconv.Atoi(p[2])
		}
		return strconv.Itoa(eraBase[p[1]]+y-1) + "年"
	})
}

// MatchSuppl reports whether the 附則 heading matches the --suppl query by
// partial match after normalizing era, numerals and spaces (DESIGN.md 3.2).
// Month and day are ignored unless the query names them, so "令和2年法律第44号"
// matches "附　則（令和二年六月一二日法律第四四号　抄）".
func MatchSuppl(heading, query string) bool {
	q := canonDate(query)
	if q == "" {
		return false
	}
	h := canonDate(heading)
	if strings.Contains(q, "月") {
		return strings.Contains(h, q)
	}
	return strings.Contains(reMonthDay.ReplaceAllString(h, ""), q)
}

// CanonicalLawNum converts a law number written with Arabic numerals
// ("平成15年法律第57号") to the upstream kanji spelling
// ("平成十五年法律第五十七号"). Other strings are returned unchanged.
func CanonicalLawNum(s string) string {
	if !reLawNumArb.MatchString(s) {
		return s
	}
	return reDigitRun.ReplaceAllStringFunc(s, func(d string) string {
		n, err := strconv.Atoi(d)
		if err != nil {
			return d
		}
		k, err := IntToKanji(n)
		if err != nil {
			return d
		}
		return k
	})
}
