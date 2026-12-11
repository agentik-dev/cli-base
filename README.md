# cli-base

cli-base is the pure Go standard-library foundation for fast, consistent, modern terminal CLIs.
Use it when building a new Go command-line tool or aligning an existing CLI to the shared surface contract.
Scaffold a starter CLI repository and run the interactive terminal UX showcase:

```sh
go run github.com/agentik-dev/cli-base/cmd/cli-new@latest init nodectl --module example.com/nodectl
go run github.com/agentik-dev/cli-base/cmd/clidemo@latest
```

Needs Go 1.27.4 on the standard library alone, with zero external dependencies.
Part of [agentik](https://github.com/agentik-dev): shared foundations and developer tooling.

## Why it exists

Every modern CLI needs the same surface mechanics: zero-connection help, predictable exit codes where `unknown` is never a pass, `--json` output that never alters the verdict, 4-tier color detection (`truecolor`, `256`, `16`, `none`) where `NO_COLOR` drops SGR bytes without losing a single fact, width-refitting Unicode tables, scrollback-safe DEC Mode 2026 live regions with Braille spinners and C1 traveling shimmer, interactive arrow-key menus that list flags off-TTY, `/dev/tty` target-name write confirmations, and copy-safe left-rail refusal cards.

`cli-base` provides those primitives once on 100% Go standard library (`go.mod` carries zero `require` lines), paired with AST and golden test guards (`cliguard`, `clitest`) and a project generator (`cmd/cli-new`) that creates a tested CLI repository in seconds.

## Packages

| Package | Role |
| --- | --- |
| `term` | Surface mode (`Screen`, `Plain`, `JSON`), 4-tier `ColorTier` & 9-token semantic palette, sealed 6-mark + light + connector `GlyphSet` with 1-col ASCII fallbacks, `TIOCGWINSZ` width ladder, `wcwidth` column measure, C1 raised-cosine `Shimmer`, and command-preserving line wrapping |
| `render` | Width-aware `Frame` & priority-shrinking `Table`, structural chrome (`HeaderBanner`, `SectionHeader`, `Rule`, `Badge`), quiet-by-default `Reading` & `EmptySection`, hierarchical `RenderTree`, `Strip` & `BubbleStrip`, `CoverLines`, `WaysAt`, and copy-safe `Refusal` left-accent cards |
| `live` | Scrollback-only `Live` region with DEC Mode 2026 synchronized redraws (`\033[?2026h`..`\033[?2026l`), cursor hide/restore safety, `ActiveWait`, bounded vs unbounded `BarMode` & `ByteProgress`, and structured NDJSON flow `Writer` / `Event` |
| `prompt` | Numbered `Menu` with off-TTY flag table (`Listed`), `--json` `Choice` payload, `UsedBar`, and pure byte-driven arrow-key `Selector` (`ReadKey`) |
| `cli` | `App` / `VerbSpec` dispatch frame with zero-connection `--help` and `version`, 4-outcome `Exits` (`0` OK, `1` Fail, `2` Usage, `3` Unknown), `Knob` (`flag > $ENV > default`) with `*fs.PathError` unwrapping, `/dev/tty` `ConfirmWriteTTY`, `EmitJSON`, and `SignalContext` |
| `buildinfo` | Link-stamped `Version`, `Commit`, `Built`, runtime `Go()`, and `Summary(toolName)` |
| `cliguard` | AST & repository test guards: `StdlibOnly`, `DirectRequires`, `GofmtClean`, `GofmtDirs`, `KnobRows`, `NoRetiredGlyphs`, `MarksRoute`, and `HermeticEnv` |
| `clitest` | `FakeTerminal`, multi-width golden snapshot runner (`CLI_SURFACE_GOLDEN=write`), `AssertColorCarriesNoFact`, `AssertPlainClean`, and `AssertSyncBalanced` |
| `cmd/clidemo` | Interactive and `--static` showcase across motion, status, install, reboot, refusal, and color-degradation scenes |
| `cmd/cli-new` | Starter CLI generator (`init <name> --module <mod> [--env-prefix <PFX>] [--dir <dir>]`) |

## Showcase and generator

Preview all components deterministically or live in your terminal:

```sh
make demo
go run ./cmd/clidemo --static --scene=all --tier=truecolor --width=80
go run ./cmd/clidemo --static --scene=status --width=60
go run ./cmd/clidemo --static --ascii --tier=none --width=80
go run ./cmd/clidemo --plain --width=80
```

Scaffold a new CLI repository with built-in `status`, `verify`, `apply`, `version`, and `cliguard` + `clitest` tests:

```sh
go run ./cmd/cli-new init vaultctl --module example.com/vaultctl --env-prefix VAULTCTL
```

## Verification

```sh
make check
```

`make check` enforces Go toolchain parity (`go1.27.4`), `gofmt`, cross-OS `go vet` (`darwin/arm64`, `linux/amd64`, `linux/arm64`), zero external dependencies (`stdlib`), zero em-dashes, public hygiene, full unit/property tests, and `cmd/clidemo` snapshot checks. Its `acceptance` gate runs the Gherkin scenarios under `features/` with godog, from the separate `acceptance/` module so the library keeps zero dependencies, and writes the Cucumber JSON report to `dist/acceptance-cucumber.json`. Its `trace` gate lints the features' tags when `agentik` is on PATH, against the spec store with the spec tool where `SPEC.md` exists and against the repo's ledger with the ledger tool otherwise, and skips where `agentik` is not on PATH.

## License

MIT; see [LICENSE](LICENSE).
