-- +goose Up
CREATE TABLE kickoff.planning_connection_cohort (
  generation_id uuid NOT NULL REFERENCES kickoff.planning_run ON DELETE CASCADE,
  solution_key text NOT NULL,
  group_key text NOT NULL,
  record_key text NOT NULL,
  PRIMARY KEY (generation_id, solution_key, group_key, record_key)
);

-- +goose Down
DROP TABLE kickoff.planning_connection_cohort;
