# Installation

CMDsmtp is one program with everything in it. The [releases](https://github.com/Cerothen/CMDsmtp/releases) have packages for Linux and the program itself for every other system. Afterwards, [Getting started](getting-started.md) leads to the first delivered mail.

## Linux packages

Take the file for Intel and AMD (`amd64`, `x86_64`) or for ARM (`arm64`, `aarch64`):

```
sudo apt install ./cmdsmtp_*_amd64.deb                  # Debian, Ubuntu
sudo dnf install ./cmdsmtp-*.x86_64.rpm                 # Fedora, RHEL; on openSUSE: zypper install
sudo pacman -U ./cmdsmtp-*-x86_64.pkg.tar.zst           # Arch
sudo apk add --allow-untrusted ./cmdsmtp_*_x86_64.apk   # Alpine
```

The service runs with a user of its own and starts with the computer. On Arch, first run `sudo systemctl enable --now cmdsmtp`.

1. Read the first password: `sudo cat /var/lib/cmdsmtp/initial-password.txt`
2. Open `https://<that computer>:8025`. The browser warns once about the [self-signed certificate](certificates.md#the-web-interface).
3. Sign in as `admin` and choose a password of your own.

If CMDsmtp was there already as a service, the package takes over the service and its data. Removing the package leaves the data.

The Flatpak is for one user of a desktop, and takes mail on port 2525: `flatpak install --user ./cmdsmtp-*.flatpak`

## Docker

```
docker run -d --name cmdsmtp --restart unless-stopped -v cmdsmtp:/data \
  -p 8025:8025 -p 25:25 -p 587:587 -p 465:465 ghcr.io/cerothen/cmdsmtp:latest
docker logs cmdsmtp
```

The log shows the first password. Everything that has to stay is in the volume `/data`. The tag `latest` is the newest release and `beta` the newest preview. Each version has a tag of its own too, such as `2026.12.31.1632`.

> **Warning:** Some Docker setups, such as Docker Desktop, show every device under the address of the Docker network. Don't approve that address, or everybody who reaches the port may send mail.

There are two ways around that: let devices [sign in with a password](clients.md#user-name-and-password), or, on Linux, use the network of the computer. For the second, replace the `-p` options with `--network host`, and allow low ports on the computer with `sysctl net.ipv4.ip_unprivileged_port_start=25`.

## Windows, macOS and FreeBSD

Download the program, such as `cmdsmtp-<version>-windows-amd64.exe`. There is nothing to unpack. The commands here call it `cmdsmtp`, so rename the download. On macOS and FreeBSD, first run `chmod +x cmdsmtp`. This way works on any Linux too.

**To try it out**, just run it. The first start makes a folder `data` beside the program and shows the password for `admin`. Then open `http://localhost:8025`.

**To keep it**, make it a service that starts with the computer:

```
sudo ./cmdsmtp --install
```

On Windows, open the terminal with *Run as administrator* and leave out `sudo`. `--uninstall` removes the service and leaves the data.

| System | Program | Data |
| --- | --- | --- |
| Linux | `/usr/local/bin` | `/var/lib/cmdsmtp` |
| macOS | `/usr/local/bin` | `/Library/Application Support/CMDsmtp` |
| FreeBSD | `/usr/local/bin` | `/var/db/cmdsmtp` |
| Windows | `Program Files\CMDsmtp` | `C:\ProgramData\CMDsmtp` |

On Linux with systemd, the service has a user of its own with few rights. Elsewhere it runs as the system.

## Ports

| Port | For |
| --- | --- |
| 8025 | The web interface |
| 25, 587, 465 | Mail from your devices. See [Listeners](listeners.md) |

The web interface can be reached from other computers. To keep it to this one, set `bind` under `ui` in `config.yaml` to `127.0.0.1:8025` and restart.

Some systems keep ports below 1024 for administrators. The service on Linux may use them. If you start the program yourself, allow it with `sudo setcap cap_net_bind_service=+ep cmdsmtp`, or choose other ports under **Listeners**.

## Options

| Option | Meaning |
| --- | --- |
| `--data-dir` | Folder for the config, key and databases |
| `--config` | Config file, if it isn't `config.yaml` in the data folder |
| `--ui-bind` | Address of the web interface, instead of the one in the config |
| `--smtp-bind` | Address of a single listener for the first start to make, instead of those on ports 25, 587 and 465 |

`cmdsmtp --help` lists the commands.

## The data folder

| File | Holds |
| --- | --- |
| `config.yaml` | Address, TLS, sign-in and log settings |
| `master.key` | The key to all stored passwords and sign-ins |
| `core.db` | Settings and the audit log |
| `mail.db` | Mail and the queue |
| `initial-password.txt` | The first password, until you choose your own |

> **Warning:** Keep a copy of `master.key` somewhere else. Without it, nobody can recover the stored passwords.

## Build it yourself

You need Go 1.27 and Node 22. In the folder with the source:

```
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -o cmdsmtp ./cmd/cmdsmtp
```

For an image, run `docker build -t cmdsmtp .` instead.
