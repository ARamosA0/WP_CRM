package infrastructure

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
)

// DefaultGraphURL is the base URL of Meta's Graph API.
const DefaultGraphURL = "https://graph.facebook.com"

// DefaultGraphVersion is the Graph API version this module was written
// for (docs/superpowers/plans/2026-12-04-fase-1-stack.md).
const DefaultGraphVersion = "v26.0"

// graphTimeout bounds each call to Meta.
const graphTimeout = 15 * time.Second

// maxGraphResponse bounds the bodies read from Meta.
const maxGraphResponse = 1 << 20

var _ domain.Graph = (*MetaGraph)(nil)

// MetaGraph implements domain.Graph over net/http.
type MetaGraph struct {
	base      string // scheme://host/version
	appID     string
	appSecret string
	client    *http.Client
}

// NewMetaGraph returns a client of the Graph API at baseURL (empty means
// DefaultGraphURL) and version (empty means DefaultGraphVersion), for the
// Meta app appID/appSecret.
func NewMetaGraph(baseURL, version, appID, appSecret string) *MetaGraph {
	return &MetaGraph{
		base:      strings.TrimSuffix(cmp.Or(baseURL, DefaultGraphURL), "/") + "/" + cmp.Or(version, DefaultGraphVersion),
		appID:     appID,
		appSecret: appSecret,
		client:    &http.Client{Timeout: graphTimeout},
	}
}

// ExchangeCode implements domain.Graph.
func (g *MetaGraph) ExchangeCode(ctx context.Context, code string) (string, error) {
	q := url.Values{"client_id": {g.appID}, "client_secret": {g.appSecret}, "code": {code}}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := g.call(ctx, "canjear el código", http.MethodGet, "/oauth/access_token?"+q.Encode(), "", &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("graph de Meta: canjear el código: la respuesta no trae access_token")
	}
	return out.AccessToken, nil
}

// PhoneNumber implements domain.Graph.
func (g *MetaGraph) PhoneNumber(ctx context.Context, phoneNumberID, token string) (string, string, error) {
	var out struct {
		DisplayPhoneNumber string `json:"display_phone_number"`
		VerifiedName       string `json:"verified_name"`
	}
	path := "/" + url.PathEscape(phoneNumberID) + "?fields=display_phone_number,verified_name"
	if err := g.call(ctx, "leer el número", http.MethodGet, path, token, &out); err != nil {
		return "", "", err
	}
	return out.DisplayPhoneNumber, out.VerifiedName, nil
}

// FirstPhoneNumber implements domain.Graph. An account without numbers is
// domain.ErrMetaRejected.
func (g *MetaGraph) FirstPhoneNumber(ctx context.Context, wabaID, token string) (string, error) {
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := g.call(ctx, "listar los números", http.MethodGet, "/"+url.PathEscape(wabaID)+"/phone_numbers", token, &out); err != nil {
		return "", err
	}
	if len(out.Data) == 0 || out.Data[0].ID == "" {
		return "", fmt.Errorf("graph de Meta: la cuenta no tiene números: %w", domain.ErrMetaRejected)
	}
	return out.Data[0].ID, nil
}

// SubscribeApp implements domain.Graph.
func (g *MetaGraph) SubscribeApp(ctx context.Context, wabaID, token string) error {
	var out struct {
		Success bool `json:"success"`
	}
	if err := g.call(ctx, "suscribir la app", http.MethodPost, "/"+url.PathEscape(wabaID)+"/subscribed_apps", token, &out); err != nil {
		return err
	}
	if !out.Success {
		return fmt.Errorf("graph de Meta: suscribir la app: %w", domain.ErrMetaRejected)
	}
	return nil
}

// call sends one request to the Graph API and decodes a 2xx JSON answer
// into out. A 4xx answer is domain.ErrMetaRejected. Errors never carry the
// URL, which may hold the app secret.
func (g *MetaGraph) call(ctx context.Context, op, method, path, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, nil)
	if err != nil {
		return fmt.Errorf("graph de Meta: %s: preparar la petición", op)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return fmt.Errorf("graph de Meta: %s: %w", op, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGraphResponse))
	if err != nil {
		return fmt.Errorf("graph de Meta: %s: leer la respuesta: %w", op, err)
	}
	switch {
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return fmt.Errorf("graph de Meta: %s: %d %s: %w", op, resp.StatusCode, graphErrorMessage(body), domain.ErrMetaRejected)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("graph de Meta: %s: respondió %d", op, resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("graph de Meta: %s: respuesta inválida: %w", op, err)
	}
	return nil
}

// graphErrorMessage returns the message of a Graph API error body, for the
// logs.
func graphErrorMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	return e.Error.Message
}
