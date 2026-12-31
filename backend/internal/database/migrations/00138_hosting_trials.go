package migrations

import "github.com/pressly/goose/v3"

const (
	// A space may be temporary: when its apps stop, when to say so beforehand, and when they were stopped. An app in it may
	// be a copy of another one, made to try something.
	v138UpSQLite = `
ALTER TABLE hosting_spaces ADD COLUMN trial_ends_at DATETIME;
ALTER TABLE hosting_spaces ADD COLUMN trial_warn_at DATETIME;
ALTER TABLE hosting_spaces ADD COLUMN trial_ended_at DATETIME;
ALTER TABLE hosting_space_projects ADD COLUMN copy_of TEXT NOT NULL DEFAULT '';
`
	v138UpPostgres = `
ALTER TABLE hosting_spaces ADD COLUMN trial_ends_at TIMESTAMPTZ;
ALTER TABLE hosting_spaces ADD COLUMN trial_warn_at TIMESTAMPTZ;
ALTER TABLE hosting_spaces ADD COLUMN trial_ended_at TIMESTAMPTZ;
ALTER TABLE hosting_space_projects ADD COLUMN copy_of TEXT NOT NULL DEFAULT '';
`
	v138Down = `
ALTER TABLE hosting_space_projects DROP COLUMN copy_of;
ALTER TABLE hosting_spaces DROP COLUMN trial_ended_at;
ALTER TABLE hosting_spaces DROP COLUMN trial_warn_at;
ALTER TABLE hosting_spaces DROP COLUMN trial_ends_at;
`
)

func init() {
	goose.AddMigrationContext(run(v138UpSQLite, v138UpPostgres), run(v138Down, v138Down))
}
