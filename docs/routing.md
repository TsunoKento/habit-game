# API / ルーティング

React に移した画面では React の `index.html` を返し、まだ移していない画面では Go がテンプレートから HTML を作って返す。どの画面が移行済みかは `docs/specification.md` の 10.8 を参照。

| Method | Path | 用途 |
|---|---|---|
| GET | `/` | ダッシュボード表示 |
| POST | `/habits` | 習慣の追加 |
| POST | `/habits/:id/delete` | 習慣の削除（論理削除） |
| POST | `/habits/:id/done` | 習慣の当日達成記録 |
| GET | `/days/:date` | 過去日画面表示（`:date` は `YYYY-MM-DD`。今日なら `/` にリダイレクト、未来日・存在しない日付は 404 画面） |
| POST | `/days/:date/habits/:id/done` | 習慣の過去日達成記録（未来日・不正な日付は 400） |
| GET | `/history` | 履歴表示（表示する月は `month` で指定する） |
| GET | `/settings` | 設定表示 |
| POST | `/settings` | 設定の保存（習慣名・基本経験値） |
| POST | `/settings/distribute` | 基本経験値の均等分配 |
| GET | `/achievements` | 実績画面表示 |
| POST | `/achievements` | 実績の追加 |
| POST | `/achievements/:id/reward` | 報酬の変更 |
| POST | `/achievements/:id/delete` | 実績の削除 |
| GET | `/assets/*` | React のビルド結果（JavaScript など）の配信。ないファイルは 404 画面 |
| GET | 上記以外のパス | 404 画面表示 |

`index.html` には `Cache-Control: no-cache` を付け、更新がすぐ反映されるようにする。`/assets/` のファイルは、内容が変わると名前も変わるため、長くキャッシュさせる。

すべての POST は、別オリジンのページから送信されたとき（`Sec-Fetch-Site` / `Origin` ヘッダで判定）、何も変更せず HTTP 403 を返す。どちらのヘッダもないリクエスト（`curl` などブラウザ以外からの送信）は拒否しない。

`POST /habits`・`POST /habits/:id/delete`・`POST /settings`・`POST /settings/distribute` は、成功すると完了メッセージの種類を付けて `/settings?notice={種類}` にリダイレクトする。失敗したときは次のとおり。

- `POST /habits`・`POST /settings` の入力エラー（習慣名・基本経験値）: 入力した値を保持するためリダイレクトせず、設定画面をエラーメッセージ付きで表示する
- `POST /habits/:id/delete` で、すでに削除した習慣だったとき: `/settings?error=habit-deleted` にリダイレクトし、設定画面の上部にメッセージを表示する
- `POST /settings` で、フォームの習慣（`exp_{id}`）が現在の習慣と食い違うとき（ほかの画面で追加・削除された後の古いフォーム）: 保存せず、`/settings?error=habits-changed` にリダイレクトする
- 4つとも、処理中にほかの画面で習慣が追加・削除されたとき: 何も変更せず、`/settings?error=habits-changed` にリダイレクトする
- `POST /habits`・`POST /settings` のフォームを読めないとき: HTTP 400 を返す

| notice | 完了メッセージ |
|---|---|
| `added` | 追加しました |
| `deleted` | 削除しました |
| `saved` | 保存しました |
| `distributed` | 均等に分配しました |

`POST /habits/:id/done` は `/` にリダイレクトする。すでに削除した習慣だったときは `/?error=habit-deleted` にリダイレクトし、ダッシュボードにメッセージを表示する。

`POST /days/:date/habits/:id/done` は `/days/:date` にリダイレクトする。すでに削除した習慣だったときは `/days/:date?error=habit-deleted` にリダイレクトし、過去日画面にメッセージを表示する。

`GET /history` は、クエリパラメータ `month`（`YYYY-MM`。例: `/history?month=2026-02`）で表示する月を切り替える。指定できるのは6か月前の月から当月までで、指定なしや範囲外・不正な値の扱いは `docs/specification.md` の 8.6 を参照。

`POST /habits/:id/done`・`POST /days/:date/habits/:id/done` で実績を達成したときは、リダイレクト先に `?achieved={実績の id}` を付け（複数ならカンマ区切り。例: `/?achieved=3,5`）、その画面に達成した実績を表示する。存在しない id・未達成の実績の id・数値でない値は無視する。達成記録の保存後に実績の判定が失敗したときは、達成記録を残して HTTP 500 を返す。

`POST /achievements`・`POST /achievements/:id/reward`・`POST /achievements/:id/delete` は、成功すると `/achievements?notice=added`・`/achievements?notice=saved`・`/achievements?notice=deleted` にリダイレクトする（完了メッセージは上の表と同じ）。失敗したときは次のとおり。

- `POST /achievements`・`POST /achievements/:id/reward` の入力エラー: 入力した値を保持するためリダイレクトせず、実績画面をエラーメッセージ付きで表示する
- `POST /achievements`・`POST /achievements/:id/reward` のフォームを読めないとき: HTTP 400 を返す
- `POST /achievements/:id/reward`・`POST /achievements/:id/delete` で、すでに削除した実績か、削除した習慣の未達成の実績だったとき: `/achievements?error=achievement-deleted` にリダイレクトし、実績画面の上部にメッセージを表示する
- `POST /achievements/:id/reward` で、すでに達成した実績だったとき: 報酬を変えずに `/achievements?error=achievement-achieved` にリダイレクトし、実績画面の上部にメッセージを表示する

`:id` を含むパスは、`:id` が数値でないとき HTTP 400 を返す。

※ `:id`・`:date` は、実装（Go の標準 `net/http` の `ServeMux`）では `{id}`・`{date}` と書く。
