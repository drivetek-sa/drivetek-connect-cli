package login

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/muesli/cancelreader"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
	"github.com/t1nk333r/drivetek-connect-cli/internal/companion"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/utils"
)

type HostingOption string

const (
	HostingOptionCloud      HostingOption = "cloud"
	HostingOptionSelfHosted HostingOption = "self-hosted"
)

type LoginTarget string

const (
	LoginTargetSameAccount      LoginTarget = "same"
	LoginTargetDifferentAccount LoginTarget = "different"
)

// promptLoginTarget asks the user whether they want to log back into the
// currently active account or a different one. It's only shown when there's
// already an active, logged-in account.
func promptLoginTarget(activeAccount *config.Account) (LoginTarget, error) {
	var target LoginTarget

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[LoginTarget]().
				Title("You already have an account").
				Description(fmt.Sprintf("Currently selected %s", utils.AccountDisplayNameWithHost(activeAccount))).
				Options(
					huh.NewOption(fmt.Sprintf("Log in again as %s", utils.AccountDisplayNameWithHost(activeAccount)), LoginTargetSameAccount),
					huh.NewOption("Log in to a different account", LoginTargetDifferentAccount),
				).
				Value(&target),
		),
	)

	if err := form.Run(); err != nil {
		return "", err
	}

	return target, nil
}

// getDeviceName returns a human-readable device name
func getDeviceName() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "Unknown Device"
	}
	return hostname
}

func loginWithWeb(hostname string, sessionCookieName string, knownEmail string) (string, error) {
	// Build base URL for login (use hostname as-is, StartDeviceWebAuth will add /api/v1)
	baseURL := hostname

	if sessionCookieName == "" {
		sessionCookieName = "p_session_token"
	}

	// Create a temporary API client for login (without auth)
	loginClient, err := api.NewClient(api.ClientConfig{
		BaseURL:           baseURL,
		AgentName:         "drivetek-connect-cli",
		SessionCookieName: sessionCookieName,
		CSRFToken:         "x-csrf-protection",
	})
	if err != nil {
		return "", fmt.Errorf("failed to create API client: %w", err)
	}

	// Get device name
	deviceName := getDeviceName()

	// Request device code
	startReq := api.DeviceWebAuthStartRequest{
		ApplicationName: "Drivetek Connect CLI",
		DeviceName:      deviceName,
	}

	startResp, err := api.StartDeviceWebAuth(loginClient, startReq)
	if err != nil {
		return "", fmt.Errorf("failed to start device web auth: %w", err)
	}

	code := startResp.Code
	// The code comes from the server and goes into a URL and onto the
	// terminal: anything but a plain code could carry query parameters or
	// terminal escape sequences.
	if !validDeviceCode(code) {
		return "", errors.New("the server sent a malformed sign-in code")
	}
	// Calculate expiry time from relative seconds
	expiresAt := time.Now().Add(time.Duration(startResp.ExpiresInSeconds) * time.Second)

	// Build the base login URL (without query parameter) for display
	baseLoginURL := fmt.Sprintf("%s/auth/login/device", strings.TrimSuffix(hostname, "/"))
	// Build the login URL with code (and, if known, the user) as query parameters for browser
	loginURL := fmt.Sprintf("%s?code=%s", baseLoginURL, url.QueryEscape(code))
	if knownEmail != "" {
		loginURL = fmt.Sprintf("%s&user=%s", loginURL, url.QueryEscape(knownEmail))
	}

	// Display code and instructions (similar to GH CLI format)
	logger.Info("First copy your one-time code: %s", code)
	logger.Info("Press Enter to open %s in your browser...", baseLoginURL)

	// The stdin reader must be cancelled before returning, otherwise it keeps
	// consuming keystrokes meant for later interactive prompts.
	stdinReader, err := cancelreader.NewReader(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("failed to read from stdin: %w", err)
	}
	defer stdinReader.Close()
	defer stdinReader.Cancel()

	go func() {
		reader := bufio.NewReader(stdinReader)
		_, err := reader.ReadString('\n')
		if err == nil {
			// User pressed Enter, open browser
			if err := browser.OpenURL(loginURL); err != nil {
				// Don't fail if browser can't be opened, just warn
				logger.Warning("Failed to open browser automatically")
				logger.Info("Please manually visit: %s", baseLoginURL)
			}
		}
	}()

	// Poll for verification (starts immediately, doesn't wait for Enter)
	return pollForSession(loginClient, code, expiresAt, time.Second)
}

// deviceCodePattern is what a device sign-in code may look like, the same
// rule the desktop app applies (api.ValidDeviceCode there).
var deviceCodePattern = regexp.MustCompile(`^[A-Za-z0-9-]{4,32}$`)

