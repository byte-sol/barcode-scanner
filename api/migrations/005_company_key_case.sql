-- The company key is stored exactly as it is typed. It used to be upper-cased on
-- the way in, which made "sharma" and "SHARMA" the same shop and threw away what
-- the operator typed. The key is still one to ten characters, but now of A-Z, a-z
-- and 0-9, and it is compared case-sensitively everywhere, so those two are two
-- different companies.
--
-- Every key already in the table is upper case, so this changes the rule and
-- rewrites no row.
ALTER TABLE companies DROP CONSTRAINT companies_key_format;
ALTER TABLE companies
    ADD CONSTRAINT companies_key_format
    CHECK (btrim(company_key) <> '' AND company_key ~ '^[A-Za-z0-9]+$');
