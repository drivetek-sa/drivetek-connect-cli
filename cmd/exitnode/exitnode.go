// Package exitnode implements `drivetek-connect exit-node`, which offers this
// device to the organization as an exit node. `drivetek-connect up exit-node`
// then runs it; `drivetek-connect select exit-node` uses someone else's.
package exitnode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/up/site"
	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
	"github.com/t1nk333r/drivetek-connect-cli/internal/companion"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/utils"
)

func ExitNodeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exit-node",
		Short: "Offer this device as an exit node",
		Long: `Offer this device to your organization as an exit node.

After an administrator approves it, the people they allow can send their
internet traffic through this device, and websites see its address for
everything they do. They can't reach this device, its local network or
anything you reach through Drivetek Connect.

To use someone else's exit node, see 'drivetek-connect select exit-node'.`,
	}
	cmd.AddCommand(offerCmd(), stopCmd(), statusCmd(), removeCmd())
	return cmd
}

// deviceAPI is the part of the API client these commands use.
type deviceAPI interface {
	GetDeviceExitNode(orgID, olmID string) (*api.DeviceExitNode, error)
	SetDeviceExitNode(orgID string, req api.SetDeviceExitNodeRequest) (*api.DeviceExitNode, error)
	DeleteDeviceExitNode(orgID, olmID string) error
}

// device is who asks: this device, in the account's current organization.
type device struct {
	api      deviceAPI
	orgID    string
	olmID    string
	endpoint string
	file     string
}

func currentDevice(cmd *cobra.Command) (*device, error) {
	if companion.StateFromContext(cmd.Context()).Enabled {
		return nil, errors.New("the Drivetek Connect app runs on this device; offer it as an exit node there")
	}
	accounts := config.AccountStoreFromContext(cmd.Context())
	orgID, err := utils.ResolveOrgID(accounts, "")
	if err != nil {
		return nil, err
	}
	account, err := accounts.ActiveAccount()
	if err != nil {
		return nil, err
	}
	if account.OlmCredentials == nil || account.OlmCredentials.ID == "" {
		return nil, errors.New("this device isn't registered yet; connect once with 'drivetek-connect up' first")
	}
	file, err := site.ExitNodeConfigFile()
	if err != nil {
		return nil, err
	}
	return &device{
		api:      api.FromContext(cmd.Context()),
		orgID:    orgID,
		olmID:    account.OlmCredentials.ID,
		endpoint: account.Host,
		file:     file,
	}, nil
}

func command(use, short string, run func(*device) error) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			d, err := currentDevice(cmd)
			if err == nil {
				err = run(d)
			}
			if err != nil {
				logger.Error("%v", err)
				os.Exit(1)
			}
		},
	}
}

func offerCmd() *cobra.Command {
	var name string
	cmd := command("offer", "Offer this device as an exit node", func(d *device) error {
		if name == "" {
			name, _ = os.Hostname()
		}
		offer, err := d.offer(name)
		if err != nil {
			return err
		}
		if offer.Status == "approved" {
			logger.Success("This device is an exit node named %q", offer.Name)
		} else {
			logger.Success("Offered this device as an exit node named %q", offer.Name)
			logger.Info("An administrator has to approve it before anyone can use it")
		}
		logger.Info("Run it with 'drivetek-connect up exit-node', or in the background with 'sudo drivetek-connect service install exit-node'")
		return nil
	})
	cmd.Flags().StringVar(&name, "name", "", "Name people see in their list (default: this device's name)")
	return cmd
}

func stopCmd() *cobra.Command {
	return command("stop", "Stop offering this device, keeping its approval", func(d *device) error {
		if err := d.stop(); err != nil {
			return err
		}
		logger.Success("Nobody can use this device as an exit node now")
		logger.Info("Offer it again with 'drivetek-connect exit-node offer'")
		return nil
	})
}

func statusCmd() *cobra.Command {
	return command("status", "Show whether this device is an exit node", func(d *device) error {
		state, err := d.api.GetDeviceExitNode(d.orgID, d.olmID)
		if err != nil {
			return err
		}
		fmt.Println(describe(state))
		return nil
	})
}

func removeCmd() *cobra.Command {
	return command("remove", "Withdraw this device as an exit node for good", func(d *device) error {
		if err := d.remove(); err != nil {
			return err
		}
		logger.Success("This device is no longer an exit node")
		return nil
	})
}

