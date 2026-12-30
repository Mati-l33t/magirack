<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.webp" />
    <img src="docs/images/logo-light.webp" width="128" height="128" alt="MagiRack logo" />
  </picture>
</p>

<h1 align="center">MagiRack</h1>

<p align="center">
  Your homelab as a live 3D server rack, by <strong><a href="https://magicbymati.dev/">MagicByMati</a></strong>.<br />
  Proxmox VE, your NAS, your Docker servers, pfSense, your switch and your UPS in one place, on your own server.
</p>

<p align="center">
  <a href="https://github.com/Mati-l33t/magirack/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/Mati-l33t/magirack?color=ff5f00" /></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-ff5f00" /></a>
  <img alt="Platforms" src="https://img.shields.io/badge/linux-amd64%20%7C%20arm64-555" />
</p>

<p align="center">
  <img src="docs/images/hero.webp" width="100%" alt="The rack with a server, a NAS, a firewall, a switch and a UPS" />
</p>

The lamps, displays and cables of the rack show what your real devices are doing. Click a device to see everything about it. Start with one device and add the rest when you like, every one is optional.

## Features

**Your devices**
- **Proxmox VE:** servers and clusters, VMs and LXCs, storage, backups, tasks, updates, logs and temperatures.
- **OpenMediaVault, Debian or Ubuntu as a NAS**, one or several: disks and their health, RAID, ZFS, file systems, Docker containers with their versions, updates and logs, virtual machines, services and the system log.
- **TrueNAS (beta):** pools, disks, apps with their updates and logs, containers, virtual machines, services, and who changed what.
- **Proxmox Backup Server (beta):** the backups of every machine with their age and size, whether they passed the last check, how full the datastores are, and failed jobs.
- **Docker servers:** as many as you have, each with its own place in the rack. Containers with their load, health, logs, versions and updates, also those that you manage with Portainer, Dockge or Compose. Needs Debian or Ubuntu.
- **pfSense:** traffic, gateways, connections, VPN, dynamic DNS, devices in the network and the firewall log.
- **Network switch:** every port with its speed and traffic, for switches with SNMP.
- **UPS:** charge, runtime, load and power cuts, for every UPS that works with NUT.
- **Websites:** whether your pages answer, how long they did, and when their certificates run out.

<p align="center">
  <img src="docs/images/devices.webp" width="100%" alt="Pages of a Proxmox server, a NAS and a firewall, and the rack in the light theme" />
</p>

**Every day**
- **Alerts** on your phone or in your chat: ntfy, email, Telegram, Discord, Gotify or a webhook.
- **History** of up to two years, small enough for an LXC with a few gigabytes. Go back in time and see the rack as it was.
- **Start, stop, restart and console** for VMs, LXCs, Docker containers and TrueNAS apps, and a button to back up a VM or LXC. This is off until you turn it on.
- **Overview page** for a display on the wall, and a view-only login for it or for your family.
- **Dark and light**, for PC, tablet and phone. It can be installed as an app, and devices without 3D get a fast view.

<p align="center">
  <img src="docs/images/phones.webp" width="100%" alt="The rack, the NAS and a server on phones" />
</p>

