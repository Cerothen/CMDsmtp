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
| **Connector** | Sending from any address of your domain, without a mailbox. Your organization recognizes CMDsmtp by its certificate or its public address |

With OAuth, authenticated SMTP must be turned on for the mailbox in the Microsoft 365 admin center.

### Set up a connector

You need a domain that is set up in Microsoft 365, and a network that lets port 25 out. Many internet providers and cloud services block it. Microsoft doesn't allow this way from programs that a third party hosts, such as in Azure.

1. In the [Microsoft 365 admin center](https://admin.microsoft.com/#/Domains), open your domain and its **DNS records**. Copy the value of the MX record, such as `example-com.mail.protection.outlook.com`.
2. Here, make a provider for Microsoft 365 and choose **Connector**. Enter that value as the server. Port 25 and STARTTLS are filled in.
3. In the [Exchange admin center](https://admin.cloud.microsoft/exchange#/connectors), under **Mail flow**, **Connectors**, choose **Add a connector**. It goes from **Your organization's email server** to **Office 365**.
4. Under **Authenticating sent email**, choose how it recognizes CMDsmtp:

   | Check | What to do |
   | --- | --- |
   | **Certificate**, the better one | Enter your domain there with a star, such as `*.example.com`. Here, choose a certificate for a name in this domain, such as `relay.example.com`, under **Client certificate** |
   | **IP address** | Enter the public address of your network. It must be fixed, and nobody outside your organization may use it |

5. Add your public address to the SPF record of the domain. Otherwise the mail may end up as junk.
6. Save, then choose **Send test email**, with a sender address in your domain and a recipient outside of it.

The certificate must come from a trusted authority; a self-signed one isn't accepted. [Fetch one from Let's Encrypt](certificates.md#fetch-one-from-lets-encrypt) or paste your own.

**Test connection** only shows that the server answers. Whether the connector recognizes you shows with the first mail to somebody outside. If the answer is `5.7.64 Relay Access Denied`, the certificate or the address doesn't fit the connector, or the sender address isn't in your domain.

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