// validDeviceCode reports whether code looks like a device sign-in code.
func validDeviceCode(code string) bool {
	return deviceCodePattern.MatchString(code)
}

// errCodeClaimed means the sign-in code disappeared after the CLI saw it
// waiting: another poller exchanged it for the session.
var errCodeClaimed = errors.New("another device used this sign-in code before this CLI could. " +
	"If you approved it, someone else may be signed in to your account: " +
	"changing your password signs out every other session. Then try again")

type devicePollOutcome int

const (
	pollPending devicePollOutcome = iota
	pollExpired
	pollClaimed
	pollUnknown
)

// pollOutcome reads an unverified poll answer. The server deletes a code
// when a poll exchanges it for a session, and only after it expires
// otherwise. So "Code not found" before expiry means another poller took
// the session, once this one has seen the code waiting. Before that it can
// be a read replica that hasn't caught up with the new code.
func pollOutcome(message string, seenPending bool) devicePollOutcome {
	switch {
	case strings.Contains(message, "expired"):
		return pollExpired
	case strings.Contains(message, "not found"):
		if seenPending {
			return pollClaimed
		}
		return pollUnknown
	default:
		return pollPending
	}
}

// pollForSession polls the code every interval until it is approved,
// expires or is claimed by someone else, and returns the session token.
func pollForSession(loginClient *api.Client, code string, expiresAt time.Time, pollInterval time.Duration) (string, error) {
	startTime := time.Now()
	maxPollDuration := 5 * time.Minute
	seenPending := false

	var token string

	for {
		// print
		logger.Debug("Polling for device web auth verification...")
		// Check if code has expired
		if time.Now().After(expiresAt) {
			logger.Error("Device web auth code has expired")
			return "", fmt.Errorf("code expired. Please try again")
		}

		// Check if we've exceeded max polling duration
		if time.Since(startTime) > maxPollDuration {
			logger.Error("Polling timed out after %v", maxPollDuration)
			return "", fmt.Errorf("polling timeout. Please try again")
		}

		// Poll for verification status
		pollResp, message, err := api.PollDeviceWebAuth(loginClient, code)
		// print debug info
		logger.Debug("Polling response: %+v, message: %s, err: %v", pollResp, message, err)
		if err != nil {
			logger.Error("Error polling device web auth: %v", err)
			return "", fmt.Errorf("failed to poll device web auth: %w", err)
		}

		// Check verification status
		if pollResp.Verified {
			token = pollResp.Token
			if token == "" {
				logger.Error("Verification succeeded but no token received")
				return "", fmt.Errorf("verification succeeded but no token received")
			}
			return token, nil
		}

		switch pollOutcome(message, seenPending) {
		case pollExpired:
			logger.Error("Device web auth code has expired")
			return "", fmt.Errorf("code expired. Please try again")
		case pollClaimed:
			logger.Error("Device web auth code was used by another device")
			return "", errCodeClaimed
		case pollPending:
			seenPending = true
		}

		// Wait before next poll
		time.Sleep(pollInterval)
	}
}

type LoginCmdOpts struct {
	Hostname string
	OrgID    string
}

func LoginCmd() *cobra.Command {
	opts := LoginCmdOpts{}

	cmd := &cobra.Command{
		Use:   "login [hostname]",
		Short: "Log in to Drivetek Connect",
		Long:  "Interactive login to select your hosting option and configure access.",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.MaximumNArgs(1)(cmd, args); err != nil {
				return err
			}

			if len(args) > 0 {
				opts.Hostname = args[0]
			}

			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			if err := loginMain(cmd, &opts); err != nil {
				os.Exit(1)
			}
		},
	}

	cmd.Flags().StringVar(&opts.OrgID, "org-id", "", "Select an organization by ID without prompting")

	return cmd
}

func resolveOrgForLogin(client *api.Client, userID, orgID string) (string, error) {
	orgsResp, err := client.ListUserOrgs(userID)
	if err != nil {
		return "", fmt.Errorf("failed to list organizations: %w", err)
	}

	for _, org := range orgsResp.Orgs {
		if org.OrgID == orgID {
			return orgID, nil
		}
	}

	if len(orgsResp.Orgs) == 0 {
		return "", fmt.Errorf("organization %q not found; authenticated user has no organizations", orgID)
	}

	return "", fmt.Errorf("organization %q not found for authenticated user; available organizations: %s", orgID, formatOrgChoices(orgsResp.Orgs))
}

