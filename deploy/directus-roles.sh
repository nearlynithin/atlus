#!/bin/sh
# Creates the Content Manager and User Remover Directus roles.
#
# Directus creates its own tables on first boot, so run this after the stack is
# up at least once. It is idempotent and can be re-run after every deploy.
set -eu
cd "$(dirname "$0")/.."
set -a
. deploy/stack.env
set +a

echo "waiting for Directus tables..."
i=0
until podman exec deploy_postgres_1 psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc \
    "SELECT to_regclass('public.directus_roles') IS NOT NULL" | grep -q t; do
  i=$((i + 1))
  if [ "$i" -gt 60 ]; then
    echo "timed out waiting for Directus tables" >&2
    exit 1
  fi
  sleep 2
done

podman exec -i deploy_postgres_1 psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 <<'SQL'
INSERT INTO directus_roles (id, name, icon, description)
SELECT gen_random_uuid(), 'Content Manager', 'supervised_user_circle', 'Content Manager can CRUD levels'
WHERE NOT EXISTS (SELECT 1 FROM directus_roles WHERE name = 'Content Manager');

INSERT INTO directus_roles (id, name, icon, description)
SELECT gen_random_uuid(), 'User Remover', 'person_remove', 'Permanently delete players and their related rows'
WHERE NOT EXISTS (SELECT 1 FROM directus_roles WHERE name = 'User Remover');

INSERT INTO directus_policies (id, name, icon, description, admin_access, app_access)
SELECT gen_random_uuid(), 'Content Manager', 'badge', 'Can create and edit puzzle content', false, true
WHERE NOT EXISTS (SELECT 1 FROM directus_policies WHERE name = 'Content Manager');

INSERT INTO directus_policies (id, name, icon, description, admin_access, app_access)
SELECT gen_random_uuid(), 'User Remover', 'person_remove', 'Can permanently delete players and their related rows', false, true
WHERE NOT EXISTS (SELECT 1 FROM directus_policies WHERE name = 'User Remover');

INSERT INTO directus_access (id, role, policy, sort)
SELECT gen_random_uuid(), r.id, p.id, 1
FROM directus_roles r, directus_policies p
WHERE r.name = 'Content Manager' AND p.name = 'Content Manager'
  AND NOT EXISTS (SELECT 1 FROM directus_access a WHERE a.role = r.id AND a.policy = p.id);

INSERT INTO directus_access (id, role, policy, sort)
SELECT gen_random_uuid(), r.id, p.id, NULL::int
FROM directus_roles r, directus_policies p
WHERE r.name = 'User Remover' AND p.name = 'User Remover'
  AND NOT EXISTS (SELECT 1 FROM directus_access a WHERE a.role = r.id AND a.policy = p.id);

INSERT INTO directus_permissions (collection, action, fields, policy)
SELECT c.collection, c.action, '*', p.id
FROM directus_policies p
CROSS JOIN (VALUES
  ('levels', 'read'),
  ('levels', 'create'),
  ('levels', 'update'),
  ('puzzle_versions', 'read'),
  ('puzzle_versions', 'create'),
  ('puzzle_versions', 'update'),
  ('puzzle_versions', 'delete')
) AS c(collection, action)
WHERE p.name = 'Content Manager'
  AND NOT EXISTS (
    SELECT 1 FROM directus_permissions x
    WHERE x.policy = p.id AND x.collection = c.collection AND x.action = c.action
  );

INSERT INTO directus_permissions (collection, action, fields, policy)
SELECT c.collection, c.action, '*', p.id
FROM directus_policies p
CROSS JOIN (VALUES
  ('users', 'read'),
  ('users', 'delete')
) AS c(collection, action)
WHERE p.name = 'User Remover'
  AND NOT EXISTS (
    SELECT 1 FROM directus_permissions x
    WHERE x.policy = p.id AND x.collection = c.collection AND x.action = c.action
  );
SQL

podman restart deploy_directus_1 >/dev/null 2>&1 || true
echo "directus roles ready"
