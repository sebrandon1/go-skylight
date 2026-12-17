package cmd

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	buddyCharacterRespJSON   = `{"data":{"id":null,"type":"buddy_character","attributes":{"kind":"robot","color":"lavender","hat_kind":"cap","shirt_kind":"none","shoes_kind":"none","pants_kind":"none","accessory_point_value":null}}}`
	buddyAccessoriesRespJSON = `{"data":[{"id":"1","type":"category_buddy_accessory","attributes":{"kind":"hat","key":"cap","redeemable":false,"image_url":"https://example.com/cap.png","seasonal":false,"unlocked":true}}],"meta":{"accessory_point_value":5,"reward_points":{"category_id":42,"lifetime_points_earned":81,"current_point_balance":7}}}`
)

// setBuddyFlag sets a flag on cmd and clears its Changed state after the test.
func setBuddyFlag(t *testing.T, cmd *cobra.Command, name, value string) {
	t.Helper()
	if err := cmd.Flags().Set(name, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Flags().Lookup(name).Changed = false })
}

// setBuddyCategory points the buddy commands at category 42 for the test.
func setBuddyCategory(t *testing.T) {
	t.Helper()
	old := buddyCategoryID
	buddyCategoryID = "42"
	t.Cleanup(func() { buddyCategoryID = old })
}

func TestBuddyCmdExists(t *testing.T) {
	assertCommandRegistered(t, rootCmd, "buddy")
}

func TestBuddyCharacterGetCmd_Table(t *testing.T) {
	var path string
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		fmt.Fprint(w, buddyCharacterRespJSON)
	})
	setBuddyCategory(t)
	t.Cleanup(func() { outputFormat = "" })
	outputFormat = outputTable

	out := captureStdout(func() {
		if err := buddyCharacterGetCmd.RunE(buddyCharacterGetCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.HasSuffix(path, "/frames/test-frame/categories/42/buddy_character") {
		t.Errorf("path = %s", path)
	}
	for _, want := range []string{"kind     robot", "color    lavender", "hat      cap"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestBuddyCharacterSetCmd_SendsChangedFlagsOnly(t *testing.T) {
	var method, body string
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		fmt.Fprint(w, buddyCharacterRespJSON)
	})
	setBuddyCategory(t)
	setBuddyFlag(t, buddyCharacterSetCmd, flagBuddyColor, "lavender")
	setBuddyFlag(t, buddyCharacterSetCmd, flagBuddyShoes, "none")

	captureStdout(func() {
		if err := buddyCharacterSetCmd.RunE(buddyCharacterSetCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if method != http.MethodPut {
		t.Errorf("method = %s, want PUT", method)
	}
	if body != `{"color":"lavender","shoes_kind":"none"}` {
		t.Errorf("PUT body = %s", body)
	}
}

func TestBuddyCharacterSetCmd_NoFlags(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected")
	})
	if err := buddyCharacterSetCmd.RunE(&cobra.Command{}, nil); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Errorf("want nothing-to-change error, got %v", err)
	}
}

func TestBuddyCharacterSetCmd_InvalidKind(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected")
	})
	setBuddyFlag(t, buddyCharacterSetCmd, flagBuddyKind, "dragon")
	if err := buddyCharacterSetCmd.RunE(buddyCharacterSetCmd, nil); err == nil || !strings.Contains(err.Error(), "invalid buddy kind") {
		t.Errorf("want invalid kind error, got %v", err)
	}
}

func TestBuddyCharacterSetCmd_DryRun(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected on dry run")
	})
	setBuddyCategory(t)
	setBuddyFlag(t, buddyCharacterSetCmd, flagBuddyKind, "tiger")
	dryRun = true
	t.Cleanup(func() { dryRun = false })

	out := captureStdout(func() {
		if err := buddyCharacterSetCmd.RunE(buddyCharacterSetCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run: would update buddy character of category 42: kind=tiger") {
		t.Errorf("unexpected output: %s", out)
	}
}

func TestBuddyAccessoriesCmd_Table(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/categories/42/buddy_accessories") {
			t.Errorf("path = %s", r.URL.Path)
		}
		fmt.Fprint(w, buddyAccessoriesRespJSON)
	})
	setBuddyCategory(t)
	t.Cleanup(func() { outputFormat = "" })
	outputFormat = outputTable

	out := captureStdout(func() {
		if err := buddyAccessoriesCmd.RunE(buddyAccessoriesCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"ID  KIND  KEY  UNLOCKED", "1   hat   cap  yes", "Star balance: 7 (lifetime earned: 81)", "Accessory price: 5 stars"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "example.com") {
		t.Errorf("table should not print image URLs:\n%s", out)
	}
}

func TestBuddyAccessoriesUnlockCmd(t *testing.T) {
	var method, body string
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		fmt.Fprint(w, `{"meta":{"reward_points":{"category_id":42,"lifetime_points_earned":81,"current_point_balance":2}}}`)
	})
	setBuddyCategory(t)
	buddyAccessoryID, yes = 7, true
	t.Cleanup(func() { buddyAccessoryID, yes = 0, false })

	out := captureStdout(func() {
		if err := buddyAccessoriesUnlockCmd.RunE(buddyAccessoriesUnlockCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if method != http.MethodPost || body != `{"buddy_accessory_id":7}` {
		t.Errorf("request = %s %s", method, body)
	}
	if !strings.Contains(out, `"current_point_balance": 2`) {
		t.Errorf("unexpected output: %s", out)
	}
}

func TestBuddyAccessoriesUnlockCmd_DryRun(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected on dry run")
	})
	setBuddyCategory(t)
	buddyAccessoryID, dryRun = 7, true
	t.Cleanup(func() { buddyAccessoryID, dryRun = 0, false })

	out := captureStdout(func() {
		if err := buddyAccessoriesUnlockCmd.RunE(buddyAccessoriesUnlockCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run: would unlock buddy accessory 7 for category 42") {
		t.Errorf("unexpected output: %s", out)
	}
}

func TestBuddyAccessoriesUnlockCmd_Declined(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected when confirmation is declined")
	})
	mockStdin(t, "n\n")
	buddyAccessoryID = 7
	t.Cleanup(func() { buddyAccessoryID = 0 })
	captureStderr(func() {
		if err := buddyAccessoriesUnlockCmd.RunE(buddyAccessoriesUnlockCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestBuddyAccessoriesUnlockCmd_InvalidID(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected")
	})
	buddyAccessoryID = 0
	if err := buddyAccessoriesUnlockCmd.RunE(buddyAccessoriesUnlockCmd, nil); err == nil {
		t.Error("expected error for a non-positive accessory ID")
	}
}

func TestBuddyCommands_RequireFrameID(t *testing.T) {
	old := frameID
	t.Cleanup(func() { frameID = old })
	frameID = ""
	for _, c := range []*cobra.Command{buddyCharacterGetCmd, buddyCharacterSetCmd, buddyAccessoriesCmd, buddyAccessoriesUnlockCmd} {
		if err := c.RunE(c, nil); err == nil {
			t.Errorf("%s: expected frame-id error", c.CommandPath())
		}
	}
}
