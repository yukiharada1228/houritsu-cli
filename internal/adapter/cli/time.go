package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// pointFlags are --at and --upcoming (DESIGN.md 3.3).
type pointFlags struct {
	at       string
	upcoming bool
}

func (p *pointFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&p.at, "at", "", "the version in force on YYYY-MM-DD")
	cmd.Flags().BoolVar(&p.upcoming, "upcoming", false, "the origin/upcoming version (includes promulgated amendments not yet in force)")
}

func (p *pointFlags) point() (domain.PointInTime, error) {
	at := normalize(p.at)
	switch {
	case at != "" && p.upcoming:
		return domain.PointInTime{}, &domain.InvalidArgumentError{Msg: "--at and --upcoming cannot be combined"}
	case p.upcoming:
		return domain.Upcoming(), nil
	case at != "":
		pt, err := domain.At(at)
		if err != nil {
			return domain.PointInTime{}, &domain.InvalidArgumentError{Msg: "--at: " + err.Error()}
		}
		return pt, nil
	}
	return domain.Main(), nil
}

func timeCommands(d Deps, opts *Options, stdout io.Writer, fail func(string, error)) []*cobra.Command {
	var (
		hArticle, hSuppl, since, until string
		hUpcoming                      bool
		hLimit                         int
	)
	history := &cobra.Command{
		Use:   "history <LAW>",
		Short: "改正履歴（新しい順）を表示する。--article で条を変えた改正だけに絞る",
		Long: "改正履歴を新しい順に表示する。各項目に施行日・改正法令番号・題名・法令ID・公布日・法案情報・変更行数を付ける。\n" +
			"--article を指定すると各改正の前後の版でその条を切り出して比較し、文言が変わった改正だけを残す\n" +
			"（条番号の繰り下げ・移動は追跡しない）。履歴は e-Gov の収録範囲（主に 2015 年頃以降）に限られる。",
		Example: "  houritsu history 個人情報保護法 --limit 5\n  houritsu history 個人情報保護法 --article 16 --limit 1\n" +
			"  houritsu history 415AC0000000057 --since 2020-01-01 --upcoming",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := d.History(*opts).Run(cmd.Context(), usecase.HistoryInput{
				Law: normalize(args[0]), Article: normalize(hArticle), Suppl: normalize(hSuppl),
				Since: normalize(since), Until: normalize(until), Upcoming: hUpcoming, Limit: hLimit,
			})
			if err != nil {
				fail("history", err)
				return nil
			}
			return d.Presenter(*opts).History(stdout, r)
		},
	}
	history.Flags().StringVar(&hArticle, "article", "", "keep only amendments that changed this article (e.g. 16, 16の2, 附則3)")
	history.Flags().StringVar(&hSuppl, "suppl", "", "select an amending 附則 for a 附則 article")
	history.Flags().StringVar(&since, "since", "", "enforced on or after YYYY-MM-DD")
	history.Flags().StringVar(&until, "until", "", "enforced on or before YYYY-MM-DD")
	history.Flags().BoolVar(&hUpcoming, "upcoming", false, "include promulgated amendments not yet in force")
	history.Flags().IntVar(&hLimit, "limit", usecase.DefaultHistoryLimit, "maximum number of entries (0 = unlimited)")

	var (
		dArticle, toArticle, dSuppl, from, to, format string
		dContext, dMaxChars                           int
	)
	diff := &cobra.Command{
		Use:   "diff <LAW> --from <DATE|改正法令番号> [--to <DATE|改正法令番号|upcoming>]",
		Short: "2 時点間の差分（条単位も可）。行内の文字単位の変更を [-旧-]{+新+} で示す",
		Long: "2 時点間の差分を表示する。--from / --to には YYYY-MM-DD、main、upcoming、改正法令番号（例 令和2年法律第44号）\n" +
			"または改正法令ID を指定できる。--from に改正法令を与え --to を省くと「その改正の直前 → 直後」を比較する。\n" +
			"--to の既定は main。--article で条を切り出してから比較する。条番号が変わった場合は --to-article に新番号を指定する。",
		Example: "  houritsu diff 個人情報保護法 --article 16 --from 2020-01-01\n" +
			"  houritsu diff 個人情報保護法 --article 16 --from 令和2年法律第44号\n" +
			"  houritsu diff 個人情報保護法 --from 2024-01-01 --to upcoming --format side",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "unified" && format != "side" {
				fail("diff", &domain.InvalidArgumentError{Msg: "--format must be unified or side"})
				return nil
			}
			r, err := d.Diff(*opts).Run(cmd.Context(), usecase.DiffInput{
				Law: normalize(args[0]), Article: normalize(dArticle), ToArticle: normalize(toArticle), Suppl: normalize(dSuppl),
				From: normalize(from), To: normalize(to), Context: dContext, MaxChars: dMaxChars,
			})
			if err != nil {
				fail("diff", err)
				return nil
			}
			return d.Presenter(*opts).Diff(stdout, r, format)
		},
	}
	diff.Flags().StringVar(&dArticle, "article", "", "diff only this article")
	diff.Flags().StringVar(&toArticle, "to-article", "", "the article's number in the newer version when it was renumbered")
	diff.Flags().StringVar(&dSuppl, "suppl", "", "select an amending 附則 for a 附則 article")
	diff.Flags().StringVar(&from, "from", "", "older point: YYYY-MM-DD, main, upcoming, or an amending law number/ID (required)")
	diff.Flags().StringVar(&to, "to", "", "newer point: YYYY-MM-DD, main, upcoming, or an amending law number/ID")
	diff.Flags().StringVar(&format, "format", "unified", "unified ([-旧-]{+新+} inline) or side (旧/新 lines)")
	diff.Flags().IntVar(&dContext, "context", usecase.DefaultDiffContext, "unchanged lines around each change")
	diff.Flags().IntVar(&dMaxChars, "max-chars", usecase.DefaultMaxChars, "maximum characters of diff text (0 = unlimited)")

	var aUpcoming bool
	amendment := &cobra.Command{
		Use:   "amendment <改正法令ID|改正法令番号>",
		Short: "改正法令が施行されたコミット（段階施行なら複数）と、それぞれで変更された法令を表示する",
		Example: "  houritsu amendment 令和2年法律第44号\n  houritsu amendment 502AC0000000044\n" +
			"  houritsu amendment 令和8年法律第27号 --upcoming",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := d.Amendment(*opts).Run(cmd.Context(), usecase.AmendmentInput{Query: normalize(args[0]), Upcoming: aUpcoming})
			if err != nil {
				fail("amendment", err)
				return nil
			}
			return d.Presenter(*opts).Amendment(stdout, r)
		},
	}
	amendment.Flags().BoolVar(&aUpcoming, "upcoming", false, "include revisions not yet in force (origin/upcoming)")

	return []*cobra.Command{history, diff, amendment}
}

