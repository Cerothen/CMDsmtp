# Changelog

## Unreleased

### NEW

- Relays mail through any SMTP server, with STARTTLS, TLS or no encryption, and with or without a password.
- Listeners on any number of ports, each with its own encryption, certificate, password and limit settings. The first start makes one on port 2525.
- Clients are recognized by address or by user name and password. Unknown ones wait for approval; a listener can also take and hold their mail.
- A queue on the disk that survives a crash, tries again for two days and never sends to somebody who already got the mail.
- List of all mail with every recipient, attempt and answer. Mail can be sent again or stopped.
- Connection test and test email for providers.
- Old mail is deleted by itself after a time you choose.
- First start with an empty data folder creates the config, the master key, both databases and a password for `admin`.
- Web interface with sign-in, dashboard, audit log and 16 themes. Ember is the default.
- Commands `reset-password`, `healthcheck` and `version`.
- Docker image for a user without root rights, with a health check.
