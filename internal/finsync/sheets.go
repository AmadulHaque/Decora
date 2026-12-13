package finsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (s *Service) doJSON(ctx context.Context, method, target string, body any, out any) error {
	for attempt := 0; ; attempt++ {
		token, err := s.AccessToken(ctx)
		if err != nil {
			return err
		}
		var reader io.Reader
		if body != nil {
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			reader = bytes.NewReader(payload)
		}
		request, err := http.NewRequestWithContext(ctx, method, target, reader)
		if err != nil {
			return err
		}
		request.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response, err := s.cfg.HTTPClient.Do(request)
		if err != nil {
			if attempt < maxRetries && !isContextError(err) {
				s.cfg.Sleep(backoffDelay(attempt, 0))
				continue
			}
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
		response.Body.Close()
		if readErr != nil {
			return readErr
		}
		if response.StatusCode == http.StatusUnauthorized && attempt == 0 {
			s.invalidateAccess()
			continue
		}
		if (response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500) && attempt < maxRetries {
			s.cfg.Sleep(backoffDelay(attempt, retryAfter(response)))
			continue
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return parseAPIError(response.StatusCode, data)
		}
		if out != nil && len(data) > 0 {
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("decode google response: %w", err)
			}
		}
		return nil
	}
}

func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func backoffDelay(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	base := 500 * time.Millisecond << attempt
	jitter := time.Duration(rand.Int63n(int64(250 * time.Millisecond)))
	return base + jitter
}

func retryAfter(response *http.Response) time.Duration {
	value := strings.TrimSpace(response.Header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if wait := time.Until(when); wait > 0 {
			return wait
		}
	}
	return 0
}

func parseAPIError(status int, data []byte) error {
	var payload struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(data, &payload)
	message := payload.Error.Message
	if message == "" {
		message = payload.ErrorDescription
	}
	if message == "" {
		message = strings.TrimSpace(string(data))
	}
	return &APIError{Status: status, Code: payload.Error.Status, Message: message}
}

func (s *Service) SpreadsheetLink(id string) string {
	return "https://docs.google.com/spreadsheets/d/" + url.PathEscape(id) + "/edit"
}

func (s *Service) CreateSpreadsheet(ctx context.Context, title string, tabs []string) (Spreadsheet, error) {
	payload := map[string]any{"properties": map[string]any{"title": title}}
	if len(tabs) > 0 {
		list := make([]any, 0, len(tabs))
		for _, tab := range tabs {
			tab = strings.TrimSpace(tab)
			if tab == "" {
				continue
			}
			list = append(list, map[string]any{"properties": map[string]any{"title": tab}})
		}
		if len(list) > 0 {
			payload["sheets"] = list
		}
	}
	var response struct {
		SpreadsheetID  string `json:"spreadsheetId"`
		SpreadsheetURL string `json:"spreadsheetUrl"`
	}
	if err := s.doJSON(ctx, http.MethodPost, s.cfg.SheetsBaseURL+"/v4/spreadsheets", payload, &response); err != nil {
		return Spreadsheet{}, err
	}
	if response.SpreadsheetID == "" {
		return Spreadsheet{}, errors.New("google did not return a spreadsheet id")
	}
	link := response.SpreadsheetURL
	if link == "" {
		link = s.SpreadsheetLink(response.SpreadsheetID)
	}
	return Spreadsheet{ID: response.SpreadsheetID, URL: link}, nil
}

func (s *Service) EnsureTabs(ctx context.Context, id string, tabs []string) error {
	var info struct {
		Sheets []struct {
			Properties struct {
				Title string `json:"title"`
			} `json:"properties"`
		} `json:"sheets"`
	}
	target := s.cfg.SheetsBaseURL + "/v4/spreadsheets/" + url.PathEscape(id) + "?fields=sheets.properties.title"
	if err := s.doJSON(ctx, http.MethodGet, target, nil, &info); err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, sheet := range info.Sheets {
		existing[sheet.Properties.Title] = true
	}
	requests := make([]any, 0, len(tabs))
	for _, tab := range tabs {
		tab = strings.TrimSpace(tab)
		if tab == "" || existing[tab] {
			continue
		}
		requests = append(requests, map[string]any{"addSheet": map[string]any{"properties": map[string]any{"title": tab}}})
	}
	if len(requests) == 0 {
		return nil
	}
	update := s.cfg.SheetsBaseURL + "/v4/spreadsheets/" + url.PathEscape(id) + ":batchUpdate"
	return s.doJSON(ctx, http.MethodPost, update, map[string]any{"requests": requests}, nil)
}

