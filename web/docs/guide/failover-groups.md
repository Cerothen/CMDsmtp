# Failover groups

A failover group is a chain of providers. If the first can't send, the next one does.

## Make a group

1. Choose **New failover group** and give it a name.
2. Choose **Add provider** for each one, in the order in which they should be tried. **Create a new one** at the end of that menu makes a provider on the spot.
3. Drag a provider by its handle, or use the arrows, to change the order. A click on its name opens it.

**Use for all mail** puts the group in place of the default provider. Only one group can have this. Without it, the group is used only where a [routing rule](routing-rules.md) names it.

## When the next one sends

The next provider takes over when one

- can't be reached or refuses the sign-in,
- has put a mail off as often as **Attempts before switching** says,
- has reached its limit, or refuses the mail by its own rules, if **Switch when a provider refuses because of its rules** is on.

The others are never asked when

- the address doesn't exist or the content was refused, because that is final,
- a provider got the mail without confirming it. Only that one gets it again, because the mail could otherwise arrive twice. A [routing rule](routing-rules.md#when-a-provider-goes-silent) can allow the next one.
