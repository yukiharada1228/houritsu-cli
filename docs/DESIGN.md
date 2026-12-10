# houritsu-cli 設計書

AIエージェント（Claude Code / Codex 等）が日本の法令を正確・省コンテキストで参照できるようにする CLI と Agent Skill の設計。
この文書は実装担当のエージェントに渡すことを前提に、仕様・データ形式・受け入れ条件を具体的に記す。

---

## 0. 背景と目的

[Kohei-Wada/houritsu](https://github.com/Kohei-Wada/houritsu) は e-Gov の全法令（約 9,000 本、約 516MB）を
「1 コミット = 1 改正法令の施行」とした git リポジトリである。データは優秀だが、エージェントが直接使うと次の問題がある。

| 問題 | 具体例 |
|---|---|
| 法令の特定が難しい | `git grep '^title: "..."'` は正式名称の完全一致前提。略称「個人情報保護法」・読み仮名・部分一致で引けない |
| 条の抽出が難しい | 見出しの深さが章/節構成で `###`〜`#####` に変わる。条番号は漢数字（第十六条の二）。附則にも同じ条番号がある |
| コンテキストを浪費する | 1 法令ファイルが数百 KB になる。`cat` すると溢れる |
| 時点指定・差分が難しい | `git rev-list --before` + `git show` の組み立てを毎回誤る。条単位の diff がない |
| 引用キーが散在する | 法令ID・施行日・改正法令が frontmatter / trailer に分散。SHA は毎日変わるため引用不可 |

**目的**: これらを吸収する CLI `houritsu` と、その使い方をエージェントに教える `SKILL.md` を作る。

**非目的**: 法的助言・解釈の生成、e-Gov API の直接呼び出し、houritsu データ自体の加工・再配布、Web UI。

---

## 1. 全体構成

クリーンアーキテクチャ（依存は常に内側へ）で構成する。法令の構造や条番号の規則は git・SQLite・CLI のどれにも依存しない「ドメイン」として切り出し、外部の仕組みは差し替え可能な adapter にする。将来の MCP サーバーは CLI と並ぶ別の adapter として足せるようにする。

```
        ┌──────────────────────────────────────────────┐
        │ Frameworks & Drivers: cmd/houritsu (main, DI) │
        │  ┌────────────────────────────────────────┐  │
        │  │ Interface Adapters                     │  │
        │  │  cli（cobra）/ presenter（text, json） │  │
        │  │  gitstore / sqliteindex / mdparser     │  │
        │  │  ┌──────────────────────────────────┐  │  │
        │  │  │ Use Cases (application)          │  │  │
        │  │  │  SearchLaws, GetArticle, ...     │  │  │
        │  │  │  + ports（interface 定義）       │  │  │
        │  │  │  ┌────────────────────────────┐  │  │  │
        │  │  │  │ Entities (domain)          │  │  │  │
        │  │  │  │ Law, Version, ArticleRef,  │  │  │  │
        │  │  │  │ Structure, 漢数字, 時点    │  │  │  │
        │  │  │  └────────────────────────────┘  │  │  │
        │  │  └──────────────────────────────────┘  │  │
        │  └────────────────────────────────────────┘  │
        └──────────────────────────────────────────────┘
```

```
houritsu-cli/
├── go.mod                         # module github.com/<owner>/houritsu-cli
├── cmd/houritsu/main.go           # 組み立て（依存の注入）のみ。ロジックを書かない
├── internal/
│   ├── domain/                    # 【Entities】標準ライブラリ以外に依存しない
│   │   ├── law.go                 # LawID, LawNum, LawMeta, LawType, Repealed
│   │   ├── version.go             # Version（施行日・改正法令・revision_id）, PointInTime（main/upcoming/at）
│   │   ├── amendment.go           # Amendment（施行日、改正法令、Bill 情報、SkippedRevision）
│   │   ├── articleref.go          # ArticleRef（条・枝番・項・号・附則スコープ・別表）と解析
│   │   ├── numerals.go            # 漢数字 ⇔ 整数
│   │   ├── structure.go           # LawDocument → 構造ツリー、条の切り出し、項号の絞り込み
│   │   ├── textdiff.go            # 条単位の文字差分（純粋関数）
│   │   └── errors.go              # ErrAmbiguousLaw, ErrArticleNotFound 等（候補を保持する型付きエラー）
│   ├── usecase/                   # 【Use Cases】domain と ports にのみ依存
│   │   ├── ports.go               # LawRepository, LawIndex, HistoryReader, TextSearcher, RepoSyncer, Clock
│   │   ├── resolve_law.go         # <LAW> 指定 → LawID（曖昧時は候補付きエラー）
│   │   ├── search_laws.go
│   │   ├── get_info.go
│   │   ├── get_toc.go
│   │   ├── get_article.go
│   │   ├── get_full_text.go
│   │   ├── get_history.go
│   │   ├── diff_versions.go
│   │   ├── grep_text.go
│   │   ├── find_amendment.go
│   │   ├── sync_repo.go
│   │   └── doctor.go
│   ├── adapter/                   # 【Interface Adapters】
│   │   ├── gitstore/              # LawRepository, HistoryReader, TextSearcher, RepoSyncer の git 実装（os/exec, cat-file --batch）
│   │   ├── sqliteindex/           # LawIndex の SQLite 実装
│   │   ├── mdparser/              # 上流 Markdown + YAML frontmatter → domain.LawDocument
│   │   ├── presenter/             # usecase の出力 DTO → text / json、文字数制限、エラー→終了コード
│   │   └── cli/                   # cobra コマンド。引数を usecase の入力 DTO に変換するだけ
│   └── testutil/                  # 偽データリポジトリ生成、ports の in-memory fake
├── skills/houritsu/SKILL.md
└── docs/DESIGN.md
```

### 1.1 依存ルール（必ず守る）

- `domain` → 標準ライブラリのみ（例外なし）。全角・半角の NFKC 正規化（`golang.org/x/text`）は `adapter/cli` で入力を受けた直後、および `adapter/mdparser` で行い、domain には正規化済みの文字列だけを渡す。`os`, `os/exec`, `database/sql`, `cobra`, `yaml` を import しない。
- `usecase` → `domain` のみ。I/O は `ports.go` の interface 経由。出力は表示形式を持たない DTO（`ArticleResult` 等）で返す。
- `adapter/*` → `usecase`, `domain` に依存してよい。adapter 同士は直接依存しない（`cli` は usecase と presenter を受け取るだけ）。
- `cmd/houritsu` だけが全具象型を知り、組み立てる。
- 検査: `depguard`（golangci-lint）か、`go list -deps` を使うテストで上記ルールを CI で機械的に確認する。

### 1.2 ports（usecase/ports.go）の骨子

```go
type LawRepository interface {
    // 指定時点の法令文書。時点に存在しなければ domain.ErrNotInForceAt
    Load(ctx context.Context, id domain.LawID, at domain.PointInTime) (domain.LawDocument, domain.Version, error)
    LoadMany(ctx context.Context, id domain.LawID, versions []domain.VersionRef) ([]domain.LawDocument, error) // history 用の一括取得
}
type HistoryReader interface {
    Amendments(ctx context.Context, id domain.LawID, q HistoryQuery) ([]domain.Amendment, error)
    ByAmendmentLaw(ctx context.Context, amendmentID domain.LawID, includeUpcoming bool) ([]domain.Amendment, error)
}
type TextSearcher interface { // 全文検索は履歴とは別の関心事として分ける
    Grep(ctx context.Context, q GrepQuery) ([]GrepHit, error)
}
type LawIndex interface {
    Lookup(ctx context.Context, q LookupQuery) ([]domain.LawMeta, error) // 完全一致→前方→部分→trigram のランク付き
    Rebuild(ctx context.Context, src []domain.LawMeta, stamp string) error
    Stamp(ctx context.Context) (string, error)
}
type RepoSyncer interface {
    Status(ctx context.Context) (RepoStatus, error)
    Sync(ctx context.Context, opt SyncOptions) (RepoStatus, error)
}
```

- `domain.VersionRef` は内部の git 参照を隠す不透明な値で、SHA を domain・usecase の出力に出さない（presenter は SHA を知らない）。
- **純粋な核と I/O の分離**: `domain/structure.go`・`articleref.go`・`numerals.go`・`textdiff.go` は「文字列／バイト列を受け取り値を返す」純粋関数とし、ファイル・git・時刻に触れない。I/O は usecase が ports 経由で行い、純粋関数を I/O で挟む形（入力 → 純粋な判定・切り出し → 出力）にする。条の切り出しの大半はテーブル駆動テストとファズテストだけで検証できる状態を保つ。
- **層は目的ではない**: この構成の目的は、法令の規則（domain）を git・SQLite・CLI の変更から守ることにある。中身が受け渡しだけになる usecase や ports は作らない。usecase ファイルは上記一覧を上限の目安とし、マイルストーンで必要になった時点で追加する（M2 で作るのは `resolve_law` / `search_laws` / `get_toc` / `get_article` 程度）。
- 「曖昧なら推測しない」「SHA を出さない」「文字数制限」などの方針は usecase と presenter の責務として配置し、adapter に分散させない。

### 1.3 テスト戦略（層ごと）

| 層 | テスト |
|---|---|
| domain | 純粋関数の table-driven test とファズテスト（漢数字、ArticleRef 解析、条の切り出し） |
| usecase | `testutil` の in-memory fake ports で全分岐（曖昧・未発見・時点外・切り詰め） |
| adapter | gitstore / sqliteindex は `t.TempDir()` の偽 git リポジトリで結合テスト。presenter はゴールデンファイル |
| e2e | ビルド済みバイナリを偽リポジトリに対して実行。`-tags live` で実データ |

- **言語**: Go（go.mod の go ディレクティブは現行安定版）。依存は最小限：`github.com/spf13/cobra`（CLI）、`gopkg.in/yaml.v3`（frontmatter）、`modernc.org/sqlite`（cgo 不要の SQLite。FTS5 対応を確認すること）、`golang.org/x/text/unicode/norm`（NFKC）。
- **配布**: 単一バイナリ。`CGO_ENABLED=0` でビルドし、`go install github.com/<owner>/houritsu-cli/cmd/houritsu@latest` と GoReleaser による GitHub Releases（darwin/linux/windows × amd64/arm64）で配る。Homebrew tap は任意。
- **git 操作**: `os/exec` で `git` コマンドを呼ぶ（go-git は partial clone・性能の面で使わない）。引数はスライスで渡し、シェルを経由しない。`exec.CommandContext` でタイムアウトを付ける。
- **起動速度**: エージェントは短いコマンドを何度も呼ぶため、起動は 20ms 以内を目標にする（Go を選ぶ主な理由の一つ）。
- **外部ネットワーク**: `sync`（clone/fetch）以外では一切通信しない。

---

## 2. データリポジトリの扱い

### 2.1 所在の解決順

1. `--repo PATH` オプション
2. 環境変数 `HOURITSU_REPO`
3. 既定 `${XDG_DATA_HOME:-~/.local/share}/houritsu/repo`

見つからない場合はエラーコード `REPO_NOT_FOUND` を返し、`houritsu sync` を案内する。自動 clone はしない（516MB の暗黙ダウンロードを避ける）。

### 2.2 `houritsu sync`

- 未取得なら `git clone --filter=blob:none https://github.com/Kohei-Wada/houritsu <path>`（partial clone で初回を軽くする。必要な blob は git が遅延取得する）。
  - `--full` で通常 clone。
- 取得済みなら `git fetch --force origin main upcoming` → `main` を `origin/main` に **reset --hard**（上流は毎日 force-push される。ローカル変更は想定しない。作業ツリーに変更があれば中止してエラー）。
- 最後にインデックスを再構築（2.4）。
- 出力: 取得後の `main` 先頭コミットの `Enforced` 日付、法令数、所要時間。

### 2.3 上流データの仕様（実装の前提）

- パス: `laws/<type>/<law_idの先頭3文字>/<law_id>.md`。type は `act`, `cabinet-order`, `constitution`, `imperial-order`, `ministerial-ordinance`, `rule`。
- frontmatter 例:
  ```yaml
  law_id: "415AC0000000057"
  law_num: "平成十五年法律第五十七号"
  title: "個人情報の保護に関する法律"
  title_kana: "こじんじょうほうのほごにかんするほうりつ"
  abbrev: "個人情報保護法"        # 約 73% は null。複数略称が入る場合があるので区切りを確認して分割すること
  law_type: "Act"
  category: "憲法"
  revision_id: "415AC0000000057_20261102_508AC0000000062"
  amendment: {law_id, law_num, title, promulgated, enforced}
  source: "https://laws.e-gov.go.jp/law/415AC0000000057"
  # 任意: extract: true, repealed: {date, status}, enforcement_comment
  ```
- 本文: `# 題名` → `## 第一章　総則` → (`### 第一節`) → `#### 第十六条（定義）` のように、**条の見出しの深さは可変**。
  - 区切りの空白は全角スペース `　`。見出しの括弧書き（見出し語）は任意。
  - 項は段落先頭の全角数字「２　」、号は `- 一 ` の箇条書き。
  - 範囲削除の見出し `#### 第七条から第二十条まで` がある。
  - 附則: `## 附　則`（原始附則）、`## 附　則（令和二年六月一二日法律第四四号　抄）`（改正附則）。附則内の条は本則と番号が重複する。
  - 別表: `## 別表第一（第二条関係）`、`### 附則別表（…）`。表は HTML。
- コミット: 日付 = 施行日 00:00 JST（1970 年以前は 1970-01-02、実日付は trailer `Enforced`）。
  trailer: `Amendment-Law-Id`, `Enforced`（`YYYY-MM-DD` / `undetermined` / `unknown`）, 任意で `Skipped-Revision`, `Bill`, `Bill-Submitter`, `Bill-Url`。
  本文に `改正法令:`, `公布日:`, `施行日:`, `変更された法令:` がある。
- ブランチ: `main` = 施行済み、`origin/upcoming` = 公布済み未施行を含む。
- **コミット SHA は毎日変わる。出力・キャッシュのキーに SHA を使ってはならない。**

### 2.4 インデックス（SQLite）

場所: `<repo の親>/index.sqlite`。`main` 先頭コミットの tree ハッシュを `meta` テーブルに保存し、不一致なら自動再構築（数十秒以内を目標。frontmatter と見出し行だけを読む）。

```sql
CREATE TABLE laws (
  law_id TEXT PRIMARY KEY, path TEXT, title TEXT, title_kana TEXT, law_num TEXT,
  law_type TEXT, category TEXT, revision_id TEXT, enforced TEXT,
  amendment_law_id TEXT, amendment_law_num TEXT, amendment_title TEXT,
  repealed_date TEXT, repealed_status TEXT, extract INTEGER
);
CREATE TABLE aliases (law_id TEXT, alias TEXT, kind TEXT);   -- kind: title|abbrev|kana|law_num|normalized
CREATE VIRTUAL TABLE laws_fts USING fts5(law_id UNINDEXED, text, tokenize='trigram');
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
```

条の位置はインデックスに入れない（時点ごとに変わるため、本文取得時に都度解析する。1 ファイルの解析は数 ms）。

---

## 3. 共通仕様

### 3.1 法令の指定 `<LAW>`

以下を順に試す。

1. 法令ID（正規表現 `^[0-9]{3}[A-Z][0-9A-Z]{11}$`。e-Gov 形式。`331M50400000004`・`321CONSTITUTION` のような例外も含め、実データ 9,011 件すべてが一致することを確認済み）→ そのまま
2. 法令番号（「平成十五年法律第五十七号」。アラビア数字表記「平成15年法律第57号」も正規化して照合）
3. 題名・略称・読み仮名の完全一致（NFKC 正規化・空白除去後）
4. 部分一致 / trigram 検索

**一意に決まらない場合は本文を返さず `AMBIGUOUS_LAW` エラーで候補（最大 10 件）を返す。** 推測で 1 件を選ばない。
ただし完全一致が 1 件だけある場合（例: 正式名称が他法令名の部分文字列になる「刑法」）は完全一致を優先して確定する。

### 3.2 条の指定 `<ARTICLE>`

| 入力 | 意味 |
|---|---|
| `16`, `第16条`, `第十六条`, `１６` | 本則 第十六条 |
| `16の2`, `16-2`, `第十六条の二` | 第十六条の二 |
| `16:2`, `16条2項` | 第十六条 第2項（項まで絞る） |
| `16:2:3` | 第2項 第3号 |
| `附則3`, `suppl:3` | 原始附則 第三条 |
| `附則3 --suppl 令和2年法律第44号` | 指定改正附則の第三条（`--suppl` は附則見出しへの部分一致。和暦/西暦・漢数字/算用数字を正規化） |
| `別表1`, `別表第一` | 別表第一 |

- 漢数字変換は `internal/domain/numerals.go` に実装し、「十」「百」「千」の位取り（例: 二百三十四）と「〇」表記の両方に対応する。
- 存在しない条は `ARTICLE_NOT_FOUND`。近い候補（前後の条、削除された条の範囲見出し `第七条から第二十条まで` に含まれる場合はその旨）を返す。
- 附則の条を `--suppl` なしで指定し、改正附則が複数該当しても原始附則があれば原始附則。なければ `AMBIGUOUS_ARTICLE` で候補を返す。

### 3.3 時点の指定

- `--at YYYY-MM-DD`: その日に施行されていた版。`git rev-list -1 --before=<日付>T23:59:59+09:00 main` で求める。
  - 1970-01-02 以前の日付が指定された場合は、コミット日付が使えないため `Enforced` trailer を走査して求める（`git log --format=%H%x00%(trailers:key=Enforced,valueonly)`）。
  - その時点でファイルが存在しなければ `NOT_IN_FORCE_AT` を返し、収録範囲の制約（e-Gov 収録は主に 2015 年頃以降で、古い版がない法令もある）を `note` に入れる。
- `--upcoming`: `origin/upcoming` 先頭（未施行の改正を含む）。
- 既定: `main` 先頭。

### 3.4 出力

- 既定はテキスト（人間・エージェント両用の読みやすい形）。`--json` で機械可読 JSON。**SKILL.md ではエージェントに `--json` を推奨しない**（本文が JSON エスケープで読みにくく、トークンも増えるため）。代わりにテキスト出力の先頭に必ず引用ブロックを付ける：
  ```
  [個人情報の保護に関する法律（平成十五年法律第五十七号） 第十六条]
  law_id: 415AC0000000057  施行版: 2026-11-02（令和八年法律第六十二号による改正）
  source: https://laws.e-gov.go.jp/law/415AC0000000057
  ---
  #### 第十六条（定義）
  ...
  ```
- JSON の共通エンベロープ:
  ```json
  {"ok": true, "command": "article",
   "law": {"law_id": "...", "title": "...", "law_num": "...", "source": "..."},
   "version": {"ref": "main|upcoming|at:2020-04-01", "enforced": "2026-11-02",
               "amendment_law_id": "...", "amendment_law_num": "...", "revision_id": "..."},
   "data": { ... }, "truncated": false, "notes": []}
  ```
  エラー時: `{"ok": false, "error": {"code": "AMBIGUOUS_LAW", "message": "...", "candidates": [...]}}`、終了コード非 0。
- **SHA は出力に含めない**（`--debug` 時のみ可）。
- **文字数制限**: 本文を返すコマンドは `--max-chars N`（既定 8000）。超過時は末尾を切り `truncated: true` と、続きを取る方法（`--offset` または項指定）を notes に出す。`--max-chars 0` で無制限。
- 終了コード: 0 成功、1 一般エラー、2 引数誤り、3 見つからない、4 曖昧、5 リポジトリ未取得。

---

## 4. サブコマンド仕様

### 4.1 `houritsu search <QUERY> [--type act,...] [--category ...] [--include-repealed] [--limit 10]`

題名・略称・読み仮名・法令番号を検索。結果は関連度順（完全一致 > 前方一致 > 部分一致 > trigram）、同点は law_type（憲法 > 法律 > 政令 > 府省令 > 規則）順。

テキスト出力（1 行 1 件）:
```
415AC0000000057  法律  個人情報の保護に関する法律（個人情報保護法）  平成十五年法律第五十七号
415CO0000000507  政令  個人情報の保護に関する法律施行令  平成十五年政令第五百七号
```

### 4.2 `houritsu info <LAW>`

frontmatter の要約、現行版の施行日と改正法令、`upcoming` に未施行改正があるか（件数と最も近い施行日）、コミット数、`extract`/`repealed` の有無、関連法令の候補（同じ題名を前方に持つ施行令・施行規則を search で推定し「推定」と明示）。

### 4.3 `houritsu toc <LAW> [--at|--upcoming] [--depth N]`

見出しツリー（編・章・節・款・目・条・附則・別表）を本文なしで返す。条には見出し語を付ける。附則は見出し文字列をそのまま列挙。大法令でも数千行に収まるよう、`--depth` で章までなどに絞れるようにする。

### 4.4 `houritsu article <LAW> <ARTICLE>... [--at|--upcoming] [--suppl S] [--max-chars N]`

指定条（複数可）の本文を返す。範囲 `16-20` も可（「16-2」は「16の2」と曖昧なので、範囲は `16..20` 表記とする。`16-2` は「の」とみなす）。

**条の切り出しアルゴリズム（internal/domain/structure.go。文書の読み込みは adapter/mdparser、切り出しは domain）**:
1. 全見出し行（`^#+ `）を走査し、各見出しを分類：`hen|sho|setsu|kan|moku|article|article_range|suppl|appendix|other`。
2. 条の見出しは正規表現 `^(#+) +第([〇一二三四五六七八九十百千]+)条((?:の[〇一二三四五六七八九十百千]+)*)(?:（(.*)）)?$` に一致。全角空白の揺れは許容。
3. 条の範囲 = その見出し行から、**同じかより浅い深さの次の見出し**、または次の条見出しの直前まで。
4. 附則見出し以降は「附則スコープ」とし、スコープごとに条を別管理する（キー: `(suppl_heading or None, article_no)`）。
5. 項・号の絞り込み: 段落頭の全角数字 `^[２-９][０-９]*　` を項の開始とみなす（第1項は番号なし）。号は `^- [一二…]+ ` 。

`<ARTICLE>` を省略した場合はエラーとし、`toc` を案内する（全文の暗黙出力をしない）。全文が必要なら `houritsu at <LAW> --max-chars 0` を使う。

### 4.5 `houritsu history <LAW> [--article A] [--since DATE] [--until DATE] [--upcoming] [--limit 20]`

改正履歴（新しい順）。`git log --follow --format=... -- <path>`。`--article` 指定時は各改正の前後版でその条を切り出して比較し、変化のあった改正だけを残す（`git log -L` は見出し深さ・附則の重複で誤るため使わない）。

各項目: `enforced`, `amendment_law_num`, `amendment_title`, `amendment_law_id`, `promulgated`（コミット本文の「公布日」）、`bill`, `bill_submitter`, `bill_url`, `skipped_revision`（あれば「この差分は e-Gov に本文がない版の変更も含む」と注記）, `upcoming: true/false`, 変更行数。

注記を必ず付ける: 「履歴は e-Gov の収録範囲（主に 2015 年頃以降）に限られる。最古の項目は制定ではなく収録開始を意味しうる」。

### 4.6 `houritsu diff <LAW> [--article A] --from <DATE|改正法令番号> [--to <DATE|改正法令番号|upcoming>] [--format unified|side]`

2 時点間の差分。`--from` に改正法令番号を与えた場合は「その改正の直前 → 直後」。`--article` 指定時は条単位で切り出してから diff（条番号の繰り下げ等で見出しが変わった場合は「条が見つからない」と明示し、旧番号・新番号を手動指定させる）。日本語は行が長いので、unified diff は行内の文字単位の変更を `[-旧-]{+新+}` 形式で示す（`git diff --word-diff=plain --word-diff-regex=.` 相当）。

### 4.7 `houritsu grep <PATTERN> [--law LAW] [--type ...] [--regex] [--at DATE] [--limit 50]`

全文検索。`git grep` を使い（`--at` 時はその時点の tree に対して）、ヒットを **条単位** にまとめて返す：`law_id, title, article（附則なら附則見出し付き）, 一致行の前後 1 文`。`--limit` 超過時は件数と絞り込み方法を notes に出す。

### 4.8 `houritsu at <LAW> [--at|--upcoming] [--max-chars N] [--offset N]`

法令全文（frontmatter を除く）。既定で文字数制限がかかる。

### 4.9 `houritsu amendment <改正法令ID|改正法令番号> [--upcoming]`

1 つの改正法令が施行されたコミット（段階施行なら複数）を列挙し、それぞれで変更された法令一覧と施行日を返す。`git log --grep='^Amendment-Law-Id: <id>$' main origin/upcoming`。

### 4.10 `houritsu sync [--full] [--no-index]` / `houritsu doctor`

`doctor`: git の有無とバージョン、リポジトリの所在・最終取得日時・partial clone か否か、インデックスの鮮度を表示。

---

## 5. Agent Skill（`skills/houritsu/SKILL.md`）

frontmatter:
```yaml
---
name: houritsu
description: 日本の法令（法律・政令・府省令・規則）の条文、改正履歴、施行日、未施行の改正を調べるときに使う。houritsu CLI で e-Gov 由来の法令データを条単位で取得し、法令ID・施行日・改正法令を添えて引用する。
---
```

本文に書く内容（日本語、1 画面程度）:
1. **前提確認**: `houritsu doctor`。未取得ならユーザーに確認の上 `houritsu sync`（約 500MB）。
2. **基本手順**: `search` で法令を特定 → 必要なら `toc` で構造確認 → `article` で必要な条だけ取得。`at`（全文）は最後の手段。
3. **時点の扱い**: 「現行」は `main`。施行前の改正は `--upcoming` / `info` で確認。過去時点は `--at`。
4. **引用の作法**: 法令名・法令番号・条項号・施行版の日付・改正法令を必ず明記。SHA・GitHub パーマリンクは使わない（毎日変わる）。
5. **限界の明示**: 正本は官報。履歴は 2015 年頃以降中心、`git blame` は文言の成立時期ではない、`抄` の法令は一部のみ。法的助言ではない旨をユーザーに伝える。
6. **曖昧時**: `AMBIGUOUS_*` が返ったら候補をユーザーに示すか、文脈から選び直して再実行する。推測で条文を書かない。
7. よく使うレシピ 5 個程度（例: 「ある条が最後にいつ改正されたか」= `history <LAW> --article N --limit 1`）。

インストール方法を README に記載: `~/.claude/skills/houritsu/` へのコピーまたはシンボリックリンク、Codex 等向けには AGENTS.md への追記例。

---

## 6. 性能目標

| 操作 | 目標（ウォーム、SSD） |
|---|---|
| `search` | < 200ms |
| `article`（main） | < 300ms |
| `article --at` | < 1s |
| `history --article`（改正 50 件） | < 5s（各版の blob を `git cat-file --batch` でまとめて読む） |
| インデックス再構築 | < 60s |

---

## 7. テスト・受け入れ条件

### 7.1 単体テスト（偽リポジトリ fixture）

テストヘルパー（`internal/testutil`）が `t.TempDir()` 内で `git init` して小さな法令 3〜4 本と 4〜5 コミット（trailer 付き、1970 年以前の日付、`upcoming` ブランチ、廃止によるファイル削除を含む）を作るスクリプトを用意し、ネットワークなしで全テストが通ること。

必須ケース:
- 漢数字: 一, 十, 十六, 二十, 百一, 二百三十四, 千, 〇 表記 の往復変換
- 見出し深さ `###`/`####`/`#####` の条を同じ方法で切り出せる
- `第十六条` と `第十六条の二` を取り違えない（前方一致の誤りがない）
- 本則と附則の同番号の条を区別。`--suppl` の和暦・算用数字表記の正規化
- 範囲削除見出し `第七条から第二十条まで` に含まれる条の指定 → 専用メッセージ
- 項・号の絞り込み
- 曖昧な法令名 → 本文なしで候補のみ、終了コード 4
- `--at` で存在しない時点 → `NOT_IN_FORCE_AT`
- 出力に 40 桁 16 進（SHA）が含まれないこと（全コマンドで検査）
- `--max-chars` の切り詰めと `truncated` フラグ

### 7.2 実データでの受け入れ（手動 or `go test -tags live ./...`、実リポジトリ必要）

| コマンド | 期待 |
|---|---|
| `houritsu search 個人情報保護法` | 先頭が 415AC0000000057 |
| `houritsu article 個人情報保護法 16` | 「第十六条（定義）」で始まり、「第十七条」を含まない |
| `houritsu article 415AC0000000114 16の2` | 第十六条の二（助成業務の実施に関する基本指針） |
| `houritsu article 刑法 199` | 刑法（明治四十年法律第四十五号）に確定し、殺人の条文を返す |
| `houritsu article 個人情報保護法 附則7 --suppl 令和3年` | 令和三年改正附則の第七条（令和6年附則は第一条のみ収録のため現データでは令和3年で確認） |
| `houritsu toc 個人情報保護法 --depth 2` | 章のみ列挙 |
| `houritsu history 個人情報保護法 --article 16` | 項目すべてに施行日と改正法令番号、SHA なし |
| `houritsu diff 個人情報保護法 --article 16 --from 2020-01-01` | 文字単位差分 |
| `houritsu grep 匿名加工情報 --type act --limit 5` | 条単位で 5 件以内 + 総件数 |

### 7.3 品質

- `gofmt`、`go vet`、`golangci-lint run`、`go test -race ./...` が通る。
- 漢数字変換・条指定の解析には table-driven test と `go test -fuzz` のファズテストを付ける。
- 全コマンドの `--help` に例を 1 つ以上載せる。

---

## 8. 実装順序（マイルストーン）

1. **M1 基盤**: `domain`（numerals, articleref, law, version）、`usecase/ports.go`、`adapter/gitstore`（所在解決・sync）、`adapter/mdparser`、`testutil`、依存ルール検査、`doctor`。
2. **M2 参照**: `adapter/sqliteindex`、`domain/structure.go`、usecase と `adapter/presenter`・`adapter/cli` による `search`、`info`、`toc`、`article`（main のみ）、出力エンベロープ。← ここで SKILL.md の初版を作り、実際にエージェントで試す。
3. **M3 時間軸**: `--at`/`--upcoming`、`history`、`diff`、`amendment`。
4. **M4 検索と仕上げ**: `grep`、性能チューニング（`cat-file --batch`）、README、live テスト。
5. **（将来）MCP**: 同じ usecase を新しい adapter（`adapter/mcp`）から MCP ツール（`search_laws`, `get_article`, `get_history`, `diff_article`）として公開する薄い `houritsu mcp` サブコマンド。シェルを持たないクライアント向け。M4 完了後に判断。

各マイルストーンの完了条件（すべて満たすこと）:

- テストが通り、コミットを分けている。
- **実装エージェント自身が実行して確認する**: ビルドしたバイナリを、そのマイルストーンに該当する 7.2 の確認表のコマンドで実データに対して実行し、出力が期待どおりであることを確かめ、実行したコマンドと出力の要約を記録する。テストが通ったことだけで完了としない。
- **別のエージェントによる確認**（M2 以降）: 実装の経緯を知らないエージェントに SKILL.md と CLI だけを渡し、法令の調べもの（例: 「個人情報保護法の定義規定と、その直近の改正の施行日を調べて引用せよ」）を解かせる。つまずいた箇所（誤ったコマンド、候補一覧への対応ミス、全文の取得など）を CLI か SKILL.md に反映する。

---

## 9. 未決事項（実装者が判断し、決めた内容を README に記す）

- `abbrev` に複数略称が入る場合の区切り文字（実データを確認して対応）。
- 編・章・節・款・目以外の構造見出し（「前文」「附則別表」「様式」等）の分類。最初は `other` として toc に出せばよい。
- `history --article` で条番号の繰り下げ・移動を追跡するか（初版は追跡しないと明示する）。
- 帰属表示: 出力の notes または README に「出典：e-Gov法令検索（PDL1.0）、houritsu（Kohei-Wada）を加工」を記載する。houritsu のライセンス条件を README で確認して従う。
