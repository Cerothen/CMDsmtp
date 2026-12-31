# How CMDsmtp is built

This article is for the curious. It explains the choices behind CMDsmtp, and what each of them costs. You don't need it to use the program.

## One file

The relay, the web interface, this help and the database engine are in one program, written in Go without any C libraries. So the same source runs on Linux, Windows, macOS and FreeBSD, and there is nothing else to install or keep up to date.

**The price:** one computer does the work. CMDsmtp can't spread over several.

## On the disk before "accepted"

A device hears that its mail was accepted only after the mail is written to the disk. The queue is in the same database, so mail and queue can't disagree. The tests kill the program again and again while a thousand mails go through, and check that none is lost.

**The price:** accepting a mail takes as long as the disk needs to write it.

## Rather twice than never

Sometimes the connection breaks just after a provider got a mail, and nobody can tell whether it was delivered. CMDsmtp then gives it to the same provider again after 10 minutes. It doesn't switch to another provider by itself, because then the mail would more likely arrive twice.

**The price:** in rare cases somebody gets a mail twice. Where that is worse than not at all, a [routing rule](routing-rules.md#when-a-provider-goes-silent) forbids the second attempt.

## The original stays

A mail is kept byte for byte as it came. A [transform rule](transform-rules.md) makes a changed version beside it, and touches only the parts it is about. That keeps signatures and unusual mail intact, and you can always compare both. [Test and preview](testing-rules.md) uses the same code as real mail, so its result is the real one.

**The price:** changed mail takes more space, until its content is [deleted](settings.md#keeping-mail).

## Strangers have to ask

A relay that sends for everybody is soon used by spammers. So nobody may send until you approve them or give them a password. Limits for each [client](clients.md#limits) hold back a device that was hacked.

**The price:** the first mail of a new device is put off. A listener can [hold it](listeners.md#somebody-unknown) instead.

## Secrets

- Passwords and sign-ins of your providers are encrypted with AES-256-GCM. The key is a file of its own, `master.key`, so a copy of the database alone gives nothing away.
- Your own password is stored only as an Argon2id hash.
- Passwords in the headers of a mail are hidden from everybody who reads it, and each reading is in the [audit log](audit-log.md).
- HTML mail is cleaned and shown in a closed frame, without scripts and without pictures from the internet.

**The price:** if you lose `master.key`, you have to enter the passwords again. The content of mail isn't encrypted on the disk; only the account that runs CMDsmtp, and administrators, can read it.

## Few rights

On Linux with systemd, the service runs with a user of its own and can't change its own program. A small helper, `cmdsmtp-update`, installs [updates](updates.md#how-an-update-works) as root. The service tells it nothing but the version, so somebody who takes over the service can't make it install something else.

## What it isn't

CMDsmtp only passes mail on. It has no mailboxes, doesn't filter spam or viruses, and doesn't deliver straight to the servers of the recipients: a [provider](providers.md) with a good name does that better.
