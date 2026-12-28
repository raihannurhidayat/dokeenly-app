CREATE UNIQUE INDEX IF NOT EXISTS idx_lists_one_inbox_per_ws
    ON lists (workspace_id) WHERE is_inbox = 1;

CREATE INDEX IF NOT EXISTS idx_tasks_active_due_ws
    ON tasks (workspace_id, due_date) WHERE deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_tasks_active_list
    ON tasks (workspace_id, list_id) WHERE deleted_at IS NULL AND is_completed = 0;

CREATE INDEX IF NOT EXISTS idx_workspaces_active_rank
    ON workspaces (rank, created_at) WHERE archived_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_lists_ws_active_rank
    ON lists (workspace_id, rank, created_at) WHERE archived_at IS NULL;
