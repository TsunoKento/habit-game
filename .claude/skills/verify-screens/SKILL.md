---
name: verify-screens
description: >
  Verify habit-game in a real browser: start the app on a throwaway database,
  operate the screens with playwright-cli (done, undo, settings, history), and
  check screenshots against the design rules and the spec. Use after changing
  templates, CSS, handlers or anything else that affects what a screen shows,
  when the user says "/verify-screens", "画面を確認して", "動作確認して", or when /review
  asks for it.
---

# Verify Screens Skill

Check in a real browser what `httptest` cannot see: whether the screens work
when operated, and whether they look right. This skill only finds and reports
problems. Leave fixing them to the caller, so that a report always describes
the code as it was given.

Run every command from the root of the worktree being verified. Shell variables
do not survive between Bash calls, so set these at the top of each call that
needs them:

```bash
NAME="$(basename "$PWD")-verify"            # container, image and browser session
URL="http://$(docker port "$NAME" 8080/tcp)" # once the app is running
SHOTS=.playwright-cli/verify                 # git-ignored
p() { playwright-cli -s="$NAME" "$@"; }
```

---

## Instructions

### 1. Start the app on a throwaway database

```bash
docker rm -fv "$NAME" 2>/dev/null   # left over from an interrupted run
rm -rf .playwright-cli/verify       # old images could be mistaken for new
mkdir -p .playwright-cli/verify
docker build -q --target runtime -t "$NAME" . &&
docker run -d --name "$NAME" -p 127.0.0.1::8080 \
  -e DATABASE_DSN=/data/verify.db "$NAME"
curl -sS --retry 10 --retry-delay 1 --retry-all-errors -o /dev/null \
  -w '%{http_code}\n' "http://$(docker port "$NAME" 8080/tcp)/"
```

Do not use `docker compose` here: it mounts `./data`, which holds the user's
real records. This container has only an anonymous volume, which step 4 deletes
with it. The database starts empty and the migrations add the three initial
habits. Docker picks a free port, so other worktrees are not affected. Do not
add `--rm`: it would delete the logs of an app that fails to start.

If the build fails or the last command does not print `200`, look at
`docker logs "$NAME"`, then go to step 4 and report the failure.

### 2. Operate the screens

Open the browser at desktop width, the only target in the spec:

```bash
p open "$URL/" && p resize 1280 800
```

Go through the flows below. After each action, read the page with
`p --raw snapshot` and compare it with the expected result. Check `p console`
for errors at the same time: it is cleared each time a page loads. The 404 for
`/favicon.ico` is expected, because the app has none.

| Flow | Action | Expected |
|---|---|---|
| Done | On `/`, press 「達成する」 for one habit | Its button becomes 「取り消す」, its streak is 1日連続, and the total EXP rises by its base EXP |
| History | Open `/history`, then the link of last month | At first the current month is bold and today's row has ○ for that habit and - for the others. Then last month is bold and its rows run from its last day to its 1st |
| Undo | On `/`, press 「取り消す」 | The button, the streak and the total EXP return to what they were |
| Settings | On `/settings`, rename a habit, change the EXP values keeping the total at 100, and press 「保存」 | 「保存しました」 appears, and the new values are still there after reopening the page |
| Settings error | Save with a total other than 100 | An error appears under the total, the typed values remain, and reopening the page shows the previously saved values |

Then operate whatever the branch changed (`git diff origin/main...HEAD` and
uncommitted changes), taking the expected result from `docs/specification.md`.
If the branch changes the expected results in the table, the spec wins.

Useful selectors:

```bash
p click "getByRole('listitem').filter({ hasText: '早起き' }).getByRole('button', { name: '達成する' })"
p fill "input[name=exp_1]" 40
```

- 「削除」 opens a confirm dialog: answer it with `p dialog-accept`.
- The initial habits are created today, so past days are blank in the history
  and `/days/{past date}` shows 「習慣がありません」. That is correct.

To check a past day with habits on it, or a streak over several days, move the
creation date of the habits back. The image has no `sqlite3`, so edit a copy on
the host. The port changes on restart, so set `URL` again afterwards:

```bash
DB=.playwright-cli/verify/verify.db
docker stop "$NAME" && docker cp "$NAME:/data/verify.db" "$DB" &&
sqlite3 "$DB" "UPDATE habits SET created_at = datetime('now', '-10 days')" &&
chmod 666 "$DB" &&   # the copy keeps the host's owner, and the app must write to it
docker cp "$DB" "$NAME:/data/verify.db" && docker start "$NAME"
```

At the end, check `docker logs "$NAME"` for failures that did not reach the
screen.

### 3. Look at the screens

Take a screenshot of each screen in the state that shows the most: the
dashboard with one habit done, the history, the settings after saving, the
settings with the error, and any screen or state the branch changed. It is
easiest to take them during step 2.

```bash
p mousemove 0 0   # otherwise the button just clicked shows its hover color
p screenshot --full-page --filename="$SHOTS/dashboard.png"
```

Open every image with the Read tool and compare it with:

- 「フロントエンドデザイン方針」 in `CLAUDE.md`: layout, colors, typography
- 「画面要件」 in `docs/specification.md`: every item listed for the screen is
  there

Also look for what no rule spells out: misaligned columns, overlapping or cut
off text, uneven spacing. When a color or size is hard to judge by eye, read
the computed value:

```bash
p --raw eval "() => getComputedStyle(document.querySelector('.habit-name')).color"
```

### 4. Clean up

Always do this, also when an earlier step failed or was cut short:

```bash
playwright-cli -s="$NAME" close
docker rm -fv "$NAME"      # deletes the database volume too
docker image rm "$NAME"
rm -f .playwright-cli/verify/verify.db   # the copy made for past days, if any
```

Name the session and container as above. `playwright-cli close-all` and
`docker compose down` would also stop what the user or another worktree is
running. Write the paths to delete literally, as above: a path built from a
variable or a command cannot be checked before it is deleted. Keep the
screenshots: the report refers to them.

### 5. Report

```markdown
## 検証結果: {問題なし / 問題あり {n} 件 / 検証できず}

### 確認した項目
- {flow or screen}: {what was seen}

### 見つかった問題
- {screen}: {what happens} / 期待: {expected, and the rule or spec section}
  - {このブランチによるもの / 以前からあるもの}
  - スクリーンショット: {path}

### 確認していない項目
- {item}: {reason}
```

- List as checked only what was operated or seen in this run.
- `git diff --merge-base origin/main` on the file involved tells whether the
  branch caused a problem. Report older problems too, but keep them apart, so
  that they do not hold up the branch.
- Always fill in the last section. Recording on a past day, for example, is not
  covered by the flows above unless the branch changed it.
