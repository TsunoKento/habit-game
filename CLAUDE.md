# CLAUDE.md

このファイルは Claude Code がこのリポジトリで作業する際のガイドラインです。

---

## プロジェクト概要

**習慣レベル** — 習慣をゲーム感覚で継続・可視化するための個人用 Web アプリ。

---

## 技術スタック

- **言語**: Go
- **Web サーバ**: `net/http`
- **テンプレート**: `html/template`（React に移していない画面だけ）
- **DB**: SQLite
- **DB アクセス**: `database/sql`
- **フロントエンド**: React / TypeScript / MUI / React Router（ビルドは Vite、テストは Vitest と Testing Library）。画面を1つずつ移行中（→ `docs/specification.md` の 10.8）
- **コンテナ**: Docker（マルチステージビルド、CGO 対応）

---

## ディレクトリ構成

```
habit-game/
├── cmd/app/main.go
├── internal/
│   ├── handler/       # HTTP ハンドラ
│   ├── service/       # ビジネスロジック
│   ├── repository/    # DB アクセス
│   ├── model/         # データ構造
│   └── db/            # DB 接続・マイグレーション
├── web/               # React の画面
│   ├── src/
│   ├── dist/          # ビルド結果（.gitkeep 以外はコミットしない）
│   └── embed.go       # dist を Go のバイナリに埋め込む
├── templates/         # 未移行の画面の HTML テンプレート（CSS は各テンプレートの <style> に書く）
├── migrations/        # SQL マイグレーションファイル
├── Dockerfile
├── docker-compose.yml
├── .dockerignore
├── go.mod
└── docs/              # 仕様書・デザイン方針（→ 仕様参照）
```

---

## 開発フロー

### issue の進め方

1 issue（分けた場合は sub-issue）を 1 PR で進め、以下のスキルを順に使う。

1. `/issue` — issue を作成し、worktree・ブランチ・`.env` を用意して、セッションを worktree に切り替える。作成済みの issue（次の sub-issue など）は `/issue {N}` で worktree だけを用意する
2. 仕様の確認 — 仕様が変わる場合は、実装の前に docs だけを更新してコミットし、`/pr {N} --draft` でドラフト PR を作る。ユーザーが PR で docs を確認して OK を出したら、残りの達成基準を `/implement` で進める
3. `/implement {N}` — 達成基準を振る舞いに分解し、TDD で1つずつ実装する。サイクルの間では止まらず、達成基準を1つ満たすごとにコミットする
4. `/review {N}` — ブランチ全体を `/code-review` と `/simplify` で修正し、変えた動作を docs 全体と照合したうえで、画面に影響する変更があれば `/verify-screens` で実際の画面を確認し、達成基準を確認して issue にチェックを付ける
5. `/commit` — `/review` での修正を Conventional Commits 形式でコミットする
6. `/pr {N}` — push して、ドラフト PR を Ready for review にする（ドラフト PR がなければ `Closes #{N}` を付けて PR を作成する）
7. `/coderabbit` — CodeRabbit の指摘に対応する（修正は1件ずつ個別にコミット）
8. `/post-merge` — マージ後、セッションを main に戻し、worktree とブランチを削除する

`/verify-screens` は、検証用の DB でアプリを起動し、実際の画面を操作して、表示をデザイン方針と仕様に照らして確認する。普段の記録が入った `data/` は使わない。実装の途中で画面を確認したいときに単独で使ってもよい。

### issue の大きさ

PR は一度に読み切れる大きさに保つ。単独でリリースできる機能が2つ以上入る場合は、親 issue と sub-issue に分け、sub-issue ごとに上の流れを回す。分け方は `/issue` が下書きの段階で提案する。

- 次の sub-issue は、前の sub-issue の PR がマージされてから始める
- 親 issue は sub-issue の PR では閉じないため、最後の sub-issue の PR には親 issue の `Closes #{親の番号}` も付ける

### TDD（テスト駆動開発）

**Red → Green → Refactor** のサイクルで実装する。

1. **Red**: 失敗するテストを先に書く
2. **Green**: テストが通る最小限の実装をする
3. **Refactor**: コードを整理する

テストなしで実装を進めない。

### テスト方針

