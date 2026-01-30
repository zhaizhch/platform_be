ALTER TABLE physical_machine ADD COLUMN IF NOT EXISTS arch VARCHAR(255);
UPDATE physical_machine SET arch='x86_64' WHERE arch IS NULL;
