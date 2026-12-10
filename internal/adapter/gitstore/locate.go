// Package gitstore implements the data-repository ports on top of the git
// command line. Every git call goes through os/exec with an argument slice
// (no shell) and a context timeout.
package gitstore

import (
	"path/filepath"
)

// EnvRepo is the environment variable that overrides the repository path.
const EnvRepo = "HOURITSU_REPO"

// Source tells where a repository path came from.
type Source string

const (
	SourceFlag    Source = "--repo"
	SourceEnv     Source = EnvRepo
	SourceDefault Source = "default"
)

// Locate resolves the data repository path (DESIGN.md 2.1):
// --repo flag, then $HOURITSU_REPO, then ${XDG_DATA_HOME:-~/.local/share}/houritsu/repo.
// It does not check that the path exists.
func Locate(flag string, getenv func(string) string, home string) (string, Source) {
	if flag != "" {
		return filepath.Clean(flag), SourceFlag
	}
	if v := getenv(EnvRepo); v != "" {
		return filepath.Clean(v), SourceEnv
	}
	base := getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "houritsu", "repo"), SourceDefault
}
