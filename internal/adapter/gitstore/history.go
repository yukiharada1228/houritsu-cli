package gitstore

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

var _ usecase.HistoryReader = (*Laws)(nil)

// logFormat separates records with RS and the commit id from the body with
// US; the --raw / --numstat lines follow the body.
const logFormat = "--format=%x1e%H%x1f%B%x1f"

// lawPathspecs matches the law file under every type directory, so that a
// change of law type does not cut the history (upstream does not rename
// files otherwise, so --follow and its rename detection are not needed).
func lawPathspecs(id domain.LawID) []string {
	if len(id) < 3 {
		return nil
	}
	out := make([]string, 0, len(lawTypeDirs))
	for _, t := range lawTypeDirs {
		out = append(out, "laws/"+t+"/"+string(id)[:3]+"/"+string(id)+".md")
	}
	return out
}

// historyRev returns the branch to read and the set of commits that are
// on upcoming but not on main.
func (l *Laws) historyRev(ctx context.Context, includeUpcoming bool) (string, map[string]bool, error) {
	if _, err := l.Stamp(ctx); err != nil {
		return "", nil, err
	}
	if !includeUpcoming {
		return BranchMain, nil, nil
	}
	if _, err := l.Store.git(ctx, "rev-parse", "--verify", "-q", RefUpcoming); err != nil {
		return "", nil, fmt.Errorf("origin/upcoming is not available; run `houritsu sync`")
	}
	out, err := l.Store.git(ctx, "rev-list", BranchMain+".."+RefUpcoming)
	if err != nil {
		return "", nil, err
	}
	set := map[string]bool{}
	for _, c := range strings.Fields(out) {
		set[c] = true
	}
	return RefUpcoming, set, nil
}

// Amendments implements usecase.HistoryReader (DESIGN.md 4.5).
func (l *Laws) Amendments(ctx context.Context, id domain.LawID, q usecase.HistoryQuery) ([]domain.Amendment, error) {
	rev, upcoming, err := l.historyRev(ctx, q.IncludeUpcoming)
	if err != nil {
		return nil, err
	}
	specs := lawPathspecs(id)
	if specs == nil {
		return nil, nil
	}
	l.Store.prefetchLogBlobs(ctx, append([]string{rev, "--"}, specs...)...)
	args := append([]string{"log", "--raw", "--numstat", "--no-renames", logFormat, rev, "--"}, specs...)
	out, err := l.Store.git(ctx, args...)
	if err != nil {
		return nil, err
	}
	cut := l.shallowCommits(ctx)
	var res []domain.Amendment
	for _, a := range parseLog(out, upcoming) {
		a.Cutoff = cut[commitOf(a.Ref)]
		if !inRange(a.Enforced, q.Since, q.Until) {
			continue
		}
		res = append(res, a)
		if q.Limit > 0 && len(res) == q.Limit {
			break
		}
	}
	return res, nil
}

func inRange(e domain.Enforced, since, until string) bool {
	if since == "" && until == "" {
		return true
	}
	if e.Status != domain.EnforcedDate {
		return false
	}
	return (since == "" || e.Date >= since) && (until == "" || e.Date <= until)
}

// ByAmendmentLaw implements usecase.HistoryReader (DESIGN.md 4.9).
func (l *Laws) ByAmendmentLaw(ctx context.Context, amendmentID domain.LawID, includeUpcoming bool) ([]domain.Amendment, error) {
	if !domain.LooksLikeLawID(string(amendmentID)) {
		return nil, &domain.InvalidArgumentError{Msg: fmt.Sprintf("invalid amending law ID %q", amendmentID)}
	}
	rev, upcoming, err := l.historyRev(ctx, includeUpcoming)
	if err != nil {
		return nil, err
	}
	grep := "--grep=^Amendment-Law-Id: " + string(amendmentID) + "$"
	l.Store.prefetchLogBlobs(ctx, grep, rev, "--")
	out, err := l.Store.git(ctx, "log", "--raw", "--numstat", "--no-renames", logFormat,
		"--grep=^Amendment-Law-Id: "+string(amendmentID)+"$", rev, "--")
	if err != nil {
		return nil, err
	}
	res := parseLog(out, upcoming)
	cut := l.shallowCommits(ctx)
	for i := range res {
		res[i].Cutoff = cut[commitOf(res[i].Ref)]
	}
	return res, nil
}

func commitOf(r domain.VersionRef) string {
	c, _, _ := strings.Cut(r.Internal(), ":")
	return c
}

