# Operator guide

How to install, run, put online and upgrade Speech Shadowing.

The app is in development: this guide covers what works in the current
version, and grows with the app.

- [Requirements](#requirements)
- [Native install](#native-install)
- [Container install](#container-install)
- [Command line](#command-line)
- [Put the app online](#put-the-app-online)
- [Set up](#set-up)
- [Public URL and email](#public-url-and-email)
- [Admin sign-in from the command line](#admin-sign-in-from-the-command-line)
- [Speech engines](#speech-engines)
- [Logs and health](#logs-and-health)
- [Upgrade](#upgrade)

## Requirements

- A Linux machine, amd64 or arm64. No GPU is needed: the app and its speech
  engines run on a CPU (the reference machine is an Intel N100).
- For a native install: systemd, `curl`, `sudo`, and one of the package
  managers apt, dnf, pacman or zypper, to install ffmpeg.
- For a container install: Podman or Docker.
- To put the app online: a domain managed by Cloudflare, for
  [Cloudflare Tunnel](#put-the-app-online).

## Native install

The install script installs the app as a systemd service. As a user with
`sudo`:

```sh
curl -fsSL https://github.com/duddo/speech-shadowing/releases/latest/download/install.sh | sudo bash
```

To read the script before running it, download it, read it, then run it:

```sh
curl -fsSLO https://github.com/duddo/speech-shadowing/releases/latest/download/install.sh
less install.sh
sudo bash install.sh
```

The release's `SHA256SUMS` file lists the script too. To check the download
against it:

```sh
curl -fsSLO https://github.com/duddo/speech-shadowing/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
```

To install a given release instead of the latest, take the script from that
release and pass its tag:

```sh
curl -fsSL https://github.com/duddo/speech-shadowing/releases/download/v1.2.3/install.sh | sudo bash -s -- v1.2.3
```

### What the script does

1. Checks the system: Linux, root, systemd, `curl`, and the architecture.
2. Downloads the release and checks every file against the release's
   SHA-256 checksums.
3. Installs ffmpeg with the system's package manager, if it's missing. An
   ffmpeg already installed is kept.
4. Checks that ffmpeg can encode MP3 (libmp3lame) and decode AAC, the audio
   of Safari's recordings. If not, it stops: see
   [Troubleshooting](#troubleshooting).
5. Creates the `speech-shadowing` system user and the data directory.
6. Installs the executable and the systemd unit, then enables and starts the
   service.

It doesn't install speech engines: see [Speech engines](#speech-engines).

| Path | What |
|------|------|
| `/usr/local/bin/speech-shadowing` | The executable. |
| `/etc/systemd/system/speech-shadowing.service` | The systemd unit. |
| `/var/lib/speech-shadowing` | The data directory: the database (`speech-shadowing.db`), reference audio (`audio/`) and temporary files (`tmp/`). Readable only by the `speech-shadowing` user. |
| `/usr/local/share/doc/speech-shadowing` | `LICENSE` and `NOTICE`. |

The service runs as the `speech-shadowing` user and listens on
`127.0.0.1:8080`. It may write only to its data directory.

The script overwrites the unit on every run. To change it, use a drop-in,
which survives upgrades:

```sh
sudo systemctl edit speech-shadowing
```

### Troubleshooting

- **ffmpeg can't encode MP3 or decode AAC.** Some distributions ship a
  reduced ffmpeg. Install a full build, e.g. on Fedora the `ffmpeg` package
  from [RPM Fusion](https://rpmfusion.org), then run the script again: it
  keeps the ffmpeg already installed.
- **ffmpeg can't be installed on CentOS, RHEL, AlmaLinux or Rocky Linux.**
  ffmpeg comes from [EPEL](https://docs.fedoraproject.org/en-US/epel/getting-started/)
  there. Enable it, then run the script again.
- **In an LXC container (e.g. Proxmox), the service fails with
  `status=226/NAMESPACE`.** The unit's sandboxing needs the container's
  *nesting* feature. In Proxmox: the container's Options, Features, Nesting.

## Container install

The image `ghcr.io/duddo/speech-shadowing` holds the app and ffmpeg. Each
release has an image tagged with its version, e.g. `v1.2.3`; `latest` is the
latest release. The commands below use Podman. Docker takes the same
commands with `docker` instead of `podman`, except where this guide says
otherwise.

### The app alone

```sh
podman run -d --name speech-shadowing --restart always \
  -p 127.0.0.1:8080:8080 -v speech-shadowing-data:/data \
  ghcr.io/duddo/speech-shadowing:latest
```

- The app's data is in the volume `speech-shadowing-data`, mounted on
  `/data`.
- The port is published on `127.0.0.1` only: see
  [Put the app online](#put-the-app-online).
- To use another port of the host, change the first number, e.g.
  `-p 127.0.0.1:9090:8080`.

### The app with speech engines

[`deploy/compose.yaml`](../deploy/compose.yaml) runs the app with two
OpenAI-compatible speech engines:

- `stt`: the [whisper.cpp](https://github.com/ggml-org/whisper.cpp) server
  with the `small.en` model, for speech-to-text;
- `tts`: [Kokoro-FastAPI](https://github.com/remsky/Kokoro-FastAPI), for
  text-to-speech.

The engines publish no port: only the app reaches them, on the compose
network, so voices never leave the machine.

`podman compose` runs a compose provider, which must be installed:
`podman-compose` or Docker Compose. Then, in an empty folder:

```sh
curl -fsSLO https://raw.githubusercontent.com/duddo/speech-shadowing/main/deploy/compose.yaml
podman compose up -d
```

- The first start downloads the whisper model (about 500 MB) into a volume.
  Its log shows no progress until the end.
- On arm64, edit the `stt` image's tag first: `main-arm64` instead of
  `main`.
- To run a given release of the app instead of the latest:
  `SPEECH_SHADOWING_VERSION=v1.2.3 podman compose up -d`.
- The volumes are `speech-shadowing_app-data` (the app's data) and
  `speech-shadowing_stt-models` (the whisper model).

### Start after a reboot

The containers above have the restart policy `always`. Docker starts them
again after a reboot. Podman has no daemon: it starts them at boot only with
the `podman-restart` service enabled.

- Containers run with `sudo podman`:

  ```sh
  sudo systemctl enable podman-restart.service
  ```

- Containers run by your user (rootless Podman): enable the service for your
  user, and let your user's services run without a login:

  ```sh
  systemctl --user enable podman-restart.service
  sudo loginctl enable-linger "$USER"
  ```

## Command line

```
speech-shadowing [serve] [--addr ADDR] [--data-dir DIR]
speech-shadowing admin-login [--data-dir DIR]
speech-shadowing version
speech-shadowing help
```

- `serve` runs the web server. It's the default command.
- `admin-login` prints a sign-in link for the admin: see
  [Admin sign-in from the command line](#admin-sign-in-from-the-command-line).
- `version` prints the version, the commit and the build date.
- `help` prints the commands and flags.

| Flag | Default | Meaning |
|------|---------|---------|
| `--addr` | `127.0.0.1:8080` | Address to listen on (`serve`). |
| `--data-dir` | `./data` | Data directory (`serve`, `admin-login`). `serve` creates it if missing. |

Nothing else is configured at start: no config file, no environment
variables.

The native unit runs
`serve --addr 127.0.0.1:8080 --data-dir /var/lib/speech-shadowing`. To listen
on another port, override the command in a drop-in
(`sudo systemctl edit speech-shadowing`):

```ini
[Service]
ExecStart=
ExecStart=/usr/local/bin/speech-shadowing serve --addr 127.0.0.1:9090 --data-dir /var/lib/speech-shadowing
```

The empty `ExecStart=` clears the unit's own command. A data directory
elsewhere must also be listed in `ReadWritePaths=`, and belong to the
`speech-shadowing` user with mode `700`.

The image runs `serve --addr 0.0.0.0:8080 --data-dir /data`: inside a
container the app must listen on every interface. Choose the host's address
and port with `-p` instead.

## Put the app online

The app speaks plain HTTP. HTTPS comes from the edge in front of it:
[Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/).
`cloudflared` runs on the app's machine and connects out to Cloudflare, so no
port is opened on the router.

1. Add your domain to Cloudflare.
2. Create a tunnel in Cloudflare's dashboard, and install `cloudflared` on
   the app's machine with the command the dashboard shows. Cloudflare's guide:
   [Create a tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/get-started/create-remote-tunnel/).
3. Add a published application route to the tunnel: a hostname, e.g.
   `shadowing.example.org`, and the service URL `http://127.0.0.1:8080`.
   Write `127.0.0.1`, not `localhost`, which may mean the IPv6 address the
   app doesn't listen on.

### Don't expose the app's port

Reach the app only through Cloudflare. Keep it on `127.0.0.1`: the default
`--addr` natively, and `-p 127.0.0.1:...` for containers.

The app takes the visitor's IP address from the `CF-Connecting-IP` header
that Cloudflare adds, and always trusts it. It uses the address only to limit
sign-in requests per IP. Anyone who reaches the port directly can fake the
header and get around that limit.

With a reverse proxy other than Cloudflare, make the proxy remove
`CF-Connecting-IP` from incoming requests.

### Cloudflare features to keep off

Check that these are off for the app's domain. They set cookies or inject
scripts into the pages:

- **Bot Fight Mode**: sets the `__cf_bm` cookie. The app sets no cookie on a
  visitor until they start an exercise.
- **Web Analytics**: injects a tracking script. The app has no analytics.
- **Email Address Obfuscation**: rewrites pages and injects a script.
- **Rocket Loader**: rewrites how pages load their scripts.

## Set up

A new install starts in setup mode: every page shows "Setup in progress"
until you create the admin account. There is one admin.

1. Put the app online first (see above): set up on the address people will
   use, because you stay signed in only on the address where you set up.
2. Find the setup path in the log, in the last line that mentions it:

   ```sh
   # Native
   journalctl -u speech-shadowing | grep 'setup path' | tail -1
   # Container
   podman logs speech-shadowing 2>&1 | grep 'setup path' | tail -1
   # Compose
   podman compose logs app | grep 'setup path' | tail -1
   ```

   The line ends with the path, e.g.
   `path=/setup/IZGOTCEFF6VVGUW45OHVML27FA`.
3. Open the path on the app's address, e.g.
   `https://shadowing.example.org/setup/IZGOTCEFF6VVGUW45OHVML27FA`.
4. Enter the admin's email address and press **Create admin**. No email is
   sent: you're signed in at once, and the app shows the settings page.

The setup path changes at every start until setup is done, so take it from
the latest start. Anyone with the path can become the admin: don't share it.
Once the admin exists, the path stops working, and the log no longer shows
one.

## Public URL and email

The app sends emails for sign-in links and invitations. Until the public URL
is set and a test email succeeds, both are disabled, and a banner on the
admin pages says so. Configure them in **Admin → Settings**.

1. **General**: the public URL, the address people use, e.g.
   `https://shadowing.example.org`. Links in emails start with it.
2. **Email (SMTP)**: the server of an email provider. Any provider that
   offers SMTP works.
   - **Security**: STARTTLS (usually port 587) or TLS (usually port 465), as
     the provider says. Unencrypted SMTP isn't offered.
   - **User name** and **password**: from the provider. Leave the user name
     empty if the server needs none.
   - **Sender address**: the address emails come from, with the name
     "Speech Shadowing". Use a no-reply address on your own domain, e.g.
     `no-reply@example.org`: no mailbox is needed, since the emails ask mail
     apps not to send automatic replies.
3. Press **Send test email**. It goes to the admin's address. If it fails,
   the page says why.

Saving the email settings again turns email off until a new test succeeds.

The SMTP password is stored in the database in readable form, since it must
be sent to the provider. The data directory is readable only by the app's
user: keep it that way, and in backups too.

## Authors

Authors write exercises; each manages only their own, and the admin manages
all of them. Invite them in **Admin → Accounts**, once email works:

- **Invite an author**: enter their email. They get an email with a link,
  valid for 7 days (the invitation parameter). Signing in with it accepts
  the terms for authors. If the email fails, the page says why: the account
  is listed, and **Resend invitation** tries again with a new link.
- **Revoke**: the author is signed out and can't sign in. Their exercises
  stay as they are, and only the admin manages them. On an invitation not
  yet used, Revoke cancels it.
- **Reinstate**: a revoked author is active again and manages their
  exercises again. They sign in from the **Sign in** page.
- **Delete**: removes a revoked account, only if it has no exercises.

There is one admin, the account created at setup; it can't be revoked or
deleted.

## Admin sign-in from the command line

Authors and the admin sign in with a link sent by email. If the admin can't,
e.g. because email stopped working, `admin-login` prints a sign-in link for
the admin. Run it on the app's machine while the app runs, as the app's
user, with the app's data directory:

```sh
# Native
sudo -u speech-shadowing speech-shadowing admin-login --data-dir /var/lib/speech-shadowing
# Container
podman exec speech-shadowing speech-shadowing admin-login --data-dir /data
# Compose
podman compose exec app speech-shadowing admin-login --data-dir /data
```

The data directory is readable only by the app's user, so other users can't
run the command. Inside the container, commands already run as that user.

Open the link in any browser and press **Sign in**. The link works once,
within 15 minutes (**Admin → Settings → Parameters**, "Recovery link
validity"). If the public URL isn't set, the command prints only the path,
e.g. `/auth/IZGOTCEFF6VVGUW45OHVML27FA`: open it on the app's address.

Anyone with the link can sign in as the admin until it's used or expires:
don't share it. The link appears only in the terminal, never in the logs.
The log records its use: `signed in with a link purpose=recovery`. A new
link, from the command or from the sign-in page, replaces the admin's
previous unused one.

## Speech engines

The app uses two speech engines, each an HTTP server with the
OpenAI-compatible API:

- **speech-to-text** (STT), for scoring learners' recordings, on
  `/v1/audio/transcriptions`. The reference is the
  [whisper.cpp](https://github.com/ggml-org/whisper.cpp) server with the
  `small.en` model.
- **text-to-speech** (TTS), for the exercises' reference audio, on
  `/v1/audio/speech`. The reference is
  [Kokoro-FastAPI](https://github.com/remsky/Kokoro-FastAPI).

Any other server with the same API works too. Run speech-to-text on a
machine you control, never on a cloud service: it would send learners'
voices to a third party.

### Next to a native install

[`deploy/engines/compose.yaml`](../deploy/engines/compose.yaml) runs the two
engines alone, as containers on the app's machine. It needs Podman or Docker
and a compose provider, as in
[The app with speech engines](#the-app-with-speech-engines). The engines
publish their ports on `127.0.0.1` only, so only the app's machine reaches
them. In an empty folder:

```sh
curl -fsSLO https://raw.githubusercontent.com/duddo/speech-shadowing/main/deploy/engines/compose.yaml
podman compose up -d
```

- The first start downloads the whisper model (about 500 MB) into a volume.
  Its log shows no progress until the end: `podman compose logs -f stt`.
- On arm64, edit the `stt` image's tag first: `main-arm64` instead of
  `main`.
- To start them after a reboot, see [Start after a reboot](#start-after-a-reboot).

With the [compose example](#the-app-with-speech-engines) the engines already
run next to the app.

### Settings

In **Admin → Settings**:

| Field | Native install | Compose example |
|-------|----------------|-----------------|
| Speech-to-text: server URL | `http://127.0.0.1:8000` | `http://stt:8000` |
| Speech-to-text: model | `small.en` | `small.en` |
| Voices: server URL | `http://127.0.0.1:9000` | `http://tts:8880` |
| Voices: model | `kokoro` | `kokoro` |

The server URL is the server's base address: the app adds the
`/v1/audio/...` path. The whisper.cpp server uses the model it started with
and ignores the model field.

Each of the four voices has its own server, model and voice id, so voices
can come from different engines. Kokoro's voice ids:

| Voice | Voice id |
|-------|----------|
| British female | `bf_emma` |
| British male | `bm_george` |
| American female | `af_heart` |
| American male | `am_michael` |

The API key is optional: for a server that needs one, the app sends it as a
Bearer token. Like the SMTP password, it is stored in the database in
readable form. Leave the field empty to keep the stored key.

### Test the engines

Each engine has a **Test** button under its settings. Tests use the saved
settings.

- **Speech-to-text**: choose a recording as a WAV file. The page shows the
  transcript, the length of the recording, and how long the server took.
  To make a WAV file from another recording:
  `ffmpeg -i recording.m4a -ac 1 -ar 16000 sample.wav`.
- **Voices**: choose a voice and enter a text. The page shows a player, the
  length of the audio, and how long the server took. In most browsers the
  player's menu saves the audio as a WAV file, to test speech-to-text with.

The times show whether the machine is fast enough. The goals: a recording of
10 seconds transcribed within 10 seconds, and a segment's audio generated
within 30 seconds. If the machine misses them, try a smaller model, e.g.
`base.en` instead of `small.en`: faster, but less accurate.

Every call to an engine has a time limit: 60 seconds by default
(**Parameters**, "Timeout for external calls"). The log records each call
with how long it took and the length of the audio, never the text:

```
time=2026-12-06T10:15:02.114+01:00 level=INFO msg=transcription duration=1.84s audio=4.2s
time=2026-12-06T10:16:40.530+01:00 level=INFO msg=speech voice=en-GB-f duration=2.95s audio=3.1s
```

## Logs and health

The app logs to standard output, as text. Logs contain no IP addresses,
nicknames or emails.

| Install | Logs |
|---------|------|
| Native | `journalctl -u speech-shadowing` (add `-f` to follow) |
| Container | `podman logs speech-shadowing` |
| Compose | `podman compose logs app` |

Every night at 03:00, server time, a cleanup deletes learners inactive for
longer than the parameter (12 months by default), expired sign-in links and
sessions, temporary files left behind, and reference audio no exercise uses
any more. Files are deleted only once they are more than a day old. The log
then shows a `cleanup done` line with how many of each it deleted.

`/health` answers `200 OK` when the app and its database work, `503`
otherwise. For monitoring:

```sh
curl -fsS http://127.0.0.1:8080/health
```

## Upgrade

The app updates its database on start, when a new version needs it. An older
version then refuses to start on that database, with
`database schema version N is newer than this executable's`. To be able to go
back, back up the data first.

### Back up

The app doesn't make backups: everything is in the data directory. Copy it
while the app is stopped, or snapshot the whole machine (e.g. in Proxmox).

On a native install:

```sh
sudo systemctl stop speech-shadowing
sudo tar -C /var/lib -czf speech-shadowing-backup.tar.gz speech-shadowing
sudo systemctl start speech-shadowing
```

In a container, back up the volume while the container is stopped, e.g. with
`podman volume export speech-shadowing-data -o speech-shadowing-backup.tar`.

### Native

Run the install command again. It installs the latest release, or the one
you give, keeps the data and restarts the service:

```sh
curl -fsSL https://github.com/duddo/speech-shadowing/releases/latest/download/install.sh | sudo bash
```

It prints the old and the new version, e.g.
`Upgraded: speech-shadowing v1.2.3 -> speech-shadowing v1.3.0`.

### Container

Pull the new image, then replace the container. The data stays in the
volume.

```sh
podman pull ghcr.io/duddo/speech-shadowing:latest
podman rm -f speech-shadowing
podman run -d --name speech-shadowing --restart always \
  -p 127.0.0.1:8080:8080 -v speech-shadowing-data:/data \
  ghcr.io/duddo/speech-shadowing:latest
```

With the compose example, in its folder:

```sh
podman compose pull
podman compose up -d
```

### Go back to an older version

Stop the app, restore the backup taken before the upgrade, then install the
older version: natively by passing its tag to the install script, in a
container by its image tag. On a native install:

```sh
sudo systemctl stop speech-shadowing
sudo rm -rf /var/lib/speech-shadowing
sudo tar -C /var/lib -xzf speech-shadowing-backup.tar.gz
curl -fsSL https://github.com/duddo/speech-shadowing/releases/download/v1.2.3/install.sh | sudo bash -s -- v1.2.3
```
