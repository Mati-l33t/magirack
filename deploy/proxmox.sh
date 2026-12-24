#!/usr/bin/env bash
# MagiRack installer for Proxmox VE.
#
# Run it on the Proxmox VE host as root:
#   bash <(curl -fsSL https://github.com/Mati-l33t/magirack/releases/latest/download/proxmox.sh)
#
# It creates an unprivileged Debian LXC and installs the newest MagiRack release in it.
set -euo pipefail

REPO=Mati-l33t/magirack
SITE=https://magicbymati.dev/
DOWNLOAD=https://github.com/$REPO/releases/latest/download
TITLE="MagiRack Installer"

YW="\033[33m"
GN="\033[1;92m"
RD="\033[01;31m"
OR="\033[38;5;208m"
CL="\033[m"
BOLD="\033[1m"

info() { echo -e "  ${YW}⏳ $1...${CL}"; }
ok() { echo -e "  ${GN}✔  $1${CL}"; }
die() {
  echo -e "  ${RD}✖  $1${CL}" >&2
  exit 1
}

# Runs a command in the new container. The host's language setting is not
# carried in, because the container has no such locale yet.
ct() {
  pct exec "$CTID" -- env LANG=C.UTF-8 LC_ALL=C.UTF-8 DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none "$@"
}