- **`internal/service/`**: ビジネスロジックのユニットテストを必ず書く
- **`internal/repository/`**: SQLite を使ったインテグレーションテストを書く（モックは使わない）
- **`internal/handler/`**: `httptest` を使ったハンドラテストを書く
- **`web/`**: Testing Library で、画面に表示される内容と操作のテストを書く（`*.test.tsx`）。handler のテストは `fstest.MapFS` をビルド結果の代わりに渡し、Node なしで動くようにする
- Go のテストファイルは `*_test.go` の命名規則に従う

```bash
# テスト実行
go test ./...

# 特定パッケージのみ
go test ./internal/service/...

# カバレッジ確認
go test -cover ./...

# フロントのテスト
docker compose run --rm web npm test

# フロントの型チェック
docker compose run --rm web npm run typecheck

# 開発サーバ起動（Go と React の変更を自動でビルドする）
docker compose --profile dev up watch

# React のビルドのログ（変更が反映されないときに見る）
docker compose --profile dev logs web

# 開発サーバ停止（-v は node_modules のボリュームも消す。./data の記録は消えない）
docker compose --profile dev down -v

# web/package.json の依存を変えた後の起動（停止コマンドで古い node_modules を消してから実行する）
docker compose --profile dev up --build watch
```

> **注意**: 開発中は `watch` サービスを使う。React の変更は `web` サービス（`vite build --watch`）が `web/dist` にビルドし、それを検知した air が Go を作り直す。手動で `--build` し直す必要はないが、ブラウザの再読み込みは手動で行う。

---

## コーディング規約

### アーキテクチャ

- `handler` → `service` → `repository` の依存方向を守る
- 逆方向の依存を作らない（例: service が handler を参照しない）
- 各層はインターフェースで結合する（テスタビリティのため）

### 命名

- Go の標準的な命名規則に従う（`camelCase`、`PascalCase`）
- テーブル名・カラム名は `snake_case`

### エラーハンドリング

- エラーは握りつぶさない
- `fmt.Errorf("...: %w", err)` でラップしてコンテキストを付与する

### ドキュメント編集

- 1つのルールは1か所にだけ書き、ほかの箇所からは参照する（例: 計算手順は `docs/calculation.md` に書き、仕様書からは参照する）
- Markdown のセクション番号を含むファイルを編集した場合、番号の連番が崩れていないか必ず確認する
- セクションの追加・削除・並べ替えを行った際は、後続セクションの番号も合わせて振り直す
- 見出しのレベルは番号の深さに合わせる（`8.` は `##`、`8.1` は `###`、その下の番号なしの見出しは `####`）
- コードブロックには必ず言語指定を付ける（例: ` ```go `, ` ```text `）— MD040 対応

---

## フロントエンドデザイン方針

画面の見た目を変えるときは、先に `docs/design.md` を読む。色は、青=これからする操作、緑=できたこと、赤=削除とエラーの意味で使い分ける。

---

## 並列作業（複数 worktree）

複数の issue を同時に進める場合は git worktree を使い、worktree ごとに異なるポートで Docker を起動する。

### ポート番号のルール

`APP_PORT` は 8000 から順に探し、次のどちらにも当たらない最小のポートを使う。

- このマシンで使用中（LISTEN 中）のポート
- 他の worktree の `.env` で割り当て済みのポート（`.env` がない worktree はデフォルトの `8080` を使うため、`8080` も割り当て済みとして扱う）

### セットアップ手順

`/issue` スキルを使うと、以下が自動で行われる。

1. worktree（`../habit-game-issue-{N}`）とブランチ（`issue-{N}-{slug}`）を作成
2. 上記ルールで空きポートを選び、worktree に `.env`（`APP_PORT=...`）を作成
3. Claude Code のセッションを worktree に切り替え

起動は worktree 内で行う。

```bash
docker compose up -d
```

`.env` は `.gitignore` 済みのためコミットされない。

---

## 仕様参照

| 内容 | ファイル |
|---|---|
| 機能・画面要件 | `docs/specification.md` |
| デザイン（レイアウト・配色・文字） | `docs/design.md` |
| DB スキーマ | `docs/data-design.md` |
| 経験値・レベル・連続日数の計算 | `docs/calculation.md` |
| API / ルーティング | `docs/routing.md` |

