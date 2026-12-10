//go:build live

package mdparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveParseAll parses every law file of a real data repository
// (HOURITSU_REPO) and checks basic invariants.
func TestLiveParseAll(t *testing.T) {
	repo := os.Getenv("HOURITSU_REPO")
	if repo == "" {
		t.Skip("HOURITSU_REPO not set")
	}
	n, multi := 0, 0
	err := filepath.WalkDir(filepath.Join(repo, "laws"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repo, p)
		doc, err := Parse(filepath.ToSlash(rel), data)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if string(doc.Meta.ID)+".md" != filepath.Base(p) || doc.Meta.Title == "" || doc.Meta.Type().Dir() == "" {
			t.Errorf("%s: bad meta %+v", rel, doc.Meta)
		}
		if len(doc.Meta.Abbrevs) > 1 {
			multi++
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("parsed %d files, %d with multiple abbrevs", n, multi)
}
