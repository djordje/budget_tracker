INSERT INTO spending_categories (code) VALUES ('taxes_contributions')
ON CONFLICT (code) DO NOTHING;
