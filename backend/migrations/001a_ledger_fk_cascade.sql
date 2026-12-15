-- Fix ledger_accounts foreign key to cascade on user deletion.
-- This allows DELETE FROM users to automatically remove the user's ledger accounts.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.table_constraints WHERE table_name = 'ledger_accounts' AND constraint_name = 'ledger_accounts_user_id_fkey') THEN
        ALTER TABLE ledger_accounts DROP CONSTRAINT ledger_accounts_user_id_fkey;
    END IF;
    ALTER TABLE ledger_accounts ADD CONSTRAINT ledger_accounts_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
END
$$;
