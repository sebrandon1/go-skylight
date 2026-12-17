package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const testFrameUserEntry = `{"id":"12528537","type":"frame_user","attributes":{"status":"approved","is_owner":false,"role":"sender_only"},"relationships":{"user":{"data":{"id":"10121997","type":"user"}}}}`

const testFrameUserIncluded = `[{"id":"10121997","type":"user","attributes":{"email":"kid@example.com"}}]`

// memberRequest records one request the member mock server received.
type memberRequest struct {
	method, path string
	body         map[string]any
}

// memberMockHandler serves the frame users endpoints and records each
// request in *got.
func memberMockHandler(t *testing.T, got *[]memberRequest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := memberRequest{method: r.Method, path: r.URL.Path}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			if err := json.Unmarshal(b, &req.body); err != nil {
				t.Errorf("decoding request body: %v", err)
			}
		}
		*got = append(*got, req)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			fmt.Fprint(w, `{"data":[`+testFrameUserEntry+`],"included":`+testFrameUserIncluded+`}`)
		default:
			fmt.Fprint(w, `{"data":`+testFrameUserEntry+`,"included":`+testFrameUserIncluded+`}`)
		}
	}
}

// setMemberFlags sets flags on cmd and the backing vars, resetting both
// (including pflag's Changed state) when the test ends.
func setMemberFlags(t *testing.T, cmd *cobra.Command, flags map[string]string) {
	t.Helper()
	origID, origEmail, origRole, origDryRun, origYes := memberID, memberEmail, memberRole, dryRun, yes
	for name, val := range flags {
		if err := cmd.Flags().Set(name, val); err != nil {
			t.Fatalf("setting --%s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		memberID, memberEmail, memberRole, dryRun, yes = origID, origEmail, origRole, origDryRun, origYes
		for name := range flags {
			cmd.Flags().Lookup(name).Changed = false
		}
	})
}

func TestMemberCommandsRegistered(t *testing.T) {
	assertCommandRegistered(t, rootCmd, "member")
	for _, use := range []string{subList, "invite", "set-role", "block", "unblock"} {
		assertCommandRegistered(t, memberCmd, use)
	}
}

func TestMemberListCmd(t *testing.T) {
	var reqs []memberRequest
	newCmdTestClient(t, memberMockHandler(t, &reqs))
	origFormat := outputFormat
	outputFormat = outputTable
	t.Cleanup(func() { outputFormat = origFormat })

	out := captureStdout(func() {
		if err := memberListCmd.RunE(memberListCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"EMAIL", "10121997", "kid@example.com", "sender_only", "approved"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %s", want, out)
		}
	}
	if len(reqs) != 1 || reqs[0].path != "/frames/test-frame/users" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestMemberMutations(t *testing.T) {
	tests := []struct {
		name       string
		cmd        *cobra.Command
		flags      map[string]string
		wantMethod string
		wantPath   string
		wantBody   map[string]any
		wantOut    string
	}{
		{
			name:       "invite",
			cmd:        memberInviteCmd,
			flags:      map[string]string{"email": " kid@example.com "},
			wantMethod: http.MethodPost,
			wantPath:   "/frames/test-frame/users",
			wantBody:   map[string]any{"email": "kid@example.com"},
			wantOut:    "kid@example.com",
		},
		{
			name:       "set-role",
			cmd:        memberSetRoleCmd,
			flags:      map[string]string{flagMemberID: "10121997", "role": "sender_only"},
			wantMethod: http.MethodPatch,
			wantPath:   "/frames/test-frame/users/10121997",
			wantBody:   map[string]any{"role": "sender_only"},
			wantOut:    "sender_only",
		},
		{
			name:       "block",
			cmd:        memberBlockCmd,
			flags:      map[string]string{flagMemberID: "10121997", "yes": "true"},
			wantMethod: http.MethodDelete,
			wantPath:   "/frames/test-frame/users/10121997",
			wantOut:    "Member blocked successfully",
		},
		{
			name:       "unblock",
			cmd:        memberUnblockCmd,
			flags:      map[string]string{flagMemberID: "10121997"},
			wantMethod: http.MethodPost,
			wantPath:   "/frames/test-frame/users/10121997/approve",
			wantOut:    `"membership_id": "12528537"`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reqs []memberRequest
			newCmdTestClient(t, memberMockHandler(t, &reqs))
			setMemberFlags(t, tc.cmd, tc.flags)

			out := captureStdout(func() {
				if err := tc.cmd.RunE(tc.cmd, nil); err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			})
			if !strings.Contains(out, tc.wantOut) {
				t.Errorf("expected %q in output, got: %s", tc.wantOut, out)
			}
			if len(reqs) != 1 {
				t.Fatalf("expected 1 request, got %+v", reqs)
			}
			r := reqs[0]
			if r.method != tc.wantMethod || r.path != tc.wantPath {
				t.Errorf("request = %s %s, want %s %s", r.method, r.path, tc.wantMethod, tc.wantPath)
			}
			if len(r.body) != len(tc.wantBody) {
				t.Errorf("body = %v, want %v", r.body, tc.wantBody)
			}
			for k, v := range tc.wantBody {
				if r.body[k] != v {
					t.Errorf("body[%s] = %v, want %v", k, r.body[k], v)
				}
			}
		})
	}
}

func TestMemberMutations_DryRun(t *testing.T) {
	tests := []struct {
		name    string
		cmd     *cobra.Command
		flags   map[string]string
		wantOut string
	}{
		{"invite", memberInviteCmd, map[string]string{"email": "kid@example.com"}, "would invite kid@example.com"},
		{"set-role", memberSetRoleCmd, map[string]string{flagMemberID: "7", "role": "member"}, "would set member 7 role to member"},
		{"block", memberBlockCmd, map[string]string{flagMemberID: "7"}, "would block member 7"},
		{"unblock", memberUnblockCmd, map[string]string{flagMemberID: "7"}, "would unblock member 7"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			newCmdTestClient(t, noAPICallHandler(t))
			setMemberFlags(t, tc.cmd, tc.flags)
			if err := tc.cmd.Flags().Set("dry-run", "true"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { tc.cmd.Flags().Lookup("dry-run").Changed = false })

			out := captureStdout(func() {
				if err := tc.cmd.RunE(tc.cmd, nil); err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			})
			if !strings.Contains(out, tc.wantOut) {
				t.Errorf("expected %q in output, got: %s", tc.wantOut, out)
			}
		})
	}
}

func TestMemberBlockCmd_Declined(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setMemberFlags(t, memberBlockCmd, map[string]string{flagMemberID: "7"})
	yes = false
	mockStdin(t, "n\n")

	captureStderr(func() {
		if err := memberBlockCmd.RunE(memberBlockCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestMemberValidation(t *testing.T) {
	tests := []struct {
		name    string
		cmd     *cobra.Command
		flags   map[string]string
		wantErr string
	}{
		{"owner role", memberSetRoleCmd, map[string]string{flagMemberID: "7", "role": "owner"}, "ownership is transferred"},
		{"unknown role", memberSetRoleCmd, map[string]string{flagMemberID: "7", "role": "admin"}, `invalid --role "admin"`},
		{"bad email", memberInviteCmd, map[string]string{"email": "nope"}, "--email must be an email address"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			newCmdTestClient(t, noAPICallHandler(t))
			setMemberFlags(t, tc.cmd, tc.flags)
			err := tc.cmd.RunE(tc.cmd, nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestPrintMemberTable_Single(t *testing.T) {
	origFormat := outputFormat
	outputFormat = outputTable
	t.Cleanup(func() { outputFormat = origFormat })

	out := captureStdout(func() {
		printMemberResult(&lib.Member{ID: "10121997", MembershipID: "12528537", Role: "member", Status: "approved"}, "unused")
	})
	if !strings.Contains(out, "ID") || !strings.Contains(out, "10121997") || strings.Contains(out, "12528537") {
		t.Errorf("unexpected table output: %s", out)
	}
}
