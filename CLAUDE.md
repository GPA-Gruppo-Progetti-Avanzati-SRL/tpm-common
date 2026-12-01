# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`github.com/GPA-Gruppo-Progetti-Avanzati-SRL/tpm-common` is a standalone Go 1.19 library
of general-purpose utilities. It is consumed as a dependency by other `tpm-*` modules; it is
not an application and has no `main`. There is no build target — the deliverable is the
importable packages themselves. Keep the public API backward-compatible: a breaking change
here forces a coordinated bump in every downstream module.

## Commands

```bash
go build ./...              # compile-check everything
go vet ./...                # static checks
go test ./...               # run all tests
go test ./util/expression/  # test a single package
go test ./util -run TestIsNumeric   # run a single test by name
go generate ./lexer/...     # regenerate stringer output (needs `stringer` on PATH)
```

Tests use `testify` (`assert`/`require`) and live in external `_test` packages
(e.g. `package util_test`), so they exercise only the exported API. Some tests under
`util/testutil` and others read local config/data files via `fileutil.FindFileInClosestDirectory`
/ `FindFileInSubFolders`, which walk up/down from the working directory to locate fixtures —
run those tests from within their package directory so the search anchors correctly.

## Layout

- `util/` — the bulk of the library: one focused package (or a single top-level file) per
  concern. Top-level `util/*.go` files are all `package util` (strings, conv, slices, json,
  numeric, env, etc.); subdirectories are their own packages.
- `lexer/` — a generic Rob-Pike-style lexer (state-function machine). `lexer/ceLexer` is a
  concrete instantiation of it; downstream code uses the lexer to tokenize expression text.
- `test/` — shared on-disk fixtures used by file-manipulation tests.

## Architecture notes worth knowing before editing

**`util/expression`** is the most interconnected package and ties several others together.
It builds an evaluation `Context` (`NewContext`) over the `PaesslerAG/gval` + `jsonpath`
engines, registers the custom function library from `util/expression/funcs` (date/amount/
string/regex/json/base64/uuid helpers, exposed to expressions under names like `now`,
`amtAdd`, `substr`, `isDef`), and resolves `$`-style variables through `util/vars`. When you
add an expression function, register it in `funcs.Builtins()` and implement it in the
matching `funcs/*.go` file — the map wiring and the implementation are deliberately separate.

**Fixed-length and CSV file handling** (`util/fixedlengthfile` + `reader`/`writer`,
`util/textfile/csvreader`+`csvwriter`) are config-driven: a YAML/JSON field definition
(offset, length, alignment, pad character, discriminators) describes the record layout, and
the reader/writer packages interpret that config. Changing a layout usually means editing the
config structs in `types.go`/`config.go`, not the parsing loop.

**`util/promutil`** loads Prometheus metric definitions from embedded YAML (via
`embed.FS` + `util/fileutil.FindEmbeddedFiles`) keyed by the file's basename, and keeps a
package-level `registry`. Metric groups are configuration, not code — add a YAML file rather
than hand-registering collectors.

## Conventions to follow (match existing code)

- **Structured logging with a context constant.** Nearly every function that logs declares
  `const semLogContext = "<package>::<operation>"` at its top and threads it into every
  `zerolog` call: `log.Error().Err(err).Msg(semLogContext)`. Reuse this pattern in new code.
- **Functional options** for constructors: `type Option func(*T) error` with `WithXxx(...)`
  builders, consumed as a variadic `opts ...Option`. Used in `expression`, `vars`,
  `fileutil`, `promutil`, and others.
- **Config structs carry three tag sets** — `yaml`, `mapstructure`, and `json` — so the same
  struct loads from YAML, from a decoded map, and from JSON. Keep all three in sync when
  adding fields.
- Errors are wrapped/returned, logged at the point of failure with `semLogContext`, then
  propagated; callers decide severity.

## Dependency boundary (important)

This module is released independently and is depended on by other local `tpm-*` checkouts.
Do not edit those sibling modules from this repo. If a fix belongs in a dependency, describe
the exact change for a separate session in that repo rather than reaching outside this one.
