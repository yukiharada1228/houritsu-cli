package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func body(art16 string, with162 bool) string {
	b := "# 個人情報の保護に関する法律\n\n#### 第十六条（定義）\n\n" + art16 + "\n"
	if with162 {
		b += "\n#### 第十六条の二（基本指針）\n\n指針。\n"
	}
	return b + "\n#### 第十七条\n\n十七条本文。\n"
}

func amend(ref, date, num, id string, upcoming bool) domain.Amendment {
	return domain.Amendment{Ref: domain.NewVersionRef(ref), Enforced: domain.ParseEnforced(date),
		Law: domain.AmendmentRef{LawID: domain.LawID(id), LawNum: num, Enforced: date}, Upcoming: upcoming, LinesChanged: 2}
}

// timeEnv: v1 (2017) -> v2 (2020, changes 16, adds 16の2) -> v3 (2022, only 17 unchanged... 16の2 text same)
// -> upcoming v4 (2027, changes 16 again).
func timeEnv() (*env, *testutil.FakeHistoryReader) {
	e := newEnv()
	e.repo.ByRef = map[string]domain.LawDocument{
		"c1": {Meta: privacy, Body: body("旧定義。", false)},
		"c2": {Meta: privacy, Body: body("新定義。", true)},
		"c3": {Meta: privacy, Body: body("新定義。", true) + "\n#### 第十八条\n\n追加。\n"},
		"c4": {Meta: privacy, Body: body("新しい定義。", true)},
	}
	for _, p := range []string{"at:2018-01-01", "at:2021-01-01"} {
		e.repo.Docs[privacy.ID][p] = map[string]domain.LawDocument{
			"at:2018-01-01": e.repo.ByRef["c1"], "at:2021-01-01": e.repo.ByRef["c2"]}[p]
	}
	e.repo.Docs[privacy.ID]["upcoming"] = e.repo.ByRef["c4"]
	e.repo.Docs[privacy.ID]["main"] = e.repo.ByRef["c3"]
	h := &testutil.FakeHistoryReader{
		ByLaw: map[domain.LawID][]domain.Amendment{privacy.ID: {
			amend("c4", "2027-04-01", "令和六年法律第五号", "506AC0000000005", true),
			amend("c3", "2022-04-01", "令和三年法律第三十七号", "503AC0000000037", false),
			amend("c2", "2020-12-12", "令和二年法律第四十四号", "502AC0000000044", false),
			amend("c1", "2017-05-30", "平成二十七年法律第六十五号", "427AC0000000065", false),
		}},
		ByAmendment: map[domain.LawID][]domain.Amendment{},
		LawNums:     map[string]domain.LawID{"令和二年法律第四十四号": "502AC0000000044", "令和六年法律第五号": "506AC0000000005"},
	}
	a := amend("c2", "2020-12-12", "令和二年法律第四十四号", "502AC0000000044", false)
	a.ChangedLawIDs = []domain.LawID{privacy.ID, "999AC0000000001"}
	h.ByAmendment["502AC0000000044"] = []domain.Amendment{a}
	u := amend("c4", "2027-04-01", "令和六年法律第五号", "506AC0000000005", true)
	u.ChangedLawIDs = []domain.LawID{privacy.ID}
	h.ByAmendment["506AC0000000005"] = []domain.Amendment{u}
	return e, h
}

func dates(es []usecase.HistoryEntry) string {
	var s []string
	for _, e := range es {
		s = append(s, e.Enforced.Date+"/"+string(e.Change))
	}
	return strings.Join(s, ",")
}

