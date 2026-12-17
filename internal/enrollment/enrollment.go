// Package enrollment turns a machine enrollment key into machine client
// credentials, once. The server makes a new machine client, and uses the key
// once, every time a key is presented, so the credentials it returns are kept
// in a file and reused for the same server and key.
package enrollment

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
)

// FileName is the file in the CLI's config directory that holds the machine
// clients made with enrollment keys.
const FileName = "machine-enrollments.json"

// Credentials is one machine client made with an enrollment key.
type Credentials struct {
	Endpoint   string `json:"endpoint"`
	KeyID      string `json:"keyId"`
	OrgID      string `json:"orgId"`
	ClientID   int    `json:"clientId"`
	NiceID     string `json:"niceId"`
	Name       string `json:"name"`
	OlmID      string `json:"olmId"`
	Secret     string `json:"secret"`
	EnrolledAt string `json:"enrolledAt"`
}

type file struct {
	Machines []Credentials `json:"machines"`
}

// Enroller presents the key to the server at endpoint.
type Enroller func(endpoint, enrollmentKey, name string) (*api.EnrollMachineResponse, error)

// FilePath is where the credentials are kept: FileName in the CLI's config
// directory (the invoking user's, even under sudo).
func FilePath() (string, error) {
	dir, err := config.GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}

// KeyID is the public part of an enrollment key `<keyId>.<secret>`.
func KeyID(enrollmentKey string) (string, error) {
	keyID, secret, found := strings.Cut(strings.TrimSpace(enrollmentKey), ".")
	if !found || keyID == "" || secret == "" {
		return "", errors.New("the enrollment key isn't one: expected <id>.<secret>")
	}
	return keyID, nil
}

// NormalizeEndpoint is the server URL as it's compared: https:// added when no
// scheme is given, no trailing slash, the host in lower case.
func NormalizeEndpoint(endpoint string) string {
	e := strings.TrimSpace(endpoint)
	if !strings.HasPrefix(e, "http://") && !strings.HasPrefix(e, "https://") {
		e = "https://" + e
	}
	return strings.ToLower(strings.TrimRight(e, "/"))
}

// Load reads the kept credentials; none when the file doesn't exist. A file
// that exists but can't be read is an error, never "nothing kept": enrolling
// again would make a second client.
func Load(path string) ([]Credentials, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return f.Machines, nil
}

// Save writes the credentials, readable only by their owner (they hold
// secrets), replacing the file in one step.
func Save(path string, machines []Credentials) error {
	dir := filepath.Dir(path)
	_, statErr := os.Stat(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if errors.Is(statErr, os.ErrNotExist) {
		giveDirToSudoUser(dir)
	}
	data, err := json.MarshalIndent(file{Machines: machines}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), FileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Find is the machine client kept for endpoint and keyID.
func Find(machines []Credentials, endpoint, keyID string) (Credentials, bool) {
	endpoint = NormalizeEndpoint(endpoint)
	for _, m := range machines {
		if NormalizeEndpoint(m.Endpoint) == endpoint && m.KeyID == keyID {
			return m, true
		}
	}
	return Credentials{}, false
}

// Resolve returns the machine client for endpoint and enrollmentKey: the one
// kept in the file at path, or a new one from enroll, which it keeps before
// returning. The bool is true for a new one.
func Resolve(path, endpoint, enrollmentKey, name string, enroll Enroller) (Credentials, bool, error) {
	keyID, err := KeyID(enrollmentKey)
	if err != nil {
		return Credentials{}, false, err
	}
	machines, err := Load(path)
	if err != nil {
		return Credentials{}, false, err
	}
	if kept, ok := Find(machines, endpoint, keyID); ok {
		return kept, false, nil
	}

	res, err := enroll(endpoint, strings.TrimSpace(enrollmentKey), name)
	if err != nil {
		return Credentials{}, false, fmt.Errorf("enrolling with the key: %w", err)
	}
	if res.OlmID == "" || res.Secret == "" {
		return Credentials{}, false, errors.New("enrolling with the key: the server sent no client credentials")
	}
	creds := Credentials{
		Endpoint:   NormalizeEndpoint(endpoint),
		KeyID:      keyID,
		OrgID:      res.OrgID,
		ClientID:   res.ClientID,
		NiceID:     res.NiceID,
		Name:       res.Name,
		OlmID:      res.OlmID,
		Secret:     res.Secret,
		EnrolledAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := Save(path, append(machines, creds)); err != nil {
		// The client exists on the server now; say what it is so it isn't lost.
		return creds, true, fmt.Errorf("enrolled as client %s (ID %s) but couldn't keep its credentials in %s: %w", creds.NiceID, creds.OlmID, path, err)
	}
	return creds, true, nil
}

// EnrollWithAPI is the Enroller that calls the server.
func EnrollWithAPI(endpoint, enrollmentKey, name string) (*api.EnrollMachineResponse, error) {
	client, err := api.InitClient(endpoint, "", "")
	if err != nil {
		return nil, err
	}
	return client.EnrollMachine(enrollmentKey, name)
}

// DefaultName is the name a machine client gets when none is given: the
// host's name.
func DefaultName() string {
	if host, err := os.Hostname(); err == nil {
		return host
	}
	return ""
}

// giveDirToSudoUser hands a config directory this run just made back to the
// user who ran sudo, so their later runs without sudo can still write their
// own config there. The credentials file in it stays root's, readable only
// with sudo. Best effort; nothing to do outside sudo or on Windows.
func giveDirToSudoUser(dir string) {
	uid, errUID := strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, errGID := strconv.Atoi(os.Getenv("SUDO_GID"))
	if errUID != nil || errGID != nil {
		return
	}
	_ = os.Chown(dir, uid, gid)
}
