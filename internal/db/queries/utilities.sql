-- name: ListUtilityRules :many
SELECT u.*, COALESCE(s.name, '')::text AS site_name, COALESCE(s.name_en, '')::text AS site_name_en
FROM utility_availability u
LEFT JOIN sites s ON s.id = u.site_id
ORDER BY u.utility DESC, u.site_id NULLS FIRST, u.water_point;

-- name: CreateUtilityRule :one
INSERT INTO utility_availability (utility, site_id, water_point, provider, available_from, note)
VALUES (sqlc.arg(utility), sqlc.narg(site_id), sqlc.arg(water_point), sqlc.arg(provider), sqlc.narg(available_from), sqlc.arg(note))
RETURNING id;

-- name: UpdateUtilityRule :exec
UPDATE utility_availability SET provider = sqlc.arg(provider), available_from = sqlc.narg(available_from),
    note = sqlc.arg(note), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: DeleteUtilityRule :exec
DELETE FROM utility_availability WHERE id = $1;

-- name: SetScenarioNeeds :exec
UPDATE drill_scenarios SET needs_power = sqlc.arg(needs_power), needs_water = sqlc.arg(needs_water),
    water_point = sqlc.arg(water_point)
WHERE id = sqlc.arg(id);
