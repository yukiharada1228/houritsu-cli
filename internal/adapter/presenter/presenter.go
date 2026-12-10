// Package presenter renders usecase output DTOs as text or JSON and maps
// errors to exit codes (DESIGN.md 3.4). It never sees commit ids.
package presenter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// Exit codes (DESIGN.md 3.4).
const (
	ExitOK          = 0
	ExitError       = 1
	ExitUsage       = 2
	ExitNotFound    = 3
	ExitAmbiguous   = 4
	ExitRepoMissing = 5
)

// Presenter writes command results.
type Presenter struct {
	JSON bool
}

// ExitCode maps an error to the process exit code.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	switch domain.CodeOf(err) {
	case domain.CodeInvalidArgument:
		return ExitUsage
	case domain.CodeLawNotFound, domain.CodeArticleNotFound, domain.CodeNotInForceAt:
		return ExitNotFound
	case domain.CodeAmbiguousLaw, domain.CodeAmbiguousArticle:
		return ExitAmbiguous
	case domain.CodeRepoNotFound:
		return ExitRepoMissing
	}
	return ExitError
}

// ExitCode maps err to the exit code (method form for injection).
func (Presenter) ExitCode(err error) int { return ExitCode(err) }

type envelope struct {
	OK        bool        `json:"ok"`
	Command   string      `json:"command"`
	Law       *lawJSON    `json:"law,omitempty"`
	Version   *verJSON    `json:"version,omitempty"`
	Data      any         `json:"data,omitempty"`
	Truncated bool        `json:"truncated"`
	Notes     []string    `json:"notes"`
	Error     *errPayload `json:"error,omitempty"`
}

type errPayload struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Candidates []any  `json:"candidates,omitempty"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Error renders err and returns the exit code.
func (p Presenter) Error(w io.Writer, command string, err error) int {
	code := string(domain.CodeOf(err))
	if code == "" {
		code = "ERROR"
	}
	if p.JSON {
		notes := []string{}
		var nif *domain.NotInForceAtError
		if errors.As(err, &nif) && nif.Note != "" {
			notes = append(notes, nif.Note)
		}
		_ = writeJSON(w, envelope{OK: false, Command: command, Notes: notes,
			Error: &errPayload{Code: code, Message: err.Error(), Candidates: candidates(err)}})
	} else {
		_, _ = fmt.Fprintf(w, "error [%s]: %s\n", code, err)
		var amb *domain.AmbiguousLawError
		if errors.As(err, &amb) {
			for _, c := range amb.Candidates {
				_, _ = fmt.Fprintf(w, "  %s  %s  %s\n", c.ID, c.Title, c.LawNum)
			}
			if amb.Total > len(amb.Candidates) {
				_, _ = fmt.Fprintf(w, "  …ほか %d 件（全件は houritsu search <語> --limit %d）\n", amb.Total-len(amb.Candidates), amb.Total)
			}
			_, _ = fmt.Fprintln(w, "hint: 候補の法令ID（または正式名称）を指定して再実行する")
		}
		var nif *domain.NotInForceAtError
		if errors.As(err, &nif) && nif.Note != "" {
			_, _ = fmt.Fprintf(w, "note: %s\n", nif.Note)
		}
		var aa *domain.AmbiguousArticleError
		if errors.As(err, &aa) {
			for _, c := range aa.Candidates {
				_, _ = fmt.Fprintf(w, "  %s\n", c)
			}
			_, _ = fmt.Fprintln(w, "hint: --suppl に附則見出しの一部（例: 令和2年法律第44号）を指定する")
		}
	}
	return ExitCode(err)
}

func candidates(err error) []any {
	var amb *domain.AmbiguousLawError
	if errors.As(err, &amb) {
		out := make([]any, 0, len(amb.Candidates))
		for _, c := range amb.Candidates {
			out = append(out, map[string]string{"law_id": string(c.ID), "title": c.Title, "law_num": c.LawNum})
		}
		return out
	}
	var aa *domain.AmbiguousArticleError
	if errors.As(err, &aa) {
		out := make([]any, 0, len(aa.Candidates))
		for _, c := range aa.Candidates {
			out = append(out, c)
		}
		return out
	}
	return nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.Format(time.RFC3339)
}

// Doctor renders a doctor report.
func (p Presenter) Doctor(w io.Writer, r usecase.DoctorReport) error {
	if p.JSON {
		data := map[string]any{
			"git":              map[string]any{"available": r.GitAvailable, "version": r.GitVersion},
			"repo":             map[string]any{"path": r.RepoPath, "found": r.RepoFound, "partial_clone": r.PartialClone, "shallow": r.Shallow, "last_fetched": fmtTime(r.LastFetched), "missing_files": r.MissingFiles},
			"main_enforced":    r.MainEnforced.String(),
			"upcoming_present": r.UpcomingPresent,
			"law_count":        r.LawCount,
			"index":            string(r.Index),
			"problems":         nonNil(r.Problems),
			"healthy":          r.Healthy(),
		}
		return writeJSON(w, envelope{OK: r.Healthy(), Command: "doctor", Data: data, Notes: nonNil(r.Notes)})
	}
	var b strings.Builder
	gitLine := "not found"
	if r.GitAvailable {
		gitLine = r.GitVersion
	}
	fmt.Fprintf(&b, "git:            %s\n", gitLine)
	fmt.Fprintf(&b, "repository:     %s\n", r.RepoPath)
	fmt.Fprintf(&b, "  found:        %s\n", yesNo(r.RepoFound))
	if r.RepoFound {
		fmt.Fprintf(&b, "  partial:      %s\n", yesNo(r.PartialClone))
		fmt.Fprintf(&b, "  shallow:      %s\n", yesNo(r.Shallow))
		fmt.Fprintf(&b, "  last fetched: %s\n", fmtTime(r.LastFetched))
		fmt.Fprintf(&b, "  main 施行日:  %s\n", r.MainEnforced)
		fmt.Fprintf(&b, "  upcoming:     %s\n", yesNo(r.UpcomingPresent))
		fmt.Fprintf(&b, "  laws:         %d\n", r.LawCount)
		if r.MissingFiles > 0 {
			fmt.Fprintf(&b, "  missing:      %d files\n", r.MissingFiles)
		}
	}
	fmt.Fprintf(&b, "index:          %s\n", r.Index)
	for _, pr := range r.Problems {
		fmt.Fprintf(&b, "problem: %s\n", pr)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Sync renders a sync result.
func (p Presenter) Sync(w io.Writer, r usecase.SyncResult) error {
	if p.JSON {
		return writeJSON(w, envelope{OK: true, Command: "sync", Notes: []string{}, Data: map[string]any{
			"path": r.RepoPath, "main_enforced": r.MainEnforced.String(), "law_count": r.LawCount,
			"partial_clone": r.PartialClone, "elapsed_ms": r.Elapsed.Milliseconds(),
		}})
	}
	_, err := fmt.Fprintf(w, "synced %s\nmain 施行日: %s\nlaws: %d\nelapsed: %s\n",
		r.RepoPath, r.MainEnforced, r.LawCount, r.Elapsed.Round(time.Millisecond))
	return err
}
