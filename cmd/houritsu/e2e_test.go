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

func TestBinaryDoctorAndSync(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "houritsu")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	up := testutil.NewFakeRepo(t)
	sha := regexp.MustCompile(`[0-9a-f]{40}`)
	run := func(args ...string) (string, int) {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(testutil.GitEnv(""), "HOURITSU_REPO=")
		out, err := cmd.CombinedOutput()
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if sha.Match(out) {
			t.Fatalf("output contains a sha:\n%s", out)
		}
		return string(out), code
	}

	out, code := run("doctor", "--repo", up.Dir)
	if code != 0 || !strings.Contains(out, "main 施行日:  2022-04-01") || !strings.Contains(out, "laws:         4") {
		t.Fatalf("doctor exit %d:\n%s", code, out)
	}
	missing := filepath.Join(t.TempDir(), "none")
	out, code = run("doctor", "--repo", missing, "--json")
	if code != 5 || !strings.Contains(out, `"found": false`) {
		t.Fatalf("doctor (missing) exit %d:\n%s", code, out)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("doctor must not create the repository")
	}
	if out, code = run("bogus"); code != 2 {
		t.Fatalf("bogus exit %d:\n%s", code, out)
	}
}
