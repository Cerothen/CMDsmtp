# Listeners

A listener is a port where CMDsmtp takes mail. The first start makes three:

| Port | Encryption | For |
| --- | --- | --- |
| 25 | STARTTLS if the device wants it | Old devices. Without encryption, it never takes a password |
| 587 | STARTTLS, required | Most devices and programs |
| 465 | TLS from the start | Devices that offer only "SSL" |

Changes work at once. A mail that is just coming in is finished first.

## Address and port

Only a port, such as `587`, listens on all addresses of this computer. `127.0.0.1:587` takes mail only from programs on the same computer.

## If a listener doesn't work

Point at its status to see why. Usually another program uses the port already, or the system keeps ports below 1024 for administrators. Stop the other program, or choose another port.

## Encryption and certificate

The certificate that CMDsmtp makes for itself encrypts, and that is enough for most devices. If a device complains that it can't trust it, choose another [certificate](certificates.md). **New** beside the field makes one on the spot.

## Password

| Choice | Meaning |
| --- | --- |
| **Not offered** | Clients are recognized only by their address, MAC address or certificate |
| **Possible** | Known addresses need no password. Others can sign in |
| **Required** | Everybody signs in, wherever they come from |

Choose *Required* if the port can be reached from the internet.

## Somebody unknown

Whoever isn't known yet waits for approval under [Clients](clients.md). Until then, their mail can be treated in two ways:

- **Try again later:** the device keeps the mail and sends it again. Simple devices may lose it.
- **Take and hold the mail:** CMDsmtp keeps it and sends it once you approve. After 7 days it fails.

## Client certificates

A client can prove who it is with a certificate instead of a password. Set the listener to ask for one, and enter the fingerprint at the [client](clients.md#how-a-client-is-recognized).

## Behind a load balancer

Enter the address of the load balancer under **Trusted proxies**. It must then send a PROXY header, which names the real sender. Anybody else who sends such a header is cut off.

## Tag

A word of your own that [rules](routing-rules.md#conditions) can ask for. With it, several listeners can share a rule.
