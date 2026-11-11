package aigateway

import "encoding/json"

// Responses output is a typed sequence; reasoning is not candidate JSON.
func decodeResponses(raw []byte, out Response) (Response, error) {
	var body struct {
		Status string `json:"status"`
		Output []struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage struct {
			Total int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &body) != nil || body.Status != "completed" || body.Usage.Total < 0 {
		return out, ErrInvalidOutput
	}
	out.Tokens = body.Usage.Total
	text := ""
	messages := 0
	for _, item := range body.Output {
		if item.Type == "reasoning" {
			continue
		}
		if item.Type != "message" || item.Role != "assistant" {
			return out, ErrInvalidOutput
		}
		messages++
		for _, part := range item.Content {
			if part.Type != "output_text" {
				return out, ErrInvalidOutput
			}
			text += part.Text
		}
	}
	if messages != 1 || !json.Valid([]byte(text)) {
		return out, ErrInvalidOutput
	}
	out.JSON = json.RawMessage(text)
	return out, nil
}
