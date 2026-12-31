# データ設計

## habits テーブル

習慣マスタを管理する。

| カラム名 | 型 | 説明 |
|---|---|---|
| id | INTEGER | 主キー |
| name | TEXT | 習慣名 |
| exp_per_done | INTEGER | 1回達成時の基本経験値（削除していない習慣の合計が100になるように設定） |
| created_at | DATETIME | 作成日時 |
| deleted_at | DATETIME | 論理削除した日時（NULL は削除していない習慣） |

### 備考

- 習慣の削除は論理削除とし、`deleted_at` に日時を設定する。物理削除はしないため `daily_records` の `ON DELETE CASCADE` は働かず、達成記録は残る
- `name` にユニーク制約は持たない。削除していない習慣同士の重複はアプリ側（service 層）で検査する（SQLite の UNIQUE は1行ごとに検査されるため、1回の保存で名前を入れ替えると途中で制約違反になる）
- `created_at` は UTC で保存される（`CURRENT_TIMESTAMP`）。追加日として日付を比べるときは JST の日付に換算する

---

## daily_records テーブル

日ごとの達成記録を管理する。達成した日のみレコードを作成し、未達成日のレコードは保存しない。

| カラム名 | 型 | 説明 |
|---|---|---|
| id | INTEGER | 主キー |
| habit_id | INTEGER | habits.id への参照 |
| date | DATE | 達成した対象日 |
| exp_earned | INTEGER | 達成を記録した時点の `habits.exp_per_done` のスナップショット（過去日を記録した場合も記録操作時点の値） |
| created_at | DATETIME | 作成日時 |

### 制約

- `habit_id + date` は一意制約を持たせる
- 同一習慣の同日重複登録を防ぐ

### 備考

- `done` カラムは持たない。レコードの存在そのものが達成を意味する
- レコードが存在しない日は未達成とみなして計算する
- `exp_earned` は達成時点の基本経験値を凍結するため、後から `habits.exp_per_done` を変更しても過去の獲得経験値は変動しない

---

## achievements テーブル

ユーザーが作成した実績と報酬を管理する。

| カラム名 | 型 | 説明 |
|---|---|---|
| id | INTEGER | 主キー |
| type | TEXT | 条件の種類（`level`: 総合レベル、`streak`: 連続日数） |
| habit_id | INTEGER | habits.id への参照。`streak` の対象習慣（`level` では NULL） |
| target | INTEGER | 目標値（レベルまたは日数） |
| reward | TEXT | 報酬（報酬なしは空文字） |
| created_at | DATETIME | 作成日時 |
| achieved_at | DATETIME | 達成した日時（NULL は未達成） |

### 制約

- `type` は `level` か `streak` のみとし、`habit_id` は `streak` のとき必須、`level` のとき NULL とする

### 備考

- 連続日数は後から途切れるため、達成したことと達成日は `daily_records` から計算し直さず `achieved_at` に残す
- 習慣を削除しても実績の行は残し、未達成のものは `habits.deleted_at` を見て表示・判定から除く
- `created_at`・`achieved_at` は UTC で保存する。達成日として表示・比較するときは JST の日付に換算する
- 実績の削除は物理削除とする（ほかのテーブルから参照されないため）

---

## schema_migrations テーブル

適用済みのマイグレーションを管理する。アプリの起動時に作成し、`migrations/` のうち未適用のファイルだけをファイル名の順に適用する。

| カラム名 | 型 | 説明 |
|---|---|---|
| filename | TEXT | 主キー。適用したマイグレーションのファイル名 |
| applied_at | DATETIME | 適用日時 |
