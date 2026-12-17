package api

// Machine enrollment with a client enrollment key (Drivetek's server only;
// see "Machine enrollment keys" in DRIVETEK.md).

// EnrollMachineRequest is the body of POST /drivetek/client/enroll.
type EnrollMachineRequest struct {
	EnrollmentKey string `json:"enrollmentKey"`
	Name          string `json:"name,omitempty"`
}

// EnrollMachineResponse is the machine client the server made. Secret is
// shown only in this answer.
type EnrollMachineResponse struct {
	ClientID int    `json:"clientId"`
	OrgID    string `json:"orgId"`
	NiceID   string `json:"niceId"`
	Name     string `json:"name"`
	OlmID    string `json:"olmId"`
	Secret   string `json:"secret"`
	RoleIDs  []int  `json:"roleIds"`
}

// EnrollMachine presents a machine enrollment key and returns the machine
// client the server made for it. It needs no session: the key is the
// credential. A stock server has no such route.
func (c *Client) EnrollMachine(enrollmentKey, name string) (*EnrollMachineResponse, error) {
	var response EnrollMachineResponse
	err := c.Post("/drivetek/client/enroll", EnrollMachineRequest{
		EnrollmentKey: enrollmentKey,
		Name:          name,
	}, &response)
	if err != nil {
		return nil, err
	}
	return &response, nil
}
