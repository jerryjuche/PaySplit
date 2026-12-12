// Package store is the PostgreSQL layer. Money moves only through ApplyLedger.
package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jerryjuche/paysplit/backend/migrations"
)

var (
	ErrNotFound          = errors.New("store: not found")
	ErrDuplicate         = errors.New("store: duplicate")
	ErrInsufficientFunds = errors.New("store: insufficient funds")
	ErrWalletNotFound    = errors.New("store: wallet not found")
	ErrWalletHasBalance  = errors.New("store: wallet has pending balance")
)

// migrationLockID is a fixed key so two instances never migrate at once.
const migrationLockID int64 = 0x70617973 // "pays"

// Store owns the database pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects. It does not migrate.
func Open(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("store: parse database url: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("store: connect: %w", err)
	}

	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Migrate applies the embedded SQL files once, in name order, under a lock.
func (s *Store) Migrate(ctx context.Context) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return err
	}

	names, err := migrationNames()
	if err != nil {
		return err
	}

	for _, name := range names {
		var done bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}

		body, err := migrations.FS.ReadFile(name)
		if err != nil {
			return err
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("store: migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}

	return nil
}

func migrationNames() ([]string, error) {
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func isNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// ApplyLedger writes a balanced transaction. It creates missing accounts,
// locks them in code order, checks no account goes negative, then inserts.
func (s *Store) ApplyLedger(ctx context.Context, txn ledgerTxn) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := applyLedgerTx(ctx, tx, txn); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// Wallet represents a user's money storage.
type Wallet struct {
	ID        string
	UserID    string
	Name      string
	Category  string
	TargetAmountKobo int64
	Description string
	CreatedAt time.Time
}

// GetWallet returns a wallet by ID.
func (s *Store) GetWallet(ctx context.Context, id string) (Wallet, error) {
	var w Wallet
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, name, category, target_amount_kobo, description, created_at
		FROM wallets WHERE id = $1::uuid`, id).
		Scan(&w.ID, &w.UserID, &w.Name, &w.Category, &w.TargetAmountKobo, &w.Description, &w.CreatedAt)
	if isNotFound(err) {
		return Wallet{}, ErrWalletNotFound
	}
	if err != nil {
		return Wallet{}, err
	}
	return w, nil
}

// CreateWallet creates a new wallet.
func (s *Store) CreateWallet(ctx context.Context, w Wallet) (Wallet, error) {
	var out Wallet
	err := s.pool.QueryRow(ctx, `
		INSERT INTO wallets (user_id, name, category, target_amount_kobo, description, created_at)
		VALUES ($1::uuid, $2, $3, $4, $5, now())
		RETURNING id::text, user_id::text, name, category, target_amount_kobo, description, created_at`,
		w.UserID, w.Name, w.Category, w.TargetAmountKobo, w.Description).
		Scan(&out.ID, &out.UserID, &out.Name, &out.Category, &out.TargetAmountKobo, &out.Description, &out.CreatedAt)
	if isUnique(err) {
		return Wallet{}, ErrDuplicate
	}
	return out, err
}

// UpdateWallet updates a wallet by ID.
func (s *Store) UpdateWallet(ctx context.Context, id string, updates map[string]interface{}) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE wallets
		SET name = COALESCE($1, name),
			category = COALESCE($2, category),
			target_amount_kobo = COALESCE($3, target_amount_kobo),
			description = COALESCE($4, description),
			updated_at = now()
		WHERE id = $5::uuid`,
		updates["name"], updates["category"], updates["target_amount_kobo"], updates["description"], id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrWalletNotFound
	}
	return nil
}

// DeleteWallet soft-deletes a wallet if balance is zero.
func (s *Store) DeleteWallet(ctx context.Context, id string) error {
	var wallet Wallet
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text FROM wallets WHERE id = $1::uuid`, id).
		Scan(&wallet.ID, &wallet.UserID)
	if isNotFound(err) {
		return ErrWalletNotFound
	}
	// Check balance - reject if not zero
	var balance int64
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_kobo), 0) FROM ledger_entries
		WHERE account_id IN (
			SELECT id FROM ledger_accounts WHERE code = $1::user_id AND kind = 'user',
			WalletAccount($1::uuid)
		)`, id).Scan(&balance)
	if balance != 0 {
		return ErrWalletHasBalance
	}
	// Soft delete
	tag, err := s.pool.Exec(ctx, `
		UPDATE wallets SET deleted_at = now() WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrWalletNotFound
	}
	return nil
}

// GetWalletAvailableBalance gets wallet available balance.
func (s *Store) GetWalletAvailableBalance(ctx context.Context, id string) (int64, error) {
	var balance int64
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_kobo), 0) FROM ledger_entries
		WHERE account_id = WalletAccount($1::uuid)`, id).Scan(&balance)
	return balance, err
}
