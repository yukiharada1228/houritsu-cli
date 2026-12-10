// Package mdparser converts upstream Markdown + YAML frontmatter files into
// domain values. NFKC normalization of lookup keys happens here so that the
// domain only ever sees normalized strings.
package mdparser

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// ErrNoFrontmatter is returned when the file does not start with a --- block.
var ErrNoFrontmatter = errors.New("missing YAML frontmatter")

// AbbrevSeparator separates multiple abbreviations in the upstream abbrev
// field (observed in the data: "ＰＦＩ法,ＰＦＩ推進法").
const AbbrevSeparator = ","

type frontmatter struct {
	LawID              string     `yaml:"law_id"`
	LawNum             string     `yaml:"law_num"`
	Title              string     `yaml:"title"`
	TitleKana          string     `yaml:"title_kana"`
	Abbrev             *string    `yaml:"abbrev"`
	LawType            string     `yaml:"law_type"`
	Category           string     `yaml:"category"`
	RevisionID         string     `yaml:"revision_id"`
	Amendment          *amendment `yaml:"amendment"`
	Source             string     `yaml:"source"`
	Extract            bool       `yaml:"extract"`
	Repealed           *repealed  `yaml:"repealed"`
	EnforcementComment string     `yaml:"enforcement_comment"`
}

type amendment struct {
	LawID       string `yaml:"law_id"`
	LawNum      string `yaml:"law_num"`
	Title       string `yaml:"title"`
	Promulgated string `yaml:"promulgated"`
	Enforced    string `yaml:"enforced"`
}

type repealed struct {
	Date   string `yaml:"date"`
	Status string `yaml:"status"`
}

// Parse parses one law file. path is the repository-relative path and is
// stored in the metadata as is.
func Parse(path string, data []byte) (domain.LawDocument, error) {
	fm, body, err := split(data)
	if err != nil {
		return domain.LawDocument{}, fmt.Errorf("%s: %w", path, err)
	}
	meta, err := ParseMeta(path, fm)
	if err != nil {
		return domain.LawDocument{}, err
	}
	return domain.LawDocument{Meta: meta, Body: body}, nil
}

// ParseFrontmatterOnly parses just the metadata of a file (used by index
// rebuilds that must not pay for the body).
func ParseFrontmatterOnly(path string, data []byte) (domain.LawMeta, error) {
	fm, _, err := split(data)
	if err != nil {
		return domain.LawMeta{}, fmt.Errorf("%s: %w", path, err)
	}
	return ParseMeta(path, fm)
}

// ParseMeta parses the YAML frontmatter text (without --- delimiters).
func ParseMeta(path string, fmText []byte) (domain.LawMeta, error) {
	var fm frontmatter
	if err := yaml.Unmarshal(fmText, &fm); err != nil {
		return domain.LawMeta{}, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	id, err := domain.ParseLawID(fm.LawID)
	if err != nil {
		return domain.LawMeta{}, fmt.Errorf("%s: %w", path, err)
	}
	m := domain.LawMeta{
		ID:          id,
		LawNum:      fm.LawNum,
		Title:       fm.Title,
		TitleKana:   fm.TitleKana,
		Types:       domain.ParseLawTypes(fm.LawType),
		Category:    fm.Category,
		RevisionID:  fm.RevisionID,
		Source:      fm.Source,
		Extract:     fm.Extract,
		Enforcement: fm.EnforcementComment,
		Path:        path,
	}
	if fm.Abbrev != nil {
		for _, a := range strings.Split(*fm.Abbrev, AbbrevSeparator) {
			if a = strings.TrimSpace(a); a != "" {
				m.Abbrevs = append(m.Abbrevs, a)
			}
		}
	}
	if a := fm.Amendment; a != nil {
		m.Amendment = domain.AmendmentRef{
			LawID: domain.LawID(a.LawID), LawNum: a.LawNum, Title: a.Title,
			Promulgated: a.Promulgated, Enforced: a.Enforced,
		}
	}
	if r := fm.Repealed; r != nil {
		m.Repealed = &domain.Repealed{Date: r.Date, Status: r.Status}
	}
	m.Aliases = aliases(m)
	return m, nil
}

// Normalize applies NFKC and removes all whitespace. It is the canonical
// form of lookup keys and must also be applied to user input.
func Normalize(s string) string {
	s = norm.NFKC.String(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func aliases(m domain.LawMeta) []domain.Alias {
	var out []domain.Alias
	seen := map[domain.Alias]bool{}
	add := func(s string, k domain.AliasKind) {
		a := domain.Alias{Text: Normalize(s), Kind: k}
		if a.Text != "" && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	add(m.Title, domain.AliasTitle)
	for _, a := range m.Abbrevs {
		add(a, domain.AliasAbbrev)
	}
	add(m.TitleKana, domain.AliasKana)
	add(m.LawNum, domain.AliasLawNum)
	return out
}

func split(data []byte) (fm []byte, body string, err error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return nil, "", ErrNoFrontmatter
	}
	rest := data[len("---\n"):]
	end := bytes.Index(rest, []byte("\n---\n"))
	if end < 0 {
		if bytes.HasSuffix(rest, []byte("\n---")) {
			return rest[:len(rest)-len("\n---")], "", nil
		}
		return nil, "", ErrNoFrontmatter
	}
	fm = rest[:end+1]
	body = strings.TrimLeft(string(rest[end+len("\n---\n"):]), "\n")
	return fm, body, nil
}
