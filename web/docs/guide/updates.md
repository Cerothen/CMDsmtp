# Updates

CMDsmtp can look for new versions, tell you about them, and install them.

## Automatic updates

| Choice | What happens |
| --- | --- |
| **Only when I check** | CMDsmtp never asks GitHub by itself |
| **Check and tell me** | It asks once a day. A new version appears on the dashboard and in your notification channels |
| **Install by themselves** | It asks once a day, installs a new version at once, and restarts |

**Include previews** also offers versions for trying out. They can have more mistakes.

## Install a version

Choose **Install**. CMDsmtp checks the download, makes a backup of its settings, and restarts. For a few seconds it takes no mail, and devices try again later. Mail in the queue stays.

If the new version doesn't work, the old one comes back, and the page says why. That isn't possible once the new version has changed the databases.

On the command line, `sudo cmdsmtp update` does the same.

## How an update works

- The download is checked against the checksums of the release, and the new program is tried before it takes the place of the old one.
- The settings are saved to a file in the data folder that begins with `before-update-`, without mail and without the master key. The two newest stay. `cmdsmtp restore` reads them.
- On Linux with systemd, a small helper, `cmdsmtp-update`, runs as root and changes the program. `systemctl mask --now cmdsmtp-update.path` turns it off.
- If CMDsmtp came as a package, the package manager installs the update. On Alpine, that works only on the command line.

## Where it doesn't update by itself

- **In a container:** get the new image and make the container again with the same data volume.
- **As a Flatpak:** install the new file over this one.
- **Where CMDsmtp may not change its own program**, the page shows the command to run.
