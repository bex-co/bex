-- Why a one-off job failed (w6/265): the operator's sentence for the Error
-- notice Render's One-Off Jobs page draws, empty when the job did not fail.
ALTER TABLE jobs ADD COLUMN reason text NOT NULL DEFAULT '';
