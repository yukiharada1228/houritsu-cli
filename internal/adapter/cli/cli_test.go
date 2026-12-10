package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

type fakePresenter struct{ json bool }

func (f fakePresenter) Doctor(w io.Writer, r usecase.DoctorReport) error {
	_, err := io.WriteString(w, "doctor "+r.RepoPath+"\n")
	return err
}
func (f fakePresenter) Sync(w io.Writer, r usecase.SyncResult) error {
	_, err := io.WriteString(w, "sync "+r.RepoPath+"\n")
	return err
}
func (f fakePresenter) Search(w io.Writer, r usecase.SearchResult) error {
	for _, m := range r.Laws {
		_, _ = io.WriteString(w, "law "+string(m.ID)+"\n")
	}
	return nil
}
func (f fakePresenter) Info(w io.Writer, r usecase.InfoResult) error {
	_, err := io.WriteString(w, "info "+string(r.Law.ID)+"\n")
	return err
}
func (f fakePresenter) TOC(w io.Writer, r usecase.TOCResult) error {
	for _, e := range r.Entries {
		_, _ = io.WriteString(w, "toc "+e.Heading+"\n")
	}
	return nil
}
func (f fakePresenter) Article(w io.Writer, r usecase.ArticleResult) error {
	for _, a := range r.Articles {
		_, _ = io.WriteString(w, "article "+a.Heading+"\n")
	}
	return nil
}
func (f fakePresenter) Error(w io.Writer, _ string, err error) int {
	_, _ = io.WriteString(w, "error "+string(domain.CodeOf(err))+"\n")
	switch domain.CodeOf(err) {
	case domain.CodeInvalidArgument:
		return 2
	case domain.CodeLawNotFound, domain.CodeArticleNotFound:
		return 3
	case domain.CodeAmbiguousLaw, domain.CodeAmbiguousArticle:
		return 4
	}
	return 1
}

func (f fakePresenter) ExitCode(err error) int {
	if domain.CodeOf(err) == domain.CodeRepoNotFound {
		return 5
	}
	return 1
}

func deps(st usecase.RepoStatus, seen *Options) Deps {
	f := &testutil.FakeRepoSyncer{StatusValue: st, SyncValue: st}
	res := refResolver()
	repo := refRepo()
	return Deps{
		Search:  func(o Options) *usecase.SearchLaws { *seen = o; return &usecase.SearchLaws{Resolver: res} },
		Info:    func(o Options) *usecase.GetInfo { *seen = o; return &usecase.GetInfo{Resolver: res, Laws: repo} },
		TOC:     func(o Options) *usecase.GetTOC { *seen = o; return &usecase.GetTOC{Resolver: res, Laws: repo} },
		Article: func(o Options) *usecase.GetArticle { *seen = o; return &usecase.GetArticle{Resolver: res, Laws: repo} },
		Doctor:  func(o Options) *usecase.Doctor { *seen = o; return &usecase.Doctor{Repo: f} },
		Sync: func(o Options) *usecase.SyncRepo {
			*seen = o
			return &usecase.SyncRepo{Repo: f, Clock: &testutil.FakeClock{}}
		},
		Presenter: func(o Options) Presenter { return fakePresenter{json: o.JSON} },
	}
}

func TestRun(t *testing.T) {
	ok := usecase.RepoStatus{Path: "/r", Found: true, GitAvailable: true}
	tests := []struct {
		name string
		args []string
		st   usecase.RepoStatus
		code int
		out  string
		opts Options
	}{
		{"doctor ok", []string{"doctor", "--repo", "/r", "--json"}, ok, 0, "doctor /r", Options{Repo: "/r", JSON: true}},
		{"doctor missing repo", []string{"doctor"}, usecase.RepoStatus{Path: "/m", GitAvailable: true}, 5, "doctor /m", Options{}},
		{"doctor no git", []string{"doctor"}, usecase.RepoStatus{Path: "/m"}, 1, "doctor /m", Options{}},
		{"sync", []string{"sync", "--full"}, ok, 0, "sync /r", Options{}},
		{"unknown command", []string{"nope"}, ok, 2, "", Options{}},
		{"extra arg", []string{"doctor", "x"}, ok, 2, "", Options{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			var seen Options
			code := Run(context.Background(), tt.args, &out, &errb, deps(tt.st, &seen))
			if code != tt.code {
				t.Fatalf("code = %d; want %d (stdout %q stderr %q)", code, tt.code, out.String(), errb.String())
			}
			if !strings.Contains(out.String(), tt.out) {
				t.Fatalf("stdout = %q", out.String())
			}
			if tt.out != "" && seen != tt.opts {
				t.Fatalf("options = %+v; want %+v", seen, tt.opts)
			}
		})
	}
}

