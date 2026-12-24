# Security

## Reporting a vulnerability

Please do not open a public issue for security problems. Use GitHub's **private vulnerability reporting** on this repository (Security → Report a vulnerability) with steps to reproduce and the affected version. You will get a reply as soon as possible, and a fix and an advisory will be published once it is resolved.

## Design summary

- **Reading only:** MagiRack cannot change anything until you turn on control or the console. Both need two-factor login and use keys of their own, separate from the ones for reading.
- **Smallest rights:** the Proxmox token has the role `PVEAuditor`. The SSH key for OpenMediaVault can start one program that only reads, and nothing else.
- **Login:** the password is stored as an Argon2id hash, and wrong attempts are slowed down. A session has two random halves, stored as hashes: a token in an `HttpOnly`, `SameSite=Strict` cookie, and a key that only the page has. Browsers send cookies to all apps on the same computer, whatever their port, so the cookie alone opens nothing. The first password can only be set with the setup code, which only somebody with access to the server can see.
- **Secrets:** saved API tokens and SSH keys never go back to the browser. The database is readable only for the user of the service.
- **Requests:** requests from other websites are refused. A Content-Security-Policy, `X-Frame-Options: DENY`, `nosniff` and `Referrer-Policy: no-referrer` are always set.
- **Updates:** an update is only installed when its signature, made with a key kept off GitHub, and its checksums are valid, and only when it is newer. If it does not start, the old version comes back. Docker images are built only from signed, published releases but are not signed themselves.

## Deployment advice

- A VPN is the safest way to reach MagiRack from outside. If you open it to the internet, you do so at your own risk: use a reverse proxy with **HTTPS**, confirm it in the settings when MagiRack asks for it, turn on two-factor login and install updates soon.
- Forward only the reverse proxy to the internet, never MagiRack's own port.
- Keep the setup code to yourself until you have chosen a password.
- Keep copies of the data folder in a safe place, because it holds the keys to your devices.
