package websocket

// Drivetek: stop asking when the server no longer knows these credentials.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// rejectionLimit is how many rejections in a row count. One can come from a
// server that is just starting.
const rejectionLimit = 3

// OnRejected calls f, once, when the server itself has refused these credentials
// several times in a row: they were deleted or replaced. The client then stops
// trying. Without f it goes on for ever, which is right for a site's connector,
// whose credentials an administrator may restore. Call it before Connect.
func (c *Client) OnRejected(f func(reason string)) {
	c.onRejected = f
}

type rejectedError struct {
	status  int
	message string
}

func (e *rejectedError) Error() string {
	return fmt.Sprintf("the server refused the credentials (%d): %s", e.status, e.message)
}

// parseRejection returns nil unless the answer is the server's own. A proxy in
// front of it, or a sign-in page of some hotel, may answer 400 or 401 as well.
func parseRejection(status int, body []byte) *rejectedError {
	if status != http.StatusBadRequest && status != http.StatusUnauthorized {
		return nil
	}
	var answer struct {
		Success *bool  `json:"success"`
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Success == nil || *answer.Success || !answer.Error {
		return nil
	}
	return &rejectedError{status: status, message: answer.Message}
}