func orgExistsForLogin(client *api.Client, userID, orgID string) (bool, error) {
	if orgID == "" {
		return false, nil
	}

	orgsResp, err := client.ListUserOrgs(userID)
	if err != nil {
		return false, fmt.Errorf("failed to list organizations: %w", err)
	}

	for _, org := range orgsResp.Orgs {
		if org.OrgID == orgID {
			return true, nil
		}
	}

	return false, nil
}

func formatOrgChoices(orgs []api.Org) string {
	choices := make([]string, 0, len(orgs))
	for _, org := range orgs {
		if org.Name == "" {
			choices = append(choices, org.OrgID)
			continue
		}

		choices = append(choices, fmt.Sprintf("%s (%s)", org.OrgID, org.Name))
	}

	return strings.Join(choices, ", ")
}

func loginMain(cmd *cobra.Command, opts *LoginCmdOpts) error {
	if err := companion.GuardMutatingAuth(cmd.Context()); err != nil {
		logger.Error("%v", err)
		return err
	}

	apiClient := api.FromContext(cmd.Context())
	accountStore := config.AccountStoreFromContext(cmd.Context())
	cfg := config.ConfigFromContext(cmd.Context())

	hostname := opts.Hostname
	knownEmail := ""

	// If we're already logged into an account and no explicit hostname was
	// given, ask whether to log back into the same account (reusing its
	// server URL) or a different one.
	if hostname == "" {
		if activeAccount, err := accountStore.ActiveAccount(); err == nil && activeAccount != nil {
			target, err := promptLoginTarget(activeAccount)
			if err != nil {
				logger.Error("Error: %v", err)
				return err
			}

			if target == LoginTargetSameAccount {
				hostname = activeAccount.Host
				knownEmail = activeAccount.Email
			}
		}
	}

	// If hostname was provided, skip hosting option selection
	if hostname == "" {
		var hostingOption HostingOption

		// First question: select hosting option
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[HostingOption]().
					Title("Select your hosting option").
					Options(
						huh.NewOption("Drivetek (p.aloqaili.xyz)", HostingOptionCloud),
						huh.NewOption("Self-hosted", HostingOptionSelfHosted),
					).
					Value(&hostingOption),
			),
		)

		if err := form.Run(); err != nil {
			logger.Error("Error: %v", err)
			return err
		}

		// If self-hosted, prompt for hostname
		if hostingOption == HostingOptionSelfHosted {
			hostnameForm := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().
						Title("Enter hostname URL").
						Placeholder("https://your-instance.example.com").
						Value(&hostname),
				),
			)

			if err := hostnameForm.Run(); err != nil {
				logger.Error("Error: %v", err)
				return err
			}
		} else {
			// For Drivetek, use its server
			hostname = utils.DefaultHostname
		}
	}

	// Normalize hostname (preserve protocol, remove trailing slash)
	hostname = strings.TrimSuffix(hostname, "/")

	// If no protocol specified, default to https
	if !strings.HasPrefix(hostname, "http://") && !strings.HasPrefix(hostname, "https://") {
		hostname = "https://" + hostname
	}

	// The session and the device's credentials must not travel over plain
	// http, except to a server on this computer.
	if err := validateServerURL(hostname); err != nil {
		logger.Error("Error: %v", err)
		return err
	}

	// Perform web login
	sessionToken, err := loginWithWeb(hostname, cfg.SessionCookieName, knownEmail)
	if err != nil {
		logger.Error("%v", err)
		return err
	}

	if sessionToken == "" {
		err := errors.New("login appeared successful but no session token was received")
		logger.Error("Error: %v", err)
		return err
	}

	// Update the global API client (always initialized)
	// Update base URL and token (hostname already includes protocol)
	apiBaseURL := hostname + "/api/v1"
	apiClient.SetBaseURL(apiBaseURL)
	apiClient.SetToken(sessionToken)

	logger.Success("Device authorized")
	fmt.Println()

	// Get user information
	var user *api.User
	user, err = apiClient.GetUser()
	if err != nil {
		logger.Error("Failed to get user information: %v", err)
		return err
	}

	newAccount, err := accountForSignIn(accountStore, user.UserID, hostname)
	if err != nil {
		logger.Error("Error: %v", err)
		return err
	}

	userID := user.UserID

	newAccount.UserID = userID
	newAccount.Email = user.Email
	newAccount.Host = hostname
	newAccount.SessionToken = sessionToken

	// Update account with username and name from user data
	if user.Username != nil {
		newAccount.Username = user.Username
	}
	if user.Name != nil {
		newAccount.Name = user.Name
	}

	// Ensure new user has an organization selected.
	orgIDFlag := strings.TrimSpace(opts.OrgID)
	if orgIDFlag != "" {
		orgID, err := resolveOrgForLogin(apiClient, userID, orgIDFlag)
		if err != nil {
			logger.Error("Failed to select organization: %v", err)
			return err
		}

		newAccount.OrgID = orgID
	} else if newAccount.OrgID == "" {
		orgID, err := utils.SelectOrgForm(apiClient, userID)
		if err != nil {
			logger.Error("Failed to select organization: %v", err)
			return err
		}

		newAccount.OrgID = orgID
	} else {
		validOrg, err := orgExistsForLogin(apiClient, userID, newAccount.OrgID)
		if err != nil {
			logger.Error("Failed to validate organization: %v", err)
			return err
		}

		if !validOrg {
			orgID, err := utils.SelectOrgForm(apiClient, userID)
			if err != nil {
				logger.Error("Failed to select organization: %v", err)
				return err
			}

			newAccount.OrgID = orgID
		}
	}

	// Ensure OLM credentials exist
	if newAccount.OlmCredentials == nil {
		newOlmCreds, err := apiClient.CreateOlm(userID, getDeviceName())
		if err != nil {
			logger.Error("Failed to obtain olm credentials: %v", err)
			return err
		}

		newAccount.OlmCredentials = &config.OlmCredentials{
			ID:     newOlmCreds.OlmID,
			Secret: newOlmCreds.Secret,
		}
	} else {
		// logger.Info("Olm credentials already exist for this account, skipping generation")
	}

	accountStore.Accounts[user.UserID] = newAccount
	accountStore.ActiveUserID = userID

	err = accountStore.Save()
	if err != nil {
		logger.Error("Failed to save account store: %s", err)
		logger.Warning("You may not be able to login properly until this is saved.")
		return err
	}

	// Fetch server info after successful authentication
	apiServerInfo, err := apiClient.GetServerInfo()
	if err != nil {
		// Log warning but don't fail login if server info fetch fails
		logger.Debug("Failed to fetch server info: %v", err)
	} else if apiServerInfo != nil {
		// Convert api.ServerInfo to config.ServerInfo
		serverInfo := &config.ServerInfo{
			Version:                apiServerInfo.Version,
			SupporterStatusValid:   apiServerInfo.SupporterStatusValid,
			Build:                  apiServerInfo.Build,
			EnterpriseLicenseValid: apiServerInfo.EnterpriseLicenseValid,
			EnterpriseLicenseType:  apiServerInfo.EnterpriseLicenseType,
		}
		// Update account with server info
		account := accountStore.Accounts[user.UserID]
		account.ServerInfo = serverInfo
		accountStore.Accounts[user.UserID] = account
		if err := accountStore.Save(); err != nil {
			logger.Debug("Failed to save server info: %v", err)
		}
	}

	// Print logged in message after all setup is complete
	if user != nil {
		displayName := utils.UserDisplayName(user)
		if displayName != "" {
			logger.Success("Logged in as %s", displayName)
		}
	}

	return nil
}

