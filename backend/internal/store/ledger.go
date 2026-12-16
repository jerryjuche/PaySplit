package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ledgerTxn is the store view of a balanced transaction.
type ledgerTxn struct {
	Ref     string
	Memo    string
	Entries []ledgerEntry
}

type ledgerEntry struct {
	AccountCode string
	// AmountKobo is signed: debit is positive, credit is negative.
	AmountKobo int64
	Memo       string
}

// applyLedgerTx does the work inside a caller transaction.
func applyLedgerTx(ctx context.Context, tx pgx.Tx, txn ledgerTxn) error {
	if len(txn.Entries) < 2 {
		return errors.New("ledger: transaction needs at least two entries")
	}

	codes := make([]string, 0, len(txn.Entries))
	seen := make(map[string]struct{}, len(txn.Entries))
	var net int64
	for _, e := range txn.Entries {
		if e.AccountCode == "" || e.AmountKobo == 0 {
			return errors.New("ledger: bad entry")
		}
		if _, ok := seen[e.AccountCode]; ok {
			return fmt.Errorf("ledger: account %s appears twice", e.AccountCode)
		}
		seen[e.AccountCode] = struct{}{}
		codes = append(codes, e.AccountCode)
		net += e.AmountKobo
	}
	if net != 0 {
		return fmt.Errorf("ledger: transaction is unbalanced by %d kobo", net)
	}

	sort.Strings(codes)

	for _, code := range codes {
		kind, userID, allowNegative := describeAccount(code)
		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger_accounts (code, kind, user_id, allow_negative)
			VALUES ($1, $2, NULLIF($3, '')::uuid, $4)
			ON CONFLICT (code) DO NOTHING`,
			code, kind, userID, allowNegative); err != nil {
			return err
		}
	}

	type accountState struct {
		balance       int64
		allowNegative bool
	}
	state := make(map[string]accountState, len(codes))

	for _, code := range codes {
		var st accountState
		err := tx.QueryRow(ctx, `
			SELECT a.allow_negative,
			       COALESCE((SELECT SUM(e.amount_kobo) FROM ledger_entries e WHERE e.account_id = a.id), 0)
			FROM ledger_accounts a
			WHERE a.code = $1
			FOR UPDATE OF a`, code).Scan(&st.allowNegative, &st.balance)
		if err != nil {
			return err
		}
		state[code] = st
	}

	for _, e := range txn.Entries {
		st := state[e.AccountCode]
		if !st.allowNegative && st.balance+e.AmountKobo < 0 {
			return fmt.Errorf("%w: account %s", ErrInsufficientFunds, e.AccountCode)
		}
	}

	var txnID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&txnID); err != nil {
		return err
	}

	for _, e := range txn.Entries {
		memo := e.Memo
		if memo == "" {
			memo = txn.Memo
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger_entries (txn_id, account_id, amount_kobo, memo)
			SELECT $1::uuid, id, $2, $3 FROM ledger_accounts WHERE code = $4`,
			txnID, e.AmountKobo, memo, e.AccountCode); err != nil {
			return err
		}
	}

	return nil
}

// describeAccount reads the account role from its code.
// USER:<uuid>:WALLET / USER:<uuid>:SAVE are user accounts and cannot go negative.
func describeAccount(code string) (kind, userID string, allowNegative bool) {
	parts := strings.Split(code, ":")
	if len(parts) == 3 && parts[0] == "USER" {
		return "user", parts[1], false
	}
	return "system", "", true
}

// Accounts used by the product. Provider clearing is shared by Paystack
// salary credits and other DVA providers so the ledger stays provider-neutral.
const (
	AccountClearing      = "SYSTEM:PROVIDER_CLEARING"
	AccountPayoutPending = "SYSTEM:PAYOUT_PENDING"
	AccountPaidOut       = "SYSTEM:PAID_OUT"
)

// WalletAccount is the account that receives salary.
func WalletAccount(userID string) string { return "USER:" + userID + ":WALLET" }

// ReturnedSalaryAccount holds wallet money moved back to salary. It is not
// counted as fresh salary, so Run Now does not spend it.
func ReturnedSalaryAccount(userID string) string { return "USER:" + userID + ":RETURNED" }

// SavingsAccount holds money the user keeps.
func SavingsAccount(userID string) string { return "USER:" + userID + ":SAVE" }
