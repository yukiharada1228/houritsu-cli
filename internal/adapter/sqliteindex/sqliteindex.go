// Package sqliteindex implements usecase.LawIndex with SQLite (modernc.org/sqlite,
// no cgo). It indexes titles, abbreviations, readings and law numbers
// (DESIGN.md 2.4) and ranks lookups exact > prefix > substring > trigram.
package sqliteindex

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	_ "modernc.org/sqlite" // database/sql driver "sqlite"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// EnvIndex overrides the index location.
const EnvIndex = "HOURITSU_INDEX"

// Locate returns the index path: $HOURITSU_INDEX, else <repo parent>/index.sqlite.
func Locate(repoPath string, getenv func(string) string) string {
	if v := getenv(EnvIndex); v != "" {
		return filepath.Clean(v)
	}
	return filepath.Join(filepath.Dir(filepath.Clean(repoPath)), "index.sqlite")
}

// Index is the SQLite law index. The database is opened lazily.
type Index struct {
	Path string
	db   *sql.DB
}

var _ usecase.LawIndex = (*Index)(nil)

// New returns an index stored at path.
func New(path string) *Index { return &Index{Path: path} }

const schemaVersion = "1"

const schema = `
CREATE TABLE IF NOT EXISTS laws (
  law_id TEXT PRIMARY KEY, path TEXT, title TEXT, title_kana TEXT, law_num TEXT,
  law_type TEXT, category TEXT, revision_id TEXT, enforced TEXT,
  amendment_law_id TEXT, amendment_law_num TEXT, amendment_title TEXT, amendment_promulgated TEXT,
  repealed_date TEXT, repealed_status TEXT, extract INTEGER,
  abbrev TEXT, source TEXT, enforcement_comment TEXT, type_rank INTEGER
);
CREATE TABLE IF NOT EXISTS aliases (law_id TEXT, alias TEXT, kind TEXT);
CREATE INDEX IF NOT EXISTS aliases_alias ON aliases(alias);
CREATE VIRTUAL TABLE IF NOT EXISTS laws_fts USING fts5(law_id UNINDEXED, text, tokenize='trigram');
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT);
`

