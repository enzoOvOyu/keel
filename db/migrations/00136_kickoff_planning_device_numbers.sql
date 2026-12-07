-- +goose Up
CREATE TABLE kickoff.planning_device_number (
    project_id uuid NOT NULL REFERENCES project.project(project_id) ON DELETE CASCADE,
    device_key text NOT NULL,
    device_number bigint NOT NULL CHECK (device_number > 0),
    PRIMARY KEY (project_id, device_key),
    UNIQUE (project_id, device_number)
);

-- +goose Down
DROP TABLE kickoff.planning_device_number;
