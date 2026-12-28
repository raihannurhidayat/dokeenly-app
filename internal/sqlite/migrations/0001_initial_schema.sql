CREATE TABLE IF NOT EXISTS workspaces (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    icon        TEXT NOT NULL DEFAULT '',
    color       TEXT NOT NULL DEFAULT '',
    is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    rank        TEXT NOT NULL,
    archived_at TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS lists (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    icon         TEXT NOT NULL DEFAULT '',
    color        TEXT NOT NULL DEFAULT '',
    is_inbox     INTEGER NOT NULL DEFAULT 0 CHECK (is_inbox IN (0, 1)),
    default_view TEXT NOT NULL DEFAULT 'list' CHECK (default_view IN ('list', 'kanban')),
    rank         TEXT NOT NULL,
    archived_at  TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sections (
    id         TEXT PRIMARY KEY,
    list_id    TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL DEFAULT '',
    rank       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    list_id        TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    section_id     TEXT REFERENCES sections(id) ON DELETE SET NULL,
    title          TEXT NOT NULL,
    description_md TEXT NOT NULL DEFAULT '',
    priority       TEXT NOT NULL DEFAULT 'none' CHECK (priority IN ('none', 'low', 'medium', 'high')),
    due_date       TEXT,
    due_time       TEXT,
    is_completed   INTEGER NOT NULL DEFAULT 0 CHECK (is_completed IN (0, 1)),
    completed_at   TEXT,
    rank           TEXT NOT NULL,
    deleted_at     TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS subtasks (
    id           TEXT PRIMARY KEY,
    task_id      TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    title        TEXT NOT NULL,
    is_completed INTEGER NOT NULL DEFAULT 0 CHECK (is_completed IN (0, 1)),
    rank         TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tags (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    color           TEXT NOT NULL DEFAULT '',
    rank            TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    UNIQUE (workspace_id, normalized_name)
);

CREATE TABLE IF NOT EXISTS task_tags (
    task_id    TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    tag_id     TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (task_id, tag_id)
);

CREATE TABLE IF NOT EXISTS focus_sessions (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    task_id             TEXT REFERENCES tasks(id) ON DELETE SET NULL,
    mode                TEXT NOT NULL CHECK (mode IN ('pomodoro', 'stopwatch')),
    target_duration_sec INTEGER,
    actual_duration_sec INTEGER NOT NULL DEFAULT 0,
    started_at          TEXT NOT NULL,
    ended_at            TEXT,
    status              TEXT NOT NULL CHECK (status IN ('running', 'paused', 'completed', 'cancelled')),
    note                TEXT,
    created_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_ws_due ON tasks (workspace_id, deleted_at, is_completed, due_date);
CREATE INDEX IF NOT EXISTS idx_tasks_list_section_rank ON tasks (list_id, section_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_subtasks_task_rank ON subtasks (task_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_sections_list_rank ON sections (list_id, rank, created_at);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_ws_started ON focus_sessions (workspace_id, started_at DESC);
