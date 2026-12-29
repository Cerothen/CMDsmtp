# DKIM signatures

DKIM is a signature that shows receivers that a mail really comes from your domain.

Your provider usually signs your mail. Add a key here only if yours doesn't, or if it passes on mail of your own domain without a signature.

## Add a key

1. Choose **New DKIM key** and enter the **Domain**, the part after the @ of your sender addresses.
2. Leave **Your own key** empty, and CMDsmtp makes one. The **Selector** is a word that tells this key from others of the same domain.
3. After saving, a DNS record is shown. Add it as a TXT record where you manage the domain.
4. Choose **Check DNS record**. It can take some hours until everybody sees a new record.
5. Once the record is found, turn on **Sign mail**.

> **Warning:** If you sign before the record is there, receivers may treat your mail as forged.

CMDsmtp signs after the [transform rules](transform-rules.md), so their changes are covered. The key also signs for names below the domain.

If you delete a key, mail of that domain isn't signed any more, and the key can't be brought back.
