<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/branding/logo-dark.svg">
    <img src="docs/branding/logo-light.svg" alt="CMDsmtp" height="56">
  </picture>
</h1>

A self-hosted SMTP relay in one file: devices and programs send mail to it, and it passes the mail on through your mail service.

**Early version.** The service and the packages have been tested on Linux only. It relays mail through Google, Microsoft 365, Proton Mail, Exchange or any other SMTP server. If one provider can't send, the next one helps. Rules decide which provider sends what, and can change mail on the way. The sign-in with OAuth is tested against a simulated service, not yet against real Google and Microsoft accounts.

## Install a package

Each release has packages for Linux on Intel/AMD (`amd64`, `x86_64`) and ARM (`arm64`, `aarch64`):

```sh
sudo apt install ./cmdsmtp_*_amd64.deb                  # Debian, Ubuntu
sudo dnf install ./cmdsmtp-*.x86_64.rpm                 # Fedora, RHEL; on openSUSE: zypper install
sudo pacman -U ./cmdsmtp-*-x86_64.pkg.tar.zst           # Arch
sudo apk add --allow-untrusted ./cmdsmtp_*_x86_64.apk   # Alpine
```

The service then runs with a user of its own and starts with the computer (on Arch, first run `sudo systemctl enable --now cmdsmtp`). Open `https://<that computer>:8025`; the browser warns once about the [self-signed certificate](#https). The first password is in `/var/lib/cmdsmtp/initial-password.txt`, beside the rest of the data. If CMDsmtp was there already with `cmdsmtp --install`, the package takes over the service and its data. Removing the package leaves the data.

The Flatpak is for one user of a desktop: `flatpak install --user ./cmdsmtp-*.flatpak`. It takes mail on port 2525.

For every other system, download the program itself, such as `cmdsmtp-<version>-windows-amd64.exe`. There is nothing to unpack.

## Start

To try it out, just run the program. The commands here call it `cmdsmtp`, so rename the download, or type its full name. On Linux, macOS and FreeBSD, first allow it to run with `chmod +x cmdsmtp`.

```sh
./cmdsmtp
```

To keep it, install it as a service that starts with the computer:

```sh
sudo ./cmdsmtp --install
```

On Windows, open the terminal with "Run as administrator" and leave out `sudo`. The program is copied to `/usr/local/bin`, or to `Program Files\CMDsmtp`, and its data goes to `/var/lib/cmdsmtp` on Linux, `/Library/Application Support/CMDsmtp` on macOS, `/var/db/cmdsmtp` on FreeBSD and `C:\ProgramData\CMDsmtp` on Windows. On Linux with systemd the service has its own user with few rights; elsewhere it runs as the system. `--data-dir` chooses another folder. `--uninstall` removes the service and leaves the data.

Without `--install`, the first start makes a `data` folder beside the program and prints a password for `admin`. Open http://localhost:8025 and sign in. Then:

1. Under **Providers**, choose the service that sends your mail and follow the steps there. Then send a test email.
2. Point a device at this computer, port 25, 587 (STARTTLS) or 465 (TLS). Its first mail is refused for now, and the device appears on the dashboard.
3. Approve it. From then on its mail goes out. Programs can also sign in with a user name and password, which you make under **Clients**.

| Option | Meaning |
| --- | --- |
| `--data-dir` | Folder for the config, key and databases (default `data` beside the program) |
| `--config` | Config file (default `config.yaml` in the data folder) |
| `--ui-bind` | Address of the web interface, instead of the one in the config |
| `--smtp-bind` | Address of a single listener for the first start to make, instead of those on ports 25, 587 and 465 |

The web interface listens on all addresses, port 8025. To keep it to this computer, set `bind` under `ui` in `config.yaml` to `127.0.0.1:8025` and restart.

Some systems keep ports below 1024 for administrators. The dashboard then says that a listener doesn't work. The service on Linux may use them. For a program that you start yourself, allow it with `sudo setcap cap_net_bind_service=+ep cmdsmtp`, or choose other ports under **Listeners**.

With Docker:

```sh
docker build -t cmdsmtp .
docker run -d --name cmdsmtp -p 8025:8025 -p 25:25 -p 587:587 -p 465:465 -v cmdsmtp:/data cmdsmtp
docker logs cmdsmtp   # shows the first password
```

CMDsmtp recognizes devices by their address. Some Docker setups, such as Docker Desktop, show every device under the address of the Docker network. Don't approve that address, or everybody who reaches the port may send mail. Use `--network host` on Linux (and `sysctl net.ipv4.ip_unprivileged_port_start=25` on the host), or sign-in with a password.

## Sign-in with Google and Microsoft 365

Both use OAuth with an app that you register yourself; the steps are in the provider's window. CMDsmtp stores the permission encrypted and renews it. If it is taken back, mail waits in the queue, the dashboard says so, and a notification goes to the channels you set under **Notifications**.

The services send you back only to a public HTTPS address or to `localhost`. If you open CMDsmtp under another address, the last page of the sign-in doesn't load: copy its address and paste it into the provider's window.

## What happens to a mail

- A device hears "250" only after the mail is safely on the disk. If the program or the computer stops, it goes on after the next start.
- After a temporary problem it is tried again, first after a minute, then with longer pauses, for two days.
- If the connection breaks just as a provider takes a mail, nobody can tell whether it arrived. CMDsmtp waits 10 minutes and gives it to the same provider again, so in rare cases somebody gets it twice. It never switches to another provider then, unless a routing rule says so. A rule can also forbid the second attempt.
- With a failover group, the next provider sends when one can't be reached, refuses the sign-in, keeps putting a mail off or has reached its limit. A mailbox that doesn't exist is final.
- An address that a provider reports as not existing goes on the suppression list for 90 days and gets no more mail. You can change that under **Settings**.
- The content is kept for 30 days and the log for 180 days. Both can be changed under **Settings**. The content isn't encrypted on the disk, but only the user that runs CMDsmtp can read the files (on Windows, also administrators). Stored passwords are encrypted.

## Updates

CMDsmtp asks GitHub once a day for a new version and tells you on the dashboard and through your notification channels. Under **Settings, Updates** you install it with one click, let it install by itself, or turn the check off. On the command line, `sudo cmdsmtp update` does the same.

- The download is checked against the checksums of the release, and the new program is tried before it takes the old one's place.
- Before that, the settings are saved to a `before-update-` file in the data folder, without mail and without the master key. The two newest stay. `cmdsmtp restore` reads them.
- CMDsmtp then restarts. If the new version doesn't work, the old one comes back, and the page says why. That isn't possible once the new version has changed the databases.
- On Linux with systemd, the service can't change its own program. A small helper, `cmdsmtp-update`, runs as root for that. The service tells it nothing but the version. `systemctl mask --now cmdsmtp-update.path` turns it off.
- If CMDsmtp came as a package, the package manager installs the update. On Alpine, that works only on the command line.
- A container isn't updated from inside; get the new image instead. For the Flatpak, install the new file.

## HTTPS

The web interface makes a self-signed certificate at the first start and renews it by itself. A browser can't know who made it, so it warns the first time; accept it once on each device. The log shows the fingerprint to compare.

- Old `http://` addresses lead to HTTPS on the same port. On the computer itself, `http://localhost:8025` keeps working without a warning. Programs that use the API over HTTP keep working too, unencrypted; change them to `https://`.
- Behind a reverse proxy nothing has to change: it may go on using HTTP to port 8025. Add its address to `trusted_proxies` in `config.yaml`, so that CMDsmtp knows who is behind it. Do so too if pages lead away from the proxy to port 8025; that happens only with a proxy on another computer that sends no `X-Forwarded` headers.
- For a certificate of your own, name its files under `tls` in `config.yaml`. The port then takes HTTPS only.
- `self_signed: false` under `tls` turns HTTPS off.
- For a new certificate, such as after renaming the computer, delete `web-certificate.pem` in the data folder and restart.

## Certificates and DKIM

For encrypted connections from devices, CMDsmtp makes a self-signed certificate. Under **Listeners, Certificates** it can also fetch one from Let's Encrypt and renew it, if port 80 leads from the internet to this computer, or you paste your own. The web interface has a certificate of its own: see [HTTPS](#https).

Most providers sign your mail with DKIM. If yours doesn't, make a key under **Providers, DKIM**, add the DNS record that is shown there, and turn it on.

## Notifications

CMDsmtp can tell you by email, Telegram, Microsoft Teams, Slack, Discord, ntfy or webhook when a provider doesn't work, mail failed, a new client waits, a client reached its limit, another provider stepped in, a certificate can't be fetched, or there is a new version. The same event is told at most once in 30 minutes. An email goes through your own providers, so add a channel of another kind beside it.

## Who may do what

The name and password from the first start always work. With single sign-on (OpenID Connect), the groups of your sign-in service decide the role:

| Role | May |
|---|---|
| Admin | everything except backups |
| Operator | read and resend mail, manage clients and rules |
| Viewer | see the numbers and the list of mail, but no content |

Programs use an API token in the header `Authorization: Bearer ...`. You choose what it may do, how long it is valid and from which addresses it works.

Metrics for Prometheus are at `/metrics` once you turn them on under **Settings**. They need a token that may read metrics, or an address you allow.

## Backup and restore

Make a backup under **Settings, Backups**, or with a command while CMDsmtp runs:

```sh
cmdsmtp backup --file /backups/cmdsmtp.zip
```

Without the master key, nobody can read the stored passwords and sign-ins, not even you. Either keep a copy of `master.key` elsewhere, or add `--with-key`, which needs a passphrase of at least 12 characters in `CMDSMTP_PASSPHRASE` or in a file (`--passphrase-file`). `--no-mail` leaves the mail out.

To restore, also on another computer, stop CMDsmtp there and run:

```sh
cmdsmtp restore --file cmdsmtp.zip --key-file master.key
```

`--key-file` isn't needed if the backup includes the key. The whole file is checked before anything changes, and the old data stays in a folder named `before-restore-` and the time. Mail that waited in the queue is marked as failed, because the old CMDsmtp has probably sent it; `--send-queue` sends it. Everybody has to sign in again.

## The data folder

| File | Holds |
| --- | --- |
| `config.yaml` | Address, TLS, sign-in and log settings |
| `master.key` | The key to all stored credentials |
| `core.db` | Settings and the audit log |
| `mail.db` | Messages and the queue |
| `initial-password.txt` | The first password, until you choose your own |

**Keep a copy of `master.key` somewhere else.** Without it, stored credentials can't be recovered. On Linux, macOS and FreeBSD only its owner can read it; on Windows, its owner, administrators and the system can.

If you forget the password, run `cmdsmtp reset-password` with the same `--data-dir` and restart.

## Build

Go 1.27 and Node 22:

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -o cmdsmtp ./cmd/cmdsmtp
```

## License

Apache 2.0, see [LICENSE](LICENSE).

## Contributors

[@claude](https://github.com/claude)
