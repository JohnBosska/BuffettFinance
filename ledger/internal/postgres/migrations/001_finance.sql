-- +goose Up
CREATE TABLE users(id bigserial PRIMARY KEY, login text UNIQUE NOT NULL, hash text NOT NULL);
CREATE TABLE IF NOT EXISTS budgets(category text PRIMARY KEY, amount bigint NOT NULL CHECK(amount>0));
CREATE TABLE IF NOT EXISTS expenses(id bigserial PRIMARY KEY, category text NOT NULL, amount bigint NOT NULL CHECK(amount>0), spent_on date NOT NULL);
-- Legacy anonymous rows remain isolated from registered accounts.
ALTER TABLE budgets ADD COLUMN owner bigint REFERENCES users(id);
ALTER TABLE budgets DROP CONSTRAINT budgets_pkey, ADD UNIQUE(owner,category);
ALTER TABLE expenses ADD COLUMN owner bigint REFERENCES users(id), ADD COLUMN description text NOT NULL DEFAULT '';
CREATE INDEX expenses_by_user ON expenses(owner,spent_on,category);
-- +goose Down
DROP TABLE expenses, budgets, users;
