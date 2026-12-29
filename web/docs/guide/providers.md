# Providers

A provider is the mail server that delivers for you: that of your mail service, your company or your own.

## Add a provider

1. Choose **New provider** and the **Service**. Server and port are then filled in.
2. Sign in, as described below for each service.
3. **Test connection** signs in without sending anything.
4. Save, then choose **Send test email**. It goes the same way as any other mail.

The **default provider** sends everything that no [routing rule](routing-rules.md) gives to another one. A [failover group](failover-groups.md) can take its place.

## Google

There are two ways.

**OAuth** is the better one. You register an app of your own with Google, and the steps are in the window. If you don't have Google Workspace, choose *External* and publish the app. Otherwise Google ends the sign-in after 7 days.

**A password** works too, but not your normal one. Turn on 2-Step Verification for the account and make an app password.

## Microsoft 365

Microsoft turns off passwords for sending mail, step by step from the end of January 2027. So use OAuth.

| Way | For |
| --- | --- |
| **OAuth** | Somebody signs in once with a mailbox |
| **OAuth as an app** | Nobody signs in. An administrator gives the app access to a mailbox, with a few commands in PowerShell |

In both cases, authenticated SMTP must be turned on for the mailbox in the Microsoft 365 admin center.

## Proton Mail

You need a paid plan with an address of your own domain. Make an SMTP token for that address in the settings of Proton Mail, and enter it here as the password.

## Connect with OAuth

Save the provider, then choose **Connect**. The service asks you to sign in and to allow sending mail.

Services send you back only to a public HTTPS address or to `localhost`. If you open CMDsmtp under another address, the last page doesn't load. Copy its address and paste it into the window of the provider.

CMDsmtp renews the permission by itself. If somebody takes it back at the service, open the provider and connect again.

## Server and encryption

| Encryption | Usual port |
| --- | --- |
| **STARTTLS** | 587 |
| **TLS** | 465 |
| **None** | 25, only inside your own network |

If your server has a self-signed certificate, enter its **Certificate fingerprint**. A few servers want a **Client certificate**: see [Certificates](certificates.md#for-a-provider).

**Accepted sender addresses** is optional. If you list them, the [test of rules](testing-rules.md) warns when a mail comes from another address.

## Limits

Many services allow only so many mails a minute or a day. Enter these limits, and CMDsmtp keeps to them. Once a limit is reached, mail waits, or the next provider of a failover group gets it. 0 is no limit.

## If a provider doesn't work

- If it refuses the sign-in, CMDsmtp pauses it for 5 minutes, so that the account isn't locked. Mail waits in the queue.
- The reason stands on the dashboard and beside the provider's status.
- Under [Notifications](notifications.md) you choose who hears about it.

An address that doesn't exist is final. No other provider gets that mail.

## Good delivery

SPF is a DNS record that names the servers that may send for your domain. It must include your provider, whose help pages say how. [DKIM](dkim.md) is a signature that your provider usually adds.
