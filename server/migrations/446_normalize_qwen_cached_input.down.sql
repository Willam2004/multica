-- Irreversible data correction: the original input bucket did not record
-- whether cache tokens had already been separated, so a safe down migration
-- cannot reconstruct it.
SELECT 1;