// atCommand is `houritsu at` (DESIGN.md 4.8): the full text, truncated by default.
func atCommand(d Deps, opts *Options, stdout io.Writer, fail func(string, error)) *cobra.Command {
	var (
		pf               pointFlags
		maxChars, offset int
	)
	cmd := &cobra.Command{
		Use:   "at <LAW>",
		Short: "法令全文（frontmatter を除く）を表示する。既定で 8000 文字に切り詰める（最後の手段。通常は toc と article）",
		Long: "法令の本文全体を表示する。既定で --max-chars 8000 文字までに切り詰め、続きの位置を --offset で示す。\n" +
			"全文は長い（数十万文字の法令もある）。まず toc で構造を見て article で必要な条だけ取ること。",
		Example: "  houritsu at 個人情報保護法\n  houritsu at 個人情報保護法 --offset 8000\n  houritsu at 415AC0000000057 --at 2020-04-01 --max-chars 2000",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pt, err := pf.point()
			if err != nil {
				fail("at", err)
				return nil
			}
			r, err := d.FullText(*opts).Run(cmd.Context(), usecase.FullTextInput{Law: normalize(args[0]), At: pt, MaxChars: maxChars, Offset: offset})
			if err != nil {
				fail("at", err)
				return nil
			}
			return d.Presenter(*opts).FullText(stdout, r)
		},
	}
	pf.register(cmd)
	cmd.Flags().IntVar(&maxChars, "max-chars", usecase.DefaultMaxChars, "maximum characters of text (0 = unlimited)")
	cmd.Flags().IntVar(&offset, "offset", 0, "characters of the body to skip (continue from a truncated output)")
	return cmd
}
