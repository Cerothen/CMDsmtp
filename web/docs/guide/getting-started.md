# Getting started

Three steps lead from an empty CMDsmtp to the first delivered mail. The dashboard shows them until they are done. If CMDsmtp doesn't run yet, begin with the [installation](installation.md).

## Add a provider

A provider is the mail server that delivers for you.

1. Open **Providers** and choose **New provider**.
2. Choose the service. For Google, Microsoft 365 and Proton Mail, the steps to follow there are shown in the window.
3. Save, then choose **Send test email**.

More about this: [Providers](providers.md).

## Let a device send

1. On the device, enter the address of this computer as the mail server, with one of these ports:

   | Port | Encryption |
   | --- | --- |
   | 25 | STARTTLS if the device wants it. For old devices also none |
   | 587 | STARTTLS, required |
   | 465 | TLS from the start |

2. Let the device send a mail. The first one is refused for now, because CMDsmtp doesn't know the device.
3. The device appears on the dashboard under **Waiting for your answer**. If you know its address, choose **Approve**.

From then on its mail goes out. A program can also sign in with a user name and a password: see [Clients](clients.md#user-name-and-password).

> **Warning:** Approve only addresses that you know. Whoever is approved can send mail in your name.

## The dashboard

- **Warnings** at the top need something from you. Each one says how to settle it.
- **Waiting for your answer** lists new devices that tried to send.
- **Sent** and **Failed** count the mail that was finished in the last 24 hours. **In the queue** counts what is there now.
- **System** shows which version runs, since when, and how large the two databases are.
- **Recent activity** has the newest entries of the [audit log](audit-log.md).

## Keep the master key

The passwords and sign-ins of your providers are stored encrypted. The key to them is the file `master.key` in the data folder. Without it, nobody can recover them, not even you.

Copy the file to a safe place, then choose **I have a copy** in the warning on the dashboard. A [backup](backups.md) can include the key as well.

## Find something

Press **Ctrl+K**, or choose the magnifier at the top. Type a few letters of a page, a setting, a field, an item or a word of the help. **Enter** leads right to it. With nothing typed, the list shows all pages and what you can make.

**? Help** at the top of a page, and **?** in a window, show the article about what you are doing. The **(i)** beside a field explains that field.
