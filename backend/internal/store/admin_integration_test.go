package store

import (
	"errors"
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

func TestAdminDeleteBeneficiaryScopesToOwner(t *testing.T) {
	db, ctx := integrationStore(t)
	owner := integrationUser(t, db, ctx)
	other := integrationUser(t, db, ctx)

	b, err := db.CreateBeneficiary(ctx, owner.ID, Beneficiary{
		Name: "Landlord", Category: "Rent", BankCode: "058", AccountNumber: "0123456789",
		AccountName: "ADA LANDLORD", RecipientCode: "RCP_admin_del_1",
	})
	if err != nil {
		t.Fatalf("create beneficiary: %v", err)
	}

	// The admin delete path passes the customer id, so another customer cannot delete it.
	if err := db.DeleteBeneficiary(ctx, other.ID, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete with wrong owner = %v, want ErrNotFound", err)
	}
	if err := db.DeleteBeneficiary(ctx, owner.ID, b.ID); err != nil {
		t.Fatalf("delete beneficiary: %v", err)
	}

	detail, err := db.AdminUserDetail(ctx, owner.ID)
	if err != nil {
		t.Fatalf("admin detail: %v", err)
	}
	for _, item := range detail.Beneficiaries {
		if item.ID == b.ID {
			t.Fatal("deleted beneficiary still listed")
		}
	}
}

func TestPasswordResetRetiresOlderTokensAndSessions(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	first, err := db.CreatePasswordResetToken(ctx, user.ID)
	if err != nil {
		t.Fatalf("create first token: %v", err)
	}
	if _, err := db.CreatePasswordResetToken(ctx, user.ID); !errors.Is(err, ErrResetThrottled) {
		t.Fatalf("second immediate token error = %v, want ErrResetThrottled", err)
	}

	backdate := func() {
		if _, err := db.pool.Exec(ctx, `
			UPDATE password_reset_tokens SET created_at = now() - interval '2 minutes'
			WHERE user_id = $1::uuid`, user.ID); err != nil {
			t.Fatalf("backdate token: %v", err)
		}
	}
	backdate()
	second, err := db.CreatePasswordResetToken(ctx, user.ID)
	if err != nil {
		t.Fatalf("create second token: %v", err)
	}
	if _, err := db.ConsumePasswordResetToken(ctx, first); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old token consume error = %v, want ErrNotFound", err)
	}
	owner, err := db.ConsumePasswordResetToken(ctx, second)
	if err != nil || owner != user.ID {
		t.Fatalf("consume second = %q, %v", owner, err)
	}

	backdate()
	third, err := db.CreatePasswordResetToken(ctx, user.ID)
	if err != nil {
		t.Fatalf("create third token: %v", err)
	}
	if err := db.SetPassword(ctx, user.ID, "new-password-hash"); err != nil {
		t.Fatalf("set password: %v", err)
	}
	if _, err := db.ConsumePasswordResetToken(ctx, third); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token after password change error = %v, want ErrNotFound", err)
	}

	expires := time.Now().Add(time.Hour)
	if err := db.CreateRefreshToken(ctx, user.ID, "reset-test-refresh", expires); err != nil {
		t.Fatalf("create refresh token: %v", err)
	}
	if err := db.RevokeAllRefreshTokens(ctx, user.ID); err != nil {
		t.Fatalf("revoke all refresh tokens: %v", err)
	}
	if _, err := db.UserIDByRefreshToken(ctx, "reset-test-refresh"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked refresh lookup error = %v, want ErrNotFound", err)
	}
}

func TestResetPasswordConsumesTokenAndRevokesSessions(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	expires := time.Now().Add(time.Hour)
	if err := db.CreateRefreshToken(ctx, user.ID, "atomic-reset-refresh", expires); err != nil {
		t.Fatalf("create refresh token: %v", err)
	}
	token, err := db.CreatePasswordResetToken(ctx, user.ID)
	if err != nil {
		t.Fatalf("create reset token: %v", err)
	}

	owner, err := db.ResetPassword(ctx, token, "atomic-reset-hash")
	if err != nil || owner != user.ID {
		t.Fatalf("reset password = %q, %v", owner, err)
	}
	if _, err := db.ConsumePasswordResetToken(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reused token error = %v, want ErrNotFound", err)
	}
	if _, err := db.UserIDByRefreshToken(ctx, "atomic-reset-refresh"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refresh after reset error = %v, want ErrNotFound", err)
	}
}
