-- 002_customer_address_lines.sql
-- The address on an order is three lines of VARCHAR(125) instead of one
-- free-text column: house and street, then two optional lines for the area and
-- the city. Line 1 is required, lines 2 and 3 are optional, so an empty line is
-- stored as an empty string rather than NULL.
--
-- An existing address is moved, not dropped. The old value goes to line 1
-- exactly as it was. A value too long for one line is carried on into lines 2
-- and 3 instead of being cut off at 125 characters; only text past the third
-- line (375 characters) cannot be kept.

ALTER TABLE orders
    ADD COLUMN customer_address1 VARCHAR(125),
    ADD COLUMN customer_address2 VARCHAR(125),
    ADD COLUMN customer_address3 VARCHAR(125);

-- substring() past the end of the value is the empty string, so a short address
-- leaves lines 2 and 3 empty.
UPDATE orders
   SET customer_address1 = substring(customer_address from 1 for 125),
       customer_address2 = substring(customer_address from 126 for 125),
       customer_address3 = substring(customer_address from 251 for 125);

ALTER TABLE orders
    ALTER COLUMN customer_address1 SET DEFAULT '',
    ALTER COLUMN customer_address1 SET NOT NULL,
    ALTER COLUMN customer_address2 SET DEFAULT '',
    ALTER COLUMN customer_address2 SET NOT NULL,
    ALTER COLUMN customer_address3 SET DEFAULT '',
    ALTER COLUMN customer_address3 SET NOT NULL,
    ADD CONSTRAINT orders_address1_check CHECK (btrim(customer_address1) <> ''),
    DROP COLUMN customer_address;
