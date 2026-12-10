package gitstore

import (
	"context"
	"strings"
)

// prefetchChunk bounds the number of object ids passed to one git fetch.
const prefetchChunk = 500

// prefetchLogBlobs downloads, in a few batched fetches, the blobs that
// `git log --numstat` over args would otherwise fetch lazily one commit at a
// time in a partial clone (#38: 50+ amendments took over 30s). It is a
// best-effort optimisation: on any error the caller's log still works,
// only slower.
func (s *Store) prefetchLogBlobs(ctx context.Context, logArgs ...string) {
	if p, _ := s.git(ctx, "config", "--get", "remote.origin.promisor"); p != "true" {
		return
	}
	args := append([]string{"log", "--raw", "--no-renames", "--no-abbrev", "--format="}, logArgs...)
	out, err := s.git(ctx, args...)
	if err != nil || out == "" {
		return
	}
	seen := map[string]bool{}
	var oids []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, ":") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		for _, o := range f[2:4] {
			if strings.Trim(o, "0") != "" && !seen[o] {
				seen[o] = true
				oids = append(oids, o)
			}
		}
	}
	if len(oids) == 0 {
		return
	}
	// Keep only the objects that are missing locally.
	miss, err := s.git(ctx, append([]string{"rev-list", "--objects", "--missing=print", "--no-walk"}, oids...)...)
	if err != nil {
		return
	}
	var missing []string
	for _, line := range strings.Split(miss, "\n") {
		if strings.HasPrefix(line, "?") {
			missing = append(missing, line[1:])
		}
	}
	for i := 0; i < len(missing); i += prefetchChunk {
		j := min(i+prefetchChunk, len(missing))
		fetch := append([]string{"-c", "fetch.negotiationAlgorithm=noop", "fetch", "-q", "--no-tags",
			"--no-write-fetch-head", "--recurse-submodules=no", "origin"}, missing[i:j]...)
		if _, err := s.run(ctx, s.syncTimeout(), s.Path, fetch...); err != nil {
			return
		}
	}
}
