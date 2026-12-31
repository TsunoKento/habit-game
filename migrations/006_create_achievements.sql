CREATE TABLE achievements (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    type        TEXT     NOT NULL CHECK (type IN ('level', 'streak')),
    habit_id    INTEGER  REFERENCES habits(id),
    target      INTEGER  NOT NULL,
    reward      TEXT     NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    achieved_at DATETIME,
    CHECK ((type = 'streak') = (habit_id IS NOT NULL))
);
