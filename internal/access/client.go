// Package access talks to Access Manager's mesh-only listener.
package access

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/thragg-project/user-manager/internal/errors"
)

type Client struct {
	base string
	http *http.Client
}

func New(base string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil ||
		u.RawQuery != "" ||
		u.Fragment != "" {
		return nil, fmt.Errorf("invalid ACCESS_MANAGER_URL")
	}
	return &Client{base: strings.TrimRight(base, "/") + "/internal/v1", http: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) post(ctx context.Context, path string, body, dst any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", apperrors.ErrAccessUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden {
		return apperrors.ErrDenied
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", apperrors.ErrAccessUnavailable, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, dst) != nil {
		return apperrors.ErrAccessUnavailable
	}
	return nil
}

func (c *Client) Check(ctx context.Context, actor, org uuid.UUID, permission string) error {
	var decision struct {
		Allowed *bool `json:"allowed"`
	}
	err := c.post(ctx, "/permissions/check", map[string]string{
		"principal_id":    actor.String(),
		"organization_id": org.String(),
		"resource_type":   "organization",
		"resource_id":     org.String(),
		"permission":      permission,
	}, &decision)
	if err != nil {
		return err
	}
	if decision.Allowed == nil {
		return apperrors.ErrAccessUnavailable
	}
	if !*decision.Allowed {
		return apperrors.ErrDenied
	}
	return nil
}

func (c *Client) Filter(
	ctx context.Context,
	actor, org uuid.UUID,
	permission string,
	ids []uuid.UUID,
) ([]uuid.UUID, error) {
	var result []uuid.UUID
	err := c.post(ctx, "/organizations/"+org.String()+"/members/filter", map[string]any{
		"actor_id": actor, "permission": permission, "principal_ids": ids,
	}, &result)
	if err != nil {
		return nil, err
	}
	if result == nil || len(result) > len(ids) {
		return nil, apperrors.ErrAccessUnavailable
	}
	return result, nil
}
