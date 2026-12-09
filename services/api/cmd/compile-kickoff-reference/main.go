// Compile a published reference into a page-addressable knowledge source using Keel's
// configured AI Gateway. The original may also be pinned by the signed-off engineering index.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	cmclient "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
)

func main() {
	pdf := flag.String("pdf", "", "original published PDF")
	project := flag.String("project", "", "project UUID for the configured AI provider")
	actor := flag.String("actor", "", "authorized user UUID")
	out := flag.String("out", "", "output knowledge index (.md)")
	index := flag.String("index-revision", "", "exact approved page synopsis in the active knowledge pack")
	model := flag.String("model-revision", "", "published BOM model revision to bind this document to")
	table := flag.String("switch-table", "", "optional reviewed switch schedule tied to the original checksum")
	flag.Parse()
	if err := compile(*pdf, *project, *actor, *out, *model, *index, *table); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func compile(pdf, project, actor, out, model, index, table string) error {
	if pdf == "" || out == "" {
		return errors.New("supply -pdf and -out")
	}
	pid, err := uuid.Parse(project)
	if err != nil {
		return err
	}
	aid, err := uuid.Parse(actor)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	f, err := os.Open(pdf)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	var tenant, pack uuid.UUID
	var title, url, rev string
	err = pool.QueryRow(ctx, `SELECT p.tenant_id,k.revision_id,s.title,s.canonical_url,s.document_version FROM project.project p
 CROSS JOIN platform.knowledge_active a JOIN platform.knowledge_pack k USING(revision_id)
 JOIN platform.knowledge_source s ON s.checksum=$2 AND s.mime_type='application/pdf' AND s.state IN ('approved','superseded')
 WHERE p.project_id=$1 AND k.state='passed' AND (s.source_revision_id=ANY(k.source_revision_ids) OR EXISTS (
 SELECT 1 FROM platform.knowledge_source idx JOIN platform.knowledge_chunk c ON c.source_revision_id=idx.source_revision_id AND c.ordinal=1
 WHERE idx.source_revision_id=ANY(k.source_revision_ids) AND idx.publisher='Keel engineering' AND idx.canonical_url=s.canonical_url
 AND idx.state IN ('approved','superseded') AND strpos(c.text,s.checksum)>0))`, pid, sum).Scan(&tenant, &pack, &title, &url, &rev)
	if err != nil {
		return fmt.Errorf("resolve exact approved original in active pack: %w", err)
	}
	version := os.Getenv("KEEL_SECRET_KEY_VERSION")
	if version == "" {
		version = "v1"
	}
	keys := map[string]string{}
	if prev := os.Getenv("KEEL_SECRET_PREVIOUS_KEYS"); prev != "" {
		if err := json.Unmarshal([]byte(prev), &keys); err != nil {
			return err
		}
	}
	keys[version] = os.Getenv("KEEL_SECRET_MASTER_KEY")
	secrets, err := secretstore.New(database.New(pool), version, keys)
	if err != nil {
		return err
	}
	policy := egress.Policy{TrustedHosts: map[string]bool{}}
	for _, host := range strings.Split(os.Getenv("KEEL_TRUSTED_EGRESS_HOSTS"), ",") {
		if host != "" {
			policy.TrustedHosts[host] = true
		}
	}
	runner := skill.EngineeringSkillRunner{Gateway: &aigateway.Service{IAM: &iam.Service{Pool: pool}, Secrets: secrets, Policy: policy, Enabled: os.Getenv("KEEL_AI_ENABLED") == "true"}}
	req := aigateway.Request{TenantID: tenant, ActorID: aid, ProjectID: pid, PackRevision: &pack}
	indexID, err := uuid.Parse(index)
	if err != nil {
		return fmt.Errorf("supply the approved index-revision: %w", err)
	}
	// The PDF is only hashed locally. Only the approved, pack-scoped engineering
	// synopsis is eligible for the model, including summaries of the drawings.
	rows, err := pool.Query(ctx, `SELECT c.section,c.text FROM platform.knowledge_chunk c JOIN platform.knowledge_source s USING(source_revision_id)
	JOIN platform.knowledge_pack k ON k.revision_id=$1 AND s.source_revision_id=ANY(k.source_revision_ids)
	WHERE s.source_revision_id=$2 AND s.canonical_url=$3 AND s.publisher='Keel engineering' AND s.mime_type='text/markdown'
	AND s.state IN ('approved','superseded') AND k.state='passed' AND EXISTS (SELECT 1 FROM platform.knowledge_chunk intro
	WHERE intro.source_revision_id=s.source_revision_id AND intro.ordinal=1 AND strpos(intro.text,$4)>0) ORDER BY c.ordinal`, pack, indexID, url, sum)
	if err != nil {
		return err
	}
	defer rows.Close()
	var result []skill.CompiledPage
	sections := map[int]*skill.ArchitecturePage{}
	sourceTables := map[int]string{}
	collectTables := func(page int, body string) {
		for line := range strings.SplitSeq(body, "\n") {
			if strings.Count(line, "|") >= 6 || strings.Count(line, "\t") >= 6 || strings.Count(line, ",") >= 6 {
				sourceTables[page] += line + "\n"
			} else if len(sourceTables[page]) > 0 && !strings.HasSuffix(sourceTables[page], "\n\n") {
				sourceTables[page] += "\n"
			}
		}
	}
	var overview []string
	var introSection string
	pageRef := regexp.MustCompile(`(?i)(?:pages? |PDF p\. |第 )([0-9]{1,3})`)
	marker := regexp.MustCompile(`^Page ([0-9]+) · (.+)$`)
	for rows.Next() {
		var heading, body string
		if err := rows.Scan(&heading, &body); err != nil {
			return err
		}
		if introSection == "" {
			introSection = heading
		}
		if heading == introSection {
			overview = append(overview, body)
			continue
		}
		match := marker.FindStringSubmatch(heading)
		if match == nil {
			ref := pageRef.FindStringSubmatch(heading)
			if ref == nil {
				ref = pageRef.FindStringSubmatch(body)
			}
			if ref == nil || strings.HasPrefix(body, "# ") {
				overview = append(overview, body)
				continue
			}
			n, _ := strconv.Atoi(ref[1])
			collectTables(n, body)
			if sections[n] == nil {
				sections[n] = &skill.ArchitecturePage{Page: n}
			}
			sections[n].Text += "\n" + body
			continue
		}
		number, _ := strconv.Atoi(match[1])
		collectTables(number, body)
		_, text, _ := strings.Cut(body, "\n")
		var rules []skill.DocumentRule
		for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
			fields := strings.SplitN(strings.TrimSpace(line), " | ", 4)
			if len(fields) != 4 {
				continue
			}
			rules = append(rules, skill.DocumentRule{Domain: fields[0], Strength: fields[1], Scope: fields[2], Statement: fields[3], Anchor: heading})
		}
		if len(rules) > 0 {
			result = append(result, skill.CompiledPage{Page: number, Heading: match[2], Rules: rules})
		} else {
			if sections[number] == nil {
				sections[number] = &skill.ArchitecturePage{Page: number}
			}
			sections[number].Text += "\n" + body
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(sections) > 0 {
		var pages []skill.ArchitecturePage
		for _, n := range slices.Sorted(maps.Keys(sections)) {
			pages = append(pages, *sections[n])
		}
		for start := 0; start < len(pages); start += 3 {
			part, e := runner.CompileArchitecturePages(ctx, req, title, pages[start:min(start+3, len(pages))])
			if e != nil {
				return e
			}
			result = append(result, part...)
		}
	}
	if len(result) == 0 {
		return fmt.Errorf("no approved page rules for the exact original in index %s", indexID)
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n%s · %s\nOriginal SHA-256: %s\n", title, url, rev, sum)
	for _, p := range result {
		fmt.Fprintf(&md, "\n## Architecture page %d · %s\n", p.Page, strings.Join(strings.Fields(p.Heading), " "))
		for _, r := range p.Rules {
			fmt.Fprintf(&md, "- [%s / %s] %s — %s (p. %d; %s)\n", r.Domain, r.Strength, r.Scope, r.Statement, p.Page, r.Anchor)
		}
		if p.UnreadableFigure != "" {
			fmt.Fprintf(&md, "Unresolved figure: %s\n", p.UnreadableFigure)
		}
	}
	if model != "" {
		modelID, err := uuid.Parse(model)
		if err != nil {
			return err
		}
		principal := iam.Principal{UserID: aid, TenantID: &tenant, ProjectID: &pid}
		catalog := cmdb.Service{IAM: &iam.Service{Pool: pool}}
		models, err := catalog.ImportModelTemplates(ctx, principal, []uuid.UUID{modelID})
		if err != nil {
			return err
		}
		root, ok := models[modelID]
		if !ok {
			return fmt.Errorf("published model revision %s unavailable", modelID)
		}
		if !slices.ContainsFunc(root.SourceEvidence, func(e cmclient.CmdbModelSourceEvidence) bool {
			original, _, _ := strings.Cut(e.SourceUrl, "#")
			return e.ReviewState == "approved" && e.ApplicableVariantId == root.VariantId && (original == url || e.SourceUrl == url)
		}) {
			return fmt.Errorf("model revision %s has no approved evidence from %s", modelID, url)
		}
		var children []uuid.UUID
		if root.AssemblyTemplates != nil {
			for _, member := range *root.AssemblyTemplates {
				if member.ModelRevisionId != nil {
					children = append(children, *member.ModelRevisionId)
				}
			}
		}
		parts, err := catalog.ImportModelTemplates(ctx, principal, children)
		if err != nil {
			return err
		}
		paths := planning.AssemblyDocumentTemplates(root, parts)
		writeClause := func(c skill.DocumentClause) error {
			data, e := json.Marshal(c)
			if e != nil {
				return e
			}
			fmt.Fprintf(&md, "\n## Keel architecture program %s\n%s\n", modelID, data)
			return nil
		}
		if program := skill.ReviewedNodeProgram(root, sum); program != nil {
			if err = writeClause(skill.DocumentClause{NodeFabric: program}); err != nil {
				return err
			}
		}
		for _, page := range result {
			for _, r := range page.Rules {
				fact := skill.PageFact{Page: page.Page, DocumentRule: r}
				if err = writeClause(skill.DocumentClause{Fact: &fact}); err != nil {
					return err
				}
			}
		}
		fabric, err := runner.CompileConvergedProgram(ctx, req, result, sum)
		if err != nil {
			return err
		}
		if fabric != nil {
			if err = writeClause(skill.DocumentClause{Page: fabric.Page, Fabric: fabric}); err != nil {
				return err
			}
		}
		var switches []skill.DocumentSwitch
		if table != "" {
			switches, err = readSwitchTable(table, sum)
		} else {
			switches, err = runner.CompileSwitchImplementations(ctx, req, result, sourceTables, overview...)
		}
		if err != nil {
			return err
		}
		for _, sw := range switches {
			for _, l := range sw.TrayLanes {
				if err := writeClause(skill.DocumentClause{Implementation: sw.Name, Lane: &l}); err != nil {
					return err
				}
			}
			sw.TrayLanes = nil
			// Bind the exact manufacturer model/variant spelling to its catalog part number.
			var revision uuid.UUID
			err = pool.QueryRow(ctx, `SELECT m.model_revision_id FROM cmdb.model_revision m JOIN cmdb.model_variant v USING(variant_id) JOIN cmdb.product_model pm ON pm.model_id=v.model_id
              WHERE m.state='published' AND (m.tenant_id IS NULL OR m.tenant_id=$2) AND (lower(v.configuration_key)=lower($1) OR lower(pm.model_name)=lower($1))
              AND ($3='' OR m.extensions->>'manufacturer_part_number'=$3)
              ORDER BY m.published_at DESC, m.model_revision_id DESC LIMIT 1`, sw.Name, tenant, sw.PartNumber).Scan(&revision)
			if err != nil {
				return fmt.Errorf("resolve published switch %s: %w", sw.Name, err)
			}
			capabilities, err := catalog.ImportModelTemplates(ctx, principal, []uuid.UUID{revision})
			if err != nil {
				return err
			}
			if err := bindSwitchCapacity(&sw, capabilities[revision]); err != nil {
				return err
			}
			if err = writeClause(skill.DocumentClause{Switch: &sw}); err != nil {
				return err
			}
		}
		var management []skill.CompiledPage
		for _, p := range result {
			for _, r := range p.Rules {
				if r.Domain == "oob" {
					management = append(management, p)
					break
				}
			}
		}
		published := skill.CatalogAssemblyWiring(root)
		if published != nil || len(management) > 0 && len(children) > 0 {
			var bound skill.AssemblyWiring
			if len(management) > 0 {
				bound, err = runner.BindAssemblyWiring(ctx, req, management, paths, overview...)
			}
			if err != nil {
				return err
			}
			if published != nil {
				bound = skill.MergeCatalogWiring(*published, bound)
			}
			if err := planning.CheckAssemblyProgram(root, parts, bound); err != nil {
				return err
			}
			for _, rule := range bound.Rules {
				if err = writeClause(skill.DocumentClause{Page: bound.Page, Wire: &rule}); err != nil {
					return err
				}
			}
			for _, mat := range bound.Materials {
				if err = writeClause(skill.DocumentClause{Page: bound.Page, Material: &mat}); err != nil {
					return err
				}
			}
			data, err := json.MarshalIndent(bound, "", "  ")
			if err != nil {
				return err
			}
			if err = os.WriteFile(out+".assembly-wiring.json", data, 0600); err != nil {
				return err
			}
		}
	}
	return os.WriteFile(out, []byte(md.String()), 0600)
}
