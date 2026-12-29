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

If the new version doesn't start, the old one comes back, and the page says why.

## Where it doesn't update by itself

- **In a container:** get the new image and make the container again with the same data volume.
- **As a Flatpak:** install the new file over this one.
- **Where CMDsmtp may not change its own program**, the page shows the command to run.
