# 2026 CLI builder/scaffolding landscape vs. `pkg/forge`

Research date: 2026-07-29. Question: does an off-the-shelf tool now give the
`corey` CLI (Jira/Bitbucket) — and potentially `kit`/`confluence` — the same
convention `pkg/forge` hand-rolls, without hand-rolling it?

## What `pkg/forge` actually is (read from `~/repos/cli-forge`)

Five files, ~350 lines total: `app.go`, `help.go`, `output.go`, `spinner.go`,
`theme.go`. Confirmed by reading the source:

- **Theme** (`theme.go`): a `Theme` struct of `lipgloss.AdaptiveColor` fields
  (Primary/Secondary/Accent/Success/Warning/Error) + a bubbles `spinner.Spinner`,
  shared by all CLIs via `DefaultTheme()`.
- **Dual output** (`output.go`, `app.go`): a global `--json` flag flips an
  `OutputMode` (`Interactive`/`JSON`) stashed on the cobra context; handlers call
  `forge.OutputFrom(cmd)` and either call styled `Header/Info/Success/Warn` (stderr,
  suppressed in JSON mode) or `out.JSON(v)` (stdout). This is the piece that maps
  directly to "dual interactive/JSON output."
- **Spinner** (`spinner.go`): `out.Spin(title, fn)` runs `fn` under a
  bubbletea/bubbles spinner, degrading to no-spinner when not a TTY or in JSON mode.
- **Styled help** (`help.go`): a hand-written `SetHelpFunc` replacement for
  cobra's default template, themed with the same lipgloss styles.
- Scaffolding is a **Claude Code skill**, not a Go tool: `.claude/commands/new-cli.md`
  and `new-command.md` are prose instructions telling an agent which files/templates
  (`templates/cli/main.go.tmpl`, `templates/command/command.go.tmpl`) to copy and
  edit, then to register the new binary + brew formula in `.goreleaser.yaml` by hand.
- `cmd/kit` and `cmd/confluence` both instantiate via `forge.New(name, desc, forge.WithVersion(v))`,
  confirming both CLIs actually run through this layer today.
- `.goreleaser.yaml` builds both binaries (darwin/linux, amd64/arm64) and publishes
  two Homebrew formulae to `coreycoburn/homebrew-tap` — this part is untouched by
  anything below; goreleaser + the personal tap are out of scope for replacement.

Corey's stated complaint is specifically the theme/output/spinner wrapper — not
cobra, goreleaser, or the tap.

## charm.sh ecosystem

### `charmbracelet/fang` — the direct comparison

Verified via `gh api` against the live repo (not a blog aggregator):

