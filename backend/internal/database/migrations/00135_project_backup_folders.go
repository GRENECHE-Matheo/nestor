package migrations

import "github.com/pressly/goose/v3"

const (
	// A backup records the folders of the server it holds or left out (JSON), and a known reason when it failed.
	v135Up = `
ALTER TABLE project_backups ADD COLUMN folders TEXT DEFAULT '[]';
ALTER TABLE project_backups ADD COLUMN error_code TEXT NOT NULL DEFAULT '';
`
	v135Down = `
ALTER TABLE project_backups DROP COLUMN error_code;
ALTER TABLE project_backups DROP COLUMN folders;
`
)

func init() {
	goose.AddMigrationContext(run(v135Up, v135Up), run(v135Down, v135Down))
}
