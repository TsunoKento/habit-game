package db_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"habit-game/internal/db"
	"habit-game/migrations"
)

func TestOpen_CreatesTablesFromMigrations(t *testing.T) {
	migrations := fstest.MapFS{
		"001_initial_schema.sql": {
			Data: []byte(`CREATE TABLE IF NOT EXISTS habits (
				id          INTEGER PRIMARY KEY AUTOINCREMENT,
				name        TEXT NOT NULL,
				exp_per_done INTEGER NOT NULL,
				created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			);
			CREATE TABLE IF NOT EXISTS daily_records (
				id       INTEGER PRIMARY KEY AUTOINCREMENT,
				habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
				date     DATE NOT NULL,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE(habit_id, date)
			);`),
		},
	}

	conn, err := db.Open(":memory:", migrations)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	for _, table := range []string{"habits", "daily_records", "schema_migrations"} {
		var name string
		err := conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Errorf("table %q not found: %v", table, err)
		}
	}
}

func TestOpen_SkipsAlreadyAppliedMigrations(t *testing.T) {
	const dsn = "file:testskip?mode=memory&cache=shared"

	migrations1 := fstest.MapFS{
		"001_create.sql": {
			Data: []byte(`CREATE TABLE IF NOT EXISTS habits (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`),
		},
	}

	conn, err := db.Open(dsn, migrations1)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	defer conn.Close()

	// Apply migrations a second time on the same shared in-memory DB.
	// 001_create.sql should be skipped; only 002_noop.sql should be applied.
	migrations2 := fstest.MapFS{
		"001_create.sql": {
			Data: []byte(`CREATE TABLE IF NOT EXISTS habits (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`),
		},
		"002_noop.sql": {
			Data: []byte(`CREATE TABLE IF NOT EXISTS noop (id INTEGER PRIMARY KEY);`),
		},
	}

	conn2, err := db.Open(dsn, migrations2)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer conn2.Close()

	var count int
	if err := conn2.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 migration records, got %d", count)
	}
}

func TestOpen_SeedsInitialHabits(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	type habit struct {
		id         int
		name       string
		expPerDone int
	}
	want := []habit{
		{1, "早起き", 33},
		{2, "英語学習", 33},
		{3, "運動", 34},
	}

	rows, err := conn.Query(`SELECT id, name, exp_per_done FROM habits ORDER BY id`)
	if err != nil {
		t.Fatalf("query habits: %v", err)
	}
	defer rows.Close()

	var got []habit
	for rows.Next() {
		var h habit
		if err := rows.Scan(&h.id, &h.name, &h.expPerDone); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, h)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows error: %v", err)
	}

	if len(got) != len(want) {
		t.Fatalf("expected %d habits, got %d", len(want), len(got))
	}
	for i, w := range want {
		g := got[i]
		if g.id != w.id || g.name != w.name || g.expPerDone != w.expPerDone {
			t.Errorf("habit[%d]: got {%d, %q, %d}, want {%d, %q, %d}",
				i, g.id, g.name, g.expPerDone, w.id, w.name, w.expPerDone)
		}
	}
}

// TestOpen_SeedNotDuplicated verifies that running Open twice on the same DB
// does not insert duplicate habit rows. Idempotency is guaranteed by the
// migration system (each migration file is applied exactly once).
func TestOpen_SeedNotDuplicated(t *testing.T) {
	const dsn = "file:testseednodupe?mode=memory&cache=shared"

	conn1, err := db.Open(dsn, migrations.FS)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	defer conn1.Close()

	conn2, err := db.Open(dsn, migrations.FS)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer conn2.Close()

	var count int
	if err := conn2.QueryRow(`SELECT COUNT(*) FROM habits`).Scan(&count); err != nil {
		t.Fatalf("query habits: %v", err)
	}
	if count != 3 {
		t.Errorf("expected 3 habits after double Open, got %d", count)
	}
}

