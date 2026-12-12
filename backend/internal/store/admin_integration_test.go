package store

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestAdminSeedAndPayinEligibility(t *testing.T) {
	db, ctx := integrationStore(t)

	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-password"), 12)
	admin, err := db.SeedAdmin(ctx, fmt.Sprintf("admin-%d@example.test", time.Now().UnixNano()), string(hash), true)
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	ok, err := db.IsAdmin(ctx, admin.ID)
	if err != nil || !ok {
		t.Fatalf("IsAdmin = %v, %v", ok, err)
	}

	user := integrationUser(t, db, ctx)
	list, err := db.ListUsers(ctx, "", "", 10, 0)
	if err != nil {
		t.Fatalf("list users: %v", err)
	}
	found := false
	for _, item := range list {
		if item.User.ID == user.ID {
			found = true
			if item.PayinEligible {
				t.Fatal("unverified user reported payin eligible")
			}
			if item.IneligibleReason != "kyc_not_verified" {
				t.Fatalf("reason = %q, want kyc_not_verified", item.IneligibleReason)
			}
		}
	}
	if !found {
		t.Fatal("seeded user not found in admin list")
	}

	intent, err := db.CreatePayinIntent(ctx, user.ID, admin.ID, 50000)
	if err != nil {
		t.Fatalf("create payin intent: %v", err)
	}
	if intent.Source != "admin_test_payin" || intent.Status != "pending" {
		t.Fatalf("intent = %+v", intent)
	}
}