**Running it**
- **Lightweight:** one program with its database built in.
- **Safe:** it only reads until you allow more, needs no administrator passwords, and installs only signed updates.
- **Private:** no telemetry. The few outside contacts are listed under [Security](#security).

<details>
<summary><strong>More screenshots</strong></summary>
<br />
<p align="center">
  <img src="docs/images/screen.webp" width="100%" alt="The overview on a display on the wall" />
</p>
<p align="center">
  <img src="docs/images/proxmox.webp" width="49%" alt="A Proxmox server" />
  <img src="docs/images/light.webp" width="49%" alt="The rack in the light theme" />
</p>
</details>

## Install

### Proxmox VE (LXC)

Run on your **Proxmox host** as root:

```sh
bash <(curl -fsSL https://github.com/Mati-l33t/magirack/releases/latest/download/proxmox.sh)
```

It creates an unprivileged Debian LXC (default 1 core, 512 MB RAM, 4 GB disk, DHCP) and installs MagiRack in it. It also prints a link. Open it and choose a password.

Choose **Advanced** to set the container ID, hostname, disk, CPU, RAM, bridge, static IP, VLAN, root password, port and the address of a reverse proxy. In the default install the container's console signs in as root without a password. Signing in to the container shows its address, and `update` installs the newest version.

### Docker

```sh
curl -fsSLO https://raw.githubusercontent.com/Mati-l33t/magirack/main/compose.yaml
docker compose up -d
docker exec magirack magirack setup-code
```

The last command shows the setup code. Open `http://<address of the computer>:8420`, enter the code and choose a password. The image `ghcr.io/mati-l33t/magirack` is built for amd64 and arm64, runs as a user without special rights and keeps all data in the volume `data`.

### Debian, Ubuntu and other Linux systems

Run on a system with systemd (amd64 or arm64), including an existing LXC or VM:

```sh
curl -fsSL https://github.com/Mati-l33t/magirack/releases/latest/download/install.sh | sudo bash
```

Optional settings can be put in front of `bash`, for example `sudo MAGIRACK_PORT=9000 MAGIRACK_TRUSTED_PROXIES=192.168.1.20 bash`.

## Connect your devices

Open **Settings** in MagiRack. Every device has a page with short steps and commands to copy.

| Device | How MagiRack reads it |
| --- | --- |
| Proxmox VE | API token with the role `PVEAuditor`, which can only read |
| OpenMediaVault, Debian, Ubuntu, Docker servers | SSH key that can start one read-only program and nothing else |
| TrueNAS 25.10 or newer (beta) | API key of a user with the role Readonly Admin, only over HTTPS |
| Proxmox Backup Server (beta) | API token with the role `Audit`, which can only read, only over HTTPS |
| pfSense | SNMP, and a small program for logs, VPN and connections if you want them |
| Switch | SNMP version 2c |
| UPS | NUT (Network UPS Tools), on any computer in your network |

## Updates

With the Proxmox, Debian or Ubuntu installation, MagiRack tells you about a new version, and **Settings, About** has a button to install it. In the Proxmox LXC you can also run `update`. Every release is signed, and the [changelog](CHANGELOG.md) lists what is new. MagiRack checks the signature before it installs anything, and it goes back to the old version if the new one does not start.

With Docker:

```sh
docker compose pull && docker compose up -d
```

## Security

- MagiRack only reads until you turn on control, the console or backups. All of them need two-factor login and use keys of their own.
- Your password is stored as an Argon2id hash. Saved API tokens and SSH keys never go back to the browser.
- The service runs as its own user without special rights.
- There is no telemetry. MagiRack connects to your devices, to GitHub to look for new versions, to the registries of your Docker images, to the websites that you watch, to jsDelivr for the icons of your apps, and to the message service or mail server you choose. The searches for new versions can be turned off.

A VPN is the safest way to reach MagiRack from outside. You can also open it to the internet at your own risk: put it behind a reverse proxy with HTTPS, turn on two-factor login and install updates soon. Please report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

### Reverse proxy

MagiRack uses WebSockets, so the proxy has to pass them on. It also has to know your proxy, because otherwise all visitors count as one, and the wrong passwords of a stranger would pause your own sign-in too. Open MagiRack through the proxy and go to **Settings**: it asks whether the proxy is yours, and one click is enough.

You can also write its address into `/etc/magirack/magirack.json`, next to the other settings:

```json
{
  "trustedProxies": ["192.168.1.5"]
}
```

| Setting | Meaning | Default |
| --- | --- | --- |
| `listen` | Address and port of the web app | `:8420` |
| `dataDir` | Folder of the database | `/var/lib/magirack` |
| `trustedProxies` | Addresses of your reverse proxies | none |

Restart MagiRack after a change. With Docker, mount the file into the container at the same path.

## Questions

**I lost the setup link or the setup code.** In the Proxmox LXC, sign in to its console, which shows the link until you have chosen a password. Everywhere else this shows the code:

```sh
magirack setup-code                         # Proxmox, Debian and Ubuntu
docker exec magirack magirack setup-code    # Docker
```

**I forgot my password.** This removes it, together with two-factor login, and shows a new setup code. Your settings stay.

```sh
magirack reset-login                         # Proxmox, Debian and Ubuntu
docker exec magirack magirack reset-login    # Docker
```

**What should I back up?** The folder `/var/lib/magirack`, or the volume with Docker. It holds the keys to your devices, so keep the copy in a safe place.

**The rack does not move smoothly.** Set **Settings, Appearance, Graphics quality** to Low. The pages of the devices work without 3D as well.

## Build it yourself

You need Go 1.27 and Node.js 26.

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' ./cmd/magirack
go test ./...
```

- `cd web && npm run dev` starts the web app for development. It needs a running MagiRack on port 8420, or open it with `?demo` for made-up data.
- `models/build.sh` builds the 3D parts again. It needs Blender.
- `deploy/release.sh` builds all files of a release.

## Work by others

- App icons come from [selfh.st/icons](https://selfh.st/icons), published under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). MagiRack downloads only the ones it shows.
- The console of VMs uses [noVNC](https://github.com/novnc/noVNC) under the MPL 2.0, and the terminal uses [xterm.js](https://github.com/xtermjs/xterm.js).
- The fonts are Inter Tight and Geist Mono, both under the SIL Open Font License 1.1.
- `magirack licenses` prints the licenses of all software in the program. They are also in [web/public/licenses.txt](web/public/licenses.txt).

Proxmox, OpenMediaVault, TrueNAS, pfSense and the other names belong to their owners. MagiRack is an independent project and not connected with them.

## License

[MIT](LICENSE) © Mati-l33t