func TestOpen_Migration004_BackfillsExpEarned(t *testing.T) {
	// マイグレーション 001-003 のみで開き、旧スキーマ相当の daily_records を投入する。
	preFS := pickMigrations(t,
		"001_initial_schema.sql",
		"002_seed_habits.sql",
		"003_update_exp_per_done.sql",
	)

	const dsn = "file:testmig004?mode=memory&cache=shared"

	conn1, err := db.Open(dsn, preFS)
	if err != nil {
		t.Fatalf("first Open (pre-004): %v", err)
	}
	defer conn1.Close()

	// 旧スキーマでは exp_earned カラムが無いため、明示的に列を指定して投入する。
	if _, err := conn1.Exec(`INSERT INTO daily_records (habit_id, date) VALUES (1, '2026-01-01'), (3, '2026-01-02')`); err != nil {
		t.Fatalf("insert pre-data: %v", err)
	}

	// 全マイグレーション (004 含む) を適用して再オープン → backfill が走る。
	conn2, err := db.Open(dsn, migrations.FS)
	if err != nil {
		t.Fatalf("second Open (with 004): %v", err)
	}
	defer conn2.Close()

	rows, err := conn2.Query(`SELECT habit_id, exp_earned FROM daily_records ORDER BY habit_id`)
	if err != nil {
		t.Fatalf("query daily_records: %v", err)
	}
	defer rows.Close()

	got := map[int64]int{}
	for rows.Next() {
		var habitID int64
		var exp int
		if err := rows.Scan(&habitID, &exp); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got[habitID] = exp
	}
	if got[1] != 33 {
		t.Errorf("backfill: habit 1 exp_earned = %d, want 33", got[1])
	}
	if got[3] != 34 {
		t.Errorf("backfill: habit 3 exp_earned = %d, want 34", got[3])
	}
}

func TestOpen_CloseIsIdempotent(t *testing.T) {
	conn, err := db.Open(":memory:", fstest.MapFS{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	conn.Close()
	// Calling Close twice should not panic
	conn.Close()
}

func TestOpen_Migration006_AddsAchievementsAndKeepsExistingData(t *testing.T) {
	// 006 を適用する前の DB に、使用中のデータを用意する。
	preFS := pickMigrations(t,
		"001_initial_schema.sql",
		"002_seed_habits.sql",
		"003_update_exp_per_done.sql",
		"004_add_exp_earned_to_daily_records.sql",
		"005_add_deleted_at_to_habits.sql",
	)

	const dsn = "file:testmig006?mode=memory&cache=shared"

	conn1, err := db.Open(dsn, preFS)
	if err != nil {
		t.Fatalf("first Open (pre-006): %v", err)
	}
	defer conn1.Close()
	if _, err := conn1.Exec(`
		UPDATE habits SET name = '朝活', exp_per_done = 50 WHERE id = 1;
		UPDATE habits SET deleted_at = '2026-01-03 00:00:00' WHERE id = 2;
		INSERT INTO daily_records (habit_id, date, exp_earned) VALUES (1, '2026-01-01', 33), (2, '2026-01-02', 40);
	`); err != nil {
		t.Fatalf("insert pre-data: %v", err)
	}
	habitsBefore := dumpRows(t, conn1, `SELECT * FROM habits ORDER BY id`)
	recordsBefore := dumpRows(t, conn1, `SELECT * FROM daily_records ORDER BY id`)

	conn2, err := db.Open(dsn, migrations.FS)
	if err != nil {
		t.Fatalf("second Open (with 006): %v", err)
	}
	defer conn2.Close()

	if got := dumpRows(t, conn2, `SELECT * FROM achievements`); got != "" {
		t.Errorf("achievements = %q, want no rows", got)
	}
	if got := dumpRows(t, conn2, `SELECT * FROM habits ORDER BY id`); got != habitsBefore {
		t.Errorf("habits changed:\n got %s\nwant %s", got, habitsBefore)
	}
	if got := dumpRows(t, conn2, `SELECT * FROM daily_records ORDER BY id`); got != recordsBefore {
		t.Errorf("daily_records changed:\n got %s\nwant %s", got, recordsBefore)
	}
}

func TestOpen_AchievementsRejectInvalidTypeAndHabit(t *testing.T) {
	tests := []struct {
		name    string
		values  string
		wantErr bool
	}{
		{"総合レベル", `('level', NULL, 10, '')`, false},
		{"連続日数", `('streak', 1, 10, '')`, false},
		{"総合レベルに習慣がある", `('level', 1, 10, '')`, true},
		{"連続日数に習慣がない", `('streak', NULL, 10, '')`, true},
		{"連続日数の習慣が存在しない", `('streak', 99, 10, '')`, true},
		{"未知の条件", `('exp', NULL, 10, '')`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := db.Open(":memory:", migrations.FS)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()

			_, err = conn.Exec(`INSERT INTO achievements (type, habit_id, target, reward) VALUES ` + tt.values)
			if (err != nil) != tt.wantErr {
				t.Errorf("insert error = %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}

// dumpRows returns every value of the query result as text, one line per row.
func dumpRows(t *testing.T, conn *sql.DB, query string) string {
	t.Helper()
	rows, err := conn.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatalf("columns: %v", err)
	}
	var dump strings.Builder
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatalf("scan: %v", err)
		}
		fmt.Fprintln(&dump, values...)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows error: %v", err)
	}
	return dump.String()
}

// pickMigrations returns only the named migrations, for opening a database as
// it was before the later ones.
func pickMigrations(t *testing.T, names ...string) fstest.MapFS {
	t.Helper()
	picked := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		picked[name] = &fstest.MapFile{Data: data}
	}
	return picked
}
