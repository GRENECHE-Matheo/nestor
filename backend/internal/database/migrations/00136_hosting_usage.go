package migrations

import "github.com/pressly/goose/v3"

const (
	// What each app used on average during each quarter of an hour (at: its start, in Unix seconds). An empty project ID
	// stands for the whole server.
	v136Up = `
CREATE TABLE hosting_usage (
    project_id TEXT NOT NULL,
    at BIGINT NOT NULL,
    samples BIGINT NOT NULL CHECK(samples > 0),
    cpu_nano BIGINT NOT NULL CHECK(cpu_nano >= 0),
    memory_bytes BIGINT NOT NULL CHECK(memory_bytes >= 0),
    PRIMARY KEY (project_id, at)
);
CREATE INDEX idx_hosting_usage_at ON hosting_usage(at);
`
	v136Down = `
DROP TABLE hosting_usage;
`
)

func init() {
	goose.AddMigrationContext(run(v136Up, v136Up), run(v136Down, v136Down))
}
