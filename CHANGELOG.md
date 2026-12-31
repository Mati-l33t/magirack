# Changelog

All notable changes to MagiRack are listed here. Versions follow [semantic versioning](https://semver.org).

## 0.4.1

- Proxmox Backup Server has its own entry in Settings, Add a device. It was hidden under NAS, where nobody would look for it. Servers that are already connected move there by themselves.
- The window of a VM or LXC shows how a backup is going. Proxmox tells a percentage for a VM. For an LXC it does not, so there it is an estimate from the time of the last backup. It also says when it waits for another backup, and shows the size and the time at the end.

## 0.4.0

- A second rack. When there are many devices, the rack grew taller and taller. Now some of them can stand in a second rack next to the first one. The place of each device is chosen in Settings, Appearance, next to its name.
- **Proxmox Backup Server as a beta:** it stands in the rack like a NAS. Its page lists the backups of every machine with their age, size and the result of the last check, how full the datastores are, and what the server did lately. You get an alert when one of its jobs fails or a datastore is not available. The settings have the commands for a token that can only read.
- **Back up now:** a button in the window of a VM or LXC that starts a backup in Proxmox, for example before an update. If your storage has a limit for backups, Proxmox deletes the oldest one after the new one is complete, as it does for its own jobs. It is off until you turn it on in the settings, needs two-factor login and uses a key of its own for one storage. The window also shows when the last backup was made, and why it failed.

## 0.3.2

- **Safer against devices and websites that were broken into:** a website that MagiRack watches can no longer lead it to a device in your home network. An icon can no longer be so large or complicated that it stops your browser. A NAS or server cannot fill the memory of MagiRack with a huge answer, and the console does not send its key to another address.
- **Website uptime** is right from the first minutes on. A period that had only just begun counted as much as a whole one, so a short outage could look much longer than it was.
- The timeline stops playing when you choose another length. It went on although the button said it was paused.
- Starting MagiRack again no longer changes an average from two days ago in the history.
- A slow answer no longer replaces newer data on a page.
- The icon of a website no longer depends on the order of your app links to the same server.
- Uptime is no longer rounded down by 0.1% too much in rare cases.

## 0.3.1

- **Icons for websites:** MagiRack shows the icon of each page that it watches, also of those that you have already added. Click the icon in the settings to choose one of more than 3,000 app icons, or upload your own.
- Icons can also be uploaded as ICO files.
- The names next to the rack no longer show behind the pages for websites and alerts. The welcome card and the note about an update are hidden there too, like on all other pages.

## 0.3.0

- **Logs of Docker containers** on Docker servers and on a NAS with OpenMediaVault, Debian or Ubuntu, with a search and a filter for warnings and errors. The settings offer the newer program that this needs on the server.
- **More than one NAS:** connect as many as you have, also of different kinds. Each one has its own place in the rack, its own pages, logs and alerts, and start, stop and restart if you turn it on. The NAS that you already have keeps its names, links and history.
- A NAS or a Docker server that was installed again or has another address keeps its names, links and history. The settings show "Connect it again" when it does not answer.
- **View-only login:** a second password for your family or a display on the wall. It shows the rack and all values, but no logs and no settings, and it cannot change anything. You find it under Account.
- **Websites:** MagiRack opens the pages that you choose once a minute. You get an alert when one is down, or when its certificate is about to run out, and a page shows how long each one worked in the last day, week or month. Links that you have added to your apps can be watched with one click.
- **Alerts by email** through your own mail provider or a mail server at home, next to ntfy, Telegram, Discord, Gotify and webhooks. It is under Alerts in the settings.
- **Your own name and logo** at the top left, under Appearance. The rack keeps those of MagiRack.
- **Tidier settings:** the list only shows the devices that you have, and "Add a device" shows the rest.
- The menu at the top stays usable on small displays when you have every kind of device.
- **pfSense:** a package that is turned off, such as HAProxy, is shown as off and no longer as failed, and there is no alert about it. When a package that is turned on stops, you still get one. That needs the newer program that the settings offer.
- **TrueNAS:** when the server shows another certificate, start and stop is off until you turn it on again. Until now the key for it could go to another server that has the same address.
- The settings show "No answer" for a Proxmox server that was already off when MagiRack started. Until now they said that it is not connected.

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
