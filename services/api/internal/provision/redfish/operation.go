package redfish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"unicode/utf8"
)

type Action struct {
	Kind, PowerAction, BootTarget, BootEnabled     string
	AccountID, NewPassword, ImageURI, ComponentURI string
	BIOSAttributes                                 map[string]any
	Image                                          io.Reader
	ImageSize                                      int64
	ImageFilename                                  string
	ExpectedSystemUUID, ExpectedSerial             string
	IfMatch                                        string
}

type Result struct {
	TaskURI  string `json:"task_uri,omitempty"`
	Accepted bool   `json:"accepted"`
}

type Task struct {
	State      string `json:"state"`
	Status     string `json:"status,omitempty"`
	Message    string `json:"message,omitempty"`
	Percent    int    `json:"percent"`
	Terminal   bool   `json:"terminal"`
	Successful bool   `json:"successful"`
}

func (c *Client) Dispatch(ctx context.Context, systemURI string, action Action) (Result, error) {
	uri, err := c.normalize(systemURI)
	if err != nil {
		return Result{}, err
	}
	root, s, err := c.open(ctx)
	if err != nil {
		return Result{}, err
	}
	defer c.close(s)
	inventory, err := c.discover(ctx, root, s)
	if err != nil {
		return Result{}, err
	}
	idx := slices.IndexFunc(inventory.Systems, func(system System) bool { return system.URI == uri })
	if idx < 0 {
		if code := inventory.Issues["system:"+uri]; code != "" {
			return Result{}, problem(0, code)
		}
		return Result{}, problem(0, "REDFISH_NOT_FOUND")
	}
	system := inventory.Systems[idx]
	if (action.ExpectedSystemUUID != "" && !strings.EqualFold(system.UUID, action.ExpectedSystemUUID)) ||
		(action.ExpectedSerial != "" && system.Serial != action.ExpectedSerial) {
		return Result{}, problem(0, "REDFISH_TARGET_CHANGED")
	}
	var res response
	switch action.Kind {
	case "power":
		if system.resetURI == "" || !slices.Contains(system.ResetModes, action.PowerAction) {
			return Result{}, problem(0, "REDFISH_UNSUPPORTED")
		}
		res, err = c.requestJSON(ctx, s, http.MethodPost, system.resetURI, map[string]string{"ResetType": action.PowerAction})
	case "boot":
		if !slices.Contains(system.BootTargets, action.BootTarget) || !slices.Contains(system.BootModes, action.BootEnabled) {
			return Result{}, problem(0, "REDFISH_UNSUPPORTED")
		}
		res, err = c.requestJSON(ctx, s, http.MethodPatch, system.URI, map[string]any{"Boot": map[string]string{
			"BootSourceOverrideTarget": action.BootTarget, "BootSourceOverrideEnabled": action.BootEnabled,
		}})
	case "bios":
		if err := ValidateBIOS(system.BIOS, action.BIOSAttributes); err != nil {
			return Result{}, err
		}
		ifMatch := action.IfMatch
		if ifMatch == "" {
			ifMatch = system.BIOS.SettingsETag
		}
		res, err = c.conditionalJSON(ctx, s, http.MethodPatch, system.BIOS.SettingsURI, map[string]any{"Attributes": action.BIOSAttributes}, ifMatch)
	case "credential_rotate":
		account := inventory.accountURIs[action.AccountID]
		if account == "" || inventory.CurrentAccountID != action.AccountID {
			return Result{}, problem(0, "REDFISH_UNSUPPORTED")
		}
		if action.NewPassword == "" || action.NewPassword == c.password {
			return Result{}, problem(0, "REDFISH_INPUT")
		}
		res, err = c.requestJSON(ctx, s, http.MethodPatch, account, map[string]string{"Password": action.NewPassword})
	case "firmware":
		component, err := c.normalize(action.ComponentURI)
		if err != nil {
			return Result{}, err
		}
		if !inventory.FirmwareUpdateSupported || !firmwareTarget(inventory, system, component) {
			return Result{}, problem(0, "REDFISH_UNSUPPORTED")
		}
		if action.Image == nil || action.ImageSize <= 0 || action.ImageSize > MaxImageSize || action.ImageURI != "" {
			return Result{}, problem(0, "REDFISH_INPUT")
		}
		res, err = c.uploadFirmware(ctx, s, inventory.multipartURI, component, action)
		return c.mutationResult(res, err)
	default:
		return Result{}, problem(0, "REDFISH_INPUT")
	}
	return c.mutationResult(res, err)
}

func (c *Client) mutationResult(res response, err error) (Result, error) {
	if err != nil {
		var re *Error
		if errors.As(err, &re) && (re.Code == "REDFISH_UNREACHABLE" || re.Code == "REDFISH_RESPONSE" || re.Status >= 500) {
			p := problem(re.Status, "REDFISH_DISPATCH_UNKNOWN")
			p.Uncertain = true
			return Result{Accepted: res.status >= 200 && res.status < 300}, p
		}
		return Result{}, err
	}
	out := Result{Accepted: true}
	if res.status != http.StatusAccepted {
		return out, nil
	}
	taskURI := res.location
	if taskURI == "" {
		var t link
		if json.Unmarshal(res.body, &t) == nil {
			taskURI = t.URI
		}
	}
	out.TaskURI, err = c.normalize(taskURI)
	if err != nil {
		p := problem(res.status, "REDFISH_DISPATCH_UNKNOWN")
		p.Uncertain = true
		return out, p
	}
	return out, nil
}

