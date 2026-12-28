CREATE INDEX IF NOT EXISTS idx_task_tags_tag_task
    ON task_tags (tag_id, task_id);

CREATE INDEX IF NOT EXISTS idx_tasks_ws_trash
    ON tasks (workspace_id, deleted_at DESC) WHERE deleted_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_tasks_ws_completed
    ON tasks (workspace_id, completed_at DESC) WHERE deleted_at IS NULL AND is_completed = 1;

-- Invarian #2: task.workspace_id wajib sama dengan list.workspace_id.
CREATE TRIGGER IF NOT EXISTS trg_tasks_check_list_ws_insert
BEFORE INSERT ON tasks
BEGIN
    SELECT RAISE(ABORT, 'task dan list harus berada di workspace yang sama')
    WHERE (SELECT workspace_id FROM lists WHERE id = NEW.list_id) != NEW.workspace_id;
END;

CREATE TRIGGER IF NOT EXISTS trg_tasks_check_list_ws_update
BEFORE UPDATE OF workspace_id, list_id ON tasks
BEGIN
    SELECT RAISE(ABORT, 'task dan list harus berada di workspace yang sama')
    WHERE (SELECT workspace_id FROM lists WHERE id = NEW.list_id) != NEW.workspace_id;
END;

-- Invarian #2: bila section_id terisi, sections.list_id wajib sama dengan tasks.list_id.
CREATE TRIGGER IF NOT EXISTS trg_tasks_check_section_list_insert
BEFORE INSERT ON tasks
WHEN NEW.section_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'section harus berada di dalam list yang sama dengan task')
    WHERE (SELECT list_id FROM sections WHERE id = NEW.section_id) != NEW.list_id;
END;

CREATE TRIGGER IF NOT EXISTS trg_tasks_check_section_list_update
BEFORE UPDATE OF list_id, section_id ON tasks
WHEN NEW.section_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'section harus berada di dalam list yang sama dengan task')
    WHERE (SELECT list_id FROM sections WHERE id = NEW.section_id) != NEW.list_id;
END;

-- Invarian #2: pada task_tags, task.workspace_id wajib sama dengan tag.workspace_id.
CREATE TRIGGER IF NOT EXISTS trg_task_tags_check_ws_insert
BEFORE INSERT ON task_tags
BEGIN
    SELECT RAISE(ABORT, 'task dan tag harus berada di workspace yang sama')
    WHERE (SELECT workspace_id FROM tasks WHERE id = NEW.task_id)
       != (SELECT workspace_id FROM tags WHERE id = NEW.tag_id);
END;

CREATE TRIGGER IF NOT EXISTS trg_task_tags_check_ws_update
BEFORE UPDATE OF task_id, tag_id ON task_tags
BEGIN
    SELECT RAISE(ABORT, 'task dan tag harus berada di workspace yang sama')
    WHERE (SELECT workspace_id FROM tasks WHERE id = NEW.task_id)
       != (SELECT workspace_id FROM tags WHERE id = NEW.tag_id);
END;
