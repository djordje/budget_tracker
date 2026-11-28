CREATE TABLE spending_categories (
    code text PRIMARY KEY CHECK (code ~ '^[a-z]+(_[a-z]+)*$' AND code <> 'uncategorized')
);

INSERT INTO spending_categories (code) VALUES
    ('groceries'),
    ('coffee_shops'),
    ('restaurants'),
    ('takeaway_delivery'),
    ('home_supplies'),
    ('electronics_appliances'),
    ('housing'),
    ('utilities_communications'),
    ('pharmacy'),
    ('medical_care'),
    ('personal_care'),
    ('clothing_footwear'),
    ('travel'),
    ('transportation'),
    ('leisure_entertainment'),
    ('gifts_donations'),
    ('pets'),
    ('childcare_education'),
    ('other')
ON CONFLICT (code) DO NOTHING;

ALTER TABLE spendings
    ADD COLUMN category_code text,
    ADD CONSTRAINT spendings_category_fk FOREIGN KEY (category_code)
        REFERENCES spending_categories (code) ON UPDATE CASCADE ON DELETE RESTRICT;
