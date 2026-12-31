---
name: verify-screens
description: >
  Verify habit-game in a real browser: start the app on a throwaway database,
  operate the screens with playwright-cli (done, settings, history,
  achievements), and check screenshots against the design rules and the spec.
  Use after changing templates, CSS, handlers or anything else that affects
  what a screen shows, when the user says "/verify-screens", "画面を確認して",
  "動作確認して", or when /review asks for it.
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
| Done | On `/`, press 「達成する」 for one habit other than 早起き, which the Streak achievement flow needs undone | Its name turns gray and its button is replaced by the text 「達成済み」, its streak is 1日連続, and the total EXP rises by its base EXP |
| History | Open `/history`, then the link of last month | At first the current month is bold and today's row has ○ for that habit and - for the others. Then last month is bold and its rows run from its last day to its 1st |
| Settings | On `/settings`, rename the habit already done, move some of its EXP to the third habit, leaving 早起き as it is (otherwise level 2 is reached before the Achieved flow, or not at all today), and press 「保存」 | 「保存しました」 appears, and the new values are still there after reopening the page |
| Settings error | Save with a total other than 100 | An error appears under the total, the typed values remain, and reopening the page shows the previously saved values |
| Achievements | On `/achievements`, add 総合レベル 2 with a reward, change the reward, and add one more and delete it | 「追加しました」, 「保存しました」 and 「削除しました」 appear in turn, and one achievement with the new reward is left under 未達成 |
| Achievement error | On `/achievements`, add one with the target 1 | 「すでに達成しています」 appears under the target, and the typed values remain |
| Streak achievement | On `/achievements`, choose 「早起き」の連続日数 as the condition and add one with the target 1, then press 「達成する」 for it on `/` | It is listed as 「「早起き」を1日連続で達成」 with 「現在 0日連続」. After the press, 「実績を達成しました: 「早起き」を1日連続で達成」 appears above the habits |
| Achieved | On `/`, press 「達成する」 until the total level is 2 | 「実績を達成しました: 総合 Lv.2 に到達（報酬: …）」 appears above the habits, and `/achievements` lists it under 達成済み with today's date |
| Delete a habit | On `/achievements`, add one for the streak of a habit other than 早起き with the target 2 (all are done today by now), then press 「削除」 for that habit on `/settings` | The dialog says that its unachieved achievements (1件) are hidden too. After accepting, the achievement is no longer on `/achievements` |

Then operate whatever the branch changed (`git diff origin/main...HEAD` and
uncommitted changes), taking the expected result from `docs/specification.md`.
If the branch changes the expected results in the table, the spec wins.

Useful selectors:

```bash
p click "getByRole('listitem').filter({ hasText: '早起き' }).getByRole('button', { name: '達成する' })"
p fill "input[name=exp_1]" 30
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
settings with the error, the achievements with both lists filled, and any
screen or state the branch changed. It is easiest to take them during step 2.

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
