package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func grepCommand(d Deps, opts *Options, stdout io.Writer, fail func(string, error)) *cobra.Command {
	var (
		law, types string
		regex      bool
		limit      int
	)
	point := &pointFlags{}
	cmd := &cobra.Command{
		Use:   "grep <PATTERN>",
		Short: "全文検索。ヒットを条単位にまとめ、一致文と前後 1 文を表示する",
		Long: "法令の全文を検索し、ヒットを条単位（附則の条は附則見出し付き）にまとめて表示する。\n" +
			"既定は固定文字列の検索で、半角英数字は全角でも探す（例: PFI で ＰＦＩ も一致）。--regex で正規表現（POSIX 拡張）。--limit は条の件数で、超えた分は総件数と\n" +
			"絞り込み方法を note に出す。--at で過去の時点、--upcoming で未施行の改正を含む版を検索する。",
		Example: "  houritsu grep 匿名加工情報 --type act --limit 5\n  houritsu grep 仮名加工情報 --law 個人情報保護法\n" +
			"  houritsu grep '個人(識別)?符号' --regex --type act\n  houritsu grep 匿名加工情報 --law 個人情報保護法 --at 2016-01-01",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ts, err := parseTypes(types)
			if err != nil {
				fail("grep", err)
				return nil
			}
			at, err := point.point()
			if err != nil {
				fail("grep", err)
				return nil
			}
			// The pattern is not NFKC-normalized: statute text keeps full-width
			// letters and digits, and the usecase also searches that form.
			pattern := strings.TrimSpace(args[0])
			r, err := d.Grep(*opts).Run(cmd.Context(), usecase.GrepInput{
				Pattern: pattern, Regex: regex, Law: normalize(law), Types: ts, At: at, Limit: limit,
			})
			if err != nil {
				fail("grep", err)
				return nil
			}
			return d.Presenter(*opts).Grep(stdout, r)
		},
	}
	cmd.Flags().StringVar(&law, "law", "", "search only this law (<LAW>: name, abbreviation, law number or ID)")
	cmd.Flags().StringVar(&types, "type", "", "law types, comma separated: act, cabinet-order, constitution, imperial-order, ministerial-ordinance, rule")
	cmd.Flags().BoolVar(&regex, "regex", false, "treat PATTERN as a regular expression (POSIX extended)")
	cmd.Flags().IntVar(&limit, "limit", usecase.DefaultGrepLimit, "maximum number of articles")
	point.register(cmd)
	return cmd
}
