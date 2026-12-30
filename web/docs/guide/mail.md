# Mail and the queue

Every mail that CMDsmtp accepted is listed under **Mail**. Click one to see each recipient, each attempt and what the provider answered.

A device hears that its mail was accepted only after it is safely on the disk. If the computer stops, CMDsmtp goes on after the next start.

## All mail

The newest mail is at the top. Search by subject, address or client, or show only one status.

| Status | Meaning |
| --- | --- |
| Held | Waits until somebody approves the client. After 7 days it fails |
| Queued | Goes out as soon as a connection is free |
| Sending | Is being handed to the provider now |
| Trying again | The provider couldn't take it yet |
| Sent | The provider took it |
| Failed | It was refused for good, or somebody stopped it |
| Gave up | Trying didn't help, or a routing rule allows no further attempt |
| No answer | The provider got the whole mail but didn't confirm it. This stands beside an attempt |
| Captured | Kept here instead of being sent |

## The queue

The queue holds what isn't finished. After a temporary problem CMDsmtp tries again by itself: first after a minute, then with longer pauses of up to 4 hours, for two days.

**No answer** means that the connection broke just after the provider got the mail. Nobody can tell whether it was delivered. CMDsmtp waits 10 minutes and gives it to the same provider again, so in rare cases somebody gets a mail twice. A [routing rule](routing-rules.md#when-a-provider-goes-silent) can forbid that, or allow the next provider of a group.

## Captured mail

Mail stays here instead of being sent if its [client](clients.md#capture) or a [routing rule](routing-rules.md#where-mail-goes) says so. That is useful for trying out a new device. The device believes that its mail was sent.

Open a captured mail and choose **Send now** to send it after all.

## Read a mail

The window of a mail has several tabs. **Summary** also lists which [transform rules](transform-rules.md) changed the mail, and how. **Formatted** shows it as in a mail program, **Raw** shows its source, and **Changes** compares the mail as it came with the mail as it goes out.

- Scripts in a mail never run, and links lead nowhere.
- Pictures from the internet load only when you ask for them, because loading them can tell the sender that somebody reads the mail.
- Attachments are not checked for viruses.
- Passwords and permissions in headers are hidden.
- Every reading is noted in the audit log.

Viewers see who sent what to whom, but not the content.

## Send again or stop

**Send again** covers only the recipients who haven't received the mail. The arrow beside it sends with a provider of your choice. Sending again also reaches addresses on the [suppression list](suppressions.md).

**Stop sending** ends all attempts. Whoever hasn't received the mail doesn't get it, but you can send it again later.

Once the content was deleted, a mail can't be sent again. How long it is kept is set under [Settings](settings.md#keeping-mail).
