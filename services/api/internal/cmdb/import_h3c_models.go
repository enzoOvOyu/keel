package cmdb

import (
	"keel/services/api/internal/kickoff/ports"
	"strings"
)

type importModelLookupInput struct {
	ports.ImportLookup
	H3CModelToken string `json:"h3c_model_token"`
	H3CAP         bool   `json:"h3c_ap"`
}

// 只规范化已核实的三类H3C型号；用途前缀不是型号，AP不能在归一化时丢失。
func importModelLookupInputs(inputs []ports.ImportLookup) []importModelLookupInput {
	out := make([]importModelLookupInput, len(inputs))
	for n, in := range inputs {
		out[n].ImportLookup = in
		if in.Manufacturer != "" && !strings.EqualFold(strings.TrimSpace(in.Manufacturer), "H3C") {
			continue
		}
		name := strings.ToUpper(strings.TrimSpace(in.ModelName))
		for _, prefix := range []string{"HDD STORAGE_", "SSD STORAGE_", "CPU-MGMT-NODE_", "CTRL-CPU_"} {
			name = strings.TrimPrefix(name, prefix)
		}
		name = strings.NewReplacer(" ", "", "-", "", "_", "", "(", "", ")", "").Replace(name)
		name = strings.TrimPrefix(name, "H3C")
		name = strings.TrimPrefix(name, "UNISERVER")
		switch name {
		case "R4300G6", "R4900G6", "R4900G7":
			out[n].H3CModelToken = strings.ToLower(name)
		case "R4900G7AP":
			out[n].H3CModelToken = "r4900g7"
			out[n].H3CAP = true
		}
	}
	return out
}

// 每个Variant仍由原查询选其最新已发布Revision；基础配置不压过完整配置候选。
// 其他厂商保留原精确匹配，缺制造商且出现多候选时由既有审核处理。
const importModelNameMatchSQL = `
 ((i.h3c_model_token='' OR lower(mf.name)<>'h3c') AND
  (lower(m.model_name)=lower(i.model_name) OR lower(m.model_name)=lower(mf.name||' '||i.model_name) OR lower(i.model_name)=lower(mf.name||' '||m.model_name)))
 OR (i.h3c_model_token<>'' AND lower(mf.name)='h3c'
  AND regexp_replace(regexp_replace(lower(m.model_name),'^(h3c[[:space:]]+)?(uniserver[[:space:]]+)?','','i'),'[[:space:]_-]','','g')=i.h3c_model_token
  AND (i.h3c_model_token<>'r4900g7' OR i.h3c_ap=(coalesce(mv.configuration_key,'') LIKE '%-ap' OR mv.name ~* '(^|[^a-z0-9])ap([^a-z0-9]|$)')))`
