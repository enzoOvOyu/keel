package kickoff

import (
	"net/http"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) previewRoomLayout(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create"); e != nil {
		return e
	}
	var in c.KickoffRoomLayoutRequest
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	ids := []uuid.UUID{}
	if in.Specification.ModelRevisionId != nil {
		ids = append(ids, *in.Specification.ModelRevisionId)
	}
	for _, v := range deref(in.Resources) {
		if v.ModelRevisionId != nil {
			ids = append(ids, *v.ModelRevisionId)
		}
	}
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
	models, e := reader.ImportModelTemplates(r.Context(), *iam.Current(r), ids)
	if e != nil {
		return e
	}
	for _, id := range ids {
		if _, ok := models[id]; !ok {
			return planningError("ROOM_MODEL_UNAVAILABLE", "机柜型号配置不存在、未发布或无权读取 / Rack model revision is unavailable")
		}
	}
	out, e := planning.PreviewRoom(in.Specification, deref(in.Resources), models)
	if e != nil {
		return planningError("ROOM_LAYOUT_INVALID", e.Error())
	}
	iam.JSON(w, 200, out)
	return nil
}
