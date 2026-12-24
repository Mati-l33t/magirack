#!/usr/bin/env bash
# MagiRack installer for Debian, Ubuntu and other Linux systems with systemd.
#
#   curl -fsSL https://github.com/Mati-l33t/magirack/releases/latest/download/install.sh | sudo bash
#
# Optional settings (environment variables), used when there is no /etc/magirack/magirack.json yet:
#   MAGIRACK_PORT=8420                      port to listen on
#   MAGIRACK_TRUSTED_PROXIES=192.168.1.20   reverse proxy address(es)
#
# Running it again updates or repairs an existing installation.
set -euo pipefail

download=https://github.com/Mati-l33t/magirack/releases/latest/download
# The key that belongs to the releases, the same as in internal/update/release.go.
public_key="Yd0egknbLVbGsHM6RRBBQYszSmTpkZ+D8KSPWYTE67o="

program=/usr/local/bin/magirack
settings=/etc/magirack/magirack.json
units=(magirack.service magirack-update.service magirack-update.path)

step() { echo -e "\033[1;33m==>\033[0m $1"; }
ok() { echo -e "\033[1;32m✓\033[0m $1"; }
die() {
  echo -e "\033[1;31mError:\033[0m $1" >&2
  exit 1
}

fetch() {
  curl -fsSL --proto '=https' --retry 3 --connect-timeout 15 -o "$1" "$download/$1" || die "could not download $1"
}

# verify checks that the list of checksums was signed with the key of the releases.
verify() {
  [[ -n $public_key ]] || die "this copy of the installer has no key to check the download"
  # Every Ed25519 key in this format starts with the same twelve bytes.
  printf -- '-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEA%s\n-----END PUBLIC KEY-----\n' "$public_key" > key.pem
  openssl pkeyutl -verify -rawin -pubin -inkey key.pem -sigfile checksums.txt.sig -in checksums.txt > /dev/null 2>&1 ||
    die "the signature of the release is not valid"
}

# new_settings writes the settings file for the port and the proxies.
new_settings() {
  local address list=""
  for address in ${MAGIRACK_TRUSTED_PROXIES//,/ }; do list+="${list:+, }\"$address\""; done
  printf '{\n  "listen": ":%s",\n  "trustedProxies": [%s]\n}\n' "${MAGIRACK_PORT:-8420}" "$list"
}

main() {
  [[ $EUID -eq 0 ]] || die "run as root (for example: curl ... | sudo bash)"
  [[ -d /run/systemd/system ]] || die "systemd is required"
  MAGIRACK_PORT=${MAGIRACK_PORT:-} MAGIRACK_TRUSTED_PROXIES=${MAGIRACK_TRUSTED_PROXIES:-}
  if [[ -n $MAGIRACK_PORT ]]; then
    [[ $MAGIRACK_PORT =~ ^[1-9][0-9]{3,4}$ ]] && ((MAGIRACK_PORT >= 1024 && MAGIRACK_PORT <= 65535)) ||
      die "MAGIRACK_PORT must be a number from 1024 to 65535"
  fi
  local machine
  case $(uname -m) in
    x86_64) machine=amd64 ;;
    aarch64 | arm64) machine=arm64 ;;
    *) die "unsupported architecture $(uname -m) (amd64 and arm64 are supported)" ;;
  esac
  if ! command -v curl > /dev/null || ! command -v openssl > /dev/null || [[ ! -e /etc/ssl/certs/ca-certificates.crt ]]; then
    command -v apt-get > /dev/null || die "please install: curl openssl ca-certificates"
    step "Installing curl, openssl and ca-certificates"
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl openssl ca-certificates > /dev/null
  fi

  folder=$(mktemp -d)
  trap 'rm -rf "$folder"' EXIT
  cd "$folder"
  step "Downloading MagiRack ($machine)"
  fetch checksums.txt
  fetch checksums.txt.sig
  verify
  local file
  file=$(sed -n "s/^[0-9a-f]\{64\} [ *]\(magirack_[0-9.]*_linux_$machine\)$/\1/p" checksums.txt)
  [[ -n $file ]] || die "the release has no program for this computer"
  local name
  for name in "$file" "${units[@]}"; do
    fetch "$name"
    grep -E "^[0-9a-f]{64} [ *]$name\$" checksums.txt | sha256sum --check --status || die "$name is damaged"
  done
  ok "Signature and checksums are right"

  step "Installing"
  chmod 755 "$file"
  if [[ ! -e $settings && -n $MAGIRACK_PORT$MAGIRACK_TRUSTED_PROXIES ]]; then
    new_settings > magirack.json
    # The program reads the settings first, so it finds mistakes in them.
    "./$file" -config magirack.json version > /dev/null || die "the settings are not valid"
    install -D -m 644 magirack.json "$settings"
  fi
  id magirack > /dev/null 2>&1 || useradd --system --home-dir /var/lib/magirack --no-create-home --shell /usr/sbin/nologin magirack
  # A new file under the old name, because a program that runs cannot be overwritten.
  install -m 755 "$file" "$program.new"
  mv "$program.new" "$program"
  install -m 644 "${units[@]}" /etc/systemd/system/
  systemctl daemon-reload
  systemctl enable --quiet magirack.service magirack-update.path

  step "Starting"
  systemctl restart magirack.service magirack-update.path
  for _ in {1..30}; do
    if "$program" health > /dev/null 2>&1; then
      local address port code
      address=$(hostname -I | cut -d ' ' -f 1)
      port=$(sed -n 's/.*"listen": *"[^"]*:\([0-9]*\)".*/\1/p' "$settings" 2> /dev/null || true)
      # There is none once a password is set.
      code=$("$program" setup-code 2> /dev/null || true)
      ok "MagiRack $("$program" version) is running"
      echo
      if [[ -n $code ]]; then
        echo "  Open this link and choose a password:"
        echo -e "  \033[1;38;5;208mhttp://$address:${port:-8420}/#/setup/$code\033[0m"
        echo
        echo -e "  Lost it later? \033[1mmagirack setup-code\033[0m shows the code again."
      else
        echo -e "  Open: \033[1;38;5;208mhttp://$address:${port:-8420}\033[0m"
      fi
      echo
      return
    fi
    sleep 1
  done
  die "MagiRack did not start; see: journalctl -u magirack"
}

main "$@"