func TestHelpHasExamples(t *testing.T) {
	for _, c := range []string{"doctor", "sync", "search", "info", "toc", "article"} {
		var out bytes.Buffer
		var seen Options
		if code := Run(context.Background(), []string{c, "--help"}, &out, &out, deps(usecase.RepoStatus{}, &seen)); code != 0 {
			t.Fatalf("%s --help exit %d", c, code)
		}
		if !strings.Contains(out.String(), "Examples:") {
			t.Fatalf("%s --help lacks examples:\n%s", c, out.String())
		}
	}
}

func refMeta(id, title, num, abbrev string) domain.LawMeta {
	m := domain.LawMeta{ID: domain.LawID(id), Title: title, LawNum: num, Types: []domain.LawType{domain.LawTypeAct}}
	m.Aliases = []domain.Alias{{Text: title, Kind: domain.AliasTitle}, {Text: num, Kind: domain.AliasLawNum}}
	if abbrev != "" {
		m.Abbrevs = []string{abbrev}
		m.Aliases = append(m.Aliases, domain.Alias{Text: abbrev, Kind: domain.AliasAbbrev})
	}
	return m
}

var (
	refPrivacy = refMeta("415AC0000000057", "個人情報の保護に関する法律", "平成十五年法律第五十七号", "個人情報保護法")
	refOrder   = refMeta("415CO0000000507", "個人情報の保護に関する法律施行令", "平成十五年政令第五百七号", "")
)

func refResolver() *usecase.LawResolver {
	return &usecase.LawResolver{
		Index:   &testutil.FakeLawIndex{},
		Catalog: &testutil.FakeLawCatalog{Laws: []domain.LawMeta{refPrivacy, refOrder}, StampVal: "s"},
	}
}

func refRepo() *testutil.FakeLawRepository {
	body := "# 個人情報の保護に関する法律\n\n## 第一章　総則\n\n### 第十六条（定義）\n\n定義。\n\n### 第十七条\n\n十七。\n"
	return &testutil.FakeLawRepository{
		Docs:     map[domain.LawID]map[string]domain.LawDocument{refPrivacy.ID: {"main": {Meta: refPrivacy, Body: body}}},
		Versions: map[domain.LawID]map[string]domain.Version{refPrivacy.ID: {"main": {}}},
	}
}

func TestReferenceCommands(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		out  []string
		not  []string
	}{
		{"search", []string{"search", "個人情報"}, 0, []string{"law 415AC0000000057", "law 415CO0000000507"}, nil},
		{"search fullwidth normalized", []string{"search", "個人情報保護法　"}, 0, []string{"law 415AC0000000057"}, nil},
		{"search bad type", []string{"search", "x", "--type", "nope"}, 2, []string{"INVALID_ARGUMENT"}, nil},
		{"search type label", []string{"search", "個人情報", "--type", "法律"}, 0, nil, nil},
		{"info", []string{"info", "個人情報保護法"}, 0, []string{"info 415AC0000000057"}, nil},
		{"toc", []string{"toc", "個人情報保護法", "--depth", "2"}, 0, []string{"toc 第一章　総則"}, []string{"第十六条"}},
		{"article", []string{"article", "個人情報保護法", "１６"}, 0, []string{"article 第十六条（定義）"}, []string{"第十七条"}},
		{"article multiple", []string{"article", "個人情報保護法", "16", "17"}, 0, []string{"第十六条", "article 第十七条"}, nil},
		{"article without ARTICLE", []string{"article", "個人情報保護法"}, 2, []string{"INVALID_ARGUMENT"}, []string{"article 第"}},
		{"article ambiguous law", []string{"article", "個人情報", "16"}, 4, []string{"AMBIGUOUS_LAW"}, []string{"article 第"}},
		{"article missing", []string{"article", "個人情報保護法", "99"}, 3, []string{"ARTICLE_NOT_FOUND"}, nil},
		{"law not found", []string{"info", "存在しない法律"}, 3, []string{"LAW_NOT_FOUND"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			var seen Options
			code := Run(context.Background(), tt.args, &out, &errb, deps(usecase.RepoStatus{}, &seen))
			if code != tt.code {
				t.Fatalf("code = %d; want %d (stdout %q stderr %q)", code, tt.code, out.String(), errb.String())
			}
			for _, o := range tt.out {
				if !strings.Contains(out.String(), o) {
					t.Errorf("stdout lacks %q: %q", o, out.String())
				}
			}
			for _, o := range tt.not {
				if strings.Contains(out.String(), o) {
					t.Errorf("stdout contains %q: %q", o, out.String())
				}
			}
		})
	}
}
