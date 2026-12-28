# Changelog

## Unreleased

### NEW

- Sign-in with OAuth for Google, Microsoft 365 (as a person or as an app) and other services. The permission is stored encrypted and renewed by itself.
- Choose Google, Microsoft 365, Proton Mail or Exchange Server for a provider, and its settings are filled in, with the steps to set it up.
- Alerts to ntfy, Discord, Slack or a webhook when a provider's sign-in is refused or it can't be reached, and when it works again.
- Relays mail through any SMTP server, with STARTTLS, TLS or no encryption, and with or without a password.
- Listeners on any number of ports, each with its own encryption, certificate, password and limit settings. The first start makes one on port 2525.
- Clients are recognized by address or by user name and password. Unknown ones wait for approval; a listener can also take and hold their mail.
- A queue on the disk that survives a crash, tries again for two days, and then only for recipients who still wait.
- List of all mail with every recipient, attempt and answer. Mail can be sent again or stopped.
- Connection test and test email for providers.
- Old mail is deleted by itself after a time you choose.
- First start with an empty data folder creates the config, the master key, both databases and a password for `admin`.
- Web interface with sign-in, dashboard, audit log and 16 themes. Ember is the default.
- Commands `reset-password`, `healthcheck` and `version`.
- Docker image for a user without root rights, with a health check.
