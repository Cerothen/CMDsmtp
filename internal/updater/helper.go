package updater

// The service on systemd has a user of its own that can't change programs. It writes the version it wants to Spool, a
// folder of root that its group may write to. A path unit then starts "cmdsmtp update --requested" as root, which
// fetches that release itself, checks it, installs it and says in Status how it went. Only the version crosses over.
const (
	Spool  = "/var/spool/cmdsmtp-update"
	Status = "/var/lib/cmdsmtp-update"
	// Request is the file in Spool that the path unit waits for.
	Request = "request"
)
