// Package ledger holds the double-entry rules. It has no database or HTTP code.
package ledger

import (
	"errors"
	"fmt"
)

// Direction is the side of a ledger entry.
type Direction string

const (
	Debit  Direction = "DEBIT"
	Credit Direction = "CREDIT"
)

var (
	ErrNoEntries  = errors.New("ledger: transaction has no entries")
	ErrSingleLeg  = errors.New("ledger: transaction needs at least two entries")
	ErrAmount     = errors.New("ledger: entry amount must be positive")
	ErrDirection  = errors.New("ledger: entry direction must be DEBIT or CREDIT")
	ErrAccount    = errors.New("ledger: entry has no account code")
	ErrUnbalanced = errors.New("ledger: transaction is not balanced")
)

// Entry is one leg of a transaction.
type Entry struct {
	AccountCode string
	Direction   Direction
	AmountKobo  int64
	Memo        string
}

// SignedAmountKobo is the stored form: debit is positive, credit is negative.
func (e Entry) SignedAmountKobo() int64 {
	if e.Direction == Credit {
		return -e.AmountKobo
	}
	return e.AmountKobo
}

// Txn is a set of entries that must net to zero.
type Txn struct {
	Ref     string
	Memo    string
	Entries []Entry
}

// NetKobo is the signed sum. A valid transaction returns 0.
func (t Txn) NetKobo() int64 {
	var net int64
	for _, e := range t.Entries {
		net += e.SignedAmountKobo()
	}
	return net
}

// Validate checks the invariant before any database work.
func (t Txn) Validate() error {
	if len(t.Entries) == 0 {
		return ErrNoEntries
	}
	if len(t.Entries) < 2 {
		return ErrSingleLeg
	}

	for i, e := range t.Entries {
		if e.AccountCode == "" {
			return fmt.Errorf("%w at position %d", ErrAccount, i)
		}
		if e.Direction != Debit && e.Direction != Credit {
			return fmt.Errorf("%w at position %d", ErrDirection, i)
		}
		if e.AmountKobo <= 0 {
			return fmt.Errorf("%w at position %d", ErrAmount, i)
		}
	}

	if err := t.checkDuplicateAccount(); err != nil {
		return err
	}

	if net := t.NetKobo(); net != 0 {
		return fmt.Errorf("%w by %d kobo", ErrUnbalanced, net)
	}

	return nil
}

// TwoSided builds a balanced transaction between two accounts.
func TwoSided(ref, memo, debitAccount, creditAccount string, amountKobo int64) Txn {
	return Txn{
		Ref:  ref,
		Memo: memo,
		Entries: []Entry{
			{AccountCode: debitAccount, Direction: Debit, AmountKobo: amountKobo, Memo: memo},
			{AccountCode: creditAccount, Direction: Credit, AmountKobo: amountKobo, Memo: memo},
		},
	}
}

func (t Txn) checkDuplicateAccount() error {
	if len(t.Entries) < 2 {
		return nil
	}

	seen := make(map[string]struct{}, len(t.Entries))
	for _, e := range t.Entries {
		if _, ok := seen[e.AccountCode]; ok {
			return fmt.Errorf("ledger: account %s appears twice in one transaction", e.AccountCode)
		}
		seen[e.AccountCode] = struct{}{}
	}

	return nil
}
