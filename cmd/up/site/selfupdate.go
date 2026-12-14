package site

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/fosrl/newt/logger"
	newtpkg "github.com/fosrl/newt/newt"
	"github.com/fosrl/newt/websocket"
	"github.com/t1nk333r/drivetek-connect-cli/internal/selfupdate"
	versionpkg "github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// startSelfUpdateChecks keeps a site's CLI up to date from the fork's GitHub
// releases: two minutes after start and then every six hours it looks for a
// newer dtc-cli-X.Y release and, if there is one, downloads this platform's
// binary, checks it against the release's SHA256SUMS (signed with the
// release key built into the CLI), swaps it in for the running binary and
// restarts. A CLI built without a release key never installs an update
// (selfupdate.Enabled); it only logs that one is available.
//
// Upstream instead follows the download URL the server's newt version
// endpoint returns for agent "cli", which on the stock server is a fosrl/cli
// release. That URL is never fetched here: the server is asked only whether
// updates are allowed at all (it answers 204 when an admin turned them off),
// and a URL it sends that isn't one of the fork's release assets is logged
// and ignored.
func startSelfUpdateChecks(ctx context.Context, resolvedCfg newtpkg.Config) {
	// Reuse the websocket client's TLS parameters for the server request.
	var serverTLS *tls.Config
	if resolvedCfg.TLSClientCert != "" || resolvedCfg.TLSPrivateKey != "" {
		serverTLS, _ = websocket.BuildTLSConfig(
			resolvedCfg.TLSClientCert,
			resolvedCfg.TLSClientKey,
			resolvedCfg.TLSClientCAs,
			resolvedCfg.TLSPrivateKey,
		)
	}

	doUpdate := func() {
		if err := checkAndSelfUpdate(ctx, resolvedCfg, serverTLS); err != nil {
			logger.Error("Auto-update check failed: %v", err)
		}
	}

	go func() {
		select {
		case <-time.After(2 * time.Minute):
		case <-ctx.Done():
			return
		}
		doUpdate()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				doUpdate()
			case <-ctx.Done():
				return
			}
		}
	}()
}

func checkAndSelfUpdate(ctx context.Context, cfg newtpkg.Config, serverTLS *tls.Config) error {
	if versionpkg.Number == "dev" {
		logger.Debug("selfupdate: dev build, not updating")
		return nil
	}
	// Container images update by pulling a new image (the Dockerfile sets
	// this, as newt's own images do).
	if os.Getenv("NEWT_SYSTEM_SUBSTRATE") == "CONTAINER" {
		logger.Debug("selfupdate: running in a container image, not updating")
		return nil
	}

	allowed, serverURL, err := serverUpdatePolicy(ctx, cfg, serverTLS)
	if err != nil {
		// The server's answer only matters for "updates are off"; carry on.
		logger.Debug("selfupdate: server version check failed: %v", err)
	}
	if !allowed {
		logger.Debug("selfupdate: the server has updates turned off")
		return nil
	}
	if serverURL != "" && !versionpkg.IsReleaseURL(serverURL) {
		logger.Debug("selfupdate: ignoring the server's update URL %s: not a %s release", serverURL, versionpkg.Repo)
	}

	rel, err := versionpkg.LatestRelease(ctx)
	if err != nil {
		return err
	}
	if !versionpkg.Newer(versionpkg.Number, rel.Version) {
		logger.Debug("selfupdate: up to date (%s, latest %s)", versionpkg.Number, rel.Version)
		return nil
	}

	if !selfupdate.Enabled() {
		logger.Warn("Version %s is available, but self-update is disabled until a release signing key is configured; "+
			"update this site by hand (get-cli.sh, or the MSI on Windows)", rel.Version)
		return nil
	}

	exePath, err := selfupdate.Executable()
	if err != nil {
		return err
	}
	if err := selfupdate.CanWrite(exePath); err != nil {
		return fmt.Errorf("version %s is available, but %s can't be replaced: %w", rel.Version, exePath, err)
	}

	logger.Info("Updating %s from %s to %s", exePath, versionpkg.Number, rel.Version)
	if err := selfupdate.Install(ctx, rel, exePath); err != nil {
		return err
	}
	logger.Info("Updated to %s; restarting", rel.Version)

	if restart := updateRestart(); restart != nil {
		return restart()
	}
	return selfupdate.Restart(exePath)
}

// serverUpdatePolicy asks the server's newt version endpoint (as the stock
// CLI does, with agent "cli") whether updates are allowed. It returns
// allowed=false only when the server says updates are off (204), and the
// download URL the server offered, if any. The URL is reported, never
// fetched.
func serverUpdatePolicy(ctx context.Context, cfg newtpkg.Config, serverTLS *tls.Config) (allowed bool, downloadURL string, err error) {
	if cfg.Endpoint == "" || cfg.ID == "" || cfg.Secret == "" {
		return true, "", nil
	}

	body, err := json.Marshal(map[string]string{
		"newtId":   cfg.ID,
		"secret":   cfg.Secret,
		"platform": runtime.GOOS + "_" + runtime.GOARCH,
		"agent":    "cli",
	})
	if err != nil {
		return true, "", err
	}
	versionURL, err := url.JoinPath(strings.TrimRight(cfg.Endpoint, "/"), "/api/v1/auth/newt/version")
	if err != nil {
		return true, "", err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, versionURL, bytes.NewReader(body))
	if err != nil {
		return true, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "x-csrf-protection")
	req.Header.Set("User-Agent", versionpkg.UserAgent())

	client := &http.Client{Timeout: 30 * time.Second}
	if serverTLS != nil {
		client.Transport = &http.Transport{TLSClientConfig: serverTLS}
	}
	resp, err := client.Do(req)
	if err != nil {
		return true, "", err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNoContent:
		return false, "", nil
	case http.StatusOK:
	default:
		// An older server without the endpoint (404) or an error: no say.
		return true, "", fmt.Errorf("server returned %d", resp.StatusCode)
	}

	var vr struct {
		Data struct {
			DownloadURL string `json:"downloadUrl"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&vr); err != nil {
		return true, "", err
	}
	return true, vr.Data.DownloadURL, nil
}
