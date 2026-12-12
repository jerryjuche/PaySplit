-- RLS deny-all: backend uses a privileged connection; anon/authenticated roles get nothing.

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'users') THEN
    ALTER TABLE users ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON users;
    CREATE POLICY deny_all ON users FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'refresh_tokens') THEN
    ALTER TABLE refresh_tokens ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON refresh_tokens;
    CREATE POLICY deny_all ON refresh_tokens FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'kyc_records') THEN
    ALTER TABLE kyc_records ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON kyc_records;
    CREATE POLICY deny_all ON kyc_records FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'virtual_accounts') THEN
    ALTER TABLE virtual_accounts ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON virtual_accounts;
    CREATE POLICY deny_all ON virtual_accounts FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'split_rules') THEN
    ALTER TABLE split_rules ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON split_rules;
    CREATE POLICY deny_all ON split_rules FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'salary_payments') THEN
    ALTER TABLE salary_payments ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON salary_payments;
    CREATE POLICY deny_all ON salary_payments FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'split_runs') THEN
    ALTER TABLE split_runs ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON split_runs;
    CREATE POLICY deny_all ON split_runs FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'split_allocations') THEN
    ALTER TABLE split_allocations ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON split_allocations;
    CREATE POLICY deny_all ON split_allocations FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'transfers') THEN
    ALTER TABLE transfers ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON transfers;
    CREATE POLICY deny_all ON transfers FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'ledger_accounts') THEN
    ALTER TABLE ledger_accounts ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON ledger_accounts;
    CREATE POLICY deny_all ON ledger_accounts FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'ledger_entries') THEN
    ALTER TABLE ledger_entries ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON ledger_entries;
    CREATE POLICY deny_all ON ledger_entries FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'webhook_events') THEN
    ALTER TABLE webhook_events ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON webhook_events;
    CREATE POLICY deny_all ON webhook_events FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'wallets') THEN
    ALTER TABLE wallets ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON wallets;
    CREATE POLICY deny_all ON wallets FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'idempotency_keys') THEN
    ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON idempotency_keys;
    CREATE POLICY deny_all ON idempotency_keys FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'audit_logs') THEN
    ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON audit_logs;
    CREATE POLICY deny_all ON audit_logs FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'beneficiaries') THEN
    ALTER TABLE beneficiaries ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON beneficiaries;
    CREATE POLICY deny_all ON beneficiaries FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'transactions') THEN
    ALTER TABLE transactions ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON transactions;
    CREATE POLICY deny_all ON transactions FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'kyc_sessions') THEN
    ALTER TABLE kyc_sessions ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON kyc_sessions;
    CREATE POLICY deny_all ON kyc_sessions FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'password_reset_tokens') THEN
    ALTER TABLE password_reset_tokens ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON password_reset_tokens;
    CREATE POLICY deny_all ON password_reset_tokens FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;

DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'payin_intents') THEN
    ALTER TABLE payin_intents ENABLE ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS deny_all ON payin_intents;
    CREATE POLICY deny_all ON payin_intents FOR ALL USING (false) WITH CHECK (false);
  END IF;
END $$;
