package migrations

import "github.com/pressly/goose/v3"

const (
	// Each app of a space keeps its part of the space's share, how it weighs against the other apps, and the limits its
	// services had before joining (JSON by service name) so they come back when it leaves. Zero means no limit.
	v134Up = `
ALTER TABLE hosting_space_projects ADD COLUMN cpu_nano BIGINT NOT NULL DEFAULT 0 CHECK(cpu_nano >= 0);
ALTER TABLE hosting_space_projects ADD COLUMN memory_bytes BIGINT NOT NULL DEFAULT 0 CHECK(memory_bytes >= 0);
ALTER TABLE hosting_space_projects ADD COLUMN weight BIGINT NOT NULL DEFAULT 1000 CHECK(weight > 0);
ALTER TABLE hosting_space_projects ADD COLUMN previous_limits TEXT NOT NULL DEFAULT '{}';
`
	v134Down = `
ALTER TABLE hosting_space_projects DROP COLUMN previous_limits;
ALTER TABLE hosting_space_projects DROP COLUMN weight;
ALTER TABLE hosting_space_projects DROP COLUMN memory_bytes;
ALTER TABLE hosting_space_projects DROP COLUMN cpu_nano;
`
)

func init() {
	goose.AddMigrationContext(run(v134Up, v134Up), run(v134Down, v134Down))
}
