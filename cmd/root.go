package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	cliRetryAttempts     = 3
	cliRetryBaseDelay    = 500 * time.Millisecond
	cliRetryMaxDelay     = 10 * time.Second
	cliRequestsPerSecond = 5
	cliRequestBurst      = 10
)

const (
	outputJSON  = "json"
	outputTable = "table"
)

var (
	email             string
	password          string
	token             string
	userID            string
	frameID           string
	refreshToken      string
	deviceFingerprint string
	outputFormat      string
	quiet             bool
	autoClient        *lib.Client
)

var version = "dev"

var rootCmd = &cobra.Command{
	Use:           "skylight",
	Short:         "Skylight CLI interacts with the Skylight Calendar API",
	Long:          "Skylight CLI interacts with the Skylight Calendar API.\n\n" + exitCodesHelp,
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true, // Execute prints errors, with a JSON line for scripts

}

// SetVersion sets the version string for the root command.
func SetVersion(v string) {
	version = v
	rootCmd.Version = v
}

var getCmd = &cobra.Command{
	Use:   subGet,
	Short: "Get objects from Skylight",
}

func init() {
	rootCmd.PersistentPreRunE = rootPersistentPreRun
	rootCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return asUsageError(err) })

	rootCmd.PersistentFlags().StringVar(&configPath, "config", "", "Config file path (default ~/.skylight/config)")
	rootCmd.PersistentFlags().StringVar(&email, "email", "", "Skylight account email (deprecated: use --refresh-token)")
	rootCmd.PersistentFlags().StringVar(&password, "password", "", "Skylight account password (deprecated: use --refresh-token)")
	rootCmd.PersistentFlags().StringVar(&token, "token", "", "Bearer access token (alternative to --refresh-token)")
	rootCmd.PersistentFlags().StringVar(&userID, "user-id", "", "User ID (used with --token)")
	rootCmd.PersistentFlags().StringVar(&frameID, "frame-id", "", "Frame ID")
	rootCmd.PersistentFlags().StringVar(&refreshToken, flagRefreshToken, "", "OAuth2 refresh token")
	rootCmd.PersistentFlags().StringVar(&deviceFingerprint, "device-fingerprint", "", "Device fingerprint UUID (stable per device)")
	// Default is "" (not "json") so loadConfig() can distinguish "flag set" from "unset".
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "", "Output format: json or table")
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "Suppress non-essential success messages")
	registerCommonFlagCompletions()

	getCmd.Hidden = true

	rootCmd.AddCommand(getCmd)
	rootCmd.AddCommand(loginCmd)
	rootCmd.AddCommand(bountyCmd)
	rootCmd.AddCommand(rotationCmd)
	rootCmd.AddCommand(addonCmd)
	rootCmd.AddCommand(buddyCmd)
	rootCmd.AddCommand(calendarCmd)
	rootCmd.AddCommand(choreCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(rewardCmd)
	rootCmd.AddCommand(mealCmd)
	rootCmd.AddCommand(categoryCmd)
	rootCmd.AddCommand(profileCmd)
	rootCmd.AddCommand(labelCmd)
	rootCmd.AddCommand(messageCmd)
	rootCmd.AddCommand(storyCmd)
	rootCmd.AddCommand(memberCmd)
	rootCmd.AddCommand(frameCmd)
	rootCmd.AddCommand(photoCmd)
	rootCmd.AddCommand(configCmd)
}

func rootPersistentPreRun(cmd *cobra.Command, args []string) error {
	// Load config file first (CLI flags take precedence since they're already set)
	loadConfig()

	if outputFormat == "" {
		outputFormat = outputJSON
	}

	if err := validateEnum(outputFormat, []string{outputJSON, outputTable}); err != nil {
		return err
	}

	if err := validateRequiredFlags(cmd); err != nil {
		return err
	}

	if err := resolveDateFlags(cmd); err != nil {
		return err
	}

	// Authentication is lazy: getClient logs in the first time a command needs
	// the API, so local commands (completion, template, config, help) never
	// touch the network or rotate the refresh token. Profile names are the
	// exception: resolving one needs the API, so resolveProfileFlags logs in
	// only when a profile flag holds a name rather than an ID.
	return resolveProfileFlags(cmd)
}

