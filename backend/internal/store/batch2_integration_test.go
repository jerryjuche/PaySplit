package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBeneficiaryLifecycle(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	b, err := db.CreateBeneficiary(ctx, user.ID, Beneficiary{
		Name: "Landlord", BankCode: "058", BankName: "GTBank",
		AccountNumber: "0123456789", AccountName: "ADA LANDLORD", RecipientCode: "RCP_test123",
	})
	if err != nil {
		t.Fatalf("create beneficiary: %v", err)
	}
	if b.RecipientCode != "RCP_test123" {
		t.Fatalf("recipient code = %q", b.RecipientCode)
	}

	if _, err := db.CreateBeneficiary(ctx, user.ID, Beneficiary{
		Name: "Duplicate", BankCode: "058", AccountNumber: "0123456789",
	}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate error = %v, want ErrDuplicate", err)
	}

	list, err := db.ListBeneficiaries(ctx, user.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}

	found, err := db.FindBeneficiaryByAccount(ctx, user.ID, "0123456789", "058")
	if err != nil || found.ID != b.ID {
		t.Fatalf("find by account = %+v, %v", found, err)
	}

	narration := "December rent"
	updated, err := db.UpdateBeneficiary(ctx, user.ID, b.ID, "Landlord Ltd", BeneficiaryCategoryBills, "", &narration)
	if err != nil {
		t.Fatalf("update beneficiary: %v", err)
	}
	if updated.Name != "Landlord Ltd" || updated.Category != BeneficiaryCategoryBills || updated.Narration != narration {
		t.Fatalf("updated beneficiary = %+v", updated)
	}
	if updated.AccountName != "ADA LANDLORD" {
		t.Fatalf("account name changed: %q", updated.AccountName)
	}

	if err := db.DeleteBeneficiary(ctx, user.ID, b.ID); err != nil {
		t.Fatalf("delete beneficiary: %v", err)
	}
	if _, err := db.GetBeneficiary(ctx, user.ID, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted lookup = %v, want ErrNotFound", err)
	}
}

func TestRunNowPreviewExecuteAndStatement(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)
	seedSalary(t, db, ctx, user.ID, 100_000)

	wallet, err := db.CreateWallet(ctx, Wallet{UserID: user.ID, Name: "Rent pot", Category: "goal"})
	if err != nil {
		t.Fatalf("create wallet: %v", err)
	}
	if _, err := db.CreateBeneficiary(ctx, user.ID, Beneficiary{
		Name: "Landlord", BankCode: "058", AccountNumber: "0123456789",
		AccountName: "ADA LANDLORD", RecipientCode: "RCP_live1",
	}); err != nil {
		t.Fatalf("create beneficiary: %v", err)
	}

	if _, err := db.CreateRule(ctx, user.ID, SplitRule{
		Name: "Rent pot", Destination: "save", ValueBps: 4000, Priority: 1,
		WalletID: wallet.ID, Status: RuleStatusActive,
	}); err != nil {
		t.Fatalf("create save rule: %v", err)
	}
	if _, err := db.CreateRule(ctx, user.ID, SplitRule{
		Name: "Landlord", Destination: "transfer", ValueBps: 3000, Priority: 2,
		AccountNumber: "0123456789", BankCode: "058", Status: RuleStatusActive,
	}); err != nil {
		t.Fatalf("create transfer rule: %v", err)
	}

	preview, err := db.PreviewSplit(ctx, user.ID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.SalaryAvailableKobo != 100_000 || preview.AllocatedKobo != 70_000 {
		t.Fatalf("preview = %+v, want 100000 available and 70000 allocated", preview)
	}
	if preview.RemainderKobo != 30_000 || len(preview.Items) != 2 {
		t.Fatalf("preview remainder/items = %d/%d", preview.RemainderKobo, len(preview.Items))
	}

	// Preview must not move money.
	if bal, _ := db.SalaryBalance(ctx, user.ID); bal != 100_000 {
		t.Fatalf("salary after preview = %d, want 100000", bal)
	}

	run, err := db.RunNow(ctx, user.ID, "run-key-1")
	if err != nil {
		t.Fatalf("run now: %v", err)
	}
	if run.AllocatedKobo != 70_000 || len(run.Payouts) != 1 {
		t.Fatalf("run = %+v", run)
	}

	if bal, _ := db.SalaryBalance(ctx, user.ID); bal != 30_000 {
		t.Fatalf("salary after run = %d, want 30000", bal)
	}
	got, err := db.GetWalletForUser(ctx, user.ID, wallet.ID)
	if err != nil || got.BalanceKobo != 40_000 {
		t.Fatalf("wallet after run = %+v, %v", got, err)
	}
	if _, err := db.GetTransaction(ctx, user.ID, run.Payouts[0].TransactionID); err != nil {
		t.Fatalf("payout transaction: %v", err)
	}

	list, err := db.ListTransactions(ctx, user.ID, TransactionFilter{Limit: 10})
	if err != nil || len(list) != 2 {
		t.Fatalf("transactions = %+v, %v", list, err)
	}
	pending, err := db.ListTransactions(ctx, user.ID, TransactionFilter{Status: "pending", Limit: 10})
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending filter = %+v, %v", pending, err)
	}

	// Replay is idempotent.
	replay, err := db.RunNow(ctx, user.ID, "run-key-1")
	if err != nil || !replay.Replayed || replay.RunID != run.RunID {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	if bal, _ := db.SalaryBalance(ctx, user.ID); bal != 30_000 {
		t.Fatalf("salary after replay = %d, want 30000", bal)
	}

	// Statement reconciles with the derived balance.
	rows, err := db.StatementBetween(ctx, user.ID, time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1))
	if err != nil || len(rows) == 0 {
		t.Fatalf("statement rows = %d, %v", len(rows), err)
	}
	var net int64
	for _, row := range rows {
		net += row.AmountKobo
	}
	bal, err := db.Balance(ctx, user.ID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if net != bal.TotalKobo {
		t.Fatalf("statement net %d != balance %d", net, bal.TotalKobo)
	}
}

func TestDoojahVerificationNeedsBothChecks(t *testing.T) {
	db, ctx := integrationStore(t)
	user := integrationUser(t, db, ctx)

	session, err := db.CreateKYCSession(ctx, "ps_test_ref", user.ID, "bvn")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if session.Status != "pending" {
		t.Fatalf("new session status = %q", session.Status)
	}

	// ID only: not verified.
	if k, verified, err := db.RecordDojahResult(ctx, session.WidgetRef, true, false, "1234", "dojah-1"); err != nil || verified {
		t.Fatalf("id-only verified = %v, %v", verified, err)
	} else if k.IDCheckStatus != "passed" || k.LivenessStatus != "not_started" {
		t.Fatalf("id-only stages = %q/%q", k.IDCheckStatus, k.LivenessStatus)
	}
	mid, err := db.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("load mid user: %v", err)
	}
	if mid.KYCStatus != KYCStatusInProgress {
		t.Fatalf("kyc after id = %q, want in_progress", mid.KYCStatus)
	}
	// Callback-style payloads cannot pass on their own; liveness now arrives too.
	if _, verified, err := db.RecordDojahResult(ctx, session.WidgetRef, true, true, "1234", "dojah-1"); err != nil || !verified {
		t.Fatalf("both checks verified = %v, %v", verified, err)
	}

	updated, err := db.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("load user: %v", err)
	}
	if updated.KYCStatus != KYCStatusVerified {
		t.Fatalf("kyc status = %q, want verified", updated.KYCStatus)
	}
}

var _ = context.Background
