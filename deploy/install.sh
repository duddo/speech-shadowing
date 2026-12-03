#!/usr/bin/env bash
# Installs or upgrades Speech Shadowing as a systemd service (T06, D102):
#
#   curl -fsSL https://github.com/duddo/speech-shadowing/releases/latest/download/install.sh | sudo bash
#
# Installs the latest release. To install a given one, pass its tag:
#
#   curl -fsSL ... | sudo bash -s -- v1.2.3
#
# It downloads the release and checks its SHA-256 checksums, installs ffmpeg
# with the system package manager, creates the speech-shadowing system user
# and the data directory /var/lib/speech-shadowing, then installs and starts
# the executable (/usr/local/bin) and its systemd unit. Running it again
# upgrades in place and keeps the data. It doesn't install speech engines.

# `curl | sh` runs this with a shell that isn't bash.
if [ -z "${BASH_VERSION:-}" ]; then
  echo "error: run this script with bash" >&2
  exit 1
fi

set -euo pipefail

readonly REPO=duddo/speech-shadowing
readonly NAME=speech-shadowing
readonly BIN=/usr/local/bin/$NAME
readonly UNIT=/etc/systemd/system/$NAME.service
readonly DATA_DIR=/var/lib/$NAME
readonly DOC_DIR=/usr/local/share/doc/$NAME

# The PATH systemd gives services: the ffmpeg checked here is the one the app
# will run.
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

# Set by the steps below.
ARCH=""
TAG=""
TMP=""

say() { printf '%s\n' "$*"; }
die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

check_system() {
  [[ $(uname -s) == Linux ]] || die "this script installs on Linux only"
  [[ $EUID -eq 0 ]] || die "run it as root, e.g. curl -fsSL <url> | sudo bash"
  [[ -d /run/systemd/system ]] || die "systemd isn't running: this script installs a systemd service"
  command -v curl >/dev/null || die "curl is missing: install it, then run this script again"
  case $(uname -m) in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "no release for this architecture ($(uname -m)): only x86_64 and aarch64" ;;
  esac
}

# The latest release's tag, taken from the page GitHub redirects to,
# .../releases/tag/<tag>. Prereleases are never the latest.
latest_tag() {
  local url
  url=$(curl -fsSLI --proto '=https' -o /dev/null -w '%{url_effective}' \
    "https://github.com/$REPO/releases/latest") ||
    die "can't reach GitHub"
  case $url in
    */releases/tag/*) TAG=${url##*/} ;;
    *) die "no release found at https://github.com/$REPO/releases" ;;
  esac
}

fetch() {
  curl -fsSL --proto '=https' --retry 3 -o "$2" "$1" || die "download failed: $1"
}

# Downloads the release's files into $TMP and checks each against SHA256SUMS.
download() {
  local base="https://github.com/$REPO/releases/download/$TAG"
  local files=("$NAME-linux-$ARCH" "$NAME.service" LICENSE NOTICE)
  local f want got
  say "Downloading $NAME $TAG for linux/$ARCH"
  fetch "$base/SHA256SUMS" "$TMP/SHA256SUMS"
  for f in "${files[@]}"; do
    fetch "$base/$f" "$TMP/$f"
    want=$(awk -v f="$f" '$2 == f { print $1 }' "$TMP/SHA256SUMS")
    [[ -n $want ]] || die "$f isn't listed in the release's SHA256SUMS"
    got=$(sha256sum "$TMP/$f")
    [[ ${got%% *} == "$want" ]] || die "wrong checksum for $f: the download is damaged"
  done
}

