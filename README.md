<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/branding/logo-dark.svg">
    <img src="docs/branding/logo-light.svg" alt="CMDsmtp" height="56">
  </picture>
</h1>

**One place for all the mail your devices and programs send.**

The printer, the NAS, the web shop and that old script all want to send mail, and few of them can sign in to a modern mail service. Point them at CMDsmtp instead. It takes their mail, keeps it safe, and passes it on through Google, Microsoft 365, Proton Mail, Exchange or any other SMTP server. Your mail password is stored once, encrypted, instead of on every device. And when somebody asks "did that mail go out?", you can look it up.

It is a single program with a web interface built in. There is no database server to run and no configuration language to learn.

![The dashboard: a new device waits for approval, above the numbers of sent, waiting and failed mail](docs/screenshots/dashboard.png)

> **Beta.** CMDsmtp is young, and only previews have been released so far. The service and the packages have been tested on Linux only, and the OAuth sign-in only against a simulated service, not yet with real Google and Microsoft accounts. Try it beside your current setup before you rely on it, and please [report what breaks](https://github.com/Cerothen/CMDsmtp/issues).

## Highlights

- **No mail lost on the way.** A device hears "accepted" only after its mail is safely on the disk. After a crash or a power cut, CMDsmtp goes on where it stopped.
- **Failover.** If one provider is down or has reached its limit, the next one sends.
- **Approve devices with one click.** Unknown devices wait on the dashboard. Known ones are recognized by address, password, certificate or MAC address, each with its own limits.
- **Rules.** Choose the provider by sender, recipient, subject, device and more. Change the sender, subject, text or headers on the way, and preview the result with a real mail first.
- **See every mail.** Search it, read it, compare what came in with what went out, see each answer of the provider, and send it again.
- **Capture instead of sending.** Let a test system "send" as much as it likes; its mail stays here.
- **Modern sign-in.** OAuth for Google and Microsoft 365, single sign-on with roles for your team, API tokens for programs.
- **Runs quietly.** Alerts by email, Telegram, Teams, Slack, Discord, ntfy or webhook, updates that go back if they fail, backups, Prometheus metrics and an audit log.

| Rules decide who sends what | Every change is there to see |
| --- | --- |
| ![A list of routing rules](docs/screenshots/rules.png) | ![A mail before and after the rules, side by side](docs/screenshots/changes.png) |

<details>
<summary>The list of mail</summary>

![The list of mail with the status of each one](docs/screenshots/mail.png)

</details>

## Install

**Debian and Ubuntu:** download the `.deb` for your computer from the [releases](https://github.com/Cerothen/CMDsmtp/releases), then:

```sh
sudo apt install ./cmdsmtp_*.deb
sudo cat /var/lib/cmdsmtp/initial-password.txt
```

**Docker:**

```sh
docker run -d --name cmdsmtp --restart unless-stopped -v cmdsmtp:/data \
  -p 8025:8025 -p 25:25 -p 587:587 -p 465:465 ghcr.io/cerothen/cmdsmtp:beta
docker logs cmdsmtp
```

The last command of each shows the first password. Open `https://<that computer>:8025`, accept the self-signed certificate, and sign in as `admin`. [Getting started](web/docs/guide/getting-started.md) leads from there to the first delivered mail.

Fedora, Arch, Alpine, Flatpak, Windows, macOS, FreeBSD and building it yourself: see [Installation](web/docs/guide/installation.md). It also explains what to watch out for with Docker.

## Learn more

The same articles are in the program, under **Help**.

- [All articles](web/docs/guide/index.md)
- [Installation](web/docs/guide/installation.md), [getting started](web/docs/guide/getting-started.md), [updates](web/docs/guide/updates.md), [backups](web/docs/guide/backups.md)
- [Providers](web/docs/guide/providers.md), [failover groups](web/docs/guide/failover-groups.md), [routing rules](web/docs/guide/routing-rules.md), [transform rules](web/docs/guide/transform-rules.md)
- [How CMDsmtp is built](web/docs/guide/design.md): the choices behind it, and what they cost
- [Changelog](CHANGELOG.md)

## License and credits

CMDsmtp is under the [Apache License 2.0](LICENSE).

It stands on the work of others, above all [Go](https://go.dev), [SQLite](https://sqlite.org) through [modernc.org/sqlite](https://gitlab.com/cznic/sqlite), [go-smtp](https://github.com/emersion/go-smtp), [React](https://react.dev), [Mantine](https://mantine.dev) and [Tabler Icons](https://tabler.io/icons). Each release has the licenses of all libraries in `THIRD_PARTY_LICENSES.md`.

Written with the help of AI: [@claude](https://github.com/claude)
