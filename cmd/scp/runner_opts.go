package scp

import sshcmd "github.com/t1nk333r/drivetek-connect-cli/cmd/ssh"

type RunOpts struct {
	User          string
	Hostname      string
	Port          int
	PrivateKeyPEM string
	Certificate   string
	ResourceID    string
	Passthrough   sshcmd.SSHPassthrough
}
