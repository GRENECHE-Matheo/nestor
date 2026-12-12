package migrations

import "github.com/pressly/goose/v3"

const (
	v133SQLiteUp = `
CREATE TABLE hosting_applications (
    id TEXT NOT NULL PRIMARY KEY CHECK(length(id) = 36),
    space_id TEXT NOT NULL CHECK(length(space_id) > 0),
    project_id TEXT NOT NULL CHECK(length(project_id) BETWEEN 1 AND 128),
    reservation_id TEXT NOT NULL CHECK(length(reservation_id) > 0),
    project_name TEXT NOT NULL CHECK(length(project_name) > 0),
    compose_project TEXT NOT NULL CHECK(length(compose_project) > 0),
    compose_file TEXT NOT NULL CHECK(length(compose_file) > 0),
    service_name TEXT NOT NULL CHECK(length(service_name) > 0),
    container_id TEXT NOT NULL CHECK(length(container_id) = 64),
    container_fingerprint TEXT NOT NULL CHECK(length(container_fingerprint) = 64),
    engine_fingerprint TEXT NOT NULL CHECK(length(engine_fingerprint) = 64),
    source_sha256 TEXT NOT NULL CHECK(length(source_sha256) = 64),
    proposed_source_sha256 TEXT NOT NULL CHECK(length(proposed_source_sha256) = 64),
    state TEXT NOT NULL CHECK(state IN ('prepared', 'cancelled')),
    revision INTEGER NOT NULL CHECK(typeof(revision) = 'integer'),
    requested_space_revision INTEGER NOT NULL CHECK(typeof(requested_space_revision) = 'integer' AND requested_space_revision BETWEEN 1 AND 9223372036854775805),
    space_revision INTEGER NOT NULL CHECK(typeof(space_revision) = 'integer' AND space_revision > requested_space_revision),
    policy_revision INTEGER NOT NULL CHECK(typeof(policy_revision) = 'integer' AND policy_revision > 0),
    cpu_nano INTEGER NOT NULL CHECK(typeof(cpu_nano) = 'integer' AND cpu_nano > 0),
    memory_bytes INTEGER NOT NULL CHECK(typeof(memory_bytes) = 'integer' AND memory_bytes >= 6291456),
    memory_swap_bytes INTEGER NOT NULL CHECK(typeof(memory_swap_bytes) = 'integer' AND memory_swap_bytes = memory_bytes),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME,
    cancelled_at DATETIME,
    CHECK((state = 'prepared' AND revision = 1 AND cancelled_at IS NULL) OR
          (state = 'cancelled' AND revision = 2 AND cancelled_at IS NOT NULL))
);
` + v133Indexes
	v133PostgresUp = `
CREATE TABLE hosting_applications (
    id text NOT NULL PRIMARY KEY CHECK(length(id) = 36),
    space_id text NOT NULL CHECK(length(space_id) > 0),
    project_id text NOT NULL CHECK(length(project_id) BETWEEN 1 AND 128),
    reservation_id text NOT NULL CHECK(length(reservation_id) > 0),
    project_name text NOT NULL CHECK(length(project_name) > 0),
    compose_project text NOT NULL CHECK(length(compose_project) > 0),
    compose_file text NOT NULL CHECK(length(compose_file) > 0),
    service_name text NOT NULL CHECK(length(service_name) > 0),
    container_id text NOT NULL CHECK(length(container_id) = 64),
    container_fingerprint text NOT NULL CHECK(length(container_fingerprint) = 64),
    engine_fingerprint text NOT NULL CHECK(length(engine_fingerprint) = 64),
    source_sha256 text NOT NULL CHECK(length(source_sha256) = 64),
    proposed_source_sha256 text NOT NULL CHECK(length(proposed_source_sha256) = 64),
    state text NOT NULL CHECK(state IN ('prepared', 'cancelled')),
    revision bigint NOT NULL,
    requested_space_revision bigint NOT NULL CHECK(requested_space_revision BETWEEN 1 AND 9223372036854775805),
    space_revision bigint NOT NULL CHECK(space_revision > requested_space_revision),
    policy_revision bigint NOT NULL CHECK(policy_revision > 0),
    cpu_nano bigint NOT NULL CHECK(cpu_nano > 0),
    memory_bytes bigint NOT NULL CHECK(memory_bytes >= 6291456),
    memory_swap_bytes bigint NOT NULL CHECK(memory_swap_bytes = memory_bytes),
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone,
    cancelled_at timestamp with time zone,
    CHECK((state = 'prepared' AND revision = 1 AND cancelled_at IS NULL) OR
          (state = 'cancelled' AND revision = 2 AND cancelled_at IS NOT NULL))
);
` + v133Indexes
	v133Indexes = `
CREATE UNIQUE INDEX idx_hosting_applications_prepared_space ON hosting_applications(space_id) WHERE state = 'prepared';
CREATE UNIQUE INDEX idx_hosting_applications_prepared_project ON hosting_applications(project_id) WHERE state = 'prepared';
CREATE UNIQUE INDEX idx_hosting_applications_prepared_container ON hosting_applications(engine_fingerprint, container_id) WHERE state = 'prepared';
CREATE INDEX idx_hosting_applications_space_history ON hosting_applications(space_id, created_at);
`
	v133Down = `
CREATE TABLE hosting_application_rollback_guard (
    prepared_count INTEGER NOT NULL CONSTRAINT hosting_applications_must_be_cancelled CHECK(prepared_count = 0)
);
INSERT INTO hosting_application_rollback_guard SELECT COUNT(*) FROM hosting_applications WHERE state <> 'cancelled';
DROP TABLE hosting_application_rollback_guard;
DROP TABLE hosting_applications;
`
)

func init() {
	goose.AddMigrationContext(run(v133SQLiteUp, v133PostgresUp), run(v133Down, v133Down))
}
