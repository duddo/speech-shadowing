# ADR 002 — SQLite driver: pure Go

Date: 2026-11-30 · Status: accepted · Decision: D71

## Context

The database is SQLite (05), for tens of users (D13). The app must deploy
both natively and in containers (D62), on the owner's hardware, and be easy to
build. The prototype used `github.com/mattn/go-sqlite3`, which links SQLite's
C library through CGO.

## Options

- **CGO driver** (`mattn/go-sqlite3`): the real SQLite C code; fastest; the
  most widely used. Needs a C compiler at build time. Cross-compiling (e.g.
  building on macOS for Linux) needs a cross C toolchain. The executable links
  dynamically against the C library unless extra flags are used.
- **Pure-Go, transpiled** (`modernc.org/sqlite`): SQLite's C code
  machine-translated to Go. No CGO. Somewhat slower; executable about 10 MB
  larger; follows new SQLite releases with a small delay.
- **Pure-Go, WebAssembly** (`github.com/ncruces/go-sqlite3`): SQLite compiled
  to WebAssembly and run by a Go runtime (wazero). No CGO either. Newer; a
  different API style besides `database/sql`.

## Decision

A pure-Go driver: `modernc.org/sqlite`.

## Consequences

- Builds with `CGO_ENABLED=0`: a static executable, simple cross-compiling,
  minimal container images, no C toolchain anywhere.
- The slower speed is irrelevant at the expected load.
- Same `database/sql` API as before. The driver name and the connection-string
  syntax for settings differ from `mattn/go-sqlite3`.
- Regardless of driver, the app must enable WAL mode, foreign keys and a busy
  timeout, and handle SQLite's single writer (e.g. serialise writes).
