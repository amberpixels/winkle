<p align="center">
  <img src="logo.svg" alt="winkle" width="456">
</p>

<div align="center">

### You were away. Here's what changed.

A Claude Code plugin that tells Claude what changed between turns: git, the time, and how long you were away.

[![Tag](https://img.shields.io/github/v/tag/amberpixels/winkle)](https://github.com/amberpixels/winkle/tags)
[![Go Version](https://img.shields.io/github/go-mod/go-version/amberpixels/winkle)](go.mod)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

</div>

---

Inside a session, Claude has no clock and cannot see git activity between prompts.
It doesn't know you committed, switched branches or came back after six hours.
winkle runs on every prompt and adds an `Environment update:` block when something is new, and nothing when nothing is.

Like Rip Van Winkle, Claude wakes up and learns what changed while it was out.

## Install

```sh
go install github.com/amberpixels/winkle/cmd/winkle@latest   # the binary the plugin runs
claude plugin marketplace add amberpixels/winkle
claude plugin install winkle@winkle
```

To update, rerun `go install` and `claude plugin marketplace update winkle`.

### From source

```sh
git clone https://github.com/amberpixels/winkle && cd winkle
just install                              # builds the binary the plugin runs, and `winkle` in $GOBIN
claude plugin marketplace add "$PWD"      # registers this clone as the marketplace: keep it in place
claude plugin install winkle@winkle
```

Rerun `just install` after pulling. The plugin calls the installed binary, so the next prompt picks up the rebuild.

## Quick Start

This is what Claude sees. You can run it by hand in any repo:

```sh
$ winkle news demo           # first Look in session "demo": a Full update
Environment update:
Git snapshot at prompt time (local, not fetched):
## main
Last commits:
bb76732 [ours ] Add the parser
Time: Tue 2026-12-08 15:04 CET

$ winkle news demo           # six hours and one teammate commit later
Environment update:
Git changed since the last snapshot (local, not fetched):
New commits (1):
9dc69b1 [other] Bump deps
Time: Tue 21:04 CET, 6h since your last message

$ winkle news demo           # nothing changed: nothing printed
$ winkle reset demo          # forget "demo", so its next Look prints in full again
```

Commits are marked `[ours ]` or `[other]` against the repo's `user.email` and `user.name`.

## Commands

| Command | What it does |
|---|---|
| `winkle news [session]` | Prints what changed since the session's last Look, or nothing. The plugin runs it on every prompt. |
| `winkle reset [session]` | Forgets what the session was shown, and prunes sessions idle for a week. The plugin runs it when a session starts, resumes, clears or compacts, because the earlier blocks may have been summarized away. |
| `winkle config [key [true\|false]]` | Reads the config, or writes one value. |
| `winkle version` | Prints the version. |

Without a session argument, `news` keeps no state and prints in full every time.

## Configuration

`~/.config/winkle/config.yaml` (or under `$XDG_CONFIG_HOME`) turns parts on and off. These are the defaults:

```yaml
git: true        # new commits, HEAD moves, branch switches, the working tree
time: true       # the date and time on the first Look, and gaps of 30 minutes or more
schedule: false  # read schedule.yaml: work hours, evenings, weekends, usual activities, vacations
```

```sh
winkle config                  # every key, its value, and whether the file or the default set it
winkle config schedule true    # write one value; the file's comments survive
```

A typo in the file logs to stderr and falls back to the defaults, so it never turns a part on.

### Schedule

With `schedule: true`, winkle reads your usual week from `~/.config/winkle/schedule.yaml` and the time line gains context: `Time: Thu 21:04 CET, evening, 6h since your last message, spanned: climbing`.
It also gives a heads-up 45 minutes before a usual departure.
Start from [`schedule.example.yaml`](schedule.example.yaml).
The labels describe habits and never claim you're away, because a user who is typing is evidently present.

## How It Works

winkle shells out to `git`: one `git status --porcelain=v2 --branch` per prompt, plus `git log` only when HEAD moved.
It never fetches and never touches the network.
What each session was last shown lives in `~/.claude/winkle/state/`, and the hooks always exit 0, so winkle can never block a prompt.
The Terms used in the code are defined in [`docs/glossary.md`](docs/glossary.md).

## Requirements

Go 1.26+, [just](https://github.com/casey/just) and git, plus Claude Code.

## License

[Apache 2.0](LICENSE) © [amberpixels](https://amberpixels.io)