- **1,928 stars, 43 forks**, `pushed_at` 2026-05-04, last commit activity April 2026.
- **v2.0.0 and v2.0.1 shipped March 9–11, 2026** — a genuine 2026 major release, not
  stale. ([release notes](https://github.com/charmbracelet/fang/releases/tag/v2.0.0))
- v2 changes, from the actual release notes: migrated to a `charm.land` vanity
  import path, moved to **Lip Gloss v2**, added **automatic terminal color-profile
  downsampling**, and — the piece that matters most here — **light/dark theme
  auto-detection** ("Light terminal? You get the light theme. Dark terminal? Dark
  theme," via `WithColorSchemeFunc`), plus fixed Windows VT/ANSI handling.
- README-confirmed feature set (fetched directly): fully styled help/usage pages,
  fully styled errors, automatic `--version` (build-info aware), a hidden `man`
  command (via `mango-cobra`), a `completion` subcommand for shell completions,
  built-in + custom themes, and silenced usage-after-error noise. Integration is
  one call: `fang.Execute(ctx, rootCmd, opts...)` wrapping an existing cobra app —
  no project scaffolding, no generator.
- **No JSON/machine-readable output support** — confirmed absent from the README.
  Fang only styles the human-facing surface (help, errors, theme); the
  interactive/JSON split `pkg/forge` provides via `OutputFrom(cmd)` has no fang
  equivalent. You'd still write that dispatch yourself.
- No spinner/progress primitive either — that's still bubbles/bubbletea territory,
  same as today.

**Net:** fang v2 now covers pieces (a), most of (d) (styled help, versioning, man
pages, completions) at a materially higher polish level than `help.go`'s
hand-written template, including the adaptive light/dark theming `theme.go` only
partially has (its `AdaptiveColor` fields still hand-set Light/Dark hex pairs
rather than deriving from a runtime scheme). It does **not** cover (b) JSON output
or (c) spinners — those pieces of `pkg/forge` would still need to exist, just
smaller (no more `help.go`, thinner `theme.go`).

### `charmbracelet/gum`

24,116 stars, actively maintained (`pushed_at` 2026-07-20; dependency-bump commits
through June 2026), but **last tagged release is v0.17.0, September 5, 2025** — no
2026 release. Gum is a shell-scriptable TUI-prompt binary (`gum choose`, `gum spin`,
`gum input`), not a Go library — irrelevant to `pkg/forge`'s in-process theme/output
model, and already used elsewhere in Corey's dotfiles (`bin/mt-tui.sh`) for its
actual purpose.

### `charmbracelet/crush`

26,934 stars, very active (`pushed_at` 2026-07-29, releasing every few days —
v0.87.0 on 2026-07-24). Per its own GitHub description: **"Glamourous agentic
coding for all"** — this is Charm's terminal AI coding agent (a Claude-Code-style
tool), not a CLI-scaffolding or app-building library. Zero relevance to this
decision beyond confirming Charm's 2026 engineering energy is going into agent
tooling, not a new CLI-app framework.

### Rest of the charmbracelet org (checked via org API, sorted by push recency)

Nothing else new and relevant: `catwalk`/`fantasy` (LLM-provider plumbing for
agents), `soft-serve` (git server), `pop` (terminal email), `bubbles`/`lipgloss`
(existing deps, both bumped in 2026 as part of fang v2's Lip Gloss v2 move) — no
new "meta" scaffolder from Charm.

## Broader Go landscape

| Tool | Stars | Latest activity (verified via `gh api`) |
|---|---|---|
| `spf13/cobra` | 44,336 | v1.10.2 released 2025-12-04; commits into July 2026, but no new theming/JSON/scaffolding feature — same stable request/response-flag core `pkg/forge` already wraps. |
| `spf13/cobra-cli` | 931 | Last push 2024-07-28 — **stale**, not a 2026 story. Bare boilerplate generator only (no theme/JSON/spinner). |
| `urfave/cli` (v3) | 24,176 | Real 2026 cadence — v3.7.0 (Mar), v3.8.0 (Mar), v3.9.0 (May), v3.10.0/.1 (Jun) — but no styling/JSON/scaffolding layer of its own; same category as cobra. |
| `alecthomas/kong` | 3,143 | Active weekly bugfix commits through July 2026, no styling/output-mode features — it's a struct-tag arg parser, different problem entirely. |

No project surfaced positions itself as a "create-cli for Go" meta-scaffolder
with baked-in styling+JSON+generator, in 2026 or otherwise. `cobra-cli` is the
closest fit to that job description and it's dormant.

## Cross-language, briefly (only where 2026 activity is real)

- **Rust — `clap`**: 16,588 stars, very active (`pushed_at` 2026-07-27, v4.6.4 on
  2026-07-21). Still just an argument parser + derive macros; no bundled
  theming/JSON convention layer of the kind `pkg/forge` provides. Not a meta tool.
- **TypeScript — `oclif`**: 9,570 stars, active (`pushed_at` 2026-07-25). Its whole
  pitch *is* the meta-scaffolder job (`oclif generate` scaffolds a plugin-based CLI
  with help/completions/JSON-flag conventions built in) — genuinely the closest
  analog to what `pkg/forge` + `/new-cli` do by hand, but it's Node-only, so not
  directly usable for a Go rewrite of `corey`.
- **TS — `unjs/citty`** (1,289 stars) and **`kazupon/gunshi`** (442 stars): both
  active in July 2026, both lightweight cobra-equivalents (command trees + args),
  neither bundles theming or a JSON-mode convention.
- **Python — `BrianPugh/cyclopts`**: 1,213 stars, active (`pushed_at` 2026-07-24),
  a real 2026 alternative to Typer/Click built on type hints with less boilerplate
  — but it's an argument-binding layer, not a styled-output/JSON-mode framework,
  and irrelevant to a Go decision regardless.

None of these change the Go-specific recommendation; included only because the
brief asked for a cross-language sanity check.

## Comparison against `pkg/forge`'s four pieces

| | (a) Theme/styling | (b) Interactive + JSON dual output | (c) Spinner/progress | (d) Cobra wrapping + scaffolding |
|---|---|---|---|---|
| **`pkg/forge` today** | Hand-rolled `Theme` struct, hand-set adaptive hex pairs | Hand-rolled `OutputMode`/`Output` + `--json` flag on context | Hand-rolled bubbletea spinner model | Hand-written help template; scaffolding is a Claude Code skill copying `.tmpl` files |
| **`fang` v2 (Mar 2026)** | Yes — styled help/errors, adaptive light/dark auto-theming, color downsampling | **No** — no JSON mode concept | No | Yes for polish (help, version, man pages, completions); **no scaffolding/generator** |
| **`gum`** | N/A (external prompt binary, not embeddable styling) | No | Yes, but as a shell tool, not an in-process API | No |
| **`cobra` / `urfave/cli` / `kong`** | No | No | No | Core command-tree parsing only; no styling or generator layer |
| **`cobra-cli`** | No | No | No | Bare boilerplate gen; stale since 2024 |
| **`oclif`** (Node, reference only) | Yes | Partial (structured JSON flag convention) | Yes | Yes — true meta-scaffolder, but wrong language |

## Recommendation

**Nothing in the Go ecosystem in 2026 fully replaces `pkg/forge` — but `fang` v2
is worth adopting for the pieces it now covers well, layered under a much
thinner remainder of `pkg/forge` rather than instead of it.**

Concretely, for the new `corey` CLI:

1. Use `fang.Execute()` over your cobra root command. It genuinely retires
   `help.go` (styled help/usage) and gives you better adaptive theming than
   `theme.go`'s hand-set Light/Dark pairs, plus `man`/completions/version handling
   you don't currently have at all.
2. Keep a small `pkg/forge`-equivalent (or trim `pkg/forge` itself) for exactly
   two things fang doesn't touch: the `--json`/`Interactive` output-mode split,
   and the `Spin()` helper. That's maybe 80–100 lines total, not 350 — a much
   smaller surface to maintain than today.
3. Scaffolding stays a Claude Code skill (`/new-cli`, `/new-command`) either way;
   no 2026 Go tool (cobra-cli is stale, nothing else claims the "meta" job) beats
   an agent following your own conventions file-by-file. `oclif` proves the
   category is worth wanting, but it's Node-only.

For `kit`/`confluence`: the same migration is low-risk and worth doing opportunistically
(swap `help.go` for `fang.Execute`, keep `output.go`/`spinner.go`), but it's not
urgent — nothing is currently broken, and the win is polish + less code to
maintain, not new capability you're missing today.

If Corey wants JSON output to eventually feel like a first-class fang concept
rather than a bolted-on flag, that's the one open gap worth watching for in
fang's next release — as of v2.0.1 (Mar 2026) it isn't there.

## Sources

- [`pkg/forge` source](file:///Users/ambio/repos/cli-forge/pkg/forge) — read directly: `app.go`, `output.go`, `theme.go`, `spinner.go`, `help.go`
- [`.goreleaser.yaml`](file:///Users/ambio/repos/cli-forge/.goreleaser.yaml), [`.claude/commands/new-cli.md`](file:///Users/ambio/repos/cli-forge/.claude/commands/new-cli.md), [`.claude/commands/new-command.md`](file:///Users/ambio/repos/cli-forge/.claude/commands/new-command.md)
- [charmbracelet/fang](https://github.com/charmbracelet/fang) — repo, README, [releases](https://github.com/charmbracelet/fang/releases), [v2.0.0 notes](https://github.com/charmbracelet/fang/releases/tag/v2.0.0), [v2.0.1 notes](https://github.com/charmbracelet/fang/releases/tag/v2.0.1), commit log — all via `gh api repos/charmbracelet/fang`
- [charmbracelet/gum](https://github.com/charmbracelet/gum) — repo + releases via `gh api`
- [charmbracelet/crush](https://github.com/charmbracelet/crush) — repo description + releases via `gh api`
- [charmbracelet org repo listing](https://github.com/orgs/charmbracelet/repositories) — via `gh api orgs/charmbracelet/repos`
- [spf13/cobra](https://github.com/spf13/cobra), [spf13/cobra-cli](https://github.com/spf13/cobra-cli), [urfave/cli](https://github.com/urfave/cli), [alecthomas/kong](https://github.com/alecthomas/kong) — repo + releases via `gh api`
- [clap-rs/clap](https://github.com/clap-rs/clap), [oclif/oclif](https://github.com/oclif/oclif), [unjs/citty](https://github.com/unjs/citty), [kazupon/gunshi](https://github.com/kazupon/gunshi), [BrianPugh/cyclopts](https://github.com/BrianPugh/cyclopts) — repo + releases via `gh api`
