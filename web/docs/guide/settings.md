# Settings

What counts for the whole of CMDsmtp. Your own language and theme are under [Personal settings](personal-settings.md).

## Relay

**Name of this server** is how CMDsmtp introduces itself to other mail servers. Some of them want a name that exists on the internet.

**Approve new clients by themselves** lets everybody who can reach a listener send mail without asking. It helps while you set up many devices.

> **Warning:** Turn it off afterwards. Otherwise strangers who reach the port can send mail in your name.

## Suppression list

If a provider answers that a mailbox doesn't exist, the address goes on the [suppression list](suppressions.md) for as many days as you enter here.

## Notifications

The number of failed mails in an hour from which on the event *Mail failed* is told.

## Metrics

Numbers for Prometheus at `/metrics`. Prometheus needs an [API token](sign-in.md#api-tokens) that may read metrics, or an address that you list here.

## Let's Encrypt

These fields are for [certificates](certificates.md) that CMDsmtp fetches. Let's Encrypt always calls port 80. Change **Port for the check** only if your router or Docker passes port 80 on to another one.

## Keeping mail

| Field | Meaning |
| --- | --- |
| **Content** | How long you can read finished mail and send it again |
| **Log** | How long the list still shows who sent what to whom |
| **Content up to** | The content of larger mail is deleted within an hour after it was sent |

Mail in the queue is never deleted. The databases don't shrink at once, but step by step. The content isn't encrypted on the disk, but only the account that runs CMDsmtp, and administrators, can read it.
