package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Offering this device as an exit node (Drivetek's server only; see "This
// device as an exit node" in DRIVETEK.md).

// ErrExitNodesUnsupported is a 404: the server has no device exit nodes, or the
// device isn't this account's in this organization. The two look the same.
var ErrExitNodesUnsupported = errors.New("this server can't use devices as exit nodes, or it doesn't know this device in this organization")

// DeviceExitNode is GET and PUT /org/:orgId/drivetek/device-exit-node.
type DeviceExitNode struct {
	// Allowed can turn false while Offer is approved and enabled, for example
	// when the organization stops device exit nodes. Nobody can use it then.
	Allowed bool `json:"allowed"`
	// Reason says why Allowed is false.
	Reason string               `json:"reason"`
	Offer  *DeviceExitNodeOffer `json:"offer"`
	// Credentials are only in the answer that created them.
	Credentials *DeviceExitNodeCredentials `json:"credentials"`
}

type DeviceExitNodeOffer struct {
	SiteResourceID int    `json:"siteResourceId"`
	Name           string `json:"name"`
	// Status is "pending" until an administrator approves, then "approved".
	Status  string `json:"status"`
	Enabled bool   `json:"enabled"`
	Online  bool   `json:"online"`
}

type DeviceExitNodeCredentials struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// SetDeviceExitNodeRequest is the body of the PUT.
type SetDeviceExitNodeRequest struct {
	OlmID          string `json:"olmId"`
	Name           string `json:"name,omitempty"`
	Enabled        bool   `json:"enabled"`
	NewCredentials bool   `json:"newCredentials,omitempty"`
}

func deviceExitNodePath(orgID string) string {
	return fmt.Sprintf("/org/%s/drivetek/device-exit-node", url.PathEscape(orgID))
}

// GetDeviceExitNode returns whether the device may be an exit node, and its
// offer if it made one.
func (c *Client) GetDeviceExitNode(orgID, olmID string) (*DeviceExitNode, error) {
	var response DeviceExitNode
	err := c.Get(deviceExitNodePath(orgID), &response, RequestOptions{Query: map[string]string{"olmId": olmID}})
	if err != nil {
		return nil, exitNodeError(err)
	}
	return &response, nil
}

// SetDeviceExitNode offers the device, or turns its offer on or off.
func (c *Client) SetDeviceExitNode(orgID string, req SetDeviceExitNodeRequest) (*DeviceExitNode, error) {
	var response DeviceExitNode
	if err := c.Put(deviceExitNodePath(orgID), req, &response); err != nil {
		return nil, exitNodeError(err)
	}
	return &response, nil
}

// DeleteDeviceExitNode withdraws the device's offer for good.
func (c *Client) DeleteDeviceExitNode(orgID, olmID string) error {
	err := c.Delete(deviceExitNodePath(orgID), nil, RequestOptions{Query: map[string]string{"olmId": olmID}})
	return exitNodeError(err)
}

// exitNodeError turns a 404 into ErrExitNodesUnsupported.
func exitNodeError(err error) error {
	var errResp *ErrorResponse
	if errors.As(err, &errResp) && errResp.Status == http.StatusNotFound {
		return ErrExitNodesUnsupported
	}
	return err
}
