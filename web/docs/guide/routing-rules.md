# Routing rules

Routing rules decide who sends a mail. They are checked from the top, separately for each recipient, and **the first one that matches counts**. If none does, the mail goes the usual way: through the failover group for all mail, or else through the default provider.

## Add a rule

1. Choose **New routing rule** and give it a name.
2. Add the **conditions**.
3. Choose the **destination**.

Drag rules by their handle, or use the arrows, to change the order. The switch turns a rule off without deleting it.

Rules apply to new mail. What is in the queue already keeps its way.

## Conditions

Either all conditions must fit, or one is enough. Without a condition, the rule applies to every mail.

| What | Example |
| --- | --- |
| Recipient, sender address | `ann@example.com` |
| From, subject, text, attachment name | A word in the mail |
| Header | `X-Priority` is `1` |
| Size | Over 10,000 KB |
| Client, listener, tag of the listener | The name of the item, or the listener's tag |
| Address of the client | In the network `192.168.1.0/24` |
| Recognized by | Its address, its password or its certificate |

**Sender address** is the one that the servers use among themselves. **From** is the one that people see. They can differ.

- **Fits the pattern:** `*` stands for any text, so `*@example.com` is everybody at that domain.
- **Fits the regular expression** is for experts: `^(alarm|error)`.

## Where mail goes

| Destination | What happens |
| --- | --- |
| **A provider** | This one sends |
| **A failover group** | The first one in the group that works sends |
| **The usual way** | As if there were no rule. Put it above others to make an exception |
| **Nobody, keep it here** | The mail is [captured](mail.md#captured-mail) |

**New** beside the field makes a provider or a group without leaving the rule. The pencil opens the chosen one.

## When a provider goes silent

Sometimes a provider gets the whole mail, but the connection breaks before it confirms. Nobody can tell whether the mail was delivered. Choose what is worse for this kind of mail: arriving twice or not at all.

- **Same provider again after 10 minutes** is the usual choice. In rare cases somebody gets the mail twice.
- **Same provider again, then the next one** is for mail that must arrive, such as alarms. It is offered only where there is a next one.
- **Don't send it again** is for mail that must not arrive twice.

Try a rule under [Test and preview](testing-rules.md) before you rely on it.