header() {
  clear 2> /dev/null || true
  echo -e "${OR}${BOLD}"
  cat << 'EOF'
   __  __             _ ____            _
  |  \/  | __ _  __ _(_)  _ \ __ _  ___| | __
  | |\/| |/ _` |/ _` | | |_) / _` |/ __| |/ /
  | |  | | (_| | (_| | |  _ < (_| | (__|   <
  |_|  |_|\__,_|\__, |_|_| \_\__,_|\___|_|\_\
                |___/
EOF
  echo -e "${CL}  ${BOLD}Your homelab as a live 3D server rack${CL} — Proxmox LXC installer"
  echo -e "  https://github.com/$REPO"
  echo
}

ask() { # title text default -> value (fails on cancel)
  whiptail --backtitle "$TITLE" --title "$1" --inputbox "$2" 10 64 "$3" 3>&1 1>&2 2>&3
}

valid_ip() {
  local part IFS=.
  [[ $1 =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || return 1
  for part in $1; do ((10#$part <= 255)) || return 1; done
}

valid_ip_cidr() { [[ $1 == */* ]] && valid_ip "${1%/*}" && [[ ${1##*/} =~ ^[0-9]{1,2}$ ]] && ((10#${1##*/} <= 32)); }

check_host() {
  [ "$(id -u)" -eq 0 ] || die "Run this script as root on the Proxmox VE host"
  for tool in pct pveam pvesm pvesh whiptail curl; do
    command -v "$tool" > /dev/null || die "'$tool' not found — run this on a Proxmox VE host"
  done
}

pick_storage() { # content type (rootdir | vztmpl), label -> storage
  local content=$1 label=$2 entries=() name free
  while read -r name free; do entries+=("$name" "$free GB free"); done < <(pvesm status -content "$content" 2> /dev/null |
    awk 'NR > 1 && $3 == "active" { printf "%s %d\n", $1, $6 / 1048576 }')
  [ ${#entries[@]} -gt 0 ] || die "No active storage supports the $label"
  if [ ${#entries[@]} -eq 2 ]; then
    echo "${entries[0]}"
    return
  fi
  whiptail --backtitle "$TITLE" --title "${label^^}" --menu "Choose the storage for the $label:" 16 60 6 \
    "${entries[@]}" 3>&1 1>&2 2>&3 || die "Cancelled"
}

# The newest Debian 13 template already on any storage that holds templates,
# so nothing is downloaded when one exists, wherever it is kept.
existing_template() {
  local store
  for store in $(pvesm status -content vztmpl 2> /dev/null | awk 'NR > 1 && $3 == "active" { print $1 }'); do
    pveam list "$store" 2> /dev/null | awk 'NR > 1 { print $1 }' | grep -E ':vztmpl/debian-13-standard_' || true
  done | sort -t/ -k2 -V | tail -n1
}

download_template() { # storage -> volume id of a freshly downloaded Debian template
  local storage=$1 available output
  pveam update > /dev/null 2>&1 || true
  available=$(pveam available --section system 2> /dev/null | awk '{print $2}' | grep -E '^debian-13-standard' | sort -V | tail -n1 || true)
  [ -n "$available" ] || available=$(pveam available --section system 2> /dev/null | awk '{print $2}' | grep -E '^debian-12-standard' | sort -V | tail -n1 || true)
  [ -n "$available" ] || die "No Debian template available from pveam"
  output=$(pveam download "$storage" "$available" 2>&1) || die "Template download failed: $(tail -n1 <<< "$output")"
  echo "$storage:vztmpl/$available"
}

defaults() {
  CTID=$(pvesh get /cluster/nextid)
  HOSTNAME_=magirack
  DISK=4
  CORES=1
  RAM=512
  BRIDGE=vmbr0
  NET=dhcp
  GATEWAY=""
  VLAN=""
  PASSWORD=""
  PORT=8420
  PROXIES=""
}

advanced() {
  local value choice
  value=$(ask "CONTAINER ID" "Container ID:" "$CTID") || die "Cancelled"
  # Proxmox also knows the numbers of VMs and of the other servers in a cluster.
  [[ $value =~ ^[0-9]+$ ]] && pvesh get /cluster/nextid --vmid "$value" > /dev/null 2>&1 || die "Container ID $value is invalid or already used"
  CTID=$value
  value=$(ask "HOSTNAME" "Hostname:" "$HOSTNAME_") || die "Cancelled"
  [[ $value =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || die "Invalid hostname"
  HOSTNAME_=$value
  value=$(ask "DISK SIZE" "Disk size in GB:" "$DISK") || die "Cancelled"
  [[ $value =~ ^[0-9]+$ ]] && [ "$value" -ge 2 ] || die "Disk size must be a number of at least 2"
  DISK=$value
  value=$(ask "CPU CORES" "CPU cores:" "$CORES") || die "Cancelled"
  [[ $value =~ ^[0-9]+$ ]] && [ "$value" -ge 1 ] || die "Invalid core count"
  CORES=$value
  value=$(ask "RAM" "Memory in MB:" "$RAM") || die "Cancelled"
  [[ $value =~ ^[0-9]+$ ]] && [ "$value" -ge 256 ] || die "Memory must be at least 256 MB"
  RAM=$value
  value=$(ask "NETWORK BRIDGE" "Network bridge:" "$BRIDGE") || die "Cancelled"
  [[ $value =~ ^[A-Za-z0-9._-]+$ ]] || die "Invalid bridge name"
  BRIDGE=$value
  choice=$(whiptail --backtitle "$TITLE" --title "IP ADDRESS" --menu "IP configuration:" 12 60 2 \
    dhcp "Automatic (DHCP)" static "Static address" 3>&1 1>&2 2>&3) || die "Cancelled"
  if [ "$choice" = static ]; then
    NET=$(ask "STATIC IP" "Address with prefix, e.g. 192.168.1.50/24:" "") || die "Cancelled"
    valid_ip_cidr "$NET" || die "Invalid address"
    GATEWAY=$(ask "GATEWAY" "Gateway, e.g. 192.168.1.1:" "") || die "Cancelled"
    valid_ip "$GATEWAY" || die "Invalid gateway"
  fi
  VLAN=$(ask "VLAN" "VLAN tag (leave empty for none):" "") || die "Cancelled"
  [ -z "$VLAN" ] || [[ $VLAN =~ ^[0-9]+$ ]] || die "Invalid VLAN tag"
  local again
  while true; do
    PASSWORD=$(whiptail --backtitle "$TITLE" --title "ROOT PASSWORD" --passwordbox \
      "Root password for the container, at least 5 characters.\nLeave empty to sign in on the console automatically." 11 64 3>&1 1>&2 2>&3) || die "Cancelled"
    [ -z "$PASSWORD" ] && break
    if [ ${#PASSWORD} -lt 5 ] || [[ $PASSWORD == *" "* ]]; then
      whiptail --backtitle "$TITLE" --title "ROOT PASSWORD" --msgbox "Use at least 5 characters and no spaces." 8 50
      continue
    fi
    again=$(whiptail --backtitle "$TITLE" --title "ROOT PASSWORD" --passwordbox "Type the password again:" 10 64 3>&1 1>&2 2>&3) || die "Cancelled"
    [ "$PASSWORD" = "$again" ] && break
    whiptail --backtitle "$TITLE" --title "ROOT PASSWORD" --msgbox "The passwords did not match. Try again." 8 50
  done
  value=$(ask "PORT" "Port MagiRack listens on:" "$PORT") || die "Cancelled"
  [[ $value =~ ^[1-9][0-9]{3,4}$ ]] && ((value >= 1024 && value <= 65535)) || die "The port must be a number from 1024 to 65535"
  PORT=$value
  PROXIES=$(ask "REVERSE PROXY" "IP address of your reverse proxy, e.g. 192.168.1.20 (optional):" "") || die "Cancelled"
  for value in ${PROXIES//,/ }; do
    valid_ip "$value" || [[ $value == *:* && $value =~ ^[0-9A-Fa-f:]+$ ]] || die "Invalid proxy address"
  done
}

# The sign-in greeting inside the container: who provides it, the system and
# where MagiRack answers. It replaces Debian's own sign-in text.
login_info() {
  pct exec "$CTID" -- bash -c 'cat > /etc/profile.d/00_magirack-details.sh' << 'GREETING'
# Shown when signing in to the MagiRack container.
_YW="\033[33m"
_GN="\033[1;92m"
_OR="\033[1;38;5;208m"
_CL="\033[m"
_IP=$(hostname -I 2> /dev/null | awk '{print $1}')
_PORT=$(sed -n 's/.*"listen": *"[^"]*:\([0-9]*\)".*/\1/p' /etc/magirack/magirack.json 2> /dev/null)
_OS=$(. /etc/os-release && echo "$NAME - Version: $VERSION_ID")
# There is a setup code until somebody has chosen a password.
_CODE=$(/usr/local/bin/magirack setup-code 2> /dev/null)
echo ""
echo -e "${_OR}MagiRack LXC Container${_CL}"
echo -e "    🌐   ${_YW}Provided by: ${_GN}MagicByMati DEV ${_YW}| Website: ${_GN}https://magicbymati.dev/${_CL}"
echo -e "    📦   ${_YW}GitHub: ${_GN}https://github.com/Mati-l33t/magirack${_CL}"
echo ""
echo -e "    🖥️   ${_YW}OS: ${_GN}${_OS}${_CL}"
echo -e "    🏠   ${_YW}Hostname: ${_GN}$(hostname)${_CL}"
echo -e "    💡   ${_YW}IP Address: ${_GN}${_IP}${_CL}"
echo -e "    🔗   ${_YW}MagiRack: ${_GN}http://${_IP}:${_PORT:-8420}${_CL}"
echo -e "    🔄   ${_YW}Update: ${_GN}update${_CL}"
if [ -n "$_CODE" ]; then
  echo ""
  echo -e "    🔑   ${_YW}Open this link and choose a password:${_CL}"
  echo -e "         ${_OR}http://${_IP}:${_PORT:-8420}/#/setup/${_CODE}${_CL}"
fi
echo ""
unset _YW _GN _OR _CL _IP _PORT _OS _CODE
GREETING
  pct exec "$CTID" -- bash -c ': > /etc/motd; chmod -x /etc/update-motd.d/* 2> /dev/null || true'
}

# The command "update" inside the container does the same as the button in MagiRack.
update_command() {
  pct exec "$CTID" -- bash -c 'cat > /usr/local/bin/update && chmod 755 /usr/local/bin/update' << 'UPDATE'
#!/bin/sh
# Installs the newest MagiRack release.
echo "Looking for a new version of MagiRack"
if systemctl start magirack-update.service; then
  echo "MagiRack $(magirack version) is the newest version."
else
  journalctl -u magirack-update.service -n 5 -o cat --no-pager
  exit 1
fi
UPDATE
}

# The container's Notes panel in the Proxmox web interface.
notes() {
  cat << NOTES
<div align='center'>
  <a href='https://github.com/$REPO' target='_blank' rel='noopener noreferrer'>
    <img src='https://raw.githubusercontent.com/$REPO/main/web/public/icons/app-192.png' alt='MagiRack' width='96' height='96'/>
  </a>
  <h2 style='font-size: 24px; margin: 20px 0;'>MagiRack LXC</h2>
  <p style='margin: 16px 0;'>
    <a href='https://github.com/$REPO/releases/latest' target='_blank' rel='noopener noreferrer'>
      <img src='https://img.shields.io/github/v/release/$REPO?label=release&color=ff5f00' alt='Latest release' />
    </a>
  </p>
  <span style='margin: 0 10px;'>
    <i class="fa fa-github fa-fw" style="color: #f5f5f5;"></i>
    <a href='https://github.com/$REPO' target='_blank' rel='noopener noreferrer' style='text-decoration: none; color: #ff7a1a;'>GitHub</a>
  </span>
  <span style='margin: 0 10px;'>
    <i class="fa fa-globe fa-fw" style="color: #f5f5f5;"></i>
    <a href='$SITE' target='_blank' rel='noopener noreferrer' style='text-decoration: none; color: #ff7a1a;'>magicbymati.dev</a>
  </span>
</div>
NOTES
}

summary() {
  echo -e "  ${BOLD}Container${CL}"
  echo -e "  ID ${OR}$CTID${CL} · hostname ${OR}$HOSTNAME_${CL} · ${OR}$CORES${CL} core(s) · ${OR}$RAM${CL} MB · ${OR}$DISK${CL} GB · bridge ${OR}$BRIDGE${CL} · IP ${OR}$NET${CL}${VLAN:+ · VLAN $VLAN}"
  echo -e "  MagiRack port ${OR}$PORT${CL}${PROXIES:+ · reverse proxy $PROXIES}"
  echo
}

CREATED=""
INSTALLER=""
finish() {
  local result=$?
  [ -z "$INSTALLER" ] || rm -f "$INSTALLER"
  [ "$result" -eq 0 ] || [ -z "$CREATED" ] ||
    echo -e "  Container $CTID is not finished. To remove it: ${BOLD}pct stop $CTID; pct destroy $CTID${CL}" >&2
}

main() {
  check_host
  header
  defaults
  local mode
  mode=$(whiptail --backtitle "$TITLE" --title "SETTINGS" --menu "Create the MagiRack container with:" 12 72 2 \
    default "Default (1 core, 512 MB, 4 GB, DHCP, console signs in as root)" \
    advanced "Advanced settings" 3>&1 1>&2 2>&3) || die "Cancelled"
  [ "$mode" = advanced ] && advanced
  header
  summary

  # Loaded first, so that nothing is created when GitHub does not answer.
  trap finish EXIT
  INSTALLER=$(mktemp)
  curl -fsSL --proto '=https' --retry 3 --connect-timeout 15 -o "$INSTALLER" "$DOWNLOAD/install.sh" || die "Could not download the installer"

  local cstore tmpl net
  cstore=$(pick_storage rootdir "container disk")
  tmpl=$(existing_template)
  if [ -z "$tmpl" ]; then
    local tstore
    tstore=$(pick_storage vztmpl "container template")
    info "Downloading the Debian template"
    tmpl=$(download_template "$tstore")
  fi
  ok "Template $tmpl"

  net="name=eth0,bridge=$BRIDGE,ip=$NET"
  [ -n "$GATEWAY" ] && net+=",gw=$GATEWAY"
  [ -n "$VLAN" ] && net+=",tag=$VLAN"
  info "Creating container $CTID"
  pct create "$CTID" "$tmpl" --hostname "$HOSTNAME_" --cores "$CORES" --memory "$RAM" --swap 512 \
    --rootfs "$cstore:$DISK" --net0 "$net" --unprivileged 1 --features nesting=1 --onboot 1 \
    --ostype debian --tags "proxmox-scripts;magirack" --description "$(notes)" > /dev/null || die "Container creation failed"
  CREATED=yes
  pct start "$CTID" || die "Container $CTID did not start"
  ok "Container $CTID started"

  info "Waiting for network"
  local online=""
  for _ in $(seq 1 60); do
    if pct exec "$CTID" -- getent hosts github.com > /dev/null 2>&1; then
      online=yes
      break
    fi
    sleep 2
  done
  [ -n "$online" ] || die "Container has no internet access"
  ok "Network ready"

  # The password goes in on standard input, never on a command line where
  # other processes on the host could read it.
  if [ -n "$PASSWORD" ]; then
    printf 'root:%s\n' "$PASSWORD" | pct exec "$CTID" -- chpasswd || die "Setting the root password failed"
  fi

  info "Updating Debian (this takes about a minute)"
  ct bash -c "apt-get update -qq && apt-get -y -qq upgrade > /dev/null && apt-get install -y -qq curl openssl ca-certificates locales > /dev/null" ||
    die "Package installation failed"
  # An English UTF-8 locale, so programs in the container stop warning about
  # the language setting a terminal brings along.
  ct bash -c "sed -i 's/^# *en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen && locale-gen > /dev/null 2>&1 && update-locale LANG=en_US.UTF-8" ||
    die "Locale setup failed"
  ok "Debian is up to date"

  info "Installing MagiRack"
  pct push "$CTID" "$INSTALLER" /root/install.sh
  ct env MAGIRACK_PORT="$PORT" MAGIRACK_TRUSTED_PROXIES="$PROXIES" bash /root/install.sh || die "MagiRack installation failed (see above)"
  ct rm /root/install.sh

  login_info
  update_command

  # Without a password the console signs in by itself. This comes last and
  # restarts the console's login prompt, so the session it opens already shows
  # the greeting.
  if [ -z "$PASSWORD" ]; then
    ct bash -c 'mkdir -p /etc/systemd/system/container-getty@1.service.d && printf "[Service]\nExecStart=\nExecStart=-/sbin/agetty --autologin root --noclear --keep-baud tty%%I 115200,38400,9600 \$TERM\n" > /etc/systemd/system/container-getty@1.service.d/override.conf && systemctl daemon-reload && systemctl restart container-getty@1.service'
  fi

  ok "MagiRack is installed in container $CTID"
  echo
  echo -e "  The container's console shows the link too, until you have chosen a password."
  echo -e "  Updates: ${BOLD}Settings → About${CL}, or run ${BOLD}update${CL} in the container."
  [ -z "$PASSWORD" ] && echo -e "  The container's console signs in as root without a password. Set one with ${BOLD}pct exec $CTID -- passwd${CL} if others can open it."
  echo
}

main "$@"
