package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/model"
)

func TestResetLocalAdminPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing reader.db")
	if err := InitDB(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(CloseDB)

	createUserWithSession := func(username, role string) {
		t.Helper()
		user := model.User{ID: username, Username: username, Role: role, Password: "original-hash"}
		if err := CreateUser(&user); err != nil {
			t.Fatal(err)
		}
		session := model.UserSession{ID: username + "-session", UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}
		if err := CreateSession(&session); err != nil {
			t.Fatal(err)
		}
	}
	assertCredentials := func(username, hash string, signedIn bool) {
		t.Helper()
		user, err := GetUserByUsername(username)
		if err != nil || user == nil || user.Password != hash {
			t.Fatalf("unexpected account state for %s: %v", username, err)
		}
		session, _, err := GetSessionWithUser(username + "-session")
		if err != nil || (session != nil) != signedIn {
			t.Fatalf("unexpected session state for %s: %v", username, err)
		}
	}

	createUserWithSession("owner", "admin")
	createUserWithSession("reader", "user")
	if _, err := ResetLocalAdminPassword(path, "reader", "new-hash"); err == nil {
		t.Fatal("reset unexpectedly accepted a regular user")
	}
	admin, err := ResetLocalAdminPassword(path, "", "new-hash")
	if err != nil || admin != "owner" {
		t.Fatalf("reset sole administrator: got %q, %v", admin, err)
	}
	assertCredentials("owner", "new-hash", false)
	assertCredentials("reader", "original-hash", true)

	createUserWithSession("second-admin", "admin")
	if _, err := ResetLocalAdminPassword(path, "", "unexpected-hash"); err == nil || !strings.Contains(err.Error(), "--username") {
		t.Fatalf("expected an explicit username for multiple administrators, got %v", err)
	}
	assertCredentials("owner", "new-hash", false)
	assertCredentials("second-admin", "original-hash", true)

	// Inject a session deletion failure to verify it rolls back the password update.
	if _, err := DB().Exec(`CREATE TRIGGER fail_session_deletion BEFORE DELETE ON "UserSession"
		BEGIN SELECT RAISE(ABORT, 'simulated session failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := ResetLocalAdminPassword(path, "second-admin", "unexpected-hash"); err == nil || !strings.Contains(err.Error(), "revoke existing sessions") {
		t.Fatalf("expected a session revocation error, got %v", err)
	}
	assertCredentials("second-admin", "original-hash", true)
}

func TestResetLocalAdminPasswordRequiresExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if _, err := ResetLocalAdminPassword(path, "", "new-hash"); err == nil {
		t.Fatal("reset unexpectedly opened a missing database")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reset should not create a database: %v", err)
	}
}
