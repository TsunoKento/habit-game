---
name: verify
description: >
  Verify habit-game in a real browser: start the app on a throwaway database,
  operate the screens with playwright-cli (done, undo, settings, history), and
  check screenshots against the design rules and the spec. Use after changing
  templates, CSS, handlers or anything else that affects what a screen shows,
  when the user says "/verify", "画面を確認して", "動作確認して", or when /review
  asks for it.
---

# Verify Skill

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
docker build -q --target runtime -t "$NAME" . &&
docker run -d --rm --name "$NAME" -p 127.0.0.1::8080 \
  -e DATABASE_DSN=/data/verify.db "$NAME"
curl -sS --retry 10 --retry-delay 1 --retry-all-errors -o /dev/null \
  -w '%{http_code}\n' "http://$(docker port "$NAME" 8080/tcp)/"
```

Do not use `docker compose` here: it mounts `./data`, which holds the user's
real records. This container has only an anonymous volume, which is deleted
with it. The database starts empty and the migrations add the three initial
habits. Docker picks a free port, so other worktrees are not affected.

If the build fails or the last command does not print `200`, look at
`docker logs "$NAME"`, then go to step 4 and report the failure.
