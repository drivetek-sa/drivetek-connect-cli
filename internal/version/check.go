package version

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
)

// GitHubRelease is a newer release found by the update check.
type GitHubRelease struct {
	TagName string // the Drivetek version, e.g. "1.5"
	Name    string
	URL     string // release page
}

// GetLatestRelease fetches the latest release of the fork from GitHub.
func GetLatestRelease() (*GitHubRelease, error) {
	logger.Debug("Checking the latest release of %s", Repo)

	rel, err := LatestRelease(context.Background())
	if err != nil {
		return nil, err
	}

	logger.Debug("Latest release: %s", rel.Tag)

	return &GitHubRelease{
		TagName: rel.Version,
		Name:    rel.Tag,
		URL:     rel.URL,
	}, nil
}

// normalizeVersion removes 'v' prefix from version string if present
func normalizeVersion(v string) string {
	return strings.TrimPrefix(v, "v")
}

// CompareVersions compares the current version with the latest version
// Returns:
// - -1 if current < latest
// - 0 if current == latest
// - 1 if current > latest
// - error if versions cannot be parsed
func CompareVersions(current, latest string) (int, error) {
	currentNorm := normalizeVersion(current)
	latestNorm := normalizeVersion(latest)

	currentVer, err := semver.NewVersion(currentNorm)
	if err != nil {
		return 0, fmt.Errorf("failed to parse current version %s: %w", current, err)
	}

	latestVer, err := semver.NewVersion(latestNorm)
	if err != nil {
		return 0, fmt.Errorf("failed to parse latest version %s: %w", latest, err)
	}

	return currentVer.Compare(latestVer), nil
}

// CheckForUpdate checks if there's an update available
// Returns the latest release if an update is available, nil otherwise
func CheckForUpdate() (*GitHubRelease, error) {
	// A dev build has no version to compare; don't spend GitHub's
	// unauthenticated rate limit on it.
	if Number == "dev" {
		logger.Debug("Skipping update check for a dev build")
		return nil, nil
	}

	latest, err := GetLatestRelease()
	if err != nil {
		logger.Debug("Update check failed while fetching latest version: %v", err)
		return nil, err
	}

	comparison, err := CompareVersions(Number, latest.TagName)
	if err != nil {
		logger.Debug("Update check failed during version comparison current=%s latest=%s err=%v", Number, latest.TagName, err)
		return nil, err
	}

	logger.Debug("Version comparison current=%s latest=%s result=%d", Number, latest.TagName, comparison)

	// If current version is less than latest, update is available
	if comparison < 0 {
		return latest, nil
	}

	return nil, nil
}

// CheckForUpdateAsync checks for updates asynchronously and displays a message if available.
// It waits a short time for the check to complete so the message is shown even for fast commands.
// It respects the cache interval and only checks once per day.
func CheckForUpdateAsync(showMessage func(*GitHubRelease)) {
	// First, check if we have cached info that shows an update
	if cachedRelease, ok := getCachedUpdateInfo(); ok {
		showMessage(cachedRelease)
		return
	}

	// If we shouldn't check yet (based on cache interval), skip
	if !shouldCheckForUpdate() {
		return
	}

	// Channel to signal when the check is complete
	done := make(chan *GitHubRelease, 1)

	// Check for updates in the background
	go func() {
		latest, err := CheckForUpdate()
		if err != nil {
			// Silently fail - don't show errors for update checks
			logger.Debug("Background update check failed: %v", err)
			done <- nil
			return
		}

		// Cache the result (even if no update, to avoid checking too frequently)
		cacheUpdateInfo(latest)
		done <- latest
	}()

	// Wait a short time for the check to complete (200ms should be enough for most cases)
	select {
	case release := <-done:
		// Check completed, show message if update is available
		if release != nil {
			showMessage(release)
		}
	case <-time.After(1000 * time.Millisecond):
		// Timeout - continue without showing message (check continues in background)
		// This ensures fast commands don't get blocked
		logger.Debug("Update check timed out after 1000ms; continuing without blocking")
	}
}
