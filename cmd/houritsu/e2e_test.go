package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/testutil"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "houritsu-e2e")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "houritsu")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

var reSHA = regexp.MustCompile(`[0-9a-f]{40}`)

func TestE2E(t *testing.T) {
	repo := testutil.NewFakeRepo(t)
	index := filepath.Join(t.TempDir(), "index.sqlite")
	env := append(testutil.GitEnv(""), "HOURITSU_REPO="+repo.Dir, "HOURITSU_INDEX="+index)

	tests := []struct {
		args []string
		code int
		want []string
		not  []string
	}{
		{[]string{"search", "個人情報保護法"}, 0, []string{"415AC0000000057  法律  個人情報の保護に関する法律（個人情報保護法）"}, nil},
		{[]string{"search", "個人情報", "--json"}, 0, []string{`"ok": true`, "415CO0000000507"}, nil},
		{[]string{"article", "個人情報保護法", "16"}, 0, []string{"[個人情報の保護に関する法律（平成十五年法律第五十七号） 第十六条]", "law_id: 415AC0000000057", "#### 第十六条（定義）"}, []string{"第十六条の二", "第十七条"}},
		{[]string{"article", "個人情報保護法", "16の2", "--json"}, 0, []string{`"command": "article"`, `"ref": "main"`, "基本指針"}, nil},
		{[]string{"article", "個人情報保護法", "19"}, 3, []string{"ARTICLE_NOT_FOUND", "第十八条から第二十条まで"}, nil},
		{[]string{"article", "個人情報保護法", "附則1", "--suppl", "令和2年法律第44号"}, 0, []string{"政令で定める日から施行する"}, nil},
		{[]string{"article", "個人情報保護法", "16", "--max-chars", "10", "--json"}, 0, []string{`"truncated": true`}, nil},
		{[]string{"article", "刑法", "199"}, 0, []string{"刑法（明治四十年法律第四十五号）", "人を殺した者"}, nil},
		{[]string{"article", "個人情報", "1"}, 4, []string{"AMBIGUOUS_LAW", "415CO0000000507"}, []string{"この法律は"}},
		{[]string{"article", "個人情報保護法"}, 2, []string{"INVALID_ARGUMENT", "toc"}, nil},
		{[]string{"toc", "個人情報保護法", "--depth", "2"}, 0, []string{"第一章　総則", "附　則（令和二年"}, []string{"第十六条"}},
		{[]string{"info", "個人情報保護法"}, 0, []string{"施行版: ", "未施行の改正: あり", "415CO0000000507"}, nil},
		{[]string{"info", "存在しない法律名"}, 3, []string{"LAW_NOT_FOUND"}, nil},
		{[]string{"doctor"}, 0, []string{"index:          fresh"}, nil},
		// M3: time axis.
		{[]string{"article", "個人情報保護法", "16", "--at", "2018-01-01"}, 0, []string{"施行版: 2017-05-30", "時点: at:2018-01-01", "生存する個人に関する情報をいう。"}, []string{"個人識別符号"}},
		{[]string{"article", "個人情報保護法", "16の2", "--at", "2018-01-01"}, 3, []string{"ARTICLE_NOT_FOUND"}, nil},
		{[]string{"article", "個人情報保護法", "16", "--upcoming"}, 0, []string{"政令で定める符号", "施行版: 2027-04-01", "時点: upcoming"}, nil},
		{[]string{"article", "個人情報保護法", "16", "--at", "2000-01-01"}, 3, []string{"NOT_IN_FORCE_AT"}, nil},
		{[]string{"article", "日本国憲法", "1", "--at", "1950-01-01"}, 0, []string{"施行版: 1947-05-03", "天皇は"}, nil},
		{[]string{"article", "日本国憲法", "1", "--at", "1940-01-01"}, 3, []string{"NOT_IN_FORCE_AT"}, nil},
		{[]string{"toc", "個人情報保護法", "--at", "2018-01-01"}, 0, []string{"第十六条（定義）"}, []string{"第十六条の二"}},
		{[]string{"history", "個人情報保護法"}, 0, []string{"2020-12-12  令和二年法律第四十四号", "2017-05-30  平成二十七年法律第六十五号", "収録範囲"}, []string{"2027-04-01"}},
		{[]string{"history", "個人情報保護法", "--upcoming", "--limit", "1"}, 0, []string{"2027-04-01  令和六年法律第五号", "[未施行]", "bill: 閣法", "skipped_revision"}, []string{"2020-12-12"}},
		{[]string{"history", "個人情報保護法", "--article", "17"}, 0, []string{"[第十七条: 収録開始]"}, []string{"2020-12-12"}},
		{[]string{"history", "個人情報保護法", "--article", "16", "--upcoming", "--json"}, 0, []string{`"article_change": "changed"`, `"enforced": "2027-04-01"`, `"article_change": "first"`}, nil},
		{[]string{"history", "411AC0000000087", "--json"}, 0, []string{`"removed": true`}, nil},
		{[]string{"diff", "個人情報保護法", "--article", "16", "--from", "2018-01-01"}, 0, []string{"旧: at:2018-01-01", "新: main", "情報{+であって、次の各号のいずれかに該当するもの+}をいう。"}, nil},
		{[]string{"diff", "個人情報保護法", "--article", "16", "--from", "令和2年法律第44号"}, 0, []string{"令和二年法律第四十四号 の直前", "令和二年法律第四十四号 の直後"}, nil},
		{[]string{"diff", "個人情報保護法", "--article", "16", "--from", "main", "--to", "upcoming"}, 0, []string{"{+政令で定める+}符号をいう。"}, nil},
		{[]string{"diff", "個人情報保護法", "--article", "16の2", "--from", "2018-01-01"}, 3, []string{"ARTICLE_NOT_FOUND"}, nil},
		{[]string{"amendment", "令和2年法律第44号"}, 0, []string{"施行 2020-12-12", "415AC0000000057  個人情報の保護に関する法律"}, nil},
		{[]string{"amendment", "427AC0000000065"}, 0, []string{"415CO0000000507", "411AC0000000087"}, nil},
		{[]string{"amendment", "令和6年法律第5号"}, 3, []string{"LAW_NOT_FOUND", "--upcoming"}, nil},
		{[]string{"amendment", "令和6年法律第5号", "--upcoming"}, 0, []string{"[未施行]"}, nil},
		{[]string{"grep", "符号"}, 0, []string{"415AC0000000057  個人情報の保護に関する法律（平成十五年法律第五十七号）  第十六条（定義）", "1 件表示 / 全 1 件"}, nil},
		{[]string{"grep", "施行期日", "--law", "個人情報保護法", "--limit", "1"}, 0, []string{"附　則 第一条（施行期日）", "全 2 件中 1 件を表示"}, nil},
		{[]string{"grep", "本文", "--type", "cabinet-order", "--json"}, 0, []string{`"command": "grep"`, "415CO0000000507", `"total": 1`}, []string{"415AC0000000057"}},
		{[]string{"grep", "政令で定める符号", "--upcoming"}, 0, []string{"時点: upcoming", "第十六条（定義）"}, nil},
		{[]string{"grep", "個人識別符号", "--at", "2018-01-01"}, 0, []string{"全 0 件"}, nil},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cmd := exec.Command(bin, tt.args...)
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			code := 0
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != tt.code {
				t.Fatalf("exit %d; want %d\n%s", code, tt.code, out)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(string(out), w) {
					t.Errorf("output contains %q:\n%s", w, out)
				}
			}
			if reSHA.Match(out) {
				t.Errorf("output contains a commit id:\n%s", out)
			}
		})
	}

	missing := exec.Command(bin, "search", "x")
	missing.Env = append(testutil.GitEnv(""), "HOURITSU_REPO="+filepath.Join(t.TempDir(), "none"), "HOURITSU_INDEX="+index)
	out, err := missing.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 5 || !strings.Contains(string(out), "REPO_NOT_FOUND") {
		t.Fatalf("missing repo: %v\n%s", err, out)
	}
}
