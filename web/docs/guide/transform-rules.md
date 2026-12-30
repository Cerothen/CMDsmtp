# Transform rules

Transform rules change a mail before it goes out. **Every rule that matches does its work**, from the top. The mail as it came is kept beside the changed one.

## Add a rule

1. Choose **New transform rule** and give it a name.
2. Add conditions. They work as in [routing rules](routing-rules.md#conditions).
3. Choose **Add change** for each thing the rule should do.

## Changes

| Change | What it does |
| --- | --- |
| Prepend to the subject, append to the subject | `[Warehouse]` before each subject. A subject that has it already stays as it is |
| Replace the whole subject | The same subject for every mail |
| Find and replace in the subject | Swap a word for another |
| Prepend to the body, append to the body | A paragraph above or below the message, such as the name of your company |
| Replace the whole body | Another message instead of the one that came. Attachments stay |
| Find and replace in the body | Swap a word for another |
| Replace the sender address | The From address that people see. See [below](#replace-the-sender) |
| Replace the sender name | The name beside the From address |
| Replace only the return address | The address that servers use among themselves. People don't see it |
| Set the reply address | Answers go there instead of to the sender |
| Send a copy to | One more recipient, whom the others don't see |
| Set header | Sets a header, whether it was there or not |
| Add header, find and replace in header, remove header | Single headers |

For replacing, *Find* can be a regular expression. `$1` then stands for what its first group found.

## Replace the sender

**Replace the sender address** changes the From address, and with it the address that gets notices of failure. The name beside it stays, and a *Sender* header with another address is removed. A rule without conditions does this for every mail.

The provider has the last word. Gmail puts the address of its account back, unless the new one is set up there: in Gmail under *Settings*, *Accounts*, *Send mail as*. Then list it in the [provider](providers.md) under **Accepted sender addresses**, and the warning about it goes away. Other providers may refuse an address that they don't know.

## What isn't changed

- Signed and encrypted parts, because that would break them.
- Headers that CMDsmtp or the structure of the mail needs.
- Texts that are too long. The window of the mail then says so.

A change can break the DKIM signature that a mail came with. The provider usually signs again, or [CMDsmtp does](dkim.md).

Rules apply to new mail. What is in the queue already keeps its changes. [Test and preview](testing-rules.md) shows what the rules make of a mail. The window of each mail lists the changes under **Transforms applied**, also when a rule matched and found nothing to change. The tab **Changes** compares both versions.

Test emails from the page **Providers** and notifications don't go through the rules.
