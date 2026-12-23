-- 004_customer_state_and_pin.sql
-- Two things about a customer's address change here.
--
-- The address is now optional: only the name and the phone are required to save
-- an order, so line 1 may be blank and the check that refused an empty first
-- line is dropped. Lines 1 to 3 are still VARCHAR(125) and still default to the
-- empty string, so an order with no address stores three empty lines rather than
-- NULLs.
--
-- The state and the PIN code get their own columns instead of living inside the
-- city line: the app shows the state as a dropdown (Delhi unless another state
-- is picked) and the PIN as its own field, and the billing system reads them
-- separately.

ALTER TABLE orders
    DROP CONSTRAINT orders_address1_check;

ALTER TABLE orders
    ADD COLUMN customer_state   VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN customer_pincode VARCHAR(10) NOT NULL DEFAULT '';
