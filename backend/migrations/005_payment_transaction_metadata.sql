ALTER TABLE payments ADD COLUMN provider_account_id TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN method TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN external_transaction_id TEXT NOT NULL DEFAULT '';