func (x *Index) open(create bool) (*sql.DB, error) {
	if x.db != nil {
		return x.db, nil
	}
	if !create {
		if _, err := os.Stat(x.Path); err != nil {
			return nil, nil
		}
	} else if err := os.MkdirAll(filepath.Dir(x.Path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+x.Path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	x.db = db
	return db, nil
}

// Close releases the database handle.
func (x *Index) Close() error {
	if x.db == nil {
		return nil
	}
	err := x.db.Close()
	x.db = nil
	return err
}

// Stamp implements usecase.LawIndex. A missing or outdated index returns "".
func (x *Index) Stamp(ctx context.Context) (string, error) {
	db, err := x.open(false)
	if err != nil || db == nil {
		return "", err
	}
	row := db.QueryRowContext(ctx, `SELECT (SELECT value FROM meta WHERE key='schema'), (SELECT value FROM meta WHERE key='stamp')`)
	var v, stamp sql.NullString
	if err := row.Scan(&v, &stamp); err != nil || v.String != schemaVersion {
		return "", nil //nolint:nilerr // no tables or an old schema: treat as missing
	}
	return stamp.String, nil
}

// Rebuild implements usecase.LawIndex: it replaces the whole index in one transaction.
func (x *Index) Rebuild(ctx context.Context, src []domain.LawMeta, stamp string) error {
	db, err := x.open(true)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DROP TABLE IF EXISTS laws`, `DROP TABLE IF EXISTS aliases`,
		`DROP TABLE IF EXISTS laws_fts`, `DROP TABLE IF EXISTS meta`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	insLaw, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO laws VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	insAlias, err := tx.PrepareContext(ctx, `INSERT INTO aliases VALUES (?,?,?)`)
	if err != nil {
		return err
	}
	insFTS, err := tx.PrepareContext(ctx, `INSERT INTO laws_fts VALUES (?,?)`)
	if err != nil {
		return err
	}
	for _, m := range src {
		var rd, rs any
		if m.Repealed != nil {
			rd, rs = m.Repealed.Date, m.Repealed.Status
		}
		types := make([]string, len(m.Types))
		for i, t := range m.Types {
			types[i] = string(t)
		}
		extract := 0
		if m.Extract {
			extract = 1
		}
		a := m.Amendment
		if _, err := insLaw.ExecContext(ctx, string(m.ID), m.Path, m.Title, m.TitleKana, m.LawNum,
			strings.Join(types, ","), m.Category, m.RevisionID, a.Enforced,
			string(a.LawID), a.LawNum, a.Title, a.Promulgated,
			rd, rs, extract, strings.Join(m.Abbrevs, ","), m.Source, m.Enforcement, m.Type().Rank()); err != nil {
			return fmt.Errorf("insert %s: %w", m.ID, err)
		}
		texts := make([]string, 0, len(m.Aliases))
		for _, al := range m.Aliases {
			if _, err := insAlias.ExecContext(ctx, string(m.ID), al.Text, string(al.Kind)); err != nil {
				return err
			}
			texts = append(texts, al.Text)
		}
		if _, err := insFTS.ExecContext(ctx, string(m.ID), strings.Join(texts, "\n")); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta VALUES ('schema', ?), ('stamp', ?)`, schemaVersion, stamp); err != nil {
		return err
	}
	return tx.Commit()
}

const lawCols = `l.law_id, l.path, l.title, l.title_kana, l.law_num, l.law_type, l.category, l.revision_id, l.enforced,
  l.amendment_law_id, l.amendment_law_num, l.amendment_title, l.amendment_promulgated,
  l.repealed_date, l.repealed_status, l.extract, l.abbrev, l.source, l.enforcement_comment, l.type_rank`

type hit struct {
	meta     domain.LawMeta
	rank     int
	typeRank int
	score    float64
}

// Lookup implements usecase.LawIndex.
func (x *Index) Lookup(ctx context.Context, q usecase.LookupQuery) ([]domain.LawMeta, error) {
	db, err := x.open(false)
	if err != nil {
		return nil, err
	}
	if db == nil || q.Text == "" {
		return nil, nil
	}
	filter, fargs := filters(q)
	var hits []hit
	seen := map[domain.LawID]bool{}

	rankExpr := `CASE WHEN l.law_id = ?1 OR a.alias = ?1 THEN 0 WHEN substr(a.alias, 1, length(?1)) = ?1 THEN 1 ELSE 2 END`
	where := `(l.law_id = ?1 OR a.alias = ?1)`
	if !q.ExactOnly {
		where = `(l.law_id = ?1 OR instr(a.alias, ?1) > 0)`
	}
	query := `SELECT ` + lawCols + `, MIN(` + rankExpr + `) AS r, MIN(length(a.alias)) AS alen
FROM laws l JOIN aliases a ON a.law_id = l.law_id
WHERE ` + where + filter + `
GROUP BY l.law_id`
	args := append([]any{q.Text}, fargs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("lookup: %w", err)
	}
	for rows.Next() {
		var h hit
		var alen int
		if err := scanLaw(rows, &h, &h.rank, &alen); err != nil {
			_ = rows.Close()
			return nil, err
		}
		h.score = float64(alen)
		seen[h.meta.ID] = true
		hits = append(hits, h)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	limit := q.Limit
	if !q.ExactOnly && (limit <= 0 || len(hits) < limit) && utf8.RuneCountInString(q.Text) >= 3 {
		th, err := x.trigram(ctx, db, q, filter, fargs, seen)
		if err != nil {
			return nil, err
		}
		hits = append(hits, th...)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.typeRank != b.typeRank {
			return a.typeRank < b.typeRank
		}
		if a.score != b.score {
			return a.score < b.score
		}
		return a.meta.ID < b.meta.ID
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]domain.LawMeta, len(hits))
	for i, h := range hits {
		out[i] = h.meta
	}
	return out, nil
}

// trigram finds laws sharing most trigrams of the query (rank 3).
func (x *Index) trigram(ctx context.Context, db *sql.DB, q usecase.LookupQuery, filter string, fargs []any, seen map[domain.LawID]bool) ([]hit, error) {
	grams := trigrams(q.Text)
	if len(grams) == 0 {
		return nil, nil
	}
	quoted := make([]string, len(grams))
	for i, g := range grams {
		quoted[i] = `"` + strings.ReplaceAll(g, `"`, `""`) + `"`
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT ` + lawCols + `, f.text, bm25(laws_fts) AS s
FROM laws_fts f JOIN laws l ON l.law_id = f.law_id
WHERE laws_fts MATCH ?1` + filter + `
ORDER BY s LIMIT ` + fmt.Sprint(limit*4)
	args := append([]any{strings.Join(quoted, " OR ")}, fargs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("trigram lookup: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []hit
	for rows.Next() {
		h := hit{rank: 3}
		var s float64
		var text string
		if err := scanLaw(rows, &h, &text, &s); err != nil {
			return nil, err
		}
		if seen[h.meta.ID] {
			continue
		}
		// Require at least half of the query trigrams to appear.
		n := 0
		for _, g := range grams {
			if strings.Contains(text, g) {
				n++
			}
		}
		if n*2 < len(grams) {
			continue
		}
		h.score = -float64(n)*1000 + s
		h.typeRank = 0 // relevance first for fuzzy matches
		out = append(out, h)
	}
	return out, rows.Err()
}

func trigrams(s string) []string {
	r := []rune(s)
	seen := map[string]bool{}
	var out []string
	for i := 0; i+3 <= len(r); i++ {
		g := string(r[i : i+3])
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

func filters(q usecase.LookupQuery) (string, []any) {
	var b strings.Builder
	var args []any
	n := 2
	if !q.IncludeRepealed {
		b.WriteString(` AND l.repealed_date IS NULL`)
	}
	if len(q.Types) > 0 {
		b.WriteString(` AND (`)
		for i, t := range q.Types {
			if i > 0 {
				b.WriteString(` OR `)
			}
			fmt.Fprintf(&b, `(',' || l.law_type || ',') LIKE ?%d`, n)
			args = append(args, "%,"+string(t)+",%")
			n++
		}
		b.WriteString(`)`)
	}
	if q.Category != "" {
		fmt.Fprintf(&b, ` AND l.category = ?%d`, n)
		args = append(args, q.Category)
	}
	return b.String(), args
}

func scanLaw(rows *sql.Rows, h *hit, extra ...any) error {
	var (
		id, path, title, kana, num, typ, cat, rev, enf sql.NullString
		alid, alnum, altitle, alprom, rdate, rstat     sql.NullString
		abbrev, source, ecomment                       sql.NullString
		extract, typeRank                              sql.NullInt64
	)
	dest := []any{&id, &path, &title, &kana, &num, &typ, &cat, &rev, &enf,
		&alid, &alnum, &altitle, &alprom, &rdate, &rstat, &extract, &abbrev, &source, &ecomment, &typeRank}
	if err := rows.Scan(append(dest, extra...)...); err != nil {
		return err
	}
	m := domain.LawMeta{
		ID: domain.LawID(id.String), Path: path.String, Title: title.String, TitleKana: kana.String,
		LawNum: num.String, Types: domain.ParseLawTypes(typ.String), Category: cat.String,
		RevisionID: rev.String, Source: source.String, Extract: extract.Int64 == 1,
		Enforcement: ecomment.String,
		Amendment: domain.AmendmentRef{LawID: domain.LawID(alid.String), LawNum: alnum.String,
			Title: altitle.String, Promulgated: alprom.String, Enforced: enf.String},
	}
	if abbrev.String != "" {
		m.Abbrevs = strings.Split(abbrev.String, ",")
	}
	if rdate.Valid {
		m.Repealed = &domain.Repealed{Date: rdate.String, Status: rstat.String}
	}
	h.meta = m
	h.typeRank = int(typeRank.Int64)
	return nil
}
