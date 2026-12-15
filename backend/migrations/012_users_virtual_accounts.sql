DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'virtual_account_number') THEN
        ALTER TABLE users ADD COLUMN virtual_account_number TEXT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'virtual_bank_name') THEN
        ALTER TABLE users ADD COLUMN virtual_bank_name TEXT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'virtual_currency') THEN
        ALTER TABLE users ADD COLUMN virtual_currency TEXT;
    END IF;
END
$$;
