# Backups

A backup is one file with all settings and, if you like, the mail. You make it while CMDsmtp runs. Only the superuser can, because it holds everything.

## Make a backup

1. Choose whether to **include mail**. The file then gets as large as the mail database.
2. Choose whether to **include the master key**. Without the key, stored passwords and sign-ins can't be read. If you leave it out, keep a copy of `master.key` elsewhere.
3. With the key, enter a **passphrase** of at least 12 characters. Nobody can open the file without it.
4. Enter your password and choose **Download backup**.

For regular backups there is a command, which you can start with the scheduler of your system:

```
cmdsmtp backup --file /backups/cmdsmtp.zip
```

`--no-mail` leaves the mail out, and `--with-key` includes the key.

## Restore

This works on the same computer or on another one.

1. Stop CMDsmtp there.
2. Run the command that is shown on the page:

   ```
   cmdsmtp restore --file cmdsmtp.zip --key-file master.key
   ```

   `--key-file` isn't needed if the backup includes the key.
3. Start CMDsmtp. Everybody has to sign in again.

The whole file is checked before anything changes, and what was there before stays in a folder beside it.

Mail that waited in the queue is marked as failed instead of being sent, because the old CMDsmtp has probably sent it. With `--send-queue` it is sent.