// shallowCommits returns the boundary commits of a shallow clone (empty
// for a full or partial clone).
func (l *Laws) shallowCommits(ctx context.Context) map[string]bool {
	if !l.Memoize {
		return l.readShallow(ctx)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.shallow == nil {
		l.shallow = l.readShallow(ctx)
	}
	return l.shallow
}

func (l *Laws) readShallow(ctx context.Context) map[string]bool {
	set := map[string]bool{}
	p, err := l.Store.git(ctx, "rev-parse", "--git-path", "shallow")
	if err != nil {
		return set
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(l.Store.Path, p)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return set
	}
	for _, c := range strings.Fields(string(data)) {
		set[c] = true
	}
	return set
}

// AmendmentLawID implements usecase.HistoryReader.
func (l *Laws) AmendmentLawID(ctx context.Context, lawNum string, includeUpcoming bool) (domain.LawID, error) {
	if lawNum == "" || strings.ContainsAny(lawNum, "\\^$.*[]+?(){}|\n") {
		return "", &domain.InvalidArgumentError{Msg: fmt.Sprintf("invalid law number %q", lawNum)}
	}
	rev, _, err := l.historyRev(ctx, includeUpcoming)
	if err != nil {
		return "", err
	}
	out, err := l.Store.git(ctx, "log", "-1", "--format=%(trailers:key=Amendment-Law-Id,valueonly)",
		"--grep=^改正法令: "+lawNum+"$", rev, "--")
	if err != nil {
		return "", err
	}
	return domain.LawID(firstLine(out)), nil
}

// parseLog parses the output of git log with logFormat, --raw and --numstat.
func parseLog(out string, upcoming map[string]bool) []domain.Amendment {
	var res []domain.Amendment
	for _, rec := range strings.Split(out, "\x1e") {
		parts := strings.SplitN(rec, "\x1f", 3)
		if len(parts) < 2 {
			continue
		}
		commit := strings.TrimSpace(parts[0])
		a := parseBody(parts[1])
		a.Upcoming = upcoming[commit]
		var lawPath string
		if len(parts) == 3 {
			for _, line := range strings.Split(parts[2], "\n") {
				line = strings.TrimSpace(line)
				switch {
				case strings.HasPrefix(line, ":"): // --raw: ":old new sha sha S\tpath"
					meta, p, ok := strings.Cut(line, "\t")
					if !ok || !isLawFile(p) {
						continue
					}
					f := strings.Fields(meta)
					if len(f) > 0 && f[len(f)-1] == "D" {
						a.Removed = true
					} else {
						lawPath = p
					}
					a.ChangedLawIDs = append(a.ChangedLawIDs, domain.LawID(strings.TrimSuffix(path.Base(p), ".md")))
				case line != "": // --numstat: "added\tdeleted\tpath"
					f := strings.Split(line, "\t")
					if len(f) != 3 || !isLawFile(f[2]) {
						continue
					}
					add, _ := strconv.Atoi(f[0])
					del, _ := strconv.Atoi(f[1])
					a.LinesChanged += add + del
				}
			}
		}
		// The ref carries the blob path so that LoadMany can read every
		// version in one cat-file batch. Removals have no blob.
		ref := commit
		if lawPath != "" && len(a.ChangedLawIDs) == 1 {
			ref = commit + ":" + lawPath
		}
		a.Ref = domain.NewVersionRef(ref)
		res = append(res, a)
	}
	return res
}

func isLawFile(p string) bool { return strings.HasPrefix(p, "laws/") && strings.HasSuffix(p, ".md") }

// parseBody reads the commit message written by upstream (DESIGN.md 2.3).
func parseBody(body string) domain.Amendment {
	var a domain.Amendment
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) > 0 {
		a.Law.Title = strings.TrimSuffix(strings.TrimSpace(lines[0]), " 施行")
	}
	inChanged := false
	enforced := ""
	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if inChanged {
			if rest, ok := strings.CutPrefix(line, "- "); ok {
				a.ChangedLaws = append(a.ChangedLaws, rest)
				continue
			}
			inChanged = false
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch key {
		case "改正法令":
			a.Law.LawNum = val
		case "公布日":
			a.Law.Promulgated = val
		case "変更された法令":
			inChanged = true
		case "Amendment-Law-Id":
			a.Law.LawID = domain.LawID(val)
		case "Enforced":
			enforced = val
		case "Skipped-Revision":
			a.SkippedRevision = append(a.SkippedRevision, val)
		case "Bill":
			a.Bill = val
		case "Bill-Submitter":
			a.BillSubmitter = val
		case "Bill-Url":
			a.BillURL = val
		}
	}
	a.Enforced = domain.ParseEnforced(enforced)
	a.Law.Enforced = a.Enforced.Date
	return a
}