// tryRefreshTokenAuth attempts OAuth2 refresh-token auto-login. handled reports
// whether a refresh token was configured (and thus this flow was attempted).
func tryRefreshTokenAuth() (handled bool, err error) {
	if refreshToken == "" {
		return false, nil
	}

	// A token passed with --refresh-token is the caller's choice. Otherwise
	// the config file holds the newest token.
	preferFile := !rootCmd.PersistentFlags().Changed(flagRefreshToken)
	c, err := rotateRefreshToken(refreshToken, deviceFingerprint, preferFile)
	if err != nil {
		return true, fmt.Errorf("auto-login failed: %w", err)
	}
	autoClient = c
	if c.RefreshToken != "" {
		refreshToken = c.RefreshToken
	}
	return true, nil
}

// rotateRefreshToken builds a client from a refresh token. The client renews
// through the same locked exchange on any later 401. When the session cache is
// enabled and holds a live access token for this refresh token, the client
// starts from it and no exchange happens at all.
func rotateRefreshToken(token, fingerprint string, preferFile bool) (*lib.Client, error) {
	generated := false
	if fingerprint == "" {
		if saved, err := readConfigValues(); err == nil {
			fingerprint = saved[cfgDeviceFingerprint]
		}
	}
	if fingerprint == "" {
		fingerprint, generated = newUUID(), true
	}

	session := &sessionState{enabled: sessionCacheEnabled(token, preferFile)}
	opts := append(cliClientOptions(), lib.WithTokenExchange(func(current, fp string) (*lib.OAuthTokenResponse, error) {
		tok, err := exchangeRefreshToken(current, fp, preferFile, generated, session)
		if err == nil {
			generated = false
		}
		return tok, err
	}))
	if session.enabled && !generated {
		if cached := cachedAccessToken(token); cached != "" {
			session.accessToken = cached
			opts = append(opts, lib.WithAccessToken(cached))
		}
	}
	return lib.NewClientWithRefreshToken(token, fingerprint, opts...)
}

// sessionState is one client's view of the access token cache.
type sessionState struct {
	enabled     bool
	accessToken string // the access token the client holds now
}

// renewedElsewhere returns the cached tokens when another run already renewed
// the access token for refreshToken, or nil when this run must exchange.
func (s *sessionState) renewedElsewhere(refreshToken string) *lib.OAuthTokenResponse {
	if !s.enabled {
		return nil
	}
	cached := cachedAccessToken(refreshToken)
	if cached == "" || cached == s.accessToken {
		return nil
	}
	s.accessToken = cached
	return &lib.OAuthTokenResponse{AccessToken: cached, RefreshToken: refreshToken}
}

// record caches tok, whose refresh token is next, after an exchange.
func (s *sessionState) record(tok *lib.OAuthTokenResponse, next string) {
	s.accessToken = tok.AccessToken
	if s.enabled {
		saveSessionCache(tok, next)
	}
}

// forget drops the cache after the server rejected its refresh token.
func (s *sessionState) forget(err error) {
	if s.enabled && lib.IsAuthError(err) {
		removeSessionCache()
	}
}

// exchangeRefreshToken exchanges a refresh token and saves its replacement
// while holding the config lock. Refresh tokens are single-use, so a run that
// waited on the lock, or a long-running command whose token another run has
// since rotated, must use the token saved in the file. If another run already
// renewed the access token, its cached token is used instead of rotating again,
// since each rotation revokes the access token every other run holds.
func exchangeRefreshToken(token, fingerprint string, preferFile, saveFingerprint bool, session *sessionState) (*lib.OAuthTokenResponse, error) {
	unlock, err := lockConfig()
	if err != nil {
		// The exchange still works without a lock, for example on a read-only
		// config volume.
		fmt.Fprintf(os.Stderr, "warning: could not lock config, concurrent runs may conflict: %v\n", err)
	} else {
		defer unlock()
	}

	if preferFile {
		if saved, err := readConfigValues(); err == nil && saved[cfgRefreshToken] != "" {
			token = saved[cfgRefreshToken]
		}
	}

	if !saveFingerprint {
		if tok := session.renewedElsewhere(token); tok != nil {
			return tok, nil
		}
	}

	tok, err := lib.RefreshOAuthToken(token, fingerprint)
	if err != nil {
		session.forget(err)
		return nil, err
	}

	tokenRotated := tok.RefreshToken != "" && tok.RefreshToken != token
	if tokenRotated || saveFingerprint {
		toSave := map[string]string{cfgDeviceFingerprint: fingerprint}
		if tokenRotated {
			toSave[cfgRefreshToken] = tok.RefreshToken
		}
		if err := saveConfigLocked(toSave); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to persist credentials, the next run will need a new login: %v\n", err)
		}
	}
	next := token
	if tokenRotated {
		next = tok.RefreshToken
	}
	session.record(tok, next)
	return tok, nil
}

