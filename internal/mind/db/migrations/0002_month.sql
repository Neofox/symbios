-- 0002_month: spending is reported by calendar month. The monthly limit is the
-- provider's, on the operator's key, and no longer the ledger's.
ALTER TABLE spending RENAME COLUMN period_start TO month;
ALTER INDEX spending_period RENAME TO spending_month;
