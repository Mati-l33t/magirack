# Security

## Reporting a vulnerability

Please do not open a public issue for security problems. Use GitHub's **private vulnerability reporting** on this repository (Security → Report a vulnerability) with steps to reproduce and the affected version. You will get a reply as soon as possible, and a fix and an advisory will be published once it is resolved.

## Design summary

- **Reading only:** MagiRack cannot change anything until you turn on control, the console or backups. All of them need two-factor login and use keys of their own, separate from the ones for reading.
- **Smallest rights:** the Proxmox token has the role `PVEAuditor`. The SSH key for Docker servers and for a NAS with OpenMediaVault, Debian or Ubuntu can start one program that only reads, and nothing else. It also reads the logs of your containers, and some apps write private things there. All these servers share this key. The API key for TrueNAS belongs to a user with the role Readonly Admin. The API token for Proxmox Backup Server has the role Audit. It can see the names of your backups, but cannot open or delete them. MagiRack sends both only over HTTPS, and only to a server with the certificate that you have confirmed.
- **Start and stop over SSH:** every server gets a second key of its own. It can start one other program, which accepts only start, stop and restart of a container or virtual machine that exists.
- **Start and stop on TrueNAS:** TrueNAS has no role for only this. The second key, for the user `magirack-control`, can also change and delete apps, containers and virtual machines, and a new app could reach your files. MagiRack uses it only to start, stop and restart. Leave this off if you do not need it.
- **Backups from MagiRack:** the key for "Back up now" belongs to the user `magirack-backup` in Proxmox and works for one storage. MagiRack refuses a key that can write to more than one. It only starts new backups with it. If the storage has a limit for backups, Proxmox deletes the oldest one after a new one is complete, as it does for its own jobs. Proxmox has no permission for only this: in the wrong hands, the key could also read and delete all backups on that storage, even those marked as protected. With Proxmox Backup Server, the role `DatastoreBackup` for the user of Proxmox prevents the deleting. If the storage can also hold disks, the key could replace a stopped VM or LXC with an old backup, so a storage only for backups is safer.
- **Login:** the password is stored as an Argon2id hash, and wrong attempts are slowed down. A session has two random halves, stored as hashes: a token in an `HttpOnly`, `SameSite=Strict` cookie, and a key that only the page has. Browsers send cookies to all apps on the same computer, whatever their port, so the cookie alone opens nothing. The first password can only be set with the setup code, which only somebody with access to the server can see.
- **View-only login:** the second password opens a fixed list of pages, and everything else is refused by the server. It has no logs, because apps write private things there. It can open the links that you have added to your apps, so there should be no password or key in them. It does not ask for a second factor. It cannot be the same as the password of the owner, and signing in with it does not reset the count of wrong attempts.
- **Secrets:** saved API tokens, SSH keys and the password of your mail account never go back to the browser. That password is only sent over an encrypted connection to a server with a trusted certificate. The database is readable only for the user of the service.
- **Watched websites:** MagiRack opens them without any login and reads only the status, the certificate and, once a day, the icon. A website on the internet cannot lead MagiRack to a private address in your home network. Icons that could stop a browser are refused. The view-only login sees their names and addresses, but not what follows a `?`, because that can have a secret.
- **Requests:** requests from other websites are refused. A Content-Security-Policy, `X-Frame-Options: DENY`, `nosniff` and `Referrer-Policy: no-referrer` are always set.
- **Updates:** an update is only installed when its signature, made with a key kept off GitHub, and its checksums are valid, and only when it is newer. If it does not start, the old version comes back. Docker images are built only from signed, published releases but are not signed themselves.

## Deployment advice

- A VPN is the safest way to reach MagiRack from outside. If you open it to the internet, you do so at your own risk: use a reverse proxy with **HTTPS**, confirm it in the settings when MagiRack asks for it, turn on two-factor login and install updates soon.
- Forward only the reverse proxy to the internet, never MagiRack's own port.
- Keep the setup code to yourself until you have chosen a password.
- Keep copies of the data folder in a safe place, because it holds the keys to your devices.
