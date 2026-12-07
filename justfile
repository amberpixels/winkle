binary_name := "winkle"
cmd_dir     := "./cmd/winkle"
install_dir := env("HOME") / ".claude/winkle/bin"
# Stamped from plugin.json, so the CLI and the plugin report one release
version     := `sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' .claude-plugin/plugin.json`

standardgo := "github.com/amberpixels/standardgo/cmd/standardgo@latest"

# Default: list available commands
[private]
default:
    @just --list

# Build a dev binary into bin/ (gitignored)
[group('dev')]
build:
    go build -ldflags "-X main.version={{version}}" -o bin/{{binary_name}}-dev {{cmd_dir}}

# Build the binary into the slot the plugin's bin/winkle launcher runs,
# and into $GOBIN so a bare `winkle` in a terminal runs the same build
[group('dev')]
install: install-bin
    go install -ldflags "-X main.version={{version}}" {{cmd_dir}}

# Build only the binary the plugin's launcher runs (~/.claude/winkle/bin/winkle)
[group('dev')]
install-bin:
    @mkdir -p {{install_dir}}
    go build -ldflags "-X main.version={{version}}" -o {{install_dir}}/{{binary_name}} {{cmd_dir}}

# Lint with the standardgo ruleset
[group('check')]
lint:
    go run {{standardgo}} ./...

# Run the tests
[group('check')]
test *ARGS:
    go test {{ARGS}} ./...

# Time winkle news in a repo (default: this one): a Full update, and a silent Look. Needs hyperfine.
[group('check')]
bench repo=justfile_directory(): install-bin
    #!/usr/bin/env bash
    set -euo pipefail
    dir="$(mktemp -d)"
    trap 'rm -rf "$dir"' EXIT
    printf '{"cwd":"%s"}' "{{repo}}" > "$dir/full.json"
    printf '{"cwd":"%s","session_id":"bench"}' "{{repo}}" > "$dir/look.json"
    # Session files go to the temp HOME; the schedule still comes from the real config.
    export XDG_CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}" HOME="$dir"
    hyperfine -N --warmup 5 --input "$dir/full.json" -n "Full update" "{{install_dir}}/{{binary_name}} news"
    hyperfine -N --warmup 5 --input "$dir/look.json" -n "silent Look" "{{install_dir}}/{{binary_name}} news"

# Apply the linters' automatic fixes
[group('check')]
fix:
    go run {{standardgo}} ./... --fix
