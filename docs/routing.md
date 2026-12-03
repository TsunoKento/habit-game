# API / ルーティング

初期版はサーバレンダリングを前提とする。

| Method | Path | 用途 |
|---|---|---|
| GET | `/` | ダッシュボード表示 |
| POST | `/habits/:id/done` | 習慣の当日達成記録 |
| POST | `/habits/:id/undone` | 習慣の当日達成取り消し |
| GET | `/days/:date` | 過去日画面表示（`:date` は `YYYY-MM-DD`。今日なら `/` にリダイレクト、未来日・存在しない日付は 404 画面） |
| POST | `/days/:date/habits/:id/done` | 習慣の過去日達成記録（未来日・不正な日付は 400） |
| GET | `/history` | 履歴表示 |
| GET | `/settings` | 設定表示 |
| GET | 上記以外のパス | 404 画面表示 |

※ Go の標準 `net/http` を使う場合はルーティング実装に合わせてパス設計を調整する。
