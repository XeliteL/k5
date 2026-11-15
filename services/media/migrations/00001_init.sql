-- +goose Up
CREATE TYPE job_status AS ENUM ('queued', 'running', 'done', 'failed');

CREATE TABLE media_assets (
    video_id     UUID PRIMARY KEY,
    owner_id     UUID NOT NULL,
    original_key TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    content_type TEXT NOT NULL,
    duration_sec INTEGER NOT NULL DEFAULT 0,
    renditions   TEXT[] NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE transcode_jobs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id    UUID NOT NULL REFERENCES media_assets (video_id) ON DELETE CASCADE,
    status      job_status NOT NULL DEFAULT 'queued',
    attempts    INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT NOT NULL DEFAULT '',
    run_after   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX transcode_jobs_queue_idx ON transcode_jobs (run_after)
    WHERE status IN ('queued', 'running');
CREATE INDEX transcode_jobs_video_idx ON transcode_jobs (video_id);

-- +goose Down
DROP TABLE transcode_jobs;
DROP TABLE media_assets;
DROP TYPE job_status;
