package cmd

import (
	"crypto/rand"
	"fmt"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

var (
	saveCredentials bool
	passwordStdin   bool
)

// saveLoginCredentials stores the refresh token and fingerprint from a login,
// along with the frame ID when one was given.
func saveLoginCredentials(refreshToken, fingerprint string) error {
	values := map[string]string{
		cfgRefreshToken:      refreshToken,
		cfgDeviceFingerprint: fingerprint,
	}
	if frameID != "" {
		values[cfgFrameID] = frameID
	}
	return saveConfig(values)
}

var loginCmd = &cobra.Command{
	Use:   subLogin,
	Short: "Authenticate with Skylight and save OAuth2 credentials",
	Long: `Performs a headless OAuth2 login using email and password, then saves
the refresh token and device fingerprint to the config file. Use --save to
persist the credentials so subsequent commands authenticate automatically.

In a terminal, run 'skylight login' with no flags: it asks for the email and
password (the password is not echoed), picks the frame, and saves everything.
Scripts pass the password on stdin instead of the command line:

  printf '%s' "$PASSWORD" | skylight login --email you@example.com --password-stdin --save

After logging in, the account's frames are listed. With exactly one frame its
ID is saved too; with several, a terminal asks which one, and otherwise the
frames are printed so you can pass --frame-id. An explicit --frame-id, or a
frame already in the config, is kept.`,
	RunE: runLogin,
}

func runLogin(cmd *cobra.Command, _ []string) error {
	guided, err := resolveLoginCredentials(cmd)
	if err != nil {
		return err
	}
	// The guided flow saves unless told not to: a user who answered prompts
	// expects to be logged in afterwards.
	save := saveCredentials || (guided && !cmd.Flags().Changed("save"))

	// Generate a stable device fingerprint if not provided.
	fingerprint := deviceFingerprint
	if fingerprint == "" {
		fingerprint = newUUID()
	}

	fmt.Printf("Logging in as %s...\n", email)
	tok, err := lib.LoginHeadless(email, password, fingerprint)
	if err != nil {
		return fmt.Errorf("logging in: %w", err)
	}

	printSuccess("Login successful!")

	if frameID == "" {
		frameID = chooseLoginFrame(cmd, tok.AccessToken)
	}

	var saveErr error
	if save {
		saveErr = saveLoginCredentials(tok.RefreshToken, fingerprint)
	}

	return printLoginResult(tok, fingerprint, save, guided, saveErr)
}

// printLoginResult reports a finished login. Tokens are only printed when they
// were not stored: a saved refresh token must stay out of scrollback and logs,
// but a failed save must not lose the session.
func printLoginResult(tok *lib.OAuthTokenResponse, fingerprint string, save, guided bool, saveErr error) error {
	if !save || saveErr != nil {
		fmt.Printf("Access Token:  %s\n", tok.AccessToken)
		fmt.Printf("Refresh Token: %s\n", tok.RefreshToken)
	}
	fmt.Printf("Fingerprint:   %s\n", fingerprint)
	fmt.Printf("Expires In:    %d seconds\n", tok.ExpiresIn)
	if frameID != "" && !save {
		fmt.Printf("Frame ID:      %s\n", frameID)
	}

	if saveErr != nil {
		return fmt.Errorf("saving credentials: %w", saveErr)
	}
	if save {
		path := configPath
		if path == "" {
			path = defaultConfigPath()
		}
		fmt.Printf("Credentials saved to %s\n", path)
		if guided && frameID != "" {
			fmt.Print("\nTry:\n  skylight status\n  skylight chore list --after today --before today -o table\n")
		}
	}
	return nil
}

func init() {
	loginCmd.Flags().BoolVar(&saveCredentials, "save", false, "Save refresh token and fingerprint to config file (default true when login prompts for credentials)")
	loginCmd.Flags().BoolVar(&passwordStdin, "password-stdin", false, "Read the password from stdin")
}

// newUUID generates a random UUID v4 string.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant bits
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
