package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/skill"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
)

type recognitionGolden struct {
	Regions [][2]int `json:"regions"`
	Records []struct {
		Row    int               `json:"row"`
		Kind   string            `json:"kind"`
		Fields map[string]string `json:"fields"`
	} `json:"records"`
}

// Explicitly opt-in. Uses the selected import's existing authorized provider and
// pinned pack for one small labelled QA document, never adopts/writes CMDB facts.
func TestEngineeringRecognitionEvaluation(t *testing.T) {
	if os.Getenv("KICKOFF_SKILL_EVAL") != "1" {
		t.Skip("opt-in live model evaluation requires KICKOFF_EVAL_IMPORT_ID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	imp, err := uuid.Parse(os.Getenv("KICKOFF_EVAL_IMPORT_ID"))
	if err != nil {
		t.Fatal(err)
	}
	in := skill.Input{ImportID: imp, SourceID: uuid.New(), Authorized: true, AIAllowed: true, Context: map[string]any{"qa_fixture": "mixed.csv; labelled test document, not project facts", "column_index_base": 1}}
	if err = pool.QueryRow(ctx, `SELECT tenant_id,project_id,created_by,(versions->>'knowledge_pack_revision')::uuid FROM kickoff.import_job WHERE import_id=$1 AND origin_mode='source_import'`, imp).Scan(&in.TenantID, &in.ProjectID, &in.ActorID, &in.PackRevision); err != nil {
		t.Fatal(err)
	}
	version := os.Getenv("KEEL_SECRET_KEY_VERSION")
	if version == "" {
		version = "v1"
	}
	keys := map[string]string{}
	if raw := os.Getenv("KEEL_SECRET_PREVIOUS_KEYS"); raw != "" {
		if err = json.Unmarshal([]byte(raw), &keys); err != nil {
			t.Fatal(err)
		}
	}
	keys[version] = os.Getenv("KEEL_SECRET_MASTER_KEY")
	secrets, err := secretstore.New(database.New(pool), version, keys)
	if err != nil {
		t.Fatal(err)
	}
	identity := &iam.Service{Pool: pool}
	policy := egress.Policy{TrustedHosts: map[string]bool{}}
	for _, host := range strings.Split(os.Getenv("KEEL_TRUSTED_EGRESS_HOSTS"), ",") {
		if host != "" {
			policy.TrustedHosts[host] = true
		}
	}
	runner := skill.Runner{Gateway: &aigateway.Service{IAM: identity, Secrets: secrets, Policy: policy, Enabled: os.Getenv("KEEL_AI_ENABLED") == "true"}, Knowledge: &knowledge.Service{IAM: identity}, Timeout: 110 * time.Second}
	sourceRows := []ingestion.Row{}
	if err = ingestion.Parse(ctx, "testdata/skill-recognition/mixed.csv", "mixed.csv", func(row ingestion.Row) error { sourceRows = append(sourceRows, row); return nil }); err != nil {
		t.Fatal(err)
	}
	index := indexEngineeringRows(sourceRows)
	in.SourceBounds = &index.Bounds
	in.Context["source_bounds"] = map[string]any{"start_row": index.Bounds.Start, "end_row": index.Bounds.End, "columns": index.Bounds.Columns}
	in.Context["headers"] = sourceRows[0].Headers
	for _, row := range sourceRows {
		cells := map[string]string{}
		for i, cell := range row.Cells {
			cells[fmt.Sprint(i+1)] = cell.Raw
		}
		in.Evidence = append(in.Evidence, skill.Evidence{ID: uuid.New(), ImportID: in.ImportID, ProjectID: in.ProjectID, SourceID: in.SourceID, Kind: "project_file", Text: string(marsh(map[string]any{"row": row.Number, "cells": cells})), Raw: cells, Locator: map[string]any{"kind": "csv", "row": row.Number}})
	}
	started := time.Now()
	result, plan, err := runner.Understand(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/skill-recognition/mixed.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden recognitionGolden
	if err = json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	predicted := map[int]map[string]map[string]any{}
	entityCount, relationCount, manual := 0, 0, 0
	for _, row := range sourceRows {
		for _, n := range extractEngineering(row, uuid.New(), *plan, map[string]string{}) {
			kind, _ := n.Content["entity_type"].(string)
			if kind == "engineering_evidence" {
				continue
			}
			if predicted[row.Number] == nil {
				predicted[row.Number] = map[string]map[string]any{}
			}
			attrs := n.Content["attributes"].(map[string]any)
			predicted[row.Number][kind] = attrs["engineering"].(map[string]any)
			if kind == "physical_connection" {
				relationCount++
			} else if kind == "device" {
				entityCount++
			}
			if n.State == "needs_input" {
				manual++
			}
		}
	}
	expected, correct, entities, relations, regions := 0, 0, 0, 0, 0
	for _, record := range golden.Records {
		fields := predicted[record.Row][record.Kind]
		exact := true
		for name, value := range record.Fields {
			expected++
			if fmt.Sprint(fields[name]) == value {
				correct++
			} else {
				exact = false
				t.Logf("row %d %s want %q got %v", record.Row, name, value, fields[name])
			}
		}
		if exact && record.Kind == "device" {
			entities++
		}
		if exact && record.Kind == "physical_connection" {
			relations++
		}
	}
	for _, span := range golden.Regions {
		complete := true
		for row := span[0]; row <= span[1]; row++ {
			if len(predicted[row]) == 0 {
				complete = false
			}
		}
		if complete {
			regions++
		}
	}
	report := map[string]any{"fixture": "mixed.csv (synthetic labelled QA, not production)", "attempts": result.Attempts, "elapsed_ms": time.Since(started).Milliseconds(), "fields_correct": correct, "fields_expected": expected, "field_accuracy": float64(correct) / float64(expected), "device_precision": float64(entities) / float64(max(1, entityCount)), "device_recall": float64(entities) / 4, "connection_precision": float64(relations) / float64(max(1, relationCount)), "connection_recall": float64(relations) / 2, "regions_covered": regions, "regions_expected": len(golden.Regions), "needs_input_records": manual, "plan_warnings": plan.Warnings, "plan": plan, "automatic_fact_acceptance": "not performed; candidate-only evaluation"}
	t.Log(string(marsh(report)))
	if path := os.Getenv("KICKOFF_EVAL_REPORT"); path != "" {
		if err = os.WriteFile(path, append(marsh(report), '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if correct != expected || entities != 4 || relations != 2 || entityCount != 4 || relationCount != 2 || regions != len(golden.Regions) {
		t.Fatal("recognition deviates from labelled expected engineering data")
	}
}
