package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// stdinIsTerminal and readHiddenPassword are swapped out by tests.
var (
	stdinIsTerminal    = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	readHiddenPassword = func() (string, error) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		return string(b), err
	}
)

// loginStdin reads the prompts' answers. It is shared so that line-by-line
// answers aren't lost in a second buffer.
var loginStdin *bufio.Reader

func loginReader() *bufio.Reader {
	if loginStdin == nil {
		loginStdin = bufio.NewReader(os.Stdin)
	}
	return loginStdin
}

// resolveLoginCredentials fills email and password from --password-stdin or,
// in a terminal, from prompts. guided reports whether it prompted. Without a
// terminal it never waits for input that isn't coming.
func resolveLoginCredentials(cmd *cobra.Command) (guided bool, err error) {
	if passwordStdin {
		if cmd.Flags().Changed("password") {
			return false, fmt.Errorf("--password and --password-stdin are mutually exclusive")
		}
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return false, fmt.Errorf("reading the password from stdin: %w", err)
		}
		// Like docker login --password-stdin, drop one trailing newline.
		password = strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
		if password == "" {
			return false, fmt.Errorf("--password-stdin: no password on stdin")
		}
	}

	interactive := !passwordStdin && stdinIsTerminal()
	if email == "" {
		if !interactive {
			return false, fmt.Errorf("--email and --password are required for login (or run 'skylight login' in a terminal to be prompted)")
		}
		fmt.Fprint(os.Stderr, "Email: ")
		line, err := loginReader().ReadString('\n')
		if email = strings.TrimSpace(line); email == "" {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return false, fmt.Errorf("reading the email: %w", err)
		}
		guided = true
	}
	if password == "" {
		if !interactive {
			return false, fmt.Errorf("--email and --password are required for login (use --password-stdin to pipe the password)")
		}
		fmt.Fprint(os.Stderr, "Password: ")
		pw, err := readHiddenPassword()
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return false, fmt.Errorf("reading the password: %w", err)
		}
		if password = pw; password == "" {
			return false, fmt.Errorf("no password given")
		}
		guided = true
	}
	return guided, nil
}

// chooseLoginFrame returns the frame to save after a login: the only frame,
// or the one picked at a terminal prompt. It returns "" when the frames can't
// be listed or several exist without a terminal, after printing them so the
// user can pass --frame-id.
func chooseLoginFrame(cmd *cobra.Command, accessToken string) string {
	// The OAuth login returns no user ID, and the client only needs the token.
	client, err := lib.NewClientWithToken("oauth", accessToken, cliClientOptions()...)
	if err != nil {
		return ""
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	frames, err := client.ListFrames(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not list your frames: %v\nRun 'skylight frame list', then 'skylight config set %s <id>'\n", err, cfgFrameID)
		return ""
	}
	switch len(frames) {
	case 0:
		fmt.Fprintln(os.Stderr, "No frames found on this account.")
		return ""
	case 1:
		fmt.Printf("Found 1 frame: %q (%s)\n", frames[0].Name, frames[0].ID)
		return frames[0].ID
	}

	fmt.Printf("Found %d frames:\n", len(frames))
	for i, f := range frames {
		fmt.Printf("  %d) %s (%s)\n", i+1, f.Name, f.ID)
	}
	if passwordStdin || !stdinIsTerminal() {
		fmt.Fprintf(os.Stderr, "No frame saved: pass --frame-id, or run 'skylight config set %s <id>'\n", cfgFrameID)
		return ""
	}
	return promptFrame(frames)
}

// promptFrame asks which of frames to use until the answer is valid. Enter
// picks the first; a closed stdin picks none.
func promptFrame(frames []lib.Frame) string {
	for {
		fmt.Fprint(os.Stderr, "Default frame [1]: ")
		line, err := loginReader().ReadString('\n')
		answer := strings.TrimSpace(line)
		switch n, convErr := strconv.Atoi(answer); {
		case answer == "" && err == nil:
			return frames[0].ID
		case convErr == nil && n >= 1 && n <= len(frames):
			return frames[n-1].ID
		case err != nil:
			return "" // stdin closed
		}
		fmt.Fprintf(os.Stderr, "Enter a number from 1 to %d.\n", len(frames))
	}
}
