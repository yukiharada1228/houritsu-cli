//go:build live

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestLive runs the acceptance table of DESIGN.md 7.2 against a real data
// repository: go test -tags live ./cmd/houritsu/ with HOURITSU_REPO set.
// HOURITSU_INDEX is honoured; otherwise the index is built in a temporary
// directory so that the run does not write next to the repository.
// Checks that need history are skipped on a shallow clone.
func TestLive(t *testing.T) {
	repo := os.Getenv("HOURITSU_REPO")
	if repo == "" {
		t.Skip("HOURITSU_REPO not set")
	}
	index := os.Getenv("HOURITSU_INDEX")
	if index == "" {
		index = filepath.Join(t.TempDir(), "index.sqlite")
	}
	env := append(os.Environ(), "HOURITSU_REPO="+repo, "HOURITSU_INDEX="+index)
	shallowOut, _ := exec.Command("git", "-C", repo, "rev-parse", "--is-shallow-repository").Output()
	shallow := strings.TrimSpace(string(shallowOut)) == "true"

	run := func(t *testing.T, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("houritsu %s: exit %d\n%s", strings.Join(args, " "), ee.ExitCode(), out)
		} else if err != nil {
			t.Fatal(err)
		}
		if reSHA.Match(out) {
			t.Errorf("output contains a commit id:\n%s", out)
		}
		return string(out)
	}
	body := func(out string) string {
		_, b, _ := strings.Cut(out, "\n---\n")
		return b
	}
	tests := []struct {
		name         string
		args         []string
		needsHistory bool
		check        func(t *testing.T, out string)
	}{
		{"search", []string{"search", "個人情報保護法"}, false, func(t *testing.T, out string) {
			if !strings.HasPrefix(out, "415AC0000000057 ") {
				t.Errorf("first result is not 415AC0000000057:\n%s", out)
			}
		}},
		{"article 16", []string{"article", "個人情報保護法", "16"}, false, func(t *testing.T, out string) {
			b := body(out)
			if !strings.HasPrefix(strings.TrimLeft(b, "# "), "第十六条（定義）") || strings.Contains(b, "第十七条") {
				t.Errorf("article 16:\n%s", out)
			}
		}},
		{"article 16の2", []string{"article", "415AC0000000114", "16の2"}, false, func(t *testing.T, out string) {
			if !strings.Contains(body(out), "第十六条の二（助成業務の実施に関する基本指針）") {
				t.Errorf("article 16の2:\n%s", out)
			}
		}},
		{"article 刑法 199", []string{"article", "刑法", "199"}, false, func(t *testing.T, out string) {
			if !strings.HasPrefix(out, "[刑法（明治四十年法律第四十五号）") || !strings.Contains(out, "人を殺した者") {
				t.Errorf("刑法 199:\n%s", out)
			}
		}},
		{"article 附則7 --suppl 令和3年", []string{"article", "個人情報保護法", "附則7", "--suppl", "令和3年"}, false, func(t *testing.T, out string) {
			if !strings.Contains(out, "令和三年") || !strings.Contains(body(out), "第七条") {
				t.Errorf("附則7:\n%s", out)
			}
		}},
		{"toc --depth 2", []string{"toc", "個人情報保護法", "--depth", "2"}, false, func(t *testing.T, out string) {
			reArticle := regexp.MustCompile(`(?m)^\s*第[一二三四五六七八九十百千]+条`)
			if reArticle.MatchString(body(out)) || !strings.Contains(body(out), "第一章") {
				t.Errorf("toc lists articles or lacks chapters:\n%s", out)
			}
		}},
		{"history --article 16", []string{"history", "個人情報保護法", "--article", "16"}, false, func(t *testing.T, out string) {
			reEntry := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}  \S+第\S+号`)
			n := 0
			for _, l := range strings.Split(body(out), "\n") {
				if l == "" || strings.HasPrefix(l, " ") || strings.HasPrefix(l, "note:") {
					continue
				}
				n++
				if !reEntry.MatchString(l) {
					t.Errorf("entry without date and law number: %q", l)
				}
			}
			if n == 0 {
				t.Errorf("no entries:\n%s", out)
			}
		}},
		{"diff --article 16 --from 2020-01-01", []string{"diff", "個人情報保護法", "--article", "16", "--from", "2020-01-01"}, true, func(t *testing.T, out string) {
			if !regexp.MustCompile(`\[-.+?-\]|\{\+.+?\+\}`).MatchString(out) {
				t.Errorf("no character-level diff:\n%s", out)
			}
		}},
		{"grep", []string{"grep", "匿名加工情報", "--type", "act", "--limit", "5"}, false, func(t *testing.T, out string) {
			m := regexp.MustCompile(`(\d+) 件表示 / 全 (\d+) 件`).FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("grep header:\n%s", out)
			}
			if shown, _ := strconv.Atoi(m[1]); shown > 5 {
				t.Errorf("grep header:\n%s", out)
			}
			units := 0
			for _, l := range strings.Split(body(out), "\n") {
				if regexp.MustCompile(`^\d{3}[A-Z0-9]{12}  `).MatchString(l) {
					units++
				}
			}
			if units == 0 || units > 5 {
				t.Errorf("%d units:\n%s", units, out)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.needsHistory && shallow {
				t.Skip("the data repository is a shallow clone; this check needs history before the boundary")
			}
			tt.check(t, run(t, tt.args...))
		})
	}
}
