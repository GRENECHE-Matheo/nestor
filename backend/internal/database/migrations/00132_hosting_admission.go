package migrations

import "github.com/pressly/goose/v3"

const (
	v132SQLiteUp = `
CREATE TABLE hosting_capacity (
    id TEXT NOT NULL PRIMARY KEY CHECK(id = 'local'),
    configured BOOLEAN NOT NULL DEFAULT false CHECK(configured IN (false, true)),
    revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision) = 'integer' AND revision >= 1),
    engine_fingerprint TEXT NOT NULL DEFAULT '' CHECK(length(engine_fingerprint) IN (0, 64)),
    cpu_capacity_nano INTEGER NOT NULL DEFAULT 0 CHECK(typeof(cpu_capacity_nano) = 'integer' AND cpu_capacity_nano >= 0),
    memory_capacity_bytes INTEGER NOT NULL DEFAULT 0 CHECK(typeof(memory_capacity_bytes) = 'integer' AND memory_capacity_bytes >= 0),
    host_cpu_reserve_nano INTEGER NOT NULL DEFAULT 0 CHECK(typeof(host_cpu_reserve_nano) = 'integer' AND host_cpu_reserve_nano >= 0),
    host_memory_reserve_bytes INTEGER NOT NULL DEFAULT 0 CHECK(typeof(host_memory_reserve_bytes) = 'integer' AND host_memory_reserve_bytes >= 0),
    external_cpu_reserve_nano INTEGER NOT NULL DEFAULT 0 CHECK(typeof(external_cpu_reserve_nano) = 'integer' AND external_cpu_reserve_nano >= 0),
    external_memory_reserve_bytes INTEGER NOT NULL DEFAULT 0 CHECK(typeof(external_memory_reserve_bytes) = 'integer' AND external_memory_reserve_bytes >= 0),
    reserved_cpu_nano INTEGER NOT NULL DEFAULT 0 CHECK(typeof(reserved_cpu_nano) = 'integer' AND reserved_cpu_nano >= 0),
    reserved_memory_bytes INTEGER NOT NULL DEFAULT 0 CHECK(typeof(reserved_memory_bytes) = 'integer' AND reserved_memory_bytes >= 0),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME,
    CHECK(host_cpu_reserve_nano <= cpu_capacity_nano),
    CHECK(external_cpu_reserve_nano <= cpu_capacity_nano - host_cpu_reserve_nano),
    CHECK(reserved_cpu_nano <= cpu_capacity_nano - host_cpu_reserve_nano - external_cpu_reserve_nano),
    CHECK(host_memory_reserve_bytes <= memory_capacity_bytes),
    CHECK(external_memory_reserve_bytes <= memory_capacity_bytes - host_memory_reserve_bytes),
    CHECK(reserved_memory_bytes <= memory_capacity_bytes - host_memory_reserve_bytes - external_memory_reserve_bytes),
    CHECK(NOT configured OR (length(engine_fingerprint) = 64 AND host_cpu_reserve_nano > 0 AND host_memory_reserve_bytes > 0))
);
INSERT INTO hosting_capacity (id) VALUES ('local');

CREATE TABLE hosting_reservations (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL UNIQUE REFERENCES hosting_spaces(id) ON DELETE RESTRICT,
    engine_fingerprint TEXT NOT NULL CHECK(length(engine_fingerprint) = 64),
    cpu_nano INTEGER NOT NULL CHECK(typeof(cpu_nano) = 'integer' AND cpu_nano > 0),
    memory_bytes INTEGER NOT NULL CHECK(typeof(memory_bytes) = 'integer' AND memory_bytes > 0),
    policy_revision INTEGER NOT NULL CHECK(typeof(policy_revision) = 'integer' AND policy_revision >= 1),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME
);
`
	v132PostgresUp = `
CREATE TABLE hosting_capacity (
    id text NOT NULL PRIMARY KEY CHECK(id = 'local'),
    configured boolean NOT NULL DEFAULT false,
    revision bigint NOT NULL DEFAULT 1 CHECK(revision >= 1),
    engine_fingerprint text NOT NULL DEFAULT '' CHECK(length(engine_fingerprint) IN (0, 64)),
    cpu_capacity_nano bigint NOT NULL DEFAULT 0 CHECK(cpu_capacity_nano >= 0),
    memory_capacity_bytes bigint NOT NULL DEFAULT 0 CHECK(memory_capacity_bytes >= 0),
    host_cpu_reserve_nano bigint NOT NULL DEFAULT 0 CHECK(host_cpu_reserve_nano >= 0),
    host_memory_reserve_bytes bigint NOT NULL DEFAULT 0 CHECK(host_memory_reserve_bytes >= 0),
    external_cpu_reserve_nano bigint NOT NULL DEFAULT 0 CHECK(external_cpu_reserve_nano >= 0),
    external_memory_reserve_bytes bigint NOT NULL DEFAULT 0 CHECK(external_memory_reserve_bytes >= 0),
    reserved_cpu_nano bigint NOT NULL DEFAULT 0 CHECK(reserved_cpu_nano >= 0),
    reserved_memory_bytes bigint NOT NULL DEFAULT 0 CHECK(reserved_memory_bytes >= 0),
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone,
    CHECK(host_cpu_reserve_nano <= cpu_capacity_nano),
    CHECK(external_cpu_reserve_nano <= cpu_capacity_nano - host_cpu_reserve_nano),
    CHECK(reserved_cpu_nano <= cpu_capacity_nano - host_cpu_reserve_nano - external_cpu_reserve_nano),
    CHECK(host_memory_reserve_bytes <= memory_capacity_bytes),
    CHECK(external_memory_reserve_bytes <= memory_capacity_bytes - host_memory_reserve_bytes),
    CHECK(reserved_memory_bytes <= memory_capacity_bytes - host_memory_reserve_bytes - external_memory_reserve_bytes),
    CHECK(NOT configured OR (length(engine_fingerprint) = 64 AND host_cpu_reserve_nano > 0 AND host_memory_reserve_bytes > 0))
);
INSERT INTO hosting_capacity (id) VALUES ('local');

CREATE TABLE hosting_reservations (
    id text NOT NULL PRIMARY KEY,
    space_id text NOT NULL UNIQUE REFERENCES hosting_spaces(id) ON DELETE RESTRICT,
    engine_fingerprint text NOT NULL CHECK(length(engine_fingerprint) = 64),
    cpu_nano bigint NOT NULL CHECK(cpu_nano > 0),
    memory_bytes bigint NOT NULL CHECK(memory_bytes > 0),
    policy_revision bigint NOT NULL CHECK(policy_revision >= 1),
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone
);
`
	v132Down = `
DROP TABLE hosting_reservations;
DROP TABLE hosting_capacity;
`
)

func init() {
	goose.AddMigrationContext(run(v132SQLiteUp, v132PostgresUp), run(v132Down, v132Down))
}
