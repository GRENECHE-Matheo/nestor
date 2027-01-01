package migrations

import "github.com/pressly/goose/v3"

const (
	// A place for backups may be a shared folder of the home network: its kind says so, and is empty for an S3 storage.
	v139Up   = `ALTER TABLE s3_destinations ADD COLUMN kind TEXT NOT NULL DEFAULT '';`
	v139Down = `ALTER TABLE s3_destinations DROP COLUMN kind;`
)

func init() {
	goose.AddMigrationContext(run(v139Up, v139Up), run(v139Down, v139Down))
}
