-- +goose Up
CREATE TABLE kickoff.project_mode (
 project_id uuid PRIMARY KEY REFERENCES project.project(project_id),
 mode text NOT NULL CHECK (mode IN ('source_import','interactive_engineering')),
 selected_by uuid NOT NULL REFERENCES iam.app_user(user_id),
 selected_at timestamptz NOT NULL DEFAULT now()
);
-- 已有资料即已使用资料开局，保留最早来源，不重跑或改写历史任务。
INSERT INTO kickoff.project_mode(project_id,mode,selected_by,selected_at)
SELECT DISTINCT ON (project_id) project_id,'source_import',created_by,created_at
FROM (
 SELECT project_id,created_by,created_at FROM kickoff.source_document
 UNION ALL
 SELECT project_id,created_by,created_at FROM kickoff.import_job
) existing ORDER BY project_id,created_at,created_by;

-- +goose Down
DROP TABLE kickoff.project_mode;
