package cmdb

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
)

var ErrIdentityScope = errors.New("IDENTITY_SCOPE_REQUIRED")
var ErrIdentityValue = errors.New("INVALID_IDENTITY_VALUE")
var bdfPattern = regexp.MustCompile(`^(?:([0-9a-f]{1,4}):)?([0-9a-f]{1,2}):([0-9a-f]{1,2})\.([0-7])$`)

// NormalizeIdentity 不改变来源命名空间；序号/位置只在明确的父级及 epoch 中有意义。
func NormalizeIdentity(key contract.CmdbIdentityKey) (contract.CmdbIdentityKey, error) {
	if strings.TrimSpace(key.Provider) == "" || strings.TrimSpace(key.EntityFamily) == "" {
		return key, ErrIdentityScope
	}
	for _, v := range []*string{key.ProviderInstance, key.Generation} {
		if v != nil && strings.TrimSpace(*v) == "" {
			return key, ErrIdentityScope
		}
	}
	for _, v := range []*uuid.UUID{key.ScopeCiId, key.ParentExternalRefId, key.ManufacturerId} {
		if v != nil && *v == uuid.Nil {
			return key, ErrIdentityScope
		}
	}
	kind := string(key.IdentifierType)
	switch kind {
	case "dcgm_entity_id", "pci_bdf", "mig_uuid", "mig_gi_id", "mig_ci_id":
		if key.ScopeCiId == nil || key.Generation == nil {
			return key, ErrIdentityScope
		}
	}
	if kind == "dcgm_entity_id" && key.ProviderInstance == nil || kind == "mig_ci_id" && key.ParentExternalRefId == nil || kind == "ib_port_guid" && key.ScopeCiId == nil {
		return key, ErrIdentityScope
	}
	v := strings.TrimSpace(key.IdentifierValue)
	if v == "" {
		return key, ErrIdentityValue
	}
	switch kind {
	case "gpu_uuid":
		if len(v) < 4 || !strings.EqualFold(v[:4], "GPU-") {
			return key, ErrIdentityValue
		}
		id, e := uuid.Parse(v[4:])
		if e != nil || id == uuid.Nil {
			return key, ErrIdentityValue
		}
		v = "GPU-" + id.String()
	case "pci_bdf":
		m := bdfPattern.FindStringSubmatch(strings.ToLower(v))
		if m == nil {
			return key, ErrIdentityValue
		}
		nums := make([]uint64, 4)
		for i := range nums {
			if m[i+1] != "" {
				nums[i], _ = strconv.ParseUint(m[i+1], 16, 16)
			}
		}
		if nums[2] > 31 {
			return key, ErrIdentityValue
		}
		v = fmt.Sprintf("%04x:%02x:%02x.%x", nums[0], nums[1], nums[2], nums[3])
	case "mac_address":
		mac, e := net.ParseMAC(v)
		if e != nil || len(mac) != 6 {
			return key, ErrIdentityValue
		}
		v = mac.String()
	case "ib_guid", "ib_port_guid":
		v = strings.TrimPrefix(strings.ToLower(v), "0x")
		v = strings.ReplaceAll(v, ":", "")
		n, e := strconv.ParseUint(v, 16, 64)
		if e != nil || len(v) > 16 {
			return key, ErrIdentityValue
		}
		v = fmt.Sprintf("%016x", n)
	case "dcgm_entity_id", "mig_gi_id", "mig_ci_id":
		if strings.HasPrefix(v, "+") || strings.HasPrefix(v, "-") {
			return key, ErrIdentityValue
		}
		n, e := strconv.ParseUint(v, 10, 64)
		if e != nil {
			return key, ErrIdentityValue
		}
		v = strconv.FormatUint(n, 10)
		if kind == "mig_gi_id" && key.EntityFamily != "instance" || kind == "mig_ci_id" && key.EntityFamily != "compute_instance" {
			return key, ErrIdentityScope
		}
	case "hostname":
		v = strings.ToLower(strings.TrimSuffix(v, "."))
	case "serial_number", "asset_tag", "service_tag", "mig_uuid", "redfish_id", "k8s_uid", "external_id":
		// 未定义大小写等价规则的厂商标识保留原始大小写，不猜测合并。
	default:
		return key, ErrIdentityValue
	}
	key.IdentifierValue = v
	return key, nil
}
