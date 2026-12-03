# API / ルーティング

初期版はサーバレンダリングを前提とする。

| Method | Path | 用途 |
|---|---|---|
| GET | `/` | ダッシュボード表示 |
| POST | `/habits` | 習慣の追加 |
| POST | `/habits/:id/delete` | 習慣の削除（論理削除） |
| POST | `/habits/:id/done` | 習慣の当日達成記録 |
| POST | `/habits/:id/undone` | 習慣の当日達成取り消し |
| GET | `/days/:date` | 過去日画面表示（`:date` は `YYYY-MM-DD`。今日なら `/` にリダイレクト、未来日・存在しない日付は 404 画面） |
| POST | `/days/:date/habits/:id/done` | 習慣の過去日達成記録（未来日・不正な日付は 400） |
| GET | `/history` | 履歴表示 |
| GET | `/settings` | 設定表示 |
| POST | `/settings` | 設定の保存（習慣名・基本経験値） |
| POST | `/settings/distribute` | 基本経験値の均等分配 |
| GET | 上記以外のパス | 404 画面表示 |

`POST /habits`・`POST /habits/:id/delete`・`POST /settings`・`POST /settings/distribute` は、成功すると完了メッセージの種類を付けて `/settings?notice={種類}` にリダイレクトする。入力エラーのときは、入力した値を保持するためリダイレクトせず、設定画面をエラーメッセージ付きで表示する。すでに削除した習慣を削除しようとしたときは `/settings?error=habit-deleted` にリダイレクトし、設定画面の上部にメッセージを表示する。`POST /settings` で、フォームの習慣（`exp_{id}`）が現在の習慣と食い違うとき（ほかの画面で追加・削除された後の古いフォーム）は保存せず、`/settings?error=habits-changed` にリダイレクトする。`POST /habits`・`POST /habits/:id/delete`・`POST /settings`・`POST /settings/distribute` の処理中にほかの画面で習慣が追加・削除された場合も、何も変更せずに `/settings?error=habits-changed` にリダイレクトする。

| notice | 完了メッセージ |
|---|---|
| `added` | 追加しました |
| `deleted` | 削除しました |
| `saved` | 保存しました |
| `distributed` | 均等に分配しました |

`POST /habits/:id/done`・`POST /habits/:id/undone` は `/` にリダイレクトする。すでに削除した習慣だったときは `/?error=habit-deleted` にリダイレクトし、ダッシュボードにメッセージを表示する。

`POST /days/:date/habits/:id/done` は `/days/:date` にリダイレクトする。すでに削除した習慣だったときは `/days/:date?error=habit-deleted` にリダイレクトし、過去日画面にメッセージを表示する。

※ Go の標準 `net/http` を使う場合はルーティング実装に合わせてパス設計を調整する。
