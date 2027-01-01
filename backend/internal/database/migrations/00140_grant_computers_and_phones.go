package migrations

import "github.com/pressly/goose/v3"

const (
	// « Mes PC » used to take the rights to read and change every setting. It now has its own, given to whoever had those.
	v140SQLiteUp = `
UPDATE roles
SET permissions = json_insert(roles.permissions, '$[#]', 'computers:read')
WHERE EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'settings:read')
    AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'computers:read');
UPDATE roles
SET permissions = json_insert(roles.permissions, '$[#]', 'computers:control')
WHERE EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'settings:update')
    AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'computers:control');
INSERT INTO api_key_permissions (id, api_key_id, permission, environment_id, created_at)
SELECT
    lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' || substr(hex(randomblob(2)), 2) || '-' ||
        substr('89ab', 1 + (abs(random()) % 4), 1) || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
    source.api_key_id,
    CASE source.permission WHEN 'settings:read' THEN 'computers:read' ELSE 'computers:control' END,
    NULL,
    CURRENT_TIMESTAMP
FROM api_key_permissions AS source
WHERE source.permission IN ('settings:read', 'settings:update')
    AND source.environment_id IS NULL
    AND NOT EXISTS (
        SELECT 1 FROM api_key_permissions AS existing
        WHERE existing.api_key_id = source.api_key_id
            AND existing.permission = CASE source.permission WHEN 'settings:read' THEN 'computers:read' ELSE 'computers:control' END
            AND existing.environment_id IS NULL
    );
`
	v140PostgresUp = `
UPDATE roles SET permissions = permissions || '["computers:read"]'::jsonb
WHERE permissions @> '["settings:read"]'::jsonb AND NOT permissions @> '["computers:read"]'::jsonb;
UPDATE roles SET permissions = permissions || '["computers:control"]'::jsonb
WHERE permissions @> '["settings:update"]'::jsonb AND NOT permissions @> '["computers:control"]'::jsonb;
INSERT INTO api_key_permissions (id, api_key_id, permission, environment_id, created_at)
SELECT
    gen_random_uuid()::text,
    source.api_key_id,
    CASE source.permission WHEN 'settings:read' THEN 'computers:read' ELSE 'computers:control' END,
    NULL,
    CURRENT_TIMESTAMP
FROM api_key_permissions AS source
WHERE source.permission IN ('settings:read', 'settings:update')
    AND source.environment_id IS NULL
    AND NOT EXISTS (
        SELECT 1 FROM api_key_permissions AS existing
        WHERE existing.api_key_id = source.api_key_id
            AND existing.permission = CASE source.permission WHEN 'settings:read' THEN 'computers:read' ELSE 'computers:control' END
            AND existing.environment_id IS NULL
    );
`
	// An older Nestor does not know the limits of a linked phone, so its key goes too.
	v140SQLiteDown = `
DELETE FROM api_key_permissions WHERE api_key_id IN (SELECT id FROM api_keys WHERE kind = 'phone');
DELETE FROM api_keys WHERE kind = 'phone';
DELETE FROM api_key_permissions WHERE permission IN ('computers:read', 'computers:control');
UPDATE roles
SET permissions = (
    SELECT json_group_array(value) FROM json_each(roles.permissions) WHERE value NOT IN ('computers:read', 'computers:control')
)
WHERE EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value IN ('computers:read', 'computers:control'));
`
	v140PostgresDown = `
DELETE FROM api_key_permissions WHERE api_key_id IN (SELECT id FROM api_keys WHERE kind = 'phone');
DELETE FROM api_keys WHERE kind = 'phone';
DELETE FROM api_key_permissions WHERE permission IN ('computers:read', 'computers:control');
UPDATE roles SET permissions = permissions - 'computers:read' - 'computers:control'
WHERE permissions @> '["computers:read"]'::jsonb OR permissions @> '["computers:control"]'::jsonb;
`
)

func init() {
	goose.AddMigrationContext(run(v140SQLiteUp, v140PostgresUp), run(v140SQLiteDown, v140PostgresDown))
}