func tryLegacyEmailPasswordAuth() error {
	if email == "" || password == "" || (token != "" && userID != "") {
		return nil
	}
	//nolint:staticcheck // intentional fallback for legacy callers.
	c, err := lib.NewClient(email, password, cliClientOptions()...)
	if err != nil {
		return fmt.Errorf("auto-login failed: %w", err)
	}
	userID = c.UserID
	token = c.APIToken
	autoClient = c
	return nil
}

func requireFrameID() error {
	if frameID == "" {
		return usageErrorf("no frame selected (--frame-id is required). Run 'skylight frame list' to see your frames, then 'skylight config set %s <id>' or pass --frame-id", cfgFrameID)
	}
	return nil
}

// cliClientOptions paces CLI requests and retries transient failures, so bulk
// commands such as import survive rate limiting. The limit is an estimate,
// since Skylight does not document one.
func cliClientOptions() []lib.ClientOption {
	return []lib.ClientOption{
		lib.WithRetry(cliRetryAttempts, cliRetryBaseDelay, cliRetryMaxDelay),
		lib.WithRateLimit(cliRequestsPerSecond, cliRequestBurst),
	}
}

// errNotLoggedIn is returned when a command needs the API and no credentials
// of any kind are configured.
var errNotLoggedIn = errors.New("not logged in. Run 'skylight login' (or set SKYLIGHT_REFRESH_TOKEN)")

// getClient returns the API client, logging in on the first call. Every
// command that talks to the API goes through it, so commands that don't never
// authenticate.
func getClient() (*lib.Client, error) {
	if autoClient != nil {
		return autoClient, nil
	}
	// Prefer the OAuth2 refresh token flow (new API).
	if handled, err := tryRefreshTokenAuth(); handled {
		return autoClient, err
	}
	// Legacy: email/password via the deprecated /api/sessions endpoint.
	if err := tryLegacyEmailPasswordAuth(); err != nil {
		return nil, err
	}
	if autoClient != nil {
		return autoClient, nil
	}
	if userID == "" && token == "" {
		return nil, &authRequiredError{err: errNotLoggedIn}
	}
	client, err := lib.NewClientWithToken(userID, token, cliClientOptions()...)
	if err != nil {
		return nil, &authRequiredError{err: fmt.Errorf("creating client: %w", err)}
	}
	autoClient = client
	return client, nil
}

// Execute executes the root command.
func Execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	installGroupHandlers(rootCmd)
	err := rootCmd.ExecuteContext(ctx)
	if err != nil {
		printError(rootCmd.ErrOrStderr(), err, outputFormat != outputTable)
	}
	return err
}

// annotationGroupHelp marks a group command whose RunE only prints help, so
// rootPersistentPreRun can skip authentication for it.
const annotationGroupHelp = "skylight/group-help"

// annotationTrue is the value set on command and flag annotations that act as
// markers (group help, date flags, profile flags).
const annotationTrue = "true"

// installGroupHandlers gives every command group below root that has no Run of
// its own (chore, calendar, frame schedule, ...) a RunE, so cobra validates its
// arguments. Without one, cobra prints the group's help for a mistyped
// subcommand and exits 0. With no arguments the group still prints help and
// exits 0; with an unknown subcommand it fails with a "Did you mean" hint.
func installGroupHandlers(cmd *cobra.Command) {
	for _, c := range cmd.Commands() {
		if c.HasSubCommands() && c.Run == nil && c.RunE == nil {
			c.Args = unknownSubcommandArgs
			c.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
			if c.Annotations == nil {
				c.Annotations = map[string]string{}
			}
			c.Annotations[annotationGroupHelp] = annotationTrue
		}
		installGroupHandlers(c)
	}
}

// unknownSubcommandArgs rejects any positional argument to a command group,
// using cobra's wording for an unknown top-level command.
func unknownSubcommandArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2 // cobra's default, applied only on its own unknown-command path
	}
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		msg += "\n\nDid you mean this?\n"
		for _, s := range suggestions {
			msg += "\t" + s + "\n"
		}
	}
	return errors.New(msg)
}