# Installs ffmpeg if it's missing. An ffmpeg already there is kept, e.g. a full
# build the operator installed after check_ffmpeg stopped an earlier run.
install_ffmpeg() {
  local hint=""
  if command -v ffmpeg >/dev/null; then
    return
  fi
  say "Installing ffmpeg"
  if command -v apt-get >/dev/null; then
    apt-get update -q &&
      DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends ffmpeg
  elif command -v dnf >/dev/null; then
    hint="
On CentOS, RHEL, AlmaLinux or Rocky Linux, ffmpeg comes from EPEL:
https://docs.fedoraproject.org/en-US/epel/getting-started/"
    # Fedora's package is ffmpeg-free, RPM Fusion's is ffmpeg: ask for the file.
    dnf install -y /usr/bin/ffmpeg
  elif command -v pacman >/dev/null; then
    pacman -S --noconfirm --needed ffmpeg
  elif command -v zypper >/dev/null; then
    zypper --non-interactive install ffmpeg
  else
    die "no supported package manager (apt, dnf, pacman, zypper): install ffmpeg, then run this script again"
  fi </dev/null || die "ffmpeg couldn't be installed: install it, then run this script again.$hint"
}

# The app encodes MP3 with LAME and decodes AAC, the audio of Safari's
# recordings. Some distributions ship a reduced ffmpeg without them (D138).
# "aac" also matches another AAC decoder, listed with "(codec aac)".
check_ffmpeg() {
  local ffmpeg encoders decoders
  ffmpeg=$(command -v ffmpeg) || die "ffmpeg not found"
  encoders=$("$ffmpeg" -hide_banner -encoders 2>/dev/null) || die "$ffmpeg doesn't run"
  decoders=$("$ffmpeg" -hide_banner -decoders 2>/dev/null) || die "$ffmpeg doesn't run"
  if ! grep -qw libmp3lame <<<"$encoders" || ! grep -qw aac <<<"$decoders"; then
    die "$ffmpeg can't encode MP3 (libmp3lame) or can't decode AAC.
Some distributions ship a reduced ffmpeg. Install a full build, e.g. on Fedora
the ffmpeg package from RPM Fusion (https://rpmfusion.org), then run this
script again."
  fi
}

# The service's user, and its data directory readable only by it (NFR-SEC-08).
create_user() {
  if ! id -u "$NAME" >/dev/null 2>&1; then
    say "Creating the $NAME system user"
    useradd --system --user-group --no-create-home --home-dir "$DATA_DIR" \
      --shell "$(command -v nologin || echo /usr/sbin/nologin)" "$NAME"
  fi
  mkdir -p "$DATA_DIR"
  chown "$NAME:$NAME" "$DATA_DIR"
  chmod 700 "$DATA_DIR"
}

install_files() {
  # Copy next to the old executable, then rename over it: a running service
  # keeps the old file until it restarts.
  install -m 0755 "$TMP/$NAME-linux-$ARCH" "$BIN.new"
  mv -f "$BIN.new" "$BIN"
  install -m 0644 "$TMP/$NAME.service" "$UNIT"
  install -d "$DOC_DIR"
  install -m 0644 "$TMP/LICENSE" "$TMP/NOTICE" "$DOC_DIR"
  # SELinux (e.g. Fedora): give the files their directory's default labels.
  if command -v restorecon >/dev/null; then
    restorecon "$BIN" "$UNIT"
  fi
}

# Starts the service, or restarts it after an upgrade.
start_service() {
  systemctl daemon-reload
  systemctl enable --quiet "$NAME"
  systemctl restart "$NAME"
  sleep 2
  systemctl is-active --quiet "$NAME" ||
    die "the service didn't start: see journalctl -u $NAME"
}

# Called on the script's last line: nothing changes the system before bash has
# read the whole script, so a cut-off download does nothing.
main() {
  [[ $# -le 1 ]] || die "usage: install.sh [TAG], e.g. install.sh v1.2.3"
  check_system
  if [[ $# -eq 1 ]]; then
    TAG=$1
  else
    latest_tag
  fi
  [[ $TAG =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "not a release tag: $TAG"

  TMP=$(mktemp -d)
  trap 'rm -rf "$TMP"' EXIT
  download
  install_ffmpeg
  check_ffmpeg
  create_user

  local old=""
  if [[ -x $BIN ]]; then
    old=$("$BIN" version) || true
    old=${old%%$'\n'*}
  fi
  install_files
  start_service

  if [[ -n $old ]]; then
    say "Upgraded: $old -> $NAME $TAG"
  else
    say "Installed: $NAME $TAG"
  fi
  say "The service is running. Until setup is finished, its log shows the setup path:"
  say "  journalctl -u $NAME"
}

main "$@"
