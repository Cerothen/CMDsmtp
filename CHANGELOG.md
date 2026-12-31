# Changelog

## v2026.12.31.1653

The first full release. The program is the same as the preview 2026.12.31.1632; only the readme and the article about the installation changed.

## v2026.12.31.1632

### NEW

- Two more help articles: Installation, for every system, and How CMDsmtp is built, with the choices behind it.
- Microsoft 365 can send through a connector, without a mailbox: choose **Connector** as the way to sign in. The steps are in the window and in the help.

### IMPROVED

- The articles about certificates, updates and backups say more: reverse proxies, what happens during an update, and the passphrase on the command line.
- The client certificate and the certificate fingerprint of a provider stand under Server, below the encryption, and no longer under Limits.

### FIXED

- The client certificate of a provider is now also shown to servers that name other issuers. Before, such a server got none.

## v2026.12.30.0424

### NEW

- HTTPS for the web interface without any setup: CMDsmtp makes a self-signed certificate and renews it. The browser warns the first time; accept it once on each device. Old `http://` addresses lead to HTTPS, `http://localhost:8025` works as before, and so do reverse proxies and programs that use the API. If people sign in through another service and its return address begins with `http://`, change it there to `https://`. `self_signed: false` in `config.yaml` turns HTTPS off.
- Signing in with the password can be turned off once single sign-on works, under Settings, Single sign-on. An admin has to have signed in through the service first. If the service fails, `cmdsmtp reset-password` on the computer brings the password back.
- More changes for transform rules: prepend, append or replace the whole subject or body, replace the sender name, replace only the return address, and set the reply address. Each one says what it does.
- **Test and preview** takes an earlier mail and shows how it looks before and after the current rules. The window of a mail has a button for it.
- The window of a mail lists the transforms that were applied to it, and says when a rule matched but found nothing to change.
- A warning if Gmail may replace the From address that a rule set with the one of its account.

### IMPROVED

- Viewers see which rules changed a mail, but no longer the changed text.

### FIXED

- A transform rule for the sender address now changes the From address that people see. Before, it changed only the return address, which hardly anybody sees. Rules you have already work this way too; for the old way, use *Replace only the return address*.

## v2026.12.29.0535

### NEW

- The web interface speaks English, French, German and Italian. It starts in the language of the browser; choose another under Settings, Personal. Dates and numbers follow the language. Alerts, audit log entries and the answers of providers stay in English.
- Personal settings for everybody, whatever their role: language, theme and, for the superuser, the password.
- Linked items open where they are used: from a rule to its provider or failover group, from a group to its providers, from a listener to its certificate. *New* beside them makes one that is chosen after saving.
- Providers, failover groups and certificates show what uses them, also in the question before deleting.
- A help section with 20 articles and a search, also readable before signing in. **? Help** on every page and **?** in every window slide out the right article beside your work, and nothing typed is lost. The articles are in English.
- Search with Ctrl+K, or the magnifier at the top: finds every page, setting, field and item, and the help, and starts something new. It leads right to the field and lights it up.

### IMPROVED

- More fields explain themselves: the (i) beside the name says what a field does, with a link to the help where there is more to say.
- Releases have the program itself for Windows, macOS, Linux and FreeBSD, with nothing to unpack. If you run the program from an archive of 2026.12.29.0400, download the next version once by hand; after that, updates work by themselves again. Installed packages update as before.

## v2026.12.29.0400

### NEW

- Packages for Debian and Ubuntu, Fedora, Arch and Alpine, and a Flatpak. They take over from `cmdsmtp --install`, and update from the web interface too (on Alpine from the command line).
- Updates: CMDsmtp looks for a new version once a day and tells you, or installs it by itself if you like. Settings are backed up first, and if the new version doesn't start, the old one comes back. Also with the command `update`.
- `cmdsmtp --install` makes CMDsmtp a service that starts with the computer, on Linux, Windows, macOS and FreeBSD. `--uninstall` removes it and keeps the data.
- Certificates from Let's Encrypt, fetched and renewed by CMDsmtp.
- DKIM signatures for your own domains, with a check of the DNS record.
- Devices in the same network can be recognized by their MAC address.
- Before a client or a setting lets strangers send, you have to type a word, and the dashboard warns as long as it stays that way.
- Notifications by email, Telegram, Microsoft Teams, Slack, Discord, ntfy or webhook: when a provider doesn't work, mail failed, a new client waits, a client reached its limit, or another provider stepped in. Repeats are grouped.
- Statistics by day, provider, client and rule, also as CSV.
- A logo of its own: an envelope whose lower half is an arrow, in the colours of the theme.
- Single sign-on with OpenID Connect, with the roles Admin, Operator and Viewer.
- API tokens that may do only what you choose, with an end date and allowed addresses.
- Metrics for Prometheus, off until you turn them on.
- Backup while CMDsmtp runs, encrypted if you like, and restore on the same or another computer.
- Routing rules choose a provider, a failover group or no sending at all by recipient, sender, subject, text, attachments, size, client, listener and more. The first that matches counts, separately for each recipient.
- When a provider goes silent after getting a mail, no other provider gets that mail by itself. Only that one tries again, unless a routing rule says otherwise.
- Transform rules change headers, addresses, subject and text, or send a copy. The mail as it came is kept.
- Test a message shows what the rules make of it, without sending it.
- Mail can be read in its window: formatted, raw, what the rules changed, and its attachments. Scripts never run, and pictures from the internet load only on request. Each reading is in the audit log.
- Mail that wasn't delivered can be sent with another provider.
- A provider can list the sender addresses it accepts, and a listener can have a tag for rules.
- Failover groups: the next provider sends when one can't be reached, refuses the sign-in, puts a mail off too often or has reached its limit.
- Suppression list for addresses that get no mail. Mailboxes that don't exist are added by themselves.
- Limits for each client per minute, hour and day, and for each provider per minute and day.
- Capture: a client's mail is kept in CMDsmtp instead of being sent, for testing.
- Clients can sign in with a certificate, and CMDsmtp can show one to a provider.
- PROXY header from trusted load balancers, so that clients behind them are recognized.
- The first start listens for mail on ports 25 (STARTTLS possible), 587 (STARTTLS required) and 465 (TLS). The web interface listens on all addresses, set in `config.yaml`.
- Sign-in with OAuth for Google, Microsoft 365 (as a person or as an app) and other services. The permission is stored encrypted and renewed by itself.
- Choose Google, Microsoft 365, Proton Mail or Exchange Server for a provider, and its settings are filled in, with the steps to set it up.
- Relays mail through any SMTP server, with STARTTLS, TLS or no encryption, and with or without a password.
- Listeners on any number of ports, each with its own encryption, certificate, password and limit settings.
- Clients are recognized by address or by user name and password. Unknown ones wait for approval; a listener can also take and hold their mail.
- A queue on the disk that survives a crash, tries again for two days, and then only for recipients who still wait.
- List of all mail with every recipient, attempt and answer. Mail can be sent again or stopped.
- Connection test and test email for providers.
- Old mail is deleted by itself after a time you choose.
- First start with an empty data folder creates the config, the master key, both databases and a password for `admin`.
- Web interface with sign-in, dashboard, audit log and 16 themes. Midnight is the default.
- Commands `reset-password`, `healthcheck` and `version`.
- Docker image for a user without root rights, with a health check.
