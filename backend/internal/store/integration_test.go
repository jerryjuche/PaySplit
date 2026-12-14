package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func integrationStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx := context.Background()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	migrateCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := db.Migrate(migrateCtx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(db.Close)
	return db, ctx
}

func integrationUser(t *testing.T, db *Store, ctx context.Context) User {
	t.Helper()
	email := fmt.Sprintf("batch1-%d@example.test", time.Now().UnixNano())
	user, err := db.CreateUser(ctx, email, "not-a-real-hash", "Batch One", "")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.pool.Exec(context.Background(), `DELETE FROM transfers WHERE user_id = $1::uuid`, user.ID)
		_, _ = db.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1::uuid`, user.ID)
	})
	return user
}

func seedSalary(t *testing.T, db *Store, ctx context.Context, userID string, amount int64) {
	t.Helper()
	err := db.ApplyLedger(ctx, ledgerTxn{
		Ref:  "seed:" + userID,
		Memo: "test salary",
		Entries: []ledgerEntry{
			{AccountCode: AccountClearing, AmountKobo: -amount},
			{AccountCode: SalaryCollectionAccount(userID), AmountKobo: amount},
		},
	})
	if err != nil {
		t.Fatalf("seed salary: %v", err)
	}
}

func TestWalletFlowEndToEnd(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)
	seedSalary(t, db, ctx, user.ID, 100_000)

	wallet, err := db.CreateWallet(ctx, Wallet{UserID: user.ID, Name: "Rent", Category: "goal"})
	if err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	wallets, err := db.ListWallets(ctx, user.ID)
	if err != nil {
		t.Fatalf("list wallets: %v", err)
	}
	if len(wallets) != 1 || wallets[0].BalanceKobo != 0 {
		t.Fatalf("fresh wallet list = %+v, want one wallet with balance 0", wallets)
	}

	if _, err := db.FundWallet(ctx, user.ID, wallet.ID, "key-fund", 50_000); err != nil {
		t.Fatalf("fund wallet: %v", err)
	}
	wallets, err = db.ListWallets(ctx, user.ID)
	if err != nil {
		t.Fatalf("list wallets: %v", err)
	}
	if wallets[0].BalanceKobo != 50_000 {
		t.Fatalf("balance = %d, want 50000 (refresh must show the real balance)", wallets[0].BalanceKobo)
	}

	moved, err := db.MoveToSalary(ctx, user.ID, wallet.ID, "key-back", 20_000)
	if err != nil {
		t.Fatalf("move to salary: %v", err)
	}
	if moved.Replayed {
		t.Fatal("first movement must not be a replay")
	}
	got, err := db.GetWalletForUser(ctx, user.ID, wallet.ID)
	if err != nil {
		t.Fatalf("get wallet: %v", err)
	}
	if got.BalanceKobo != 30_000 {
		t.Fatalf("balance after move = %d, want 30000", got.BalanceKobo)
	}

	// Same key: replay, and no second debit.
	if replay, err := db.MoveToSalary(ctx, user.ID, wallet.ID, "key-back", 20_000); err != nil || !replay.Replayed {
		t.Fatalf("replay = %+v, %v; want replayed result", replay, err)
	}
	got, _ = db.GetWalletForUser(ctx, user.ID, wallet.ID)
	if got.BalanceKobo != 30_000 {
		t.Fatalf("balance after replay = %d, want 30000", got.BalanceKobo)
	}

	// A different amount under the same key is a conflict.
	if _, err := db.MoveToSalary(ctx, user.ID, wallet.ID, "key-back", 10_000); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict error = %v, want ErrIdempotencyConflict", err)
	}

	// Delete fails while money is inside.
	if err := db.DeleteWallet(ctx, user.ID, wallet.ID); !errors.Is(err, ErrWalletHasBalance) {
		t.Fatalf("delete with balance error = %v, want ErrWalletHasBalance", err)
	}

	if _, err := db.MoveToSalary(ctx, user.ID, wallet.ID, "key-empty", 30_000); err != nil {
		t.Fatalf("empty wallet: %v", err)
	}
	if err := db.DeleteWallet(ctx, user.ID, wallet.ID); err != nil {
		t.Fatalf("delete empty wallet: %v", err)
	}
	wallets, err = db.ListWallets(ctx, user.ID)
	if err != nil {
		t.Fatalf("list wallets: %v", err)
	}
	if len(wallets) != 0 {
		t.Fatalf("deleted wallet still listed: %+v", wallets)
	}

	// The ledger must still balance.
	var total int64
	if err := db.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_kobo), 0) FROM ledger_entries`).Scan(&total); err != nil {
		t.Fatalf("ledger sum: %v", err)
	}
	if total != 0 {
		t.Fatalf("global ledger = %d, want 0", total)
	}
}

