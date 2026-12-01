-- +migrate Up

-- A user's own display name, shown in the header instead of their username. NULL means unset.
ALTER TABLE user_accounts ADD COLUMN display_name TEXT;

-- +migrate Down

ALTER TABLE user_accounts DROP COLUMN display_name;
