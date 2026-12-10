package migrations

import "github.com/pressly/goose/v3"

const (
	v131SQLiteUp = `
CREATE TABLE hosting_spaces (
    id TEXT NOT NULL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE CHECK(length(name) BETWEEN 1 AND 63),
    description TEXT NOT NULL DEFAULT '' CHECK(length(description) <= 2000),
    usage TEXT NOT NULL DEFAULT 'development' CHECK(usage IN ('development', 'test', 'production')),
    owner_id TEXT NOT NULL DEFAULT '',
    revision INTEGER NOT NULL DEFAULT 1 CHECK(revision >= 1),
    cpu_budget REAL NOT NULL DEFAULT 0 CHECK(cpu_budget = 0 OR cpu_budget BETWEEN 0.01 AND 9223372036),
    memory_budget_mib INTEGER NOT NULL DEFAULT 0 CHECK(memory_budget_mib = 0 OR memory_budget_mib BETWEEN 6 AND 8796093022207),
    storage_budget_mib INTEGER NOT NULL DEFAULT 0 CHECK(storage_budget_mib BETWEEN 0 AND 8796093022207),
    archived_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME
);
CREATE TABLE hosting_space_projects (
    project_id TEXT NOT NULL PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    space_id TEXT NOT NULL REFERENCES hosting_spaces(id) ON DELETE RESTRICT,
    attached_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_hosting_space_projects_space ON hosting_space_projects(space_id);
`
	v131PostgresUp = `
CREATE TABLE hosting_spaces (
    id text NOT NULL PRIMARY KEY,
    name text NOT NULL UNIQUE CHECK(length(name) BETWEEN 1 AND 63),
    description text NOT NULL DEFAULT '' CHECK(length(description) <= 2000),
    usage text NOT NULL DEFAULT 'development' CHECK(usage IN ('development', 'test', 'production')),
    owner_id text NOT NULL DEFAULT '',
    revision bigint NOT NULL DEFAULT 1 CHECK(revision >= 1),
    cpu_budget double precision NOT NULL DEFAULT 0 CHECK(cpu_budget = 0 OR cpu_budget BETWEEN 0.01 AND 9223372036),
    memory_budget_mib bigint NOT NULL DEFAULT 0 CHECK(memory_budget_mib = 0 OR memory_budget_mib BETWEEN 6 AND 8796093022207),
    storage_budget_mib bigint NOT NULL DEFAULT 0 CHECK(storage_budget_mib BETWEEN 0 AND 8796093022207),
    archived_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone
);
CREATE TABLE hosting_space_projects (
    project_id text NOT NULL PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    space_id text NOT NULL REFERENCES hosting_spaces(id) ON DELETE RESTRICT,
    attached_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_hosting_space_projects_space ON hosting_space_projects(space_id);
`
	v131Down = `
DROP TABLE hosting_space_projects;
DROP TABLE hosting_spaces;
`
)

func init() {
	goose.AddMigrationContext(run(v131SQLiteUp, v131PostgresUp), run(v131Down, v131Down))
}
