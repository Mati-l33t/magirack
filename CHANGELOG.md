# Changelog

All notable changes to MagiRack are listed here. Versions follow [semantic versioning](https://semver.org).

## 0.2.0

- **Debian and Ubuntu as a NAS:** disks, RAID, ZFS, file systems, Docker, virtual machines, services, updates and logs, with the same commands as for OpenMediaVault.
- **TrueNAS as a beta:** pools, disks, apps with their updates and logs, containers, virtual machines and services over its API, from version 25.10. The log shows who changed what. Start, stop and restart are off until you turn them on. Please report what does not work with your server.
- **Docker servers:** connect as many servers with Docker as you have, with or without Portainer. Each one has its own place in the rack, its own pages and alerts, and start, stop and restart if you turn it on. They need Debian or Ubuntu.
- The rack and the pages show the name of the system on your NAS. In the settings, OpenMediaVault is now called NAS.
- The commands that remove MagiRack from a server also work right after disconnecting it. Until now the account could stay behind.
- Uploaded app icons that are no longer used are deleted.
- OpenMediaVault keeps working without any change. The settings offer a newer program for it.

## 0.1.1

- The logo in the notes of the Proxmox LXC has the right size and no background, also with older versions of Proxmox.
- The update service no longer reports an update when there was nothing new.

## 0.1.0

The first public release.

- **3D rack** with your real devices: lamps, displays and cables show what they are doing, in dark and light.
- **Proxmox VE, OpenMediaVault, pfSense, network switches and UPS**, each with its own pages. Every device is optional.
- **Alerts** to ntfy, Telegram, Discord, Gotify or a webhook, and a **history** of up to two years.
- **Docker apps** of the NAS with their versions, and a message when there is an update.
- **Start, stop, restart and console**, off until you turn them on with two-factor login.
- **Overview page** for a display on the wall, and an app for phones and tablets.
- **Installers** for Proxmox VE, Debian and Ubuntu, a Docker image, and signed updates from the settings.
