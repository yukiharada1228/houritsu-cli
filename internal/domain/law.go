package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// LawID is an e-Gov law identifier such as 415AC0000000057.
type LawID string

var reLawID = regexp.MustCompile(`^[0-9]{3}[A-Z][0-9A-Z]{11}$`)

// ParseLawID validates s as an e-Gov law ID.
func ParseLawID(s string) (LawID, error) {
	if !reLawID.MatchString(s) {
		return "", fmt.Errorf("invalid law id %q", s)
	}
	return LawID(s), nil
}

// LooksLikeLawID reports whether s has the e-Gov law ID shape.
func LooksLikeLawID(s string) bool { return reLawID.MatchString(s) }

func (id LawID) String() string { return string(id) }

// LawType is the upstream law_type value.
type LawType string

const (
	LawTypeConstitution         LawType = "Constitution"
	LawTypeAct                  LawType = "Act"
	LawTypeCabinetOrder         LawType = "CabinetOrder"
	LawTypeImperialOrder        LawType = "ImperialOrder"
	LawTypeMinisterialOrdinance LawType = "MinisterialOrdinance"
	LawTypeRule                 LawType = "Rule"
)

// Rank orders law types for search tie-breaking:
// 憲法 > 法律 > 政令(勅令) > 府省令 > 規則 > unknown.
func (t LawType) Rank() int {
	switch t {
	case LawTypeConstitution:
		return 0
	case LawTypeAct:
		return 1
	case LawTypeCabinetOrder, LawTypeImperialOrder:
		return 2
	case LawTypeMinisterialOrdinance:
		return 3
	case LawTypeRule:
		return 4
	default:
		return 5
	}
}

// Label is the Japanese short label of the type.
func (t LawType) Label() string {
	switch t {
	case LawTypeConstitution:
		return "憲法"
	case LawTypeAct:
		return "法律"
	case LawTypeCabinetOrder:
		return "政令"
	case LawTypeImperialOrder:
		return "勅令"
	case LawTypeMinisterialOrdinance:
		return "府省令"
	case LawTypeRule:
		return "規則"
	default:
		return string(t)
	}
}

// Dir is the upstream directory name under laws/ for the type.
func (t LawType) Dir() string {
	switch t {
	case LawTypeConstitution:
		return "constitution"
	case LawTypeAct:
		return "act"
	case LawTypeCabinetOrder:
		return "cabinet-order"
	case LawTypeImperialOrder:
		return "imperial-order"
	case LawTypeMinisterialOrdinance:
		return "ministerial-ordinance"
	case LawTypeRule:
		return "rule"
	default:
		return ""
	}
}

// ParseLawTypes splits the upstream law_type value. A few laws carry a
// combined value such as "Act,CabinetOrder"; the first entry is primary.
func ParseLawTypes(s string) []LawType {
	var out []LawType
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, LawType(p))
		}
	}
	return out
}

// Repealed records that a law was repealed or expired.
type Repealed struct {
	Date   string // YYYY-MM-DD
	Status string // e.g. Repeal, Expire
}

// AliasKind classifies an alias used for law lookup.
type AliasKind string

const (
	AliasTitle  AliasKind = "title"
	AliasAbbrev AliasKind = "abbrev"
	AliasKana   AliasKind = "kana"
	AliasLawNum AliasKind = "law_num"
)

// Alias is a lookup key for a law. Text is normalized (NFKC, no whitespace)
// by the adapter that produced it.
type Alias struct {
	Text string
	Kind AliasKind
}

// AmendmentRef names the amending law that produced a revision.
type AmendmentRef struct {
	LawID       LawID
	LawNum      string
	Title       string
	Promulgated string // YYYY-MM-DD, may be empty
	Enforced    string // YYYY-MM-DD, may be empty
}

// LawMeta is the frontmatter summary of one law file.
//
// Display strings (Title, LawNum, ...) keep the upstream spelling;
// Aliases carry the normalized lookup keys.
type LawMeta struct {
	ID          LawID
	LawNum      string
	Title       string
	TitleKana   string
	Abbrevs     []string
	Types       []LawType
	Category    string
	RevisionID  string
	Amendment   AmendmentRef
	Source      string
	Extract     bool
	Repealed    *Repealed
	Enforcement string // enforcement_comment, if any
	Path        string // repository-relative path, e.g. laws/act/415/415AC0000000057.md
	Aliases     []Alias
}

// Type returns the primary law type.
func (m LawMeta) Type() LawType {
	if len(m.Types) == 0 {
		return ""
	}
	return m.Types[0]
}

// LawDocument is one law file: metadata plus the Markdown body (without
// frontmatter). Body is kept byte-for-byte as upstream so that structural
// markers (全角空白, 全角数字 for paragraphs) survive.
type LawDocument struct {
	Meta LawMeta
	Body string
}