func TestGetHistory(t *testing.T) {
	tests := []struct {
		name  string
		in    usecase.HistoryInput
		want  string
		trunc bool
		code  domain.ErrorCode
	}{
		{"whole law", usecase.HistoryInput{Law: "個人情報保護法"}, "2022-04-01/,2020-12-12/,2017-05-30/", false, ""},
		{"with upcoming", usecase.HistoryInput{Law: "個人情報保護法", Upcoming: true, Limit: 2}, "2027-04-01/,2022-04-01/", true, ""},
		{"article 16", usecase.HistoryInput{Law: "個人情報保護法", Article: "16"}, "2020-12-12/changed,2017-05-30/first", false, ""},
		{"article 16 upcoming", usecase.HistoryInput{Law: "個人情報保護法", Article: "16", Upcoming: true}, "2027-04-01/changed,2020-12-12/changed,2017-05-30/first", false, ""},
		{"article 16の2 added", usecase.HistoryInput{Law: "個人情報保護法", Article: "16の2"}, "2020-12-12/added", false, ""},
		{"article 18 added later", usecase.HistoryInput{Law: "個人情報保護法", Article: "18"}, "2022-04-01/added", false, ""},
		{"article 17 unchanged", usecase.HistoryInput{Law: "個人情報保護法", Article: "17"}, "2017-05-30/first", false, ""},
		{"article limit 1", usecase.HistoryInput{Law: "個人情報保護法", Article: "16", Limit: 1}, "2020-12-12/changed", true, ""},
		{"article since", usecase.HistoryInput{Law: "個人情報保護法", Article: "16", Since: "2018-01-01"}, "2020-12-12/changed", false, ""},
		{"bad date", usecase.HistoryInput{Law: "個人情報保護法", Since: "2018/01/01"}, "", false, domain.CodeInvalidArgument},
		{"bad article", usecase.HistoryInput{Law: "個人情報保護法", Article: "x"}, "", false, domain.CodeInvalidArgument},
		{"ambiguous", usecase.HistoryInput{Law: "個人情報"}, "", false, domain.CodeAmbiguousLaw},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, h := timeEnv()
			g := &usecase.GetHistory{Resolver: e.res, Laws: e.repo, History: h}
			r, err := g.Run(context.Background(), tt.in)
			if tt.code != "" {
				if domain.CodeOf(err) != tt.code {
					t.Fatalf("err = %v, want %s", err, tt.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := dates(r.Entries); got != tt.want {
				t.Errorf("entries = %s, want %s", got, tt.want)
			}
			if r.Truncated != tt.trunc {
				t.Errorf("truncated = %v", r.Truncated)
			}
			if !strings.Contains(strings.Join(r.Notes, "\n"), domain.CoverageHistoryNote) {
				t.Error("coverage note missing")
			}
		})
	}
}

func TestDiffVersions(t *testing.T) {
	tests := []struct {
		name     string
		in       usecase.DiffInput
		from, to string
		inline   string
		changed  bool
		code     domain.ErrorCode
	}{
		{"date to main", usecase.DiffInput{Law: "個人情報保護法", Article: "16", From: "2018-01-01"}, "at:2018-01-01", "main", "[-旧-]{+新+}定義。", true, ""},
		{"amendment before/after", usecase.DiffInput{Law: "個人情報保護法", Article: "16", From: "令和2年法律第44号"},
			"令和二年法律第四十四号 の直前", "令和二年法律第四十四号 の直後", "[-旧-]{+新+}定義。", true, ""},
		{"amendment id", usecase.DiffInput{Law: "個人情報保護法", Article: "16", From: "502AC0000000044"},
			"502AC0000000044 の直前", "502AC0000000044 の直後", "", true, ""},
		{"to upcoming", usecase.DiffInput{Law: "個人情報保護法", Article: "16", From: "2021-01-01", To: "upcoming"}, "at:2021-01-01", "upcoming", "{+しい+}", true, ""},
		{"no change", usecase.DiffInput{Law: "個人情報保護法", Article: "17", From: "2018-01-01"}, "at:2018-01-01", "main", "", false, ""},
		{"whole law", usecase.DiffInput{Law: "個人情報保護法", From: "2021-01-01"}, "at:2021-01-01", "main", "", true, ""},
		{"article missing in old", usecase.DiffInput{Law: "個人情報保護法", Article: "16の2", From: "2018-01-01"}, "", "", "", false, domain.CodeArticleNotFound},
		{"renumbered", usecase.DiffInput{Law: "個人情報保護法", Article: "17", ToArticle: "18", From: "2018-01-01"}, "at:2018-01-01", "main", "", true, ""},
		{"unknown amendment", usecase.DiffInput{Law: "個人情報保護法", From: "令和9年法律第1号"}, "", "", "", false, domain.CodeInvalidArgument},
		{"before first version", usecase.DiffInput{Law: "個人情報保護法", From: "平成27年法律第65号"}, "", "", "", false, domain.CodeNotInForceAt},
		{"not in force", usecase.DiffInput{Law: "個人情報保護法", From: "2000-01-01"}, "", "", "", false, domain.CodeNotInForceAt},
		{"missing from", usecase.DiffInput{Law: "個人情報保護法"}, "", "", "", false, domain.CodeInvalidArgument},
		{"bad date", usecase.DiffInput{Law: "個人情報保護法", From: "2020-13-01"}, "", "", "", false, domain.CodeInvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, h := timeEnv()
			d := &usecase.DiffVersions{Resolver: e.res, Laws: e.repo, History: h}
			tt.in.Context = 1
			r, err := d.Run(context.Background(), tt.in)
			if tt.code != "" {
				if domain.CodeOf(err) != tt.code {
					t.Fatalf("err = %v, want %s", err, tt.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.From.Label != tt.from || r.To.Label != tt.to || r.Changed != tt.changed {
				t.Fatalf("from=%q to=%q changed=%v", r.From.Label, r.To.Label, r.Changed)
			}
			if tt.inline != "" {
				var got []string
				for _, hk := range r.Hunks {
					for _, op := range hk.Ops {
						if op.Kind == domain.OpChange {
							got = append(got, domain.InlineDiff(op.Segments))
						}
					}
				}
				if !strings.Contains(strings.Join(got, "\n"), tt.inline) {
					t.Errorf("inline = %q, want %q", got, tt.inline)
				}
			}
		})
	}
}

func TestDiffTruncate(t *testing.T) {
	e, h := timeEnv()
	d := &usecase.DiffVersions{Resolver: e.res, Laws: e.repo, History: h}
	r, err := d.Run(context.Background(), usecase.DiffInput{Law: "個人情報保護法", From: "2018-01-01", To: "upcoming", Context: 3, MaxChars: 5})
	if err != nil || !r.Truncated || len(r.Hunks) == 0 {
		t.Fatalf("truncate: %+v %v", r, err)
	}
}

func TestFindAmendment(t *testing.T) {
	ctx := context.Background()
	e, h := timeEnv()
	f := &usecase.FindAmendment{Resolver: e.res, History: h}
	r, err := f.Run(ctx, usecase.AmendmentInput{Query: "令和2年法律第44号"})
	if err != nil {
		t.Fatal(err)
	}
	if r.LawID != "502AC0000000044" || len(r.Entries) != 1 || len(r.Entries[0].Laws) != 2 {
		t.Fatalf("result = %+v", r)
	}
	if r.Entries[0].Laws[0].Meta.Title != privacy.Title || r.Entries[0].Laws[1].Meta.Title != "" {
		t.Fatalf("laws = %+v", r.Entries[0].Laws)
	}
	if r, err := f.Run(ctx, usecase.AmendmentInput{Query: "502AC0000000044"}); err != nil || len(r.Entries) != 1 {
		t.Fatalf("by id: %v", err)
	}
	_, err = f.Run(ctx, usecase.AmendmentInput{Query: "令和6年法律第5号"})
	if !errors.Is(err, domain.ErrLawNotFound) || !strings.Contains(err.Error(), "--upcoming") {
		t.Fatalf("upcoming without flag: %v", err)
	}
	if r, err := f.Run(ctx, usecase.AmendmentInput{Query: "令和6年法律第5号", Upcoming: true}); err != nil || !r.Entries[0].Upcoming {
		t.Fatalf("upcoming: %v", err)
	}
	if _, err := f.Run(ctx, usecase.AmendmentInput{Query: "令和9年法律第1号"}); !errors.Is(err, domain.ErrLawNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := f.Run(ctx, usecase.AmendmentInput{}); domain.CodeOf(err) != domain.CodeInvalidArgument {
		t.Fatalf("empty: %v", err)
	}
}

func TestHistoryCutoff(t *testing.T) {
	e, h := timeEnv()
	as := h.ByLaw[privacy.ID]
	as[len(as)-1].Cutoff = true
	h.ByAmendment["427AC0000000065"] = []domain.Amendment{as[len(as)-1]}
	h.ByAmendment["427AC0000000065"][0].ChangedLawIDs = []domain.LawID{privacy.ID, penal.ID}
	r, err := (&usecase.GetHistory{Resolver: e.res, Laws: e.repo, History: h}).Run(context.Background(), usecase.HistoryInput{Law: "個人情報保護法"})
	if err != nil || !strings.Contains(strings.Join(r.Notes, "\n"), domain.CutoffNote) {
		t.Fatalf("history notes = %v, %v", r.Notes, err)
	}
	a, err := (&usecase.FindAmendment{Resolver: e.res, History: h}).Run(context.Background(), usecase.AmendmentInput{Query: "427AC0000000065"})
	if err != nil || len(a.Entries[0].Laws) != 0 || !strings.Contains(strings.Join(a.Notes, "\n"), domain.CutoffNote) {
		t.Fatalf("amendment = %+v, %v", a, err)
	}
}

// TestRenumberedHeadingNote: the amendment c2→c3 here moves 第十六条（目的外利用）
// to 第十八条 and puts a new 第十六条（定義） in its place (#32).
func TestRenumberedHeadingNote(t *testing.T) {
	e, _ := timeEnv()
	e.repo.ByRef = map[string]domain.LawDocument{
		"o": {Meta: privacy, Body: "#### 第十六条（利用目的による制限）\n\n旧。\n"},
		"n": {Meta: privacy, Body: "#### 第十六条（定義）\n\n新。\n\n#### 第十八条（利用目的による制限）\n\n旧。\n"},
	}
	e.repo.Docs[privacy.ID]["at:2018-01-01"] = e.repo.ByRef["o"]
	e.repo.Docs[privacy.ID]["main"] = e.repo.ByRef["n"]
	h := &testutil.FakeHistoryReader{ByLaw: map[domain.LawID][]domain.Amendment{privacy.ID: {
		amend("n", "2022-04-01", "令和三年法律第三十七号", "503AC0000000037", false),
		amend("o", "2017-05-30", "平成二十七年法律第六十五号", "427AC0000000065", false),
	}}}
	ctx := context.Background()

	d := &usecase.DiffVersions{Resolver: e.res, Laws: e.repo, History: h}
	r, err := d.Run(ctx, usecase.DiffInput{Law: "個人情報保護法", Article: "16", From: "2018-01-01", Context: 1})
	if err != nil {
		t.Fatal(err)
	}
	notes := strings.Join(r.Notes, "\n")
	if !r.HeadingChanged || !strings.Contains(notes, "条番号の移動の可能性") || !strings.Contains(notes, "新しい版では第十八条") {
		t.Fatalf("diff notes = %q", notes)
	}
	// With --to-article the user already paired the articles: no note.
	r, err = d.Run(ctx, usecase.DiffInput{Law: "個人情報保護法", Article: "16", ToArticle: "18", From: "2018-01-01", Context: 1})
	if err != nil || r.HeadingChanged {
		t.Fatalf("to-article: %+v %v", r, err)
	}

	g := &usecase.GetHistory{Resolver: e.res, Laws: e.repo, History: h}
	hr, err := g.Run(ctx, usecase.HistoryInput{Law: "個人情報保護法", Article: "16"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hr.Entries) != 2 || !strings.Contains(hr.Entries[0].Note, "新しい版では第十八条") || hr.Entries[1].Note != "" {
		t.Fatalf("history entries = %+v", hr.Entries)
	}
}
