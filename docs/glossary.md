# Glossary

winkle's code, comments, commits and docs use these Terms as written, capitalized in prose.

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
| Launcher | `bin/winkle`, which runs the first binary it finds: the one `WINKLE_BIN` names, the one `just install` builds, or the one `go install` put in GOBIN. Finding none makes it exit 0 silently. |

A Session starts with a Reset, and its first Look prints a Full update.
Each later Look prints an Update, or nothing.
A clear or a compaction runs a Reset, and the cycle starts again.

