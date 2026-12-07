# winkle

A private Claude Code plugin that tells Claude what changed since the last turn.
Inside a session Claude has no clock and no view of git activity between prompts, so winkle adds an `Environment update:` block to a prompt when something is new:

```
Environment update:
Git changed since the last snapshot (local, not fetched):
New commits (2):
a1b2c3d [ours ] Add schedule parsing
d4e5f6a [other] Bump deps
Time: Tue 21:04 EET, evening, 6h since your last message, spanned: climbing
```

It prints nothing when nothing changed, because an identical block on every prompt buries the one that differs.

## Glossary

Code, comments, commits and tasks use these Terms as written, capitalized in prose.

| Term | What it is |
|---|---|
| Update | The block `winkle news` prints, headed `Environment update:`. It holds a Git part and a Time part, each only when it has something new. |
| Look | One `winkle news` run. A Look with a Session saves its Session file, whether it printed or not. |
| Full update | What a Look prints when the Session has no saved state: the Git part's status and last 3 commits, and the Time part with the date and Day tags. It happens on a session's first prompt, after a Reset, and on every Look without a Session. |
| Session | A Claude Code session, or a manual one named by the argument (`winkle news t1`). Each Session has one Session file. |
| Session file | `~/.claude/winkle/state/<session>.json`: what the Session was last shown. |
| Reset | Deleting a Session file, so the next Look prints a Full update. `winkle reset` runs it. |
| Prune | Deleting Session files untouched for 7 days. Every Reset prunes. |
| Git part | The Update's git lines: a Full update, or what changed since the last Look: new commits, a moved HEAD (`HEAD is now at` after an unborn one), a branch switch (`Switched from main to feat.`), the working tree. A status block over 12 lines ends with `... and N more`. Built by `internal/gitdelta`. |
| Snapshot | A repo's HEAD and status lines as of the last Look, stored in the Session file under the Repo key. |
| Repo key | A repo's top-level directory, found by walking up to `.git`. |
| Ours / Other | The mark on a commit line (`[ours ]`, `[other]`): whether the author matches the repo's git identity. |
| Time part | The Update's one `Time:` line. Built by `internal/timeline`. |
| Config | `~/.config/winkle/config.yaml`: which parts are on. By default the Git part and the plain Time part (date, time, zone, Gaps) are on, and the Schedule is off. `winkle config` reads and writes it. |
| Trigger | A reason the Time part prints: the first Look, a Period change, a Gap, or a Departure. |
| Period | The usual-week label for a moment: early, work hours, evening, late night, weekend, day off, weekday, vacation, `usual <Block>`, or `weekend, usual <Block>`. |
| Day tag | `<name> day`, from a Block whose Time of day is `unset`. It prints only on a Time part that carries the date. |
| Schedule | The usual week, read from `~/.config/winkle/` only when the Config sets `schedule: true`. The Weekly schedule is `schedule.yaml`. The Today schedule is `schedule.today.yaml`, which wins when it was written today. |
| Block | A usual activity on some days, with an Away window, a Time of day, or both. |
| Away window | `away: "HH:MM-HH:MM"`: when the user is usually away for a Block. |
| Time of day | `when: morning\|afternoon\|evening\|unset`: a rough window, used only to explain a Gap. `unset` gives a Day tag instead. |
| Gap | 30 minutes or more since the previous Look. The Time part names the Blocks the Gap spanned. |
| Departure | The start of a Block's Away window, announced once within the Lead (45 minutes) before it, even when the Lead begins the day before. Departures due together print in one clause. |
| Vacation | A date range in which the Period is `vacation` and no Departure is announced. |
| Launcher | `bin/winkle`, which runs the binary that `just install` builds, or the one `WINKLE_BIN` names. Anything but an executable file makes it exit 0 silently. |

Lifecycle: Reset → Look (Full update) → Look (Update, or nothing) → … → Reset on clear or compact.

## What it reports

- **Git part**, per repo: a Full update on the first Look, then only new commits, a moved HEAD, or a changed working tree. Commit lines are marked Ours or Other against the repo's `user.email` and `user.name`.
- **Time part**: the date, time and zone on the first Look, then a line after a Gap. With the Schedule on, it also carries the Period and Day tags, prints on a Period change and within the Lead before a Departure, and names the Blocks a Gap spanned.

## Config

`~/.config/winkle/config.yaml` (or `$XDG_CONFIG_HOME/winkle/config.yaml`) turns parts on and off. Without the file, the defaults apply:

```yaml
git: true        # the Git part
time: true       # the Time part: date, time, zone, Gaps
schedule: false  # read schedule.yaml: Periods, Day tags, Departures, spanned Blocks, Vacations
```

A key left out keeps its default. An unknown key logs to stderr and falls back to the defaults, so a typo never turns a part on. See [`config.example.yaml`](config.example.yaml).

Read and change it from the terminal:

```sh
winkle config                  # every key, its value, and whether the file or the default set it
winkle config schedule         # one value: true or false
winkle config schedule true    # write one value, creating the file if needed
```

A write changes only that key's value and keeps the file's comments. An unknown key or a value other than `true` or `false` exits 1.

## Commands

- `winkle news [session]` runs a Look: it prints the Update, or nothing. The plugin runs it on every prompt (`UserPromptSubmit`).
- `winkle reset [session]` runs a Reset, so the Session's next Look prints a Full update, and a Prune. The plugin runs it when a session starts, resumes, clears or compacts (`SessionStart`), because the earlier prints may have been summarized away.
- `winkle config [key [true|false]]` reads the Config, or writes one value (see [Config](#config)).
- `winkle version` prints the version.

## Schedule

The Schedule is off by default. Set `schedule: true` in the Config to use it.
The usual week lives in `~/.config/winkle/schedule.yaml` (or `$XDG_CONFIG_HOME/winkle/`), never in this repo.
Start from [`schedule.example.yaml`](schedule.example.yaml).
A `schedule.today.yaml` beside it wins when it was written today, for a future calendar sync.

## Install

Once, register this checkout as the `winkle` marketplace and install the plugin from it:

```sh
claude plugin marketplace add /path/to/winkle
claude plugin install winkle@winkle
```

Then, after every change:

```sh
just install
```

It builds the binary twice: into `~/.claude/winkle/bin/winkle`, which the plugin's Launcher (`bin/winkle`) runs, and with `go install` into `$GOBIN`, so a bare `winkle` in a terminal runs the same build.

Run by hand in a repo to see what Claude would get:

```sh
winkle news            # no Session: a Full update every time
winkle news t1         # Session t1: a second Look prints nothing until something changes
winkle reset t1        # Reset t1, so its next Look prints a Full update
```

## Develop

`just test`, `just lint` (standardgo), and `just bench [repo]` (needs `hyperfine`).
Session files live in `~/.claude/winkle/state/<session id>.json`.

## License

[Apache License 2.0](LICENSE).
