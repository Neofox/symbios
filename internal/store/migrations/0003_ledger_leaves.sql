-- 0003_ledger_leaves: the creature's mind keeps the ledger of what its thoughts
-- cost, in a database of its own (ADR 0028). The runtime never paid for one, so
-- these tables are empty. Should one hold rows after all, both stay as they are.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM usage_reservations) THEN
    DROP TABLE usage_reservations;
    DROP TABLE usage_periods;
  END IF;
END $$;
