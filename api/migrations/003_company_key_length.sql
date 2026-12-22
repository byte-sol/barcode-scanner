ALTER TABLE companies
    DROP CONSTRAINT IF EXISTS companies_key_format,
    ADD CONSTRAINT companies_key_format
        CHECK (btrim(company_key) <> '' AND company_key ~ '^[A-Z0-9]+$');
