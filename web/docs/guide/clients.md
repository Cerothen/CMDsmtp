# Clients

A client is a device or a program that may send mail here. Everybody else is turned away.

## Approve a new device

Let the device send a mail. It then appears on the tab **Waiting** and on the dashboard, with its address. Choose **Approve** if you know it, or **Deny**.

What happens to the first mail is decided by the [listener](listeners.md#somebody-unknown): the device is asked to try again later, or the mail is held until you approve.

You can also add a client by hand with **New client**.

## How a client is recognized

| By | Good for |
| --- | --- |
| **Addresses** | Devices with a fixed address, such as `192.168.1.20`, or a whole network, such as `192.168.1.0/24` |
| **User name and password** | Programs, and devices whose address changes |
| **Certificate** | Devices that can show one. The listener must ask for it |
| **MAC address** | Devices in the same network whose address changes |

A sign-in counts first, then the MAC address, then the address. If several clients fit an address, the one with the smallest network counts.

> **Warning:** Don't enter large networks of the internet. Everybody there could send mail in your name. CMDsmtp asks you to type a word before it saves such a network.

## User name and password

1. Enter a **User name** and save.
2. Open the client again and make a password. Say what it is for, such as the name of the device.
3. Copy the password at once. It isn't shown again.

Make a password for each device. You can then delete one without touching the others.

## MAC address

It works only for devices in the same network as CMDsmtp, not behind a router and not in Docker. Somebody in your network could copy it, so it never counts as a sign-in: a listener that requires a password still does.

## Limits

They say how many recipients a client may write to in a minute, an hour and 24 hours. Above that, it is asked to try again later. 0 is no limit. A limit protects your account if a device is hacked or runs wild.

## Capture

**Capture instead of sending** keeps the client's mail here. The device believes that it was sent. You find it under [Mail, Captured](mail.md#captured-mail) and can still send it.

## In Docker

Some Docker setups show every device under the address of the Docker network. Don't approve that address, or everybody who reaches the port may send mail. Let devices sign in with a password instead.
