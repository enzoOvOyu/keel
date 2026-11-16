package flows

import (
	"context"
	"fmt"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"net/url"
	"strconv"
)

// ReadNamespaceFile is the owner boundary for fixed FILE consumers. Callers never
// query native storage or Flows private metadata, and cannot pass arbitrary URLs.
func (s *Service) ReadNamespaceFile(ctx context.Context, p iam.Principal, ref string) (out f.WorkbenchNamespaceFile, content []byte, err error) {
	if p.ProjectID == nil {
		return out, nil, iam.Denied
	}
	project := *p.ProjectID
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, p.DeploymentID, "flows.read", false); err != nil {
		return out, nil, err
	}
	parts, err := wbParseRef(project, "namespace", ref)
	if err != nil || len(parts) != 2 {
		return out, nil, iam.Invalid
	}
	path, err := wbFilePath(parts[0])
	if err != nil {
		return out, nil, err
	}
	revision, err := strconv.Atoi(parts[1])
	if err != nil || revision < 1 {
		return out, nil, iam.Invalid
	}
	content, _, err = s.Adapter.Do(ctx, "GET", "/api/v1/main/namespaces/"+namespace(project)+"/files?path="+url.QueryEscape(path)+"&revision="+strconv.Itoa(revision), "", nil)
	if err != nil {
		return out, nil, dependency(err)
	}
	hash := fmt.Sprintf("%x", sha256Bytes(content))
	size := int64(len(content))
	etag := wbSourceHash(string(content))
	out = f.WorkbenchNamespaceFile{Path: path, Revision: &revision, FileRef: &ref, Sha256: &hash, SizeBytes: &size, Etag: &etag}
	return out, content, nil
}
