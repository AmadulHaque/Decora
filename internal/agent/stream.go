package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

func (s *Service) hasStreamSink() bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	return s.streamSink != nil
}

func providerErrorMessage(body []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		msg := strings.TrimSpace(parsed.Error.Message)
		if msg == "" {
			msg = strings.TrimSpace(parsed.Message)
		}
		if msg != "" {
			return RedactSecrets(msg)
		}
	}
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 240 {
		snippet = snippet[:240] + "…"
	}
	if snippet == "" {
		return "empty error response"
	}
	return RedactSecrets(snippet)
}

func openAIStreamPayload(req chatRequest) map[string]any {
	messages := []map[string]any{}
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.System})
	}
	for _, msg := range req.Messages {
		switch msg.Role {
		case "tool":
			messages = append(messages, map[string]any{"role": "tool", "tool_call_id": msg.ToolCallID, "content": msg.Content})
		case "assistant":
			entry := map[string]any{"role": "assistant", "content": msg.Content}
			if len(msg.ToolCalls) > 0 {
				calls := []map[string]any{}
				for _, call := range msg.ToolCalls {
					calls = append(calls, map[string]any{"id": call.ID, "type": "function",
						"function": map[string]any{"name": call.Name, "arguments": call.Arguments}})
				}
				entry["tool_calls"] = calls
			}
			messages = append(messages, entry)
		default:
			if msg.Role == "user" && len(msg.Attachments) > 0 {
				parts := []map[string]any{}
				if strings.TrimSpace(msg.Content) != "" {
					parts = append(parts, map[string]any{"type": "text", "text": msg.Content})
				}
				for _, attachment := range msg.Attachments {
					if attachment.Kind == "image" {
						parts = append(parts, map[string]any{"type": "image_url",
							"image_url": map[string]any{"url": "data:" + attachment.Mime + ";base64," + attachment.Data}})
					} else {
						parts = append(parts, map[string]any{"type": "text", "text": "Attached file " + attachment.Name + ":\n" + attachment.Data})
					}
				}
				messages = append(messages, map[string]any{"role": "user", "content": parts})
			} else {
				messages = append(messages, map[string]any{"role": msg.Role, "content": msg.Content})
			}
		}
	}
	payload := map[string]any{
		"model": req.Model, "messages": messages, "max_tokens": req.MaxTokens,
		"stream": true, "stream_options": map[string]any{"include_usage": true},
	}
	if len(req.Tools) > 0 {
		tools := []map[string]any{}
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters}})
		}
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
	}
	return payload
}

func parseOpenAIResponse(raw []byte) (chatResponse, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return chatResponse{}, errors.New(RedactSecrets(parsed.Error.Message))
		}
		return chatResponse{}, errors.New("provider returned an unexpected response")
	}
	out := chatResponse{Content: parsed.Choices[0].Message.Content, TokensIn: parsed.Usage.PromptTokens, TokensOut: parsed.Usage.CompletionTokens}
	for _, call := range parsed.Choices[0].Message.ToolCalls {
		args := call.Function.Arguments
		if strings.TrimSpace(args) == "" {
			args = "{}"
		}
		out.ToolCalls = append(out.ToolCalls, chatToolCall{ID: call.ID, Name: call.Function.Name, Arguments: args})
	}
	return out, nil
}

func (c *providerClient) streamOpenAICompatible(ctx context.Context, req chatRequest, onDelta func(string)) (chatResponse, error) {
	base := normalizeBase(req.BaseURL)
	rawPayload, err := json.Marshal(openAIStreamPayload(req))
	if err != nil {
		return chatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(rawPayload))
	if err != nil {
		return chatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if req.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+req.APIKey)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return chatResponse{}, ctx.Err()
		}
		return chatResponse{}, fmt.Errorf("provider request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return chatResponse{}, fmt.Errorf("provider request failed (HTTP %d): %s", resp.StatusCode, providerErrorMessage(body))
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return chatResponse{}, err
		}
		parsed, err := parseOpenAIResponse(raw)
		if err != nil {
			return chatResponse{}, err
		}
		if parsed.Content != "" {
			onDelta(parsed.Content)
		}
		return parsed, nil
	}

	out := chatResponse{}
	var content strings.Builder
	type toolAccum struct {
		id        string
		name      string
		arguments strings.Builder
	}
	toolCalls := map[int]*toolAccum{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	receivedDone := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") {
			continue
		}
		data := line
		if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			receivedDone = true
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return chatResponse{}, fmt.Errorf("provider error: %s", RedactSecrets(chunk.Error.Message))
		}
		if chunk.Usage != nil {
			out.TokensIn = chunk.Usage.PromptTokens
			out.TokensOut = chunk.Usage.CompletionTokens
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.Delta.Content != "" {
			content.WriteString(choice.Delta.Content)
			onDelta(choice.Delta.Content)
		} else if choice.Message.Content != "" {
			content.WriteString(choice.Message.Content)
			onDelta(choice.Message.Content)
		}
		for _, toolDelta := range choice.Delta.ToolCalls {
			acc := toolCalls[toolDelta.Index]
			if acc == nil {
				acc = &toolAccum{}
				toolCalls[toolDelta.Index] = acc
			}
			if toolDelta.ID != "" {
				acc.id = toolDelta.ID
			}
			if toolDelta.Function.Name != "" {
				acc.name += toolDelta.Function.Name
			}
			if toolDelta.Function.Arguments != "" {
				acc.arguments.WriteString(toolDelta.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return chatResponse{}, ctx.Err()
		}
		return chatResponse{}, fmt.Errorf("streaming response interrupted: %w", err)
	}
	if ctx.Err() != nil {
		return chatResponse{}, ctx.Err()
	}
	if content.Len() == 0 && len(toolCalls) == 0 && !receivedDone {
		return chatResponse{}, errors.New("provider returned an empty streaming response")
	}
	out.Content = content.String()
	indexes := make([]int, 0, len(toolCalls))
	for idx := range toolCalls {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)
	for _, idx := range indexes {
		acc := toolCalls[idx]
		args := strings.TrimSpace(acc.arguments.String())
		if args == "" {
			args = "{}"
		}
		out.ToolCalls = append(out.ToolCalls, chatToolCall{ID: acc.id, Name: acc.name, Arguments: args})
	}
	return out, nil
}

// ChatStream uses real token streaming for OpenAI/DeepSeek/OpenAI-compatible
// providers and falls back to single-delta delivery for other providers.
func (c *providerClient) ChatStream(ctx context.Context, req chatRequest, onDelta func(string)) (chatResponse, error) {
	switch req.Kind {
	case "openai", "openai-compatible":
		return c.streamOpenAICompatible(ctx, req, onDelta)
	default:
		resp, err := c.Chat(ctx, req)
		if err == nil && resp.Content != "" {
			onDelta(resp.Content)
		}
		return resp, err
	}
}
