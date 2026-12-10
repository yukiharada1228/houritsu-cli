// Package cli maps command-line arguments to usecase inputs. It receives
// usecases and the presenter from cmd/houritsu and holds no logic of its own.
package cli

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// Presenter renders results; implemented by adapter/presenter.
type Presenter interface {
	Doctor(w io.Writer, r usecase.DoctorReport) error
	Sync(w io.Writer, r usecase.SyncResult) error
	Search(w io.Writer, r usecase.SearchResult) error
	Info(w io.Writer, r usecase.InfoResult) error
	TOC(w io.Writer, r usecase.TOCResult) error
	Article(w io.Writer, r usecase.ArticleResult) error
	FullText(w io.Writer, r usecase.FullTextResult) error
	History(w io.Writer, r usecase.HistoryResult) error
	Diff(w io.Writer, r usecase.DiffResult, format string) error
	Amendment(w io.Writer, r usecase.AmendmentResult) error
	Grep(w io.Writer, r usecase.GrepResult) error
	Error(w io.Writer, command string, err error) int
	ExitCode(err error) int
}

// Options are the global flags.
type Options struct {
	Repo string
	JSON bool
}

// Deps builds usecases and the presenter from the parsed global options.
type Deps struct {
	Doctor    func(o Options) *usecase.Doctor
	Sync      func(o Options) *usecase.SyncRepo
	Search    func(o Options) *usecase.SearchLaws
	Info      func(o Options) *usecase.GetInfo
	TOC       func(o Options) *usecase.GetTOC
	Article   func(o Options) *usecase.GetArticle
	FullText  func(o Options) *usecase.GetFullText
	History   func(o Options) *usecase.GetHistory
	Diff      func(o Options) *usecase.DiffVersions
	Amendment func(o Options) *usecase.FindAmendment
	Grep      func(o Options) *usecase.GrepText
	Presenter func(o Options) Presenter
	// Version is shown by --version (set at build time; empty hides the flag).
	Version string
}

// Run executes the CLI and returns the exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, d Deps) int {
	var opts Options
	exit := 0
	fail := func(cmd string, err error) {
		exit = d.Presenter(opts).Error(stdout, cmd, err)
	}

	root := &cobra.Command{
		Use:           "houritsu",
		Short:         "日本の法令を条単位で参照する CLI（houritsu データリポジトリを使用）",
		Example:       "  houritsu search 個人情報保護法\n  houritsu article 個人情報保護法 16\n  houritsu history 個人情報保護法 --article 16 --limit 1\n  houritsu grep 匿名加工情報 --type act --limit 5\n  houritsu doctor",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.Version = d.Version
	root.PersistentFlags().StringVar(&opts.Repo, "repo", "", "data repository path (default: $HOURITSU_REPO or ${XDG_DATA_HOME:-~/.local/share}/houritsu/repo)")
	root.PersistentFlags().BoolVar(&opts.JSON, "json", false, "machine-readable JSON output")

	doctor := &cobra.Command{
		Use:     "doctor",
		Short:   "git・データリポジトリ・インデックスの状態を表示する",
		Example: "  houritsu doctor\n  houritsu doctor --repo ~/houritsu",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := d.Doctor(opts).Run(cmd.Context())
			if perr := d.Presenter(opts).Doctor(stdout, r); perr != nil {
				return perr
			}
			if err != nil {
				var rnf *domain.RepoNotFoundError
				if errors.As(err, &rnf) {
					// Report already explains it; only set the exit code.
					exit = d.Presenter(opts).ExitCode(err)
					return nil
				}
				fail("doctor", err)
			} else if !r.Healthy() {
				exit = 1
			}
			return nil
		},
	}

	var full bool
	sync := &cobra.Command{
		Use:     "sync",
		Short:   "データリポジトリを取得・更新する（初回は partial clone、約 500MB）",
		Example: "  houritsu sync\n  houritsu sync --full",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := d.Sync(opts).Run(cmd.Context(), usecase.SyncOptions{Full: full})
			if err != nil {
				fail("sync", err)
				return nil
			}
			return d.Presenter(opts).Sync(stdout, r)
		},
	}
	sync.Flags().BoolVar(&full, "full", false, "normal clone instead of partial clone")

	root.AddCommand(doctor, sync)
	root.AddCommand(referenceCommands(d, &opts, stdout, fail)...)
	root.AddCommand(timeCommands(d, &opts, stdout, fail)...)
	root.AddCommand(grepCommand(d, &opts, stdout, fail))
	root.AddCommand(atCommand(d, &opts, stdout, fail))
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(ctx); err != nil {
		return d.Presenter(opts).Error(stderr, "", &domain.InvalidArgumentError{Msg: err.Error()})
	}
	return exit
}
