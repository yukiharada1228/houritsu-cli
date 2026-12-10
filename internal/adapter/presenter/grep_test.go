package presenter

import (
	"bytes"
	"testing"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

func TestGrepGolden(t *testing.T) {
	r := usecase.GrepResult{Pattern: "匿名加工情報", At: domain.Main(), Total: 12, TotalLines: 30, TotalLaws: 2,
		Articles: []usecase.GrepArticle{
			{Law: privacyMeta, Kind: domain.KindArticle, Heading: "第十六条（定義）", Lines: 4,
				Snippets: []string{"６　この法律において「匿名加工情報」とは、次の各号に掲げる個人情報の区分に応じて当該各号に定める措置を講じて特定の個人を識別することができないように個人情報を加工して得られる個人に関する情報であって、当該個人情報を復元することができないようにしたものをいう。"}},
			{Law: privacyMeta, Kind: domain.KindArticle, Heading: "第七条", Suppl: "附　則（令和二年六月一二日法律第四四号　抄）", Lines: 1,
				Snippets: []string{"匿名加工情報に関する経過措置。"}},
		},
		Notes: []string{"全 12 件中 2 件を表示（法令 2 本、一致行 30）。--limit を増やすか、--law・--type で絞り込む"}}
	render(t, "grep", func(p Presenter, b *bytes.Buffer) error { return p.Grep(b, r) })

	unknown := usecase.GrepResult{Pattern: "の", At: domain.Main(), Total: -1, TotalLaws: 9000, TotalLines: 20000, Capped: true}
	var b bytes.Buffer
	if err := (Presenter{}).Grep(&b, unknown); err != nil || !bytes.Contains(b.Bytes(), []byte("全 不明 件")) {
		t.Fatalf("unknown total: %v\n%s", err, b.String())
	}
}
