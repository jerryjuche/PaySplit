-- 002_ledger_guards.sql: the database refuses to break double entry.
-- 1. ledger_entries is append-only.
-- 2. Every txn_id must sum to zero at commit.
-- 3. An account that cannot go negative never goes negative.

CREATE OR REPLACE FUNCTION ledger_entries_no_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'ledger_entries is append-only (attempted %)', TG_OP;
END;
$$;

DROP TRIGGER IF EXISTS ledger_entries_no_update ON ledger_entries;
CREATE TRIGGER ledger_entries_no_update
    BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW
    EXECUTE FUNCTION ledger_entries_no_mutation();

CREATE OR REPLACE FUNCTION ledger_txn_balanced()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    total bigint;
BEGIN
    SELECT COALESCE(SUM(amount_kobo), 0) INTO total
    FROM ledger_entries
    WHERE txn_id = NEW.txn_id;

    IF total <> 0 THEN
        RAISE EXCEPTION 'ledger transaction % is unbalanced by % kobo', NEW.txn_id, total;
    END IF;

    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS ledger_entries_balanced ON ledger_entries;
CREATE CONSTRAINT TRIGGER ledger_entries_balanced
    AFTER INSERT ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW
    EXECUTE FUNCTION ledger_txn_balanced();

CREATE OR REPLACE FUNCTION ledger_account_no_overdraft()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    allowed boolean;
    total   bigint;
BEGIN
    SELECT allow_negative INTO allowed FROM ledger_accounts WHERE id = NEW.account_id;

    IF NOT COALESCE(allowed, false) THEN
        SELECT COALESCE(SUM(amount_kobo), 0) INTO total
        FROM ledger_entries
        WHERE account_id = NEW.account_id;

        IF total < 0 THEN
            RAISE EXCEPTION 'account % would be overdrawn by % kobo', NEW.account_id, -total;
        END IF;
    END IF;

    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS ledger_entries_no_overdraft ON ledger_entries;
CREATE CONSTRAINT TRIGGER ledger_entries_no_overdraft
    AFTER INSERT ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW
    EXECUTE FUNCTION ledger_account_no_overdraft();
