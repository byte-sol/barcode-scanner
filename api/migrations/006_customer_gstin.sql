-- 006_customer_gstin.sql
-- A customer may be a business, and the bill then wants its GST number.
--
-- The column is the customer's GSTIN: fifteen characters, and blank for a
-- customer who is not registered, which is most of them. It sits with the other
-- customer fields on the order, is optional everywhere, and the API checks its
-- shape only when something is typed into it. Fifteen is the width of a GSTIN,
-- so a value that would not fit is refused rather than quietly cut.

ALTER TABLE orders
    ADD COLUMN customer_gstin VARCHAR(15) NOT NULL DEFAULT '';
