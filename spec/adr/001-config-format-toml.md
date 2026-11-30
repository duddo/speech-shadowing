# ADR 001 — Config file format: TOML

Date: 2026-11-30 · Status: superseded by D75 (no config file) · Decision: D70

Kept for reference: if a config file is needed again, this reasoning still applies.

## Context

The config file holds only what's needed to start the app, before an admin
exists: listen address, public URL, data directory, SMTP settings (D65).
Everything else is set from the admin panel. The file is small, flat and
edited by hand by the operator.

## Options

- **INI**: simple, has comments. No real specification, so libraries parse it
  differently. All values are strings. Poor support for nesting and lists.
  Needs a library.
- **YAML**: good for deep nesting, which we don't need. Indentation-sensitive.
  Known traps: depending on the YAML version, `no` can be read as `false`, and
  `010` as an octal number. Needs a fairly large library.
- **JSON with comments**: not a standard. Go's `encoding/json` rejects
  comments, so it needs a library or a pre-processing step. Strict quoting
  and commas make hand editing error-prone.
- **TOML**: real specification; typed values (strings, numbers, booleans,
  lists); comments; sections (`[smtp]`). Common in Go tools. Needs one small
  library.

## Decision

TOML.

## Consequences

- One dependency for parsing, e.g. `github.com/BurntSushi/toml` or
  `github.com/pelletier/go-toml/v2`, to be chosen during implementation.
- The config path is passed on the command line.
- Durations are written as strings (e.g. `"30s"`), because TOML has no
  duration type.
