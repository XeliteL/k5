-- +goose Up
CREATE TYPE video_status AS ENUM ('draft', 'processing', 'ready', 'failed');

CREATE TABLE videos (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id     UUID NOT NULL,
    owner_name   TEXT NOT NULL,
    title        TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    status       video_status NOT NULL DEFAULT 'draft',
    duration_sec INTEGER NOT NULL DEFAULT 0,
    views_count  BIGINT NOT NULL DEFAULT 0,
    likes_count  BIGINT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    search       TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('russian', title || ' ' || description)
    ) STORED
);
CREATE INDEX videos_owner_idx ON videos (owner_id, created_at DESC);
CREATE INDEX videos_feed_idx ON videos (published_at DESC) WHERE status = 'ready';
CREATE INDEX videos_search_idx ON videos USING GIN (search);

CREATE TABLE video_likes (
    video_id   UUID NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, user_id)
);

CREATE TABLE watch_history (
    user_id      UUID NOT NULL,
    video_id     UUID NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    position_sec INTEGER NOT NULL DEFAULT 0,
    watched_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX watch_history_user_idx ON watch_history (user_id, watched_at DESC);

-- +goose Down
DROP TABLE watch_history;
DROP TABLE video_likes;
DROP TABLE videos;
DROP TYPE video_status;
