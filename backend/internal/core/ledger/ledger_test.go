package ledger

import (
	"errors"
	"testing"
)

func entry(account string, dir Direction, amount int64) Entry {
	return Entry{AccountCode: account, Direction: dir, AmountKobo: amount}
}

func TestValidateBalanced(t *testing.T) {
	txn := Txn{
		Ref:     "salary",
		Entries: []Entry{entry("SYSTEM:PAYSTACK_CLEARING", Debit, 250_000), entry("USER:x:WALLET", Credit, 250_000)},
	}

	if err := txn.Validate(); err != nil {
		t.Fatalf("expected valid transaction, got %v", err)
	}
	if net := txn.NetKobo(); net != 0 {
		t.Fatalf("expected net zero, got %d", net)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name string
		txn  Txn
		want error
	}{
		{name: "empty", txn: Txn{}, want: ErrNoEntries},
		{name: "one leg", txn: Txn{Entries: []Entry{entry("a", Debit, 10)}}, want: ErrSingleLeg},
		{
			name: "zero amount",
			txn:  Txn{Entries: []Entry{entry("a", Debit, 0), entry("b", Credit, 0)}},
			want: ErrAmount,
		},
		{
			name: "bad direction",
			txn:  Txn{Entries: []Entry{entry("a", "SIDEWAYS", 10), entry("b", Credit, 10)}},
			want: ErrDirection,
		},
		{
			name: "missing account",
			txn:  Txn{Entries: []Entry{entry("", Debit, 10), entry("b", Credit, 10)}},
			want: ErrAccount,
		},
		{
			name: "unbalanced",
			txn:  Txn{Entries: []Entry{entry("a", Debit, 10), entry("b", Credit, 9)}},
			want: ErrUnbalanced,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.txn.Validate()
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestDuplicateAccountRejected(t *testing.T) {
	txn := Txn{Entries: []Entry{entry("a", Debit, 10), entry("a", Credit, 10)}}

	if err := txn.Validate(); err == nil {
		t.Fatal("expected an error for a duplicated account")
	}
}

func TestTwoSided(t *testing.T) {
	txn := TwoSided("ref", "memo", "SYSTEM:PAYSTACK_CLEARING", "USER:x:WALLET", 500)

	if err := txn.Validate(); err != nil {
		t.Fatalf("TwoSided must be valid: %v", err)
	}
	if got := txn.Entries[0].SignedAmountKobo(); got != 500 {
		t.Fatalf("debit sign: got %d", got)
	}
	if got := txn.Entries[1].SignedAmountKobo(); got != -500 {
		t.Fatalf("credit sign: got %d", got)
	}
}
