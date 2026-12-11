# houritsu-cli

日本の法令を条単位で参照する CLI `houritsu` と、その使い方を AI エージェントに教える Agent Skill（`skills/houritsu/SKILL.md`）。
データは [Kohei-Wada/houritsu](https://github.com/Kohei-Wada/houritsu)（e-Gov の全法令を「1 コミット = 1 改正法令の施行」とした git リポジトリ）を使う。
設計は [docs/DESIGN.md](docs/DESIGN.md)。

法的助言ではありません。正本は官報です。

## インストール

```sh
go install github.com/yukiharada1228/houritsu-cli/cmd/houritsu@latest
```

または [Releases](https://github.com/yukiharada1228/houritsu-cli/releases) から各 OS 向けの単一バイナリ（darwin/linux/windows × amd64/arm64、cgo 不要）を取得する。実行には `git` が必要。

## データの取得

```sh
houritsu doctor   # git・データリポジトリ・インデックスの状態
houritsu sync     # 初回は partial clone（約 500MB）。2 回目以降は fetch して main を origin/main に合わせる
```

データリポジトリの場所は `--repo PATH` → `$HOURITSU_REPO` → `${XDG_DATA_HOME:-~/.local/share}/houritsu/repo` の順に決まる。自動で clone はしない。
法令名のインデックス（SQLite）は `<repo の親>/index.sqlite`（`$HOURITSU_INDEX` で変更可）に置き、`main` が変わると次の検索時に作り直す。

初回の clone は回線によって数分かかる（clone・fetch のタイムアウトは 2 時間）。clone は `<repo>.houritsu-clone-tmp` に行い、完了してから所定の場所へ移すので、途中で止まっても不完全なリポジトリは残らない。以前のバージョンで中断して作業ツリーが欠けたリポジトリは `houritsu doctor` が `problem: 作業ツリーが不完全` と報告し、`houritsu sync` が修復する（変更されたファイルがある場合は修復せず止まる）。

partial clone（既定）では過去の版の本文を初回参照時に上流から取得するため、初回の `history --article`・`diff`・`--at` は数秒かかることがある（必要な本文はまとめて取得する。実データで改正 50 件超の地方税法の history が初回約 3 秒、法人税法が初回約 2 秒・2 回目 0.7 秒）。2 回目以降は DESIGN.md 6 章の目標内。初回から速くしたい場合は `houritsu sync --full --repo <新しいパス>` で完全な clone を取る（容量は増える）。

履歴を使うコマンド（`history`・`diff`・`amendment`・`--at`）には完全な履歴が要る。浅いクローン（`git clone --depth`）では境界より前が見えず、出力の note と `[cutoff]` でそのことを示す。

## 使い方

```sh
houritsu search 個人情報保護法                         # 題名・略称・読み・法令番号で法令を特定
houritsu toc 個人情報保護法 --depth 2                  # 見出しツリー（本文なし）
houritsu article 個人情報保護法 16 16の2 17:1          # 条・項・号を引用ブロック付きで
houritsu article 個人情報保護法 附則7 --suppl 令和3年   # 改正附則の条
houritsu info 個人情報保護法                           # 現行版の施行日・改正法令・未施行改正の有無
houritsu article 個人情報保護法 16 --at 2020-04-01      # 過去時点（--upcoming で未施行改正を含む版）
houritsu history 個人情報保護法 --article 16 --limit 1  # その条を変えた直近の改正
houritsu diff 個人情報保護法 --article 16 --from 令和2年法律第44号   # 改正の直前 → 直後
houritsu amendment 令和2年法律第44号                   # 改正法令が変えた法令の一覧
houritsu grep 匿名加工情報 --type act --limit 5         # 全文検索（ヒットは条単位）
houritsu at 個人情報保護法 --max-chars 8000 --offset 0  # 法令全文（既定 8000 文字で切り詰め、続きは --offset。最後の手段）
```

法令番号は算用数字・全角数字・`令和1年`（= 元年）でも引ける（`令和6年法律第46号` → `令和六年法律第四十六号`）。単独の法令ファイルがない改正法令の番号なら、`amendment` を案内する note を出す。
本文を返すコマンドは先頭に引用ブロック（法令名・法令番号・条・法令ID・施行版・e-Gov の URL）を付ける。`--json` で機械可読な JSON を出す。
出力にコミット SHA は含めない（上流は毎日 force-push され SHA が変わるため）。終了コード: 0 成功、1 一般エラー、2 引数誤り、3 見つからない、4 曖昧、5 リポジトリ未取得。
各コマンドの詳細は `houritsu <command> --help`。

## Agent Skill のインストール

`npx skills add`（[skills](https://github.com/vercel-labs/skills) CLI）で、Claude Code・Codex・Cursor など対応エージェントに入れられる。

```sh
npx skills add yukiharada1228/houritsu-cli                 # 対話的に対象エージェントを選ぶ
npx skills add yukiharada1228/houritsu-cli --skill houritsu -g   # ユーザー全体（グローバル）に入れる
```

スキルは `houritsu` CLI の使い方を教えるだけで、CLI 本体は上の「インストール」で別に入れる。リポジトリが非公開のあいだは、`git clone` できる認証（`gh auth login` など）が必要。

手動で入れる場合の Claude Code:

```sh
mkdir -p ~/.claude/skills
ln -s "$(pwd)/skills/houritsu" ~/.claude/skills/houritsu   # またはディレクトリごとコピー
```

Codex など `AGENTS.md` を読むエージェントには、例えば次を追記する。

```markdown
## 日本の法令
日本の法令の条文・改正履歴・施行日を調べるときは `houritsu` CLI を使う。
手順と引用の作法は skills/houritsu/SKILL.md に従う（search → toc → article。全文は取らない。SHA は引用しない）。
```

## 未決事項の決定（DESIGN.md 9 章）

| 事項 | 決定 |
|---|---|
| `abbrev` の複数略称の区切り | 半角カンマ `,`（実データ例: `ＰＦＩ法,ＰＦＩ推進法`）。M4 時点の main（9,011 ファイル）では 700 本が複数略称を持つ（`go test -tags live ./internal/adapter/mdparser/` で確認）。 |
| 編・章・節・款・目以外の見出し | 題名（先頭の `#`）・附則・別表（附則別表を含む）・条・範囲削除見出しは個別に分類し、それ以外（前文、附則様式・附則別記、様式など）は `other` として `toc` に見出し文字列のまま出す。 |
| `history --article` での条番号の繰り下げ・移動 | 追跡しない。同じ番号の条の文言を前後の版で比較し、出力の note にその旨を出す。番号が変わった場合は `diff --article 旧 --to-article 新` で手動比較する。 |
| `grep` の検索語 | 既定は固定文字列で、半角英数字は全角の表記も同時に探す（法令本文は `ＰＦＩ`・`２` のように全角で書くため）。`--regex` は git grep の POSIX 拡張正規表現で、全角への読み替えはしない。`--limit` は条の件数。一致した法令が 300 本を超えると条単位の総件数は数えず（一致行数と法令数は出す）、一致行は 20,000 行で打ち切る。 |
| 帰属表示 | 下記「出典・ライセンス」の文言を README に記載し、出力にも付ける: `info`・`toc`・`article`・`history`・`diff`・`amendment`・`grep` の JSON の `notes`、および `history`・`diff`・`amendment`・`grep` のテキストの `note:`（`info`・`toc`・`article` のテキストは引用ブロックの `source:` に e-Gov の URL を出す）。 |

## 出典・ライセンス

houritsu-cli のソースコードは [MIT License](LICENSE)。以下の法令データには別の条件が適用される。

出力するデータの出典表示:

> 出典：e-Gov法令検索（PDL1.0）、houritsu（Kohei-Wada）を加工

- 法令本文は e-Gov法令検索（https://laws.e-gov.go.jp/）のデータで、[公共データ利用規約（PDL1.0）](https://www.digital.go.jp/resources/open_data/public_data_license_v1.0) に基づく。PDL1.0 は出典の記載と、加工した場合はその旨の記載を求める。houritsu-cli は条の切り出し・差分の生成などの加工をしたうえで表示する。
- 法令の本文は著作権の対象とならない（著作権法第 13 条）。[houritsu](https://github.com/Kohei-Wada/houritsu) の LICENSE によれば、Kohei-Wada が権利を持つ部分は CC BY 4.0 で、データの再利用時は houritsu へのクレジットが求められている（ライセンスが不要な部分についてはお願い）。houritsu-cli はデータを同梱・再配布せず、利用者の手元に clone したリポジトリを読む。
- 法案番号・法案ページへのリンク（`Bill` trailer）は houritsu が smartnews-smri の法案データベースから付けたもの。

## 開発

```sh
gofmt -l . && go vet ./... && go test -race ./...   # 単体・結合・e2e（偽データリポジトリ。ネットワーク不要）
HOURITSU_REPO=~/.local/share/houritsu/repo go test -tags live ./...   # DESIGN.md 7.2 の確認表を実データで実行
go test -run XXX -bench HistoryArticle50 ./internal/adapter/gitstore/  # 改正 50 件の history --article 相当
```

- 依存ルール（domain は標準ライブラリのみ、usecase は domain のみ、adapter 同士は直接依存しない）は `internal/archtest` が `go list -deps` で検査する。
- live テストは `$HOURITSU_INDEX` がなければ一時ディレクトリにインデックスを作る（初回は再構築に数十秒）。浅いクローンでは履歴が必要な確認（`diff --from 2020-01-01`）をスキップする。
- リリース: `v*` タグを push すると GitHub Actions で GoReleaser が動き、各 OS 向けのアーカイブとチェックサムを Releases に置く（`.goreleaser.yaml`）。

### 性能

DESIGN.md 6 章の目標に対し、`cmd/houritsu` は 1 プロセス 1 コマンドの前提で git の読み取りをまとめている（main の tree の取得と浅いクローン境界の読み込みを 1 回にし、法令ファイルは種別ディレクトリの候補を 1 回の `git cat-file --batch` で読む。history・grep の複数版・複数法令の本文も 1 回の `cat-file --batch` で読む）。git の起動回数は `article`（main）3 回、`article --at` 6 回、`search` 1 回。
