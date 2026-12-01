# 06.04 — Command line

Status: done

One executable, `speech-shadowing` (D62, D75).

## Commands

```
speech-shadowing [serve] [--addr ADDR] [--data-dir DIR]
speech-shadowing admin-login [--data-dir DIR]
speech-shadowing version
speech-shadowing help
```

- **`serve`** (default when no command is given): runs the web server.
- **`admin-login`**: prints a single-use admin sign-in link, valid 15 minutes
  (D76, FR-ACC-20). Works while the server runs. Fails with a message if setup
  isn't finished. Without a public URL it prints only the path (D124).
- **`version`**: prints the version (e.g. `v1.0.0`), build date and commit.
- **`help`**: prints the commands and flags.

## Flags

| Flag | Default | Meaning |
|------|---------|---------|
| `--addr` | `127.0.0.1:8080` (D88) | Address to listen on. Local only by default; containers pass `0.0.0.0:8080`. |
| `--data-dir` | `./data` | Database, audio and temporary files (06.01). Created if missing. |

Nothing else is configured at start (D75); everything else is in the admin
panel.

## Start-up sequence (`serve`)

1. Create the data directory if missing; open the database.
2. Apply pending migrations (06.01).
3. Empty `tmp/` (left-overs from a crash).
4. If setup isn't finished: create the setup secret and log the setup path,
   e.g. `/setup/<secret>` (FR-ACC-16).
5. Start background workers: TTS queue, daily cleanup.
6. Listen.

## Shutdown

On `SIGINT` or `SIGTERM`: stop accepting new requests, let running requests
finish (e.g. an attempt being scored) for up to 30 s, stop the workers,
close the database (D89).

## Output

- Logs go to standard output (works with systemd, Podman and Docker).
  Go `log/slog`, text format, level info (D89).
- Logs never contain secrets except the setup path (FR-ACC-16) and the
  `admin-login` link, which is printed only to the terminal that ran the
  command. Watch out (D147): request logs must hide the token in
  `/auth/{token}` and the secret in `/setup/{secret}`.
- Exit codes: `0` success; `1` error (message on standard error); `2` invalid
  usage.
