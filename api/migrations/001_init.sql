-- 001_init.sql
-- Tenants, users, orders. Applied in order by cmd/server on startup and by the tests.
-- The company key is the tenancy root: it is the primary key of companies and it is
-- carried on every tenant table, so a child row can only belong to its own company.

CREATE TABLE companies (
    company_key VARCHAR(10) PRIMARY KEY,
    name        TEXT        NOT NULL,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT companies_name_check CHECK (btrim(name) <> ''),
    CONSTRAINT companies_key_format CHECK (company_key ~ '^[A-Z0-9]{10}$')
);

CREATE TABLE users (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_key   VARCHAR(10) NOT NULL REFERENCES companies (company_key) ON DELETE RESTRICT,
    username      TEXT        NOT NULL,
    full_name     TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL,
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    token_version INTEGER     NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ,
    CONSTRAINT users_role_check CHECK (role IN ('admin', 'user')),
    CONSTRAINT users_username_check CHECK (username = lower(username) AND username ~ '^[a-z0-9._-]{3,32}$'),
    CONSTRAINT users_name_check CHECK (btrim(full_name) <> '')
);

-- Usernames are unique across the whole application, not per company: the login
-- form has two fields and the username alone decides the tenant.
CREATE UNIQUE INDEX users_username_unique ON users (username);
CREATE INDEX users_company_idx ON users (company_key);

CREATE TABLE superadmins (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    token_version INTEGER     NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ,
    CONSTRAINT superadmins_username_check CHECK (username = lower(username) AND username ~ '^[a-z0-9._-]{3,32}$')
);

CREATE UNIQUE INDEX superadmins_username_unique ON superadmins (username);

-- A username is one login across the whole application, so it may not exist in
-- both tables at once. The two unique indexes cover each table; this trigger
-- covers the pair.
CREATE FUNCTION username_unique_across_accounts() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'users' THEN
        IF EXISTS (SELECT 1 FROM superadmins WHERE username = NEW.username) THEN
            RAISE EXCEPTION 'username % is already taken', NEW.username
                USING ERRCODE = 'unique_violation';
        END IF;
    ELSE
        IF EXISTS (SELECT 1 FROM users WHERE username = NEW.username) THEN
            RAISE EXCEPTION 'username % is already taken', NEW.username
                USING ERRCODE = 'unique_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER users_username_global
    BEFORE INSERT OR UPDATE OF username ON users
    FOR EACH ROW EXECUTE FUNCTION username_unique_across_accounts();

CREATE TRIGGER superadmins_username_global
    BEFORE INSERT OR UPDATE OF username ON superadmins
    FOR EACH ROW EXECUTE FUNCTION username_unique_across_accounts();

-- The company key never changes. There is no endpoint that accepts a new key, and
-- this trigger means a hand-written UPDATE in psql fails too.
CREATE FUNCTION companies_key_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.company_key <> OLD.company_key THEN
        RAISE EXCEPTION 'companies.company_key is immutable (was %, tried %)',
            OLD.company_key, NEW.company_key;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER companies_key_immutable
    BEFORE UPDATE ON companies
    FOR EACH ROW EXECUTE FUNCTION companies_key_immutable();

-- One row per company that hands out serial order numbers. The row is locked
-- inside the transaction that takes the next number, so two cashiers submitting
-- at the same instant get consecutive numbers.
CREATE TABLE counters (
    company_key VARCHAR(10) NOT NULL REFERENCES companies (company_key) ON DELETE RESTRICT,
    kind        TEXT        NOT NULL,
    last_value  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (company_key, kind),
    CONSTRAINT counters_kind_check CHECK (kind IN ('order')),
    CONSTRAINT counters_value_check CHECK (last_value >= 0)
);

CREATE TABLE orders (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_key      VARCHAR(10) NOT NULL REFERENCES companies (company_key) ON DELETE RESTRICT,
    order_number     BIGINT      NOT NULL,
    client_ref       UUID        NOT NULL,
    customer_name    TEXT        NOT NULL,
    customer_phone   TEXT        NOT NULL,
    customer_address TEXT        NOT NULL,
    bill_status      TEXT        NOT NULL DEFAULT 'pending',
    bill_number      TEXT,
    bill_amount      NUMERIC(12, 2),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT orders_number_check CHECK (order_number > 0),
    CONSTRAINT orders_name_check CHECK (btrim(customer_name) <> ''),
    CONSTRAINT orders_phone_check CHECK (btrim(customer_phone) <> ''),
    CONSTRAINT orders_address_check CHECK (btrim(customer_address) <> ''),
    CONSTRAINT orders_bill_status_check CHECK (bill_status IN ('pending', 'generated')),
    CONSTRAINT orders_bill_fields_check CHECK (
        (bill_status = 'pending'   AND bill_number IS NULL     AND bill_amount IS NULL) OR
        (bill_status = 'generated' AND bill_number IS NOT NULL AND bill_amount IS NOT NULL)
    ),
    CONSTRAINT orders_bill_number_check CHECK (bill_number IS NULL OR btrim(bill_number) <> ''),
    CONSTRAINT orders_bill_amount_check CHECK (bill_amount IS NULL OR bill_amount >= 0),
    CONSTRAINT orders_company_number_unique UNIQUE (company_key, order_number),
    CONSTRAINT orders_company_client_ref_unique UNIQUE (company_key, client_ref),
    CONSTRAINT orders_id_company_unique UNIQUE (id, company_key)
);

CREATE INDEX orders_company_created_idx ON orders (company_key, created_at DESC);

CREATE TABLE order_items (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    UUID        NOT NULL,
    company_key VARCHAR(10) NOT NULL REFERENCES companies (company_key) ON DELETE RESTRICT,
    barcode     TEXT        NOT NULL,
    quantity    INTEGER     NOT NULL,
    rate        NUMERIC(12, 2) NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT order_items_quantity_check CHECK (quantity > 0),
    CONSTRAINT order_items_rate_check CHECK (rate >= 0),
    CONSTRAINT order_items_barcode_check CHECK (btrim(barcode) <> '' AND length(barcode) <= 64),
    CONSTRAINT order_items_order_fk FOREIGN KEY (order_id, company_key)
        REFERENCES orders (id, company_key) ON DELETE CASCADE,
    CONSTRAINT order_items_order_barcode_unique UNIQUE (order_id, barcode)
);

CREATE INDEX order_items_order_idx ON order_items (order_id);

-- Who created an order, with its own log fields. Kept as its own table so the
-- creator link carries its own date and time, and so an order can later have
-- more than one linked user without a schema change.
CREATE TABLE order_users (
    order_id     UUID        NOT NULL,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    company_key  VARCHAR(10) NOT NULL REFERENCES companies (company_key) ON DELETE RESTRICT,
    created_date DATE        NOT NULL,
    created_time TIME        NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (order_id, user_id),
    CONSTRAINT order_users_order_fk FOREIGN KEY (order_id, company_key)
        REFERENCES orders (id, company_key) ON DELETE CASCADE,
    CONSTRAINT order_users_one_creator UNIQUE (order_id)
);

CREATE INDEX order_users_user_idx ON order_users (user_id);
CREATE INDEX order_users_company_date_idx ON order_users (company_key, created_date);
