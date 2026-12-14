package store

import (
	"testing"
	"time"
)

func TestEmailTokenLifecycle(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	created, err := db.CreateEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-good", time.Minute)
	if err != nil || !created {
		t.Fatalf("create token = %v, %v", created, err)
	}
	// The 60 second resend throttle blocks an immediate second token.
	if created, err := db.CreateEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-other", time.Minute); err != nil || created {
		t.Fatalf("second token = %v, %v; want throttled", created, err)
	}

	if ok, err := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-wrong"); err != nil || ok {
		t.Fatalf("wrong code = %v, %v", ok, err)
	}
	if ok, err := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-good"); err != nil || !ok {
		t.Fatalf("right code = %v, %v", ok, err)
	}

	updated, err := db.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("load user: %v", err)
	}
	if !updated.EmailVerified {
		t.Fatal("email was not marked verified")
	}
	if ok, _ := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-good"); ok {
		t.Fatal("consumed token verified twice")
	}
}

func TestEmailTokenExpires(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	if _, err := db.CreateEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-expired", time.Minute); err != nil {
		t.Fatalf("create token: %v", err)
	}
	if _, err := db.pool.Exec(ctx, `
		UPDATE auth_tokens SET expires_at = now() - interval '1 minute'
		WHERE user_id = $1::uuid`, user.ID); err != nil {
		t.Fatalf("expire token: %v", err)
	}
	if ok, err := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-expired"); err != nil || ok {
		t.Fatalf("expired token = %v, %v", ok, err)
	}
}

func TestEmailTokenAttemptCap(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	if _, err := db.CreateEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-cap", time.Minute); err != nil {
		t.Fatalf("create token: %v", err)
	}
	for i := 0; i < 5; i++ {
		if ok, _ := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "wrong"); ok {
			t.Fatalf("wrong attempt %d verified", i)
		}
	}
	if ok, err := db.VerifyEmailToken(ctx, user.ID, EmailPurposeVerify, "hash-cap"); err != nil || ok {
		t.Fatalf("token after cap = %v, %v; want locked", ok, err)
	}
}
