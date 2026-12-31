package migrations

import "github.com/pressly/goose/v3"

const (
	// A backup records the images its project ran (JSON; none at all for one made before that), so that going back to it
	// brings their version back too.
	v137Up = `
ALTER TABLE project_backups ADD COLUMN images TEXT;
`
	v137Down = `
ALTER TABLE project_backups DROP COLUMN images;
`
)

func init() {
	goose.AddMigrationContext(run(v137Up, v137Up), run(v137Down, v137Down))
}