func validBIOSValue(rule BIOSAttribute, value any) bool {
	if rule.ReadOnly || rule.WriteOnly {
		return false
	}
	switch rule.Type {
	case "Enumeration":
		v, ok := value.(string)
		return ok && slices.Contains(rule.Allowed, v)
	case "String":
		v, ok := value.(string)
		n := utf8.RuneCountInString(v)
		return ok && (rule.MinLength == nil || n >= *rule.MinLength) && (rule.MaxLength == nil || n <= *rule.MaxLength)
	case "Integer":
		var n float64
		switch v := value.(type) {
		case float64:
			n = v
		case int:
			n = float64(v)
		case json.Number:
			parsed, err := v.Int64()
			if err != nil {
				return false
			}
			n = float64(parsed)
		default:
			return false
		}
		return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n &&
			(rule.LowerBound == nil || n >= *rule.LowerBound) && (rule.UpperBound == nil || n <= *rule.UpperBound)
	case "Boolean":
		_, ok := value.(bool)
		return ok
	default:
		return false
	}
}

func firmwareTarget(inventory Inventory, system System, uri string) bool {
	for _, component := range inventory.Firmware {
		if component.URI != uri || !component.Updateable {
			continue
		}
		if slices.Contains(component.RelatedURIs, system.URI) {
			count := 0
			for _, other := range inventory.Systems {
				if slices.Contains(component.RelatedURIs, other.URI) {
					count++
				}
			}
			return count == 1
		}
		// A single-host approval cannot authorize updating shared management hardware.
		for key := range inventory.Issues {
			if strings.HasPrefix(key, "system:") {
				return false
			}
		}
		for _, related := range []struct {
			uri string
			of  func(System) string
		}{
			{system.ManagerURI, func(other System) string { return other.ManagerURI }},
			{system.ChassisURI, func(other System) string { return other.ChassisURI }},
		} {
			if related.uri == "" || !slices.Contains(component.RelatedURIs, related.uri) {
				continue
			}
			count := 0
			for _, other := range inventory.Systems {
				if related.of(other) == related.uri {
					count++
				}
			}
			if count == 1 {
				return true
			}
		}
	}
	return false
}

func (c *Client) uploadFirmware(ctx context.Context, s session, ref, component string, action Action) (response, error) {
	var prefix bytes.Buffer
	writer := multipart.NewWriter(&prefix)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="UpdateParameters"`)
	header.Set("Content-Type", "application/json")
	part, err := writer.CreatePart(header)
	if err != nil {
		return response{}, problem(0, "REDFISH_INPUT")
	}
	if err := json.NewEncoder(part).Encode(map[string]any{"Targets": []string{component}}); err != nil {
		return response{}, problem(0, "REDFISH_INPUT")
	}
	name := action.ImageFilename
	if name == "" || len(name) > 160 || strings.ContainsAny(name, "/\\\r\n\x00") {
		name = "firmware.bin"
	}
	if _, err := writer.CreateFormFile("UpdateFile", name); err != nil {
		return response{}, problem(0, "REDFISH_INPUT")
	}
	trailer := []byte(fmt.Sprintf("\r\n--%s--\r\n", writer.Boundary()))
	body := io.MultiReader(&prefix, io.LimitReader(action.Image, action.ImageSize), bytes.NewReader(trailer))
	size := int64(prefix.Len()+len(trailer)) + action.ImageSize
	return c.request(ctx, s, http.MethodPost, ref, writer.FormDataContentType(), body, size, "")
}

func (c *Client) ReadTask(ctx context.Context, taskURI string) (Task, error) {
	ref, err := c.normalize(taskURI)
	if err != nil {
		return Task{}, err
	}
	_, s, err := c.open(ctx)
	if err != nil {
		return Task{}, err
	}
	defer c.close(s)
	res, err := c.requestJSON(ctx, s, http.MethodGet, ref, nil)
	if err != nil {
		var re *Error
		if errors.As(err, &re) && (re.Code == "REDFISH_NOT_FOUND" || re.Code == "REDFISH_UNREACHABLE" || re.Status >= 500) {
			p := problem(re.Status, "REDFISH_TASK_UNKNOWN")
			p.Uncertain = true
			return Task{State: "Unknown"}, p
		}
		return Task{}, err
	}
	var data struct {
		TaskState, TaskStatus string
		PercentComplete       int
		Messages              []struct{ MessageID string }
	}
	if len(res.body) != 0 && json.Unmarshal(res.body, &data) != nil {
		return Task{}, problem(res.status, "REDFISH_RESPONSE")
	}
	out := Task{State: data.TaskState, Status: data.TaskStatus, Percent: max(0, min(data.PercentComplete, 100))}
	if len(data.Messages) > 0 && messageIDPattern.MatchString(data.Messages[0].MessageID) {
		out.Message = data.Messages[0].MessageID
	}
	switch out.State {
	case "":
		if res.status == http.StatusAccepted {
			out.State = "Running"
		} else {
			out.State, out.Terminal, out.Successful, out.Percent = "Completed", true, true, 100
		}
	case "Completed":
		out.Terminal, out.Successful = true, out.Status == "" || out.Status == "OK"
	case "Exception", "Killed", "Cancelled", "Interrupted":
		out.Terminal = true
	case "Starting", "Running", "Suspended", "Pending", "Stopping", "Cancelling", "Service":
		// Continue polling until a terminal device result or an explicit timeout.
	default:
		out.State = "Unknown"
	}
	return out, nil
}
