-- Explicit key routes remain the source of truth. Empty installations opt in
-- from group management, never by group name or an installation-specific ID.
CREATE TABLE IF NOT EXISTS group_linked_routes (
    group_id BIGINT PRIMARY KEY REFERENCES groups(id) ON DELETE CASCADE,
    image_group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL,
    luna_group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL,
    catalog_models TEXT[] NOT NULL DEFAULT '{}',
    CHECK (group_id <> image_group_id AND group_id <> luna_group_id AND image_group_id <> luna_group_id)
);

CREATE TABLE IF NOT EXISTS api_key_link_preferences (
    api_key_id BIGINT PRIMARY KEY REFERENCES api_keys(id) ON DELETE CASCADE,
    disable_image BOOLEAN NOT NULL DEFAULT FALSE,
    disable_luna BOOLEAN NOT NULL DEFAULT FALSE
);
