-- Add virtual account columns to the users table (nullable, default NULL).
ALTER TABLE IF NOT EXISTS users ADD COLUMN IF NOT EXISTS virtual_account_number TEXT;
ALTER TABLE IF NOT EXISTS users ADD COLUMN IF NOT EXISTS virtual_bank_name TEXT;
ALTER TABLE IF NOT EXISTS users ADD COLUMN IF NOT EXISTS virtual_currency TEXT;
