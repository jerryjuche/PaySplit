-- 013_provider_clearing_account.sql: the clearing account now serves any DVA
-- provider (Paystack and Monnify). Rename the existing row in place so old
-- ledger entries stay attached to the same account_id.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM ledger_accounts WHERE code = 'SYSTEM:PAYSTACK_CLEARING')
       AND NOT EXISTS (SELECT 1 FROM ledger_accounts WHERE code = 'SYSTEM:PROVIDER_CLEARING') THEN
        UPDATE ledger_accounts
        SET code = 'SYSTEM:PROVIDER_CLEARING'
        WHERE code = 'SYSTEM:PAYSTACK_CLEARING';
    END IF;
END
$$;