func TestSplitRuleLifecycle(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	first, err := db.CreateRule(ctx, user.ID, SplitRule{
		Name: "Rent", Destination: "transfer", ValueBps: 6000, Priority: 1,
		AccountNumber: "0123456789", BankCode: "058", Status: RuleStatusDraft,
	})
	if err != nil {
		t.Fatalf("create first rule: %v", err)
	}
	if first.Status != RuleStatusDraft {
		t.Fatalf("new rule status = %q, want draft", first.Status)
	}

	// The same payout account counts as the same destination.
	duplicate, err := db.RuleDestinationExists(ctx, user.ID, SplitRule{
		Destination: "transfer", AccountNumber: "0123456789", BankCode: "058",
	})
	if err != nil {
		t.Fatalf("destination check: %v", err)
	}
	if !duplicate {
		t.Fatal("same payout account must report a duplicate destination")
	}

	if _, err := db.ActivateRule(ctx, user.ID, first.ID); err != nil {
		t.Fatalf("activate first rule: %v", err)
	}

	second, err := db.CreateRule(ctx, user.ID, SplitRule{
		Name: "School", Destination: "transfer", ValueBps: 6000, Priority: 2,
		AccountNumber: "9876543210", BankCode: "058", Status: RuleStatusDraft,
	})
	if err != nil {
		t.Fatalf("create second rule: %v", err)
	}

	if _, err := db.ActivateRule(ctx, user.ID, second.ID); !errors.Is(err, ErrPercentTotalExceeded) {
		t.Fatalf("second activation error = %v, want ErrPercentTotalExceeded", err)
	}

	active, err := db.ListRulesFiltered(ctx, user.ID, RuleStatusActive)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 1 || active[0].ID != first.ID {
		t.Fatalf("active rules = %+v, want only the first rule", active)
	}
	draft, err := db.ListRulesFiltered(ctx, user.ID, RuleStatusDraft)
	if err != nil {
		t.Fatalf("list draft: %v", err)
	}
	if len(draft) != 1 || draft[0].ID != second.ID {
		t.Fatalf("draft rules = %+v, want only the second rule", draft)
	}
	all, err := db.ListRulesFiltered(ctx, user.ID, "")
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all rules = %d, want 2", len(all))
	}

	if _, err := db.PauseRule(ctx, user.ID, first.ID); err != nil {
		t.Fatalf("pause: %v", err)
	}
	paused, err := db.ListRulesFiltered(ctx, user.ID, RuleStatusPaused)
	if err != nil {
		t.Fatalf("list paused: %v", err)
	}
	if len(paused) != 1 || paused[0].ID != first.ID {
		t.Fatalf("paused rules = %+v", paused)
	}

	if _, err := db.ActivateRule(ctx, user.ID, second.ID); err != nil {
		t.Fatalf("activate second after pause: %v", err)
	}

	if err := db.SoftDeleteRule(ctx, user.ID, second.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	if _, err := db.GetRule(ctx, user.ID, second.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted rule lookup error = %v, want ErrNotFound", err)
	}
}
