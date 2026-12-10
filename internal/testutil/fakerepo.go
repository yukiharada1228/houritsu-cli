// Package testutil builds a small fake houritsu data repository and
// in-memory fakes of the usecase ports. It never touches the network.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Law IDs present in the fake repository.
const (
	IDConstitution = "321CONSTITUTION"
	IDPenalCode    = "140AC0000000045"
	IDPrivacy      = "415AC0000000057"
	IDPrivacyOrder = "415CO0000000507"
	IDRepealed     = "411AC0000000087"
)

// Paths of the law files.
var (
	PathConstitution = lawPath("constitution", IDConstitution)
	PathPenalCode    = lawPath("act", IDPenalCode)
	PathPrivacy      = lawPath("act", IDPrivacy)
	PathPrivacyOrder = lawPath("cabinet-order", IDPrivacyOrder)
	PathRepealed     = lawPath("act", IDRepealed)
)

func lawPath(typ, id string) string { return "laws/" + typ + "/" + id[:3] + "/" + id + ".md" }

// FakeRepo is a git repository laid out like upstream houritsu.
//
// main history (oldest first):
//  1. 1970-01-02 (Enforced: 1947-05-03) 日本国憲法 and 刑法
//  2. 2017-05-30 個人情報保護法 v1, 施行令, and a law that is later repealed
//  3. 2020-12-12 個人情報保護法 v2 (adds 第十六条の二, changes 第十六条)
//  4. 2022-04-01 repeal: the law file is deleted
//
// upcoming = main + 2027-04-01 個人情報保護法 v3 (Bill and Skipped-Revision trailers).
// Both branches also exist as refs/remotes/origin/{main,upcoming}, so the
// directory works as a synced data repository and as a clone source.
type FakeRepo struct {
	Dir string
}

// Commit dates (JST) of the fake history, oldest first.
var (
	MainCommitDates  = []string{"1970-01-02", "2017-05-30", "2020-12-12", "2022-04-01"}
	UpcomingEnforced = "2027-04-01"
)

// NewFakeRepo creates the repository under t.TempDir().
func NewFakeRepo(t testing.TB) *FakeRepo {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	r := &FakeRepo{Dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(t, "", "init", "-q", "-b", "main")
	r.git(t, "", "config", "uploadpack.allowFilter", "true")

	r.write(t, PathConstitution, constitution)
	r.write(t, PathPenalCode, penalCode)
	r.commit(t, "1970-01-02", "日本国憲法 施行", "昭和二十一年憲法", "321CONSTITUTION", "1947-05-03", nil)

	r.write(t, PathPrivacy, privacy(1))
	r.write(t, PathPrivacyOrder, privacyOrder)
	r.write(t, PathRepealed, repealed)
	r.commit(t, "2017-05-30", "個人情報の保護に関する法律 施行", "平成二十七年法律第六十五号", "427AC0000000065", "2017-05-30", nil)

	r.write(t, PathPrivacy, privacy(2))
	r.commit(t, "2020-12-12", "個人情報の保護に関する法律等の一部を改正する法律 施行", "令和二年法律第四十四号", "502AC0000000044", "2020-12-12", nil)

	r.remove(t, PathRepealed)
	r.commit(t, "2022-04-01", "廃止法 施行", "令和三年法律第三十七号", "503AC0000000037", "2022-04-01", nil)

	r.git(t, "", "checkout", "-q", "-b", "upcoming")
	r.write(t, PathPrivacy, privacy(3))
	r.commit(t, UpcomingEnforced, "個人情報の保護に関する法律の一部を改正する法律 施行", "令和六年法律第五号", "506AC0000000005", UpcomingEnforced, []string{
		"Skipped-Revision: 415AC0000000057_20260401_506AC0000000004",
		"Bill: 閣法 第213回国会 第10号",
		"Bill-Submitter: 内閣",
		"Bill-Url: https://example.invalid/bill",
	})
	r.git(t, "", "checkout", "-q", "main")
	r.git(t, "", "update-ref", "refs/remotes/origin/main", "main")
	r.git(t, "", "update-ref", "refs/remotes/origin/upcoming", "upcoming")
	return r
}

// URL returns a file:// URL usable as a clone source.
func (r *FakeRepo) URL() string { return "file://" + filepath.ToSlash(r.Dir) }

// Git runs git in the repository and returns trimmed stdout.
func (r *FakeRepo) Git(t testing.TB, args ...string) string {
	t.Helper()
	return r.git(t, "", args...)
}

// AddMainCommit appends a commit to main that rewrites PathPenalCode, so
// tests can simulate an upstream update.
func (r *FakeRepo) AddMainCommit(t testing.TB, date, enforced string) {
	t.Helper()
	r.write(t, PathPenalCode, penalCode+"\n（追記 "+date+"）\n")
	r.commit(t, date, "刑法の一部を改正する法律 施行", "令和七年法律第一号", "507AC0000000001", enforced, nil)
	r.git(t, "", "update-ref", "refs/remotes/origin/main", "main")
}

// GitEnv is the isolated environment used for every git call in tests.
func GitEnv(date string) []string {
	env := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=houritsu-test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=houritsu-test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
	)
	if date != "" {
		d := date + "T00:00:00+09:00"
		env = append(env, "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	}
	return env
}

func (r *FakeRepo) git(t testing.TB, date string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.Dir, "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = GitEnv(date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *FakeRepo) write(t testing.TB, rel, content string) {
	t.Helper()
	p := filepath.Join(r.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(t, "", "add", rel)
}

func (r *FakeRepo) remove(t testing.TB, rel string) {
	t.Helper()
	r.git(t, "", "rm", "-q", rel)
}

func (r *FakeRepo) commit(t testing.TB, date, subject, lawNum, amendID, enforced string, extra []string) {
	t.Helper()
	msg := subject + "\n\n改正法令: " + lawNum + "\n公布日: " + date + "\n施行日: " + enforced +
		"\n\n変更された法令:\n- (テスト)\n\nAmendment-Law-Id: " + amendID + "\nEnforced: " + enforced + "\n"
	for _, e := range extra {
		msg += e + "\n"
	}
	r.git(t, date, "commit", "-q", "-m", msg)
}
