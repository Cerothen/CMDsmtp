# Sign-in and API tokens

The name and password from the first start belong to the **superuser**. They work as long as you don't [turn that off](#without-a-password). After the first start, the password is in the file `initial-password.txt` in the data folder.

## Sign in

Enter the name and the password. If a button of another service is shown below, you can sign in with your account there.

After several wrong passwords you have to wait a little. If you forgot the password of the superuser, run `cmdsmtp reset-password` on the computer and restart CMDsmtp.

## Single sign-on

People sign in with the account they already have, at any service that speaks OpenID Connect, such as Microsoft Entra ID, Google, Keycloak or Authentik.

1. Register CMDsmtp at the service, with the **return address** that is shown here.
2. Enter the **Issuer**, the address of the service, and the client ID and secret that you got there.
3. Enter the names of the groups for each role, exactly as the service sends them.
4. Save, sign out, and try the new button.

The return address begins with `https://` if you open CMDsmtp that way. If it was registered with `http://`, change it at the service.

If nobody gets in, check **Claim with the groups**. That is the name under which your service sends the groups.

## Without a password

Once single sign-on works, you can turn off signing in with the password, under **Single sign-on**. Then the sign-in page shows only the button of the service.

1. Save the settings of the service, with at least one group for **Admins**.
2. Sign in through the service as an admin, for example in a private window. Before that, the switch can't be used, so that you don't lock yourself out.
3. Turn on **Turn off signing in with the password** and save. Everybody who signed in with the password is signed out, except you.

To change the service, its secret or the groups for admins later, turn the switch off in the same step. Then sign in once more and turn it on again.

Making a backup in the web interface needs the superuser. Without the password, use `cmdsmtp backup` on the computer. API tokens and the sign-in of devices that send mail stay as they are.

**If the service doesn't work and nobody gets in**, run `cmdsmtp reset-password` on the computer and restart CMDsmtp. The superuser gets a new password and can sign in with it again. If your data isn't in the usual place, add `--data-dir` and the folder.

## Roles

| Role | May |
| --- | --- |
| **Superuser** | Everything |
| **Admin** | Everything except backups |
| **Operator** | Read and resend mail, manage clients and rules |
| **Viewer** | See the numbers and the list of mail, but no content |

Whoever is in several groups gets the highest role. Whoever is in none can't sign in. A change of the groups counts from the next sign-in, which is needed at least every 12 hours.

## API tokens

With a token, a program can use CMDsmtp without a password.

1. Choose **New API token** and say what it may do. Give it only what it needs.
2. Say how long it is valid, and from which addresses it works.
3. Copy the token at once. It isn't shown again.

The program sends it in a header:

```
curl -H "Authorization: Bearer <token>" http://localhost:8025/api/mail
```

From another computer, use `https://` and the address of this one. The program then has to accept the self-signed [certificate](certificates.md#the-web-interface); for curl, that is `--insecure`.

A token can't make other tokens, change the sign-in or make a backup. If you delete it, programs that use it lose access at once.
