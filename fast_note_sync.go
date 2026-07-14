package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type FastNoteSyncConfig struct {
	BaseURL string `json:"base_url"`
	Token   string `json:"token"`
	Vault   string `json:"vault"`
	Note    string `json:"note"`
}

type fastNoteSyncClient struct {
	cfg        FastNoteSyncConfig
	httpClient *http.Client
}

type fastNoteSyncAppendRequest struct {
	Content string `json:"content"`
	Path    string `json:"path"`
	Vault   string `json:"vault"`
}

func loadFastNoteSyncConfigFromFile(path string) (FastNoteSyncConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FastNoteSyncConfig{}, err
	}

	var cfg FastNoteSyncConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return FastNoteSyncConfig{}, err
	}

	return cfg, nil
}

func newFastNoteSyncClient(cfg FastNoteSyncConfig) *fastNoteSyncClient {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" || strings.TrimSpace(cfg.Token) == "" || strings.TrimSpace(cfg.Vault) == "" || strings.TrimSpace(cfg.Note) == "" {
		return nil
	}

	return &fastNoteSyncClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *fastNoteSyncClient) AppendMessage(ctx context.Context, content string) error {
	if c == nil {
		return fmt.Errorf("fast note sync is not configured")
	}

	reqBody := fastNoteSyncAppendRequest{
		Content: content,
		Path:    c.cfg.Note,
		Vault:   c.cfg.Vault,
	}

	if _, err := c.postJSON(ctx, "/api/note/append", c.cfg.Token, reqBody, nil); err != nil {
		return err
	}

	return nil
}

func (c *fastNoteSyncClient) VerifyToken(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("fast note sync is not configured")
	}

	q := url.Values{}
	q.Set("vault", c.cfg.Vault)
	q.Set("page", "1")
	q.Set("pageSize", "1")

	_, err := c.getJSON(ctx, "/api/notes?"+q.Encode(), c.cfg.Token, nil)
	return err
}

func (c *fastNoteSyncClient) postJSON(ctx context.Context, path, token string, payload any, out any) ([]byte, error) {
	if c == nil {
		return nil, fmt.Errorf("fast note sync is not configured")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(strings.TrimSpace(c.cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("fast note sync base url is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("token", token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fast note sync request failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return nil, err
		}
	}

	return respBody, nil
}

func (c *fastNoteSyncClient) getJSON(ctx context.Context, rawPath, token string, out any) ([]byte, error) {
	if c == nil {
		return nil, fmt.Errorf("fast note sync is not configured")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(c.cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("fast note sync base url is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+rawPath, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("token", token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fast note sync request failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return nil, err
		}
	}

	return respBody, nil
}

func formatWeChatMessageForNote(msg wechatMessage, plainXML string) string {
	ts := time.Now()
	if msg.CreateTime > 0 {
		ts = time.Unix(msg.CreateTime, 0)
	}

	content := strings.TrimSpace(msg.Content)
	if content == "" {
		content = strings.TrimSpace(msg.Event)
	}
	if content == "" {
		content = strings.TrimSpace(msg.MsgType)
	}
	content = strings.ReplaceAll(content, "\n", " ")
	content = strings.ReplaceAll(content, "\r", " ")
	content = strings.TrimSpace(content)

	return ts.Format("2006-01-02 15:04:05") + "|" + content + "\n"
}

func sanitizeConfigPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "fast_note_sync.json"
	}
	return path
}

func configFileEnv() string {
	if v := strings.TrimSpace(os.Getenv("FAST_NOTE_SYNC_CONFIG_FILE")); v != "" {
		return v
	}
	return "fast_note_sync.json"
}