// credentials is the file `up exit-node` reads. The connector takes endpoint,
// id and secret; the rest tells which offer they belong to.
type credentials struct {
	Endpoint       string `json:"endpoint"`
	ID             string `json:"id"`
	Secret         string `json:"secret"`
	OrgID          string `json:"orgId"`
	SiteResourceID int    `json:"siteResourceId"`
}

func (d *device) offer(name string) (*api.DeviceExitNodeOffer, error) {
	state, err := d.api.GetDeviceExitNode(d.orgID, d.olmID)
	if err != nil {
		return nil, err
	}
	if !state.Allowed {
		return nil, errors.New(refusal(state.Reason))
	}
	req := api.SetDeviceExitNodeRequest{OlmID: d.olmID, Name: name, Enabled: true}
	if state.Offer != nil {
		// Without this offer's credentials here, ask for new ones.
		req.NewCredentials = !d.holdsCredentials(state.Offer.SiteResourceID)
	}
	state, err = d.api.SetDeviceExitNode(d.orgID, req)
	if err != nil {
		return nil, err
	}
	if state.Offer == nil {
		return nil, errors.New("the server didn't say which exit node this device is")
	}
	if c := state.Credentials; c != nil {
		err := d.save(credentials{
			Endpoint: d.endpoint, ID: c.ID, Secret: c.Secret,
			OrgID: d.orgID, SiteResourceID: state.Offer.SiteResourceID,
		})
		if err != nil {
			return nil, fmt.Errorf("offered, but its credentials couldn't be saved: %w", err)
		}
	} else if !d.holdsCredentials(state.Offer.SiteResourceID) {
		return nil, errors.New("the server sent no credentials for this exit node; run the command again")
	}
	return state.Offer, nil
}

func (d *device) stop() error {
	state, err := d.api.GetDeviceExitNode(d.orgID, d.olmID)
	if err != nil {
		return err
	}
	if state.Offer == nil {
		return errors.New("this device isn't offered as an exit node")
	}
	_, err = d.api.SetDeviceExitNode(d.orgID, api.SetDeviceExitNodeRequest{OlmID: d.olmID, Name: state.Offer.Name})
	return err
}

func (d *device) remove() error {
	state, err := d.api.GetDeviceExitNode(d.orgID, d.olmID)
	if err != nil {
		return err
	}
	if state.Offer == nil {
		return errors.New("this device isn't offered as an exit node")
	}
	if err := d.api.DeleteDeviceExitNode(d.orgID, d.olmID); err != nil {
		return err
	}
	// Another organization's credentials may be in the file.
	if d.holdsCredentials(state.Offer.SiteResourceID) {
		return os.Remove(d.file)
	}
	return nil
}

func (d *device) holdsCredentials(siteResourceID int) bool {
	data, err := os.ReadFile(d.file)
	if err != nil {
		return false
	}
	var c credentials
	if json.Unmarshal(data, &c) != nil {
		return false
	}
	return c.Endpoint == d.endpoint && c.OrgID == d.orgID && c.SiteResourceID == siteResourceID && c.ID != "" && c.Secret != ""
}

// save replaces the file in one step, readable only by its owner.
func (d *device) save(c credentials) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(d.file), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(d.file), "exit-node.json.*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), d.file)
}

func refusal(reason string) string {
	switch reason {
	case "off":
		return "your organization doesn't let people offer their devices as exit nodes"
	case "deviceNotApproved":
		return "an administrator has to approve this device first"
	case "deviceBlocked":
		return "this device is blocked"
	case "platform":
		return "this kind of device can't be an exit node"
	default:
		return "this device can't be an exit node"
	}
}

func describe(state *api.DeviceExitNode) string {
	o := state.Offer
	switch {
	case o == nil && !state.Allowed:
		return "Not an exit node: " + refusal(state.Reason) + "."
	case o == nil:
		return "Not an exit node. Offer it with 'drivetek-connect exit-node offer'."
	case o.Status != "approved" && !state.Allowed:
		return fmt.Sprintf("%q is offered, but can't be approved now: %s.", o.Name, refusal(state.Reason))
	case o.Status != "approved":
		return fmt.Sprintf("%q waits for an administrator's approval.", o.Name)
	case !o.Enabled:
		return fmt.Sprintf("%q is approved but turned off.", o.Name)
	case !state.Allowed:
		return fmt.Sprintf("%q is approved, but nobody can use it now: %s.", o.Name, refusal(state.Reason))
	case !o.Online:
		return fmt.Sprintf("%q is on but not running. Start it with 'drivetek-connect up exit-node'.", o.Name)
	default:
		return fmt.Sprintf("%q is on and running.", o.Name)
	}
}
