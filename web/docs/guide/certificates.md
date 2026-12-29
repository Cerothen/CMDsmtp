# Certificates

A certificate lets devices encrypt the connection and check who they are talking to. The self-signed one that CMDsmtp makes only encrypts. These certificates are for mail; the web interface takes its own from the files named in `config.yaml`.

## Fetch one from Let's Encrypt

It is free, and CMDsmtp renews it in time. You need a name such as `mail.example.com` that leads to this computer from the internet.

1. Pass port 80 of your router on to this computer. Let's Encrypt calls it to check the name.
2. Choose **New certificate** and **Fetch it**, and enter the name.
3. Save. Until the certificate arrives, a self-signed one is used.
4. Choose the certificate at the [listener](listeners.md#encryption-and-certificate).

If it can't be fetched, the reason is shown when you open the certificate. **Try again now** starts another attempt. If port 80 arrives at another port of this computer, change that under [Settings](settings.md#lets-encrypt).

## Paste your own

Choose **Paste it**, and enter the certificate with its whole chain, your own first, and the private key without a password. Both are in PEM form, which begins with `-----BEGIN`. The key is stored encrypted and never shown again.

Remember to paste a new one before it expires. The list shows a mark 30 days ahead.

## For a provider

A few servers ask CMDsmtp for a certificate too. Paste it here, and choose it in the window of the [provider](providers.md#server-and-encryption) under **Client certificate**.

## Delete a certificate

A certificate that is in use can't be deleted. **Used by** shows where; choose another one there first.
