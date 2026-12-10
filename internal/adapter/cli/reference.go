package cli

import (
	"io"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"golang.org/x/text/unicode/norm"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// normalize applies NFKC and removes whitespace (the same canonical form
// as the index keys) right after reading user input (DESIGN.md 1.1).
func normalize(s string) string {
	s = norm.NFKC.String(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func parseTypes(s string) ([]domain.LawType, error) {
	if s == "" {
		return nil, nil
	}
	byName := map[string]domain.LawType{}
	for _, t := range []domain.LawType{domain.LawTypeConstitution, domain.LawTypeAct, domain.LawTypeCabinetOrder,
		domain.LawTypeImperialOrder, domain.LawTypeMinisterialOrdinance, domain.LawTypeRule} {
		byName[strings.ToLower(string(t))] = t
		byName[t.Dir()] = t
		byName[t.Label()] = t
	}
	var out []domain.LawType
	for _, p := range strings.Split(normalize(s), ",") {
		if p == "" {
			continue
		}
		t, ok := byName[strings.ToLower(p)]
		if !ok {
			return nil, &domain.InvalidArgumentError{Msg: "unknown --type " + p + " (act, cabinet-order, constitution, imperial-order, ministerial-ordinance, rule)"}
		}
		out = append(out, t)
	}
	return out, nil
}

func referenceCommands(d Deps, opts *Options, stdout io.Writer, fail func(string, error)) []*cobra.Command {
	var (
		types, category string
		repealed        bool
		limit           int
	)
	search := &cobra.Command{
		Use:   "search <QUERY>",
		Short: "題名・略称・読み仮名・法令番号で法令を検索する（完全一致 > 前方一致 > 部分一致 > trigram）",
		Example: "  houritsu search 個人情報保護法\n  houritsu search 個人情報 --type act,cabinet-order --limit 20\n" +
			"  houritsu search 平成15年法律第57号",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ts, err := parseTypes(types)
			if err != nil {
				fail("search", err)
				return nil
			}
			r, err := d.Search(*opts).Run(cmd.Context(), usecase.SearchInput{
				Query: normalize(args[0]), Types: ts, Category: normalize(category), IncludeRepealed: repealed, Limit: limit,
			})
			if err != nil {
				fail("search", err)
				return nil
			}
			return d.Presenter(*opts).Search(stdout, r)
		},
	}
	search.Flags().StringVar(&types, "type", "", "law types, comma separated: act, cabinet-order, constitution, imperial-order, ministerial-ordinance, rule")
	search.Flags().StringVar(&category, "category", "", "e-Gov category (e.g. 憲法, 刑事)")
	search.Flags().BoolVar(&repealed, "include-repealed", false, "include repealed or expired laws")
	search.Flags().IntVar(&limit, "limit", usecase.DefaultSearchLimit, "maximum number of results")

	info := &cobra.Command{
		Use:     "info <LAW>",
		Short:   "法令の概要（法令番号・現行版の施行日と改正法令・未施行改正の有無・関連法令の推定）を表示する",
		Example: "  houritsu info 個人情報保護法\n  houritsu info 415AC0000000057",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := d.Info(*opts).Run(cmd.Context(), normalize(args[0]))
			if err != nil {
				fail("info", err)
				return nil
			}
			return d.Presenter(*opts).Info(stdout, r)
		},
	}

	var depth int
	tocPoint := &pointFlags{}
	toc := &cobra.Command{
		Use:   "toc <LAW>",
		Short: "見出しツリー（編・章・節・款・目・条・附則・別表）を本文なしで表示する",
		Long: "見出しツリーを本文なしで表示する。--depth N は見出しの '#' の数が N 以下のものだけを残す\n" +
			"（題名が 1、編または章が 2、節が 3 …）。条は所属する見出しの一段下に出るため、節の中の条は\n" +
			"--depth 4 以上で出る。--depth 2 でも附則・別表の見出しは表示される。0（既定）はすべて表示。",
		Example: "  houritsu toc 個人情報保護法 --depth 2\n  houritsu toc 刑法\n  houritsu toc 個人情報保護法 --at 2020-01-01 --depth 2",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			at, err := tocPoint.point()
			if err != nil {
				fail("toc", err)
				return nil
			}
			r, err := d.TOC(*opts).Run(cmd.Context(), usecase.TOCInput{Law: normalize(args[0]), At: at, Depth: depth})
			if err != nil {
				fail("toc", err)
				return nil
			}
			return d.Presenter(*opts).TOC(stdout, r)
		},
	}
	toc.Flags().IntVar(&depth, "depth", 0, "show headings with at most N '#' (0 = all)")
	tocPoint.register(toc)

	var (
		suppl    string
		maxChars int
	)
	artPoint := &pointFlags{}
	article := &cobra.Command{
		Use:   "article <LAW> <ARTICLE>...",
		Short: "指定した条（複数可）の本文を引用見出し付きで表示する",
		Long: "指定した条の本文を表示する。<ARTICLE> の例: 16, 第十六条, 16の2, 16-2（=16の2）, 16:2（第2項）,\n" +
			"16:2:3（第2項第3号）, 16..20（範囲）, 附則3, 別表1。附則は原始附則が既定で、改正附則は --suppl で選ぶ。",
		Example: "  houritsu article 個人情報保護法 16\n  houritsu article 個人情報保護法 16:2 17\n" +
			"  houritsu article 個人情報保護法 16 --at 2020-01-01\n  houritsu article 個人情報保護法 16 --upcoming\n" +
			"  houritsu article 個人情報保護法 附則7 --suppl 令和6年",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			arts := make([]string, 0, len(args)-1)
			for _, a := range args[1:] {
				arts = append(arts, normalize(a))
			}
			at, err := artPoint.point()
			if err != nil {
				fail("article", err)
				return nil
			}
			r, err := d.Article(*opts).Run(cmd.Context(), usecase.ArticleInput{
				Law: normalize(args[0]), Articles: arts, Suppl: normalize(suppl), At: at, MaxChars: maxChars,
			})
			if err != nil {
				fail("article", err)
				return nil
			}
			return d.Presenter(*opts).Article(stdout, r)
		},
	}
	article.Flags().StringVar(&suppl, "suppl", "", "select an amending 附則 by part of its heading (e.g. 令和2年法律第44号)")
	article.Flags().IntVar(&maxChars, "max-chars", usecase.DefaultMaxChars, "maximum characters of body text (0 = unlimited)")
	artPoint.register(article)

	return []*cobra.Command{search, info, toc, article}
}