// accountForSignIn returns the account entry a sign-in to hostname as userID
// starts from. A server chooses the user ID it reports, so an entry saved
// under that ID may belong to another server; its device (OLM) credentials
// must not be kept for this one (companion.OlmHostMatches, the rule the
// desktop app applies to its own). The entry is reused, credentials
// included, only for the same server (or the same address moved from http
// to https). A signed-in account on another server refuses the sign-in, as
// the desktop app does; a signed-out one is replaced, and this server's
// credentials are fetched again.
func accountForSignIn(store *config.AccountStore, userID, hostname string) (config.Account, error) {
	existing, exists := store.Accounts[userID]
	if !exists {
		return config.Account{}, nil
	}
	if companion.OlmHostMatches(existing.Host, hostname) {
		return existing, nil
	}
	if existing.SessionToken != "" {
		return config.Account{}, fmt.Errorf("this server reported the same account ID as your account on %s; sign out of that account first (drivetek-connect logout)", existing.Host)
	}
	logger.Debug("Replacing the signed-out account %s of %s; its device credentials are not used with %s", userID, existing.Host, hostname)
	return config.Account{}, nil
}

// validateServerURL refuses a server address that isn't https://, except
// http:// to this computer (localhost or a loopback address), like the
// desktop app's api.ValidateServerURL.
func validateServerURL(hostname string) error {
	u, err := url.Parse(hostname)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("%q is not a valid server address, such as https://connect.example.com", hostname)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("plain http:// would send your session and device credentials unencrypted; use the server's https:// address (http:// is accepted only for a server on this computer)")
	default:
		return fmt.Errorf("%q is not a valid server address, such as https://connect.example.com", hostname)
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
