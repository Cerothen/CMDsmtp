# CMDsmtp

A self-hosted SMTP relay in one file: devices and programs send mail to it, and it passes the mail on through your mail service.

**Early version.** It relays mail through Google, Microsoft 365, Proton Mail, Exchange or any other SMTP server. Fallback providers and rules are still to come. The sign-in with OAuth is tested against a simulated service, not yet against real Google and Microsoft accounts.

## Start

```sh
./cmdsmtp
```

The first start makes a `data` folder beside the program and prints a password for `admin`. Open http://localhost:8025 and sign in. Then:

1. Under **Providers**, choose the service that sends your mail and follow the steps there. Then send a test email.
2. Point a device at this computer, port 2525. Its first mail is refused for now, and the device appears on the dashboard.
3. Approve it. From then on its mail goes out. Programs can also sign in with a user name and password, which you make under **Clients**.

| Option | Meaning |
| --- | --- |
| `--data-dir` | Folder for the config, key and databases (default `data` beside the program) |
| `--config` | Config file (default `config.yaml` in the data folder) |
| `--ui-bind` | Address of the web interface, instead of the one in the config |
| `--smtp-bind` | Address of the listener that the first start makes (default `:2525`) |

With Docker:

```sh
docker build -t cmdsmtp .
docker run -d --name cmdsmtp -p 127.0.0.1:8025:8025 -p 2525:2525 -v cmdsmtp:/data cmdsmtp
docker logs cmdsmtp   # shows the first password
```

CMDsmtp recognizes devices by their address. Some Docker setups, such as Docker Desktop, show every device under the address of the Docker network. Don't approve that address, or everybody who reaches the port may send mail. Use `--network host` on Linux, or sign-in with a password.

## Sign-in with Google and Microsoft 365

Both use OAuth with an app that you register yourself; the steps are in the provider's window. CMDsmtp stores the permission encrypted and renews it. If it is taken back, mail waits in the queue, the dashboard says so, and an alert goes to ntfy, Discord, Slack or a webhook if you set one under **Settings**.

The services send you back only to a public HTTPS address or to `localhost`. If you open CMDsmtp under another address, the last page of the sign-in doesn't load: copy its address and paste it into the provider's window.

## What happens to a mail

- A device hears "250" only after the mail is safely on the disk. If the program or the computer stops, it goes on after the next start.
- After a temporary problem it is tried again, first after a minute, then with longer pauses, for two days.
- If the connection breaks just as a provider takes a mail, nobody can tell whether it arrived. CMDsmtp sends it again, so in rare cases somebody gets it twice.
- The content is kept for 30 days and the log for 180 days. Both can be changed under **Settings**. The content isn't encrypted on the disk; stored passwords are.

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

Apache 2.0, see [LICENSE](LICENSE). Parts of the interface come from [Themis](https://github.com/Cerothen/Themis), under the same license.
