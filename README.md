# CMDsmtp

A self-hosted SMTP relay in one file: devices and programs send mail to it, and it passes the mail on through Google, Microsoft 365, Proton, Exchange or any SMTP server.

**It can't relay mail yet.** So far it has the foundation: first start, encrypted storage, sign-in, the web interface and the audit log.

## Start

```sh
./cmdsmtp
```

The first start makes a `data` folder beside the program and prints a password for `admin`. Open http://127.0.0.1:8025 and sign in.

| Option | Meaning |
| --- | --- |
| `--data-dir` | Folder for the config, key and databases (default `data` beside the program) |
| `--config` | Config file (default `config.yaml` in the data folder) |
| `--ui-bind` | Address of the web interface, instead of the one in the config |

With Docker:

```sh
docker build -t cmdsmtp .
docker run -d --name cmdsmtp -p 127.0.0.1:8025:8025 -v cmdsmtp:/data cmdsmtp
docker logs cmdsmtp   # shows the first password
```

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