func (s *Service) SetValues(ctx context.Context, id, sheetRange string, rows [][]string) error {
	target := s.sheetRangeURL(id, sheetRange) + "?valueInputOption=RAW"
	return s.doJSON(ctx, http.MethodPut, target, map[string]any{
		"range":          sheetRange,
		"majorDimension": "ROWS",
		"values":         rows,
	}, nil)
}

func (s *Service) AppendValues(ctx context.Context, id, sheetRange string, rows [][]string) error {
	if len(rows) == 0 {
		return nil
	}
	target := s.sheetRangeURL(id, sheetRange) + ":append?valueInputOption=RAW&insertDataOption=INSERT_ROWS"
	return s.doJSON(ctx, http.MethodPost, target, map[string]any{
		"majorDimension": "ROWS",
		"values":         rows,
	}, nil)
}

func (s *Service) BatchUpdateValues(ctx context.Context, id string, updates []ValueRange) error {
	if len(updates) == 0 {
		return nil
	}
	data := make([]any, 0, len(updates))
	for _, update := range updates {
		data = append(data, map[string]any{
			"range":          update.Range,
			"majorDimension": "ROWS",
			"values":         update.Values,
		})
	}
	target := s.cfg.SheetsBaseURL + "/v4/spreadsheets/" + url.PathEscape(id) + "/values:batchUpdate"
	return s.doJSON(ctx, http.MethodPost, target, map[string]any{
		"valueInputOption": "RAW",
		"data":             data,
	}, nil)
}

// BatchGetValues returns rows keyed by tab name. Cell values are normalized to
// strings so the Sheet stays a transport, not a source of types.
func (s *Service) BatchGetValues(ctx context.Context, id string, ranges []string) (map[string][][]string, error) {
	query := url.Values{}
	for _, name := range ranges {
		query.Add("ranges", name)
	}
	query.Set("valueRenderOption", "UNFORMATTED_VALUE")
	query.Set("majorDimension", "ROWS")
	target := s.cfg.SheetsBaseURL + "/v4/spreadsheets/" + url.PathEscape(id) + "/values:batchGet?" + query.Encode()
	var response struct {
		ValueRanges []struct {
			Range  string  `json:"range"`
			Values [][]any `json:"values"`
		} `json:"valueRanges"`
	}
	if err := s.doJSON(ctx, http.MethodGet, target, nil, &response); err != nil {
		return nil, err
	}
	out := map[string][][]string{}
	for _, valueRange := range response.ValueRanges {
		rows := make([][]string, 0, len(valueRange.Values))
		for _, row := range valueRange.Values {
			values := make([]string, len(row))
			for i, cell := range row {
				values[i] = cellString(cell)
			}
			rows = append(rows, values)
		}
		out[rangeTab(valueRange.Range)] = rows
	}
	return out, nil
}

// rangeTab returns the tab name from an A1 range. Google quotes sheet names
// that are not plain identifiers (for example "_meta"), so the quotes have to
// be stripped before the name can be used as a lookup key.
func rangeTab(a1Range string) string {
	if index := strings.Index(a1Range, "!"); index >= 0 {
		a1Range = a1Range[:index]
	}
	tab := strings.TrimSpace(a1Range)
	if len(tab) >= 2 && tab[0] == '\'' && tab[len(tab)-1] == '\'' {
		tab = strings.ReplaceAll(tab[1:len(tab)-1], "''", "'")
	}
	return tab
}

func (s *Service) OwnerEmail(ctx context.Context, id string) (string, error) {
	query := url.Values{}
	query.Set("fields", "owners(emailAddress,displayName)")
	target := s.cfg.DriveBaseURL + "/drive/v3/files/" + url.PathEscape(id) + "?" + query.Encode()
	var response struct {
		Owners []struct {
			EmailAddress string `json:"emailAddress"`
			DisplayName  string `json:"displayName"`
		} `json:"owners"`
	}
	if err := s.doJSON(ctx, http.MethodGet, target, nil, &response); err != nil {
		return "", err
	}
	if len(response.Owners) == 0 {
		return "", nil
	}
	return response.Owners[0].EmailAddress, nil
}

func (s *Service) sheetRangeURL(id, sheetRange string) string {
	return s.cfg.SheetsBaseURL + "/v4/spreadsheets/" + url.PathEscape(id) + "/values/" + url.PathEscape(sheetRange)
}

func cellString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}
