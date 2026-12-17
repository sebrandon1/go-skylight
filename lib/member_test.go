package lib

import (
	"context"
	"net/http"
	"testing"
)

const testFrameUsersJSON = `{"data":[` +
	`{"id":"12528537","type":"frame_user","attributes":{"status":"approved","is_owner":false,"role":"member"},"relationships":{"user":{"data":{"id":"10121997","type":"user"}}}},` +
	`{"id":"900","type":"frame_user","attributes":{"status":"approved","is_owner":true,"role":"owner"},"relationships":{"user":{"data":{"id":"1","type":"user"}}}},` +
	`{"id":"901","type":"frame_user","attributes":{"status":"pending","is_owner":false,"role":"sender_only"},"relationships":{"user":{"data":null}}}` +
	`],"included":[` +
	`{"id":"10121997","type":"user","attributes":{"email":"kid@example.com"}},` +
	`{"id":"1","type":"user","attributes":{"email":"parent@example.com"}},` +
	`{"id":"5","type":"category","attributes":{"label":"ignored"}}` +
	`]}`

const testFrameUserJSON = `{"data":{"id":"12528537","type":"frame_user","attributes":{"status":"approved","is_owner":false,"role":"sender_only"},"relationships":{"user":{"data":{"id":"10121997","type":"user"}}}},"included":[{"id":"10121997","type":"user","attributes":{"email":"kid@example.com"}}]}`

func TestListMembers(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/frames/frame1/users" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(testFrameUsersJSON))
	})

	members, err := client.ListMembers(context.Background(), "frame1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []Member{
		{ID: "10121997", MembershipID: "12528537", Email: "kid@example.com", Role: MemberRoleMember, Status: "approved"},
		{ID: "1", MembershipID: "900", Email: "parent@example.com", Role: MemberRoleOwner, Status: "approved", IsOwner: true},
		{MembershipID: "901", Role: MemberRoleSenderOnly, Status: "pending"},
	}
	if len(members) != len(want) {
		t.Fatalf("got %d members, want %d", len(members), len(want))
	}
	for i := range want {
		if members[i] != want[i] {
			t.Errorf("member %d = %+v, want %+v", i, members[i], want[i])
		}
	}
}

func TestListMembersError(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	if _, err := client.ListMembers(context.Background(), "frame1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestInviteMember(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		response string
		wantNil  bool
		wantErr  bool
	}{
		{name: "returns member", status: http.StatusOK, response: testFrameUserJSON},
		{name: "no content", status: http.StatusNoContent, wantNil: true},
		{name: "validation error", status: http.StatusUnprocessableEntity, response: `{"errors":["Email is invalid"]}`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/frames/frame1/users" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if got := decodeBody(t, r)["email"]; got != "kid@example.com" {
					t.Errorf("email = %v", got)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.response))
			})
			m, err := client.InviteMember(context.Background(), "frame1", "kid@example.com")
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				if !IsValidation(err) {
					t.Errorf("expected validation error, got %v", err)
				}
				return
			}
			if (m == nil) != tc.wantNil {
				t.Fatalf("wantNil=%v got %+v", tc.wantNil, m)
			}
			if m != nil && m.Email != "kid@example.com" {
				t.Errorf("email = %q", m.Email)
			}
		})
	}
}

func TestSetMemberRole(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/frames/frame1/users/10121997" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		body := decodeBody(t, r)
		if len(body) != 1 || body["role"] != MemberRoleSenderOnly {
			t.Errorf("body = %v", body)
		}
		_, _ = w.Write([]byte(testFrameUserJSON))
	})
	m, err := client.SetMemberRole(context.Background(), "frame1", "10121997", MemberRoleSenderOnly)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m == nil || m.Role != MemberRoleSenderOnly || m.ID != "10121997" || m.MembershipID != "12528537" {
		t.Errorf("member = %+v", m)
	}
}

func TestBlockMember(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{name: "ok", status: http.StatusOK},
		{name: "no content", status: http.StatusNoContent},
		{name: "not found", status: http.StatusNotFound, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/api/frames/frame1/users/10121997" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.status)
			})
			err := client.BlockMember(context.Background(), "frame1", "10121997")
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
		})
	}
}

func TestApproveMember(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/frame1/users/10121997/approve" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(testFrameUserJSON))
	})
	m, err := client.ApproveMember(context.Background(), "frame1", "10121997")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m == nil || m.ID != "10121997" || m.Status != "approved" {
		t.Errorf("member = %+v", m)
	}
}

func TestSetMemberRoleWithoutIncluded(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"id":"12528537","type":"frame_user","attributes":{"status":"approved","is_owner":false,"role":"member"},"relationships":{"user":{"data":{"id":"10121997","type":"user"}}}}}`))
	})
	m, err := client.SetMemberRole(context.Background(), "frame1", "10121997", MemberRoleMember)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := Member{ID: "10121997", MembershipID: "12528537", Role: MemberRoleMember, Status: "approved"}
	if m == nil || *m != want {
		t.Errorf("member = %+v, want %+v", m, want)
	}
}

// A frame_user ID instead of a user ID gets a 404 from the live API
// (`user "<id>" not found`); the mutations must report it.
func TestMemberMutationsNotFound(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":["user \"12528537\" not found"]}`))
	})
	ctx := context.Background()
	if _, err := client.SetMemberRole(ctx, "frame1", "12528537", MemberRoleMember); err == nil {
		t.Error("SetMemberRole: expected error")
	}
	if _, err := client.ApproveMember(ctx, "frame1", "12528537"); err == nil {
		t.Error("ApproveMember: expected error")
	}
	if err := client.BlockMember(ctx, "frame1", "12528537"); err == nil {
		t.Error("BlockMember: expected error")
	}
}
