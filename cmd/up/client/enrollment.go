package client

import (
	"errors"
	"os"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/enrollment"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
)

// resolveEnrollmentKey turns --enrollment-key (or DRIVETEK_CONNECT_ENROLLMENT_KEY)
// into machine client credentials: the ones kept from an earlier run with
// the same server and key, or a new machine client the server makes now
// (internal/enrollment). It sets opts.ID and opts.Secret, and opts.OrgID when
// none was given.
//
// The environment variable is ignored when credentials are already given
// (--id/--secret, their environment variables, or a parent `up` that passed
// them to its subprocess), so an inherited variable never enrolls again.
func resolveEnrollmentKey(cmd *cobra.Command, opts *ClientUpCmdOpts) error {
	fromFlag := cmd.Flags().Changed("enrollment-key")
	if !fromFlag {
		if opts.ID != "" || opts.Secret != "" || os.Getenv("DRIVETEK_CONNECT_SUBPROCESS") == "1" {
			return nil
		}
		opts.EnrollmentKey = os.Getenv("DRIVETEK_CONNECT_ENROLLMENT_KEY")
	}
	if opts.EnrollmentKey == "" {
		return nil
	}
	if opts.ID != "" || opts.Secret != "" {
		return errors.New("--enrollment-key replaces --id and --secret; pass one or the other")
	}
	if opts.Endpoint == "" {
		return errors.New("--enrollment-key needs --endpoint, the server to enroll with")
	}

	path, err := enrollment.FilePath()
	if err != nil {
		return err
	}
	name := opts.EnrollmentName
	if name == "" {
		name = enrollment.DefaultName()
	}
	creds, isNew, err := enrollment.Resolve(path, opts.Endpoint, opts.EnrollmentKey, name, enrollment.EnrollWithAPI)
	if err != nil {
		if creds.OlmID == "" {
			return err
		}
		// Enrolled, but the credentials couldn't be kept: connect with them
		// now, and say that the next run will make another client.
		logger.Warning("%v. This run uses the new client; the next run with this key will make another one.", err)
	}
	if isNew {
		logger.Success("Enrolled this machine as client %s in organization %s", creds.NiceID, creds.OrgID)
	}

	opts.ID = creds.OlmID
	opts.Secret = creds.Secret
	if opts.OrgID == "" {
		opts.OrgID = creds.OrgID
	}
	return nil
}
