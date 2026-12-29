# Transform rules

Transform rules change a mail before it goes out. **Every rule that matches does its work**, from the top. The mail as it came is kept beside the changed one.

## Add a rule

1. Choose **New transform rule** and give it a name.
2. Add conditions. They work as in [routing rules](routing-rules.md#conditions).
3. Choose **Add change** for each thing the rule should do.

## Changes

| Change | What it is for |
| --- | --- |
| Put before the subject | `[Warehouse]` before each subject |
| Replace in the subject, replace in the text | Swap a word for another |
| Add to the end of the text | A line with the name of your company |
| Set header | Sets a header, whether it was there or not |
| Add header, replace in header, remove header | Single headers, such as `Reply-To` |
| Change the sender address | For providers that accept only the address of the account |
| Send a copy to | One more recipient, whom the others don't see |

For replacing, *Find* can be a regular expression. `$1` then stands for what its first group found.

## What isn't changed

- Signed and encrypted parts, because that would break them.
- Headers that CMDsmtp or the structure of the mail needs.
- Texts that are too long. The window of the mail then says so.

A change can break the DKIM signature that a mail came with. The provider usually signs again, or [CMDsmtp does](dkim.md).

Rules apply to new mail. What is in the queue already keeps its changes. In the window of a mail, the tab **Changes** shows what the rules did.
