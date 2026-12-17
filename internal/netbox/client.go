package netbox

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// APIError — типизированная ошибка ответа NetBox (не-2xx).
// Позволяет вызывающему коду различать 400/401/403/404/409/5xx через errors.As.
type APIError struct {
	StatusCode int
	Status     string
	Method     string
	Endpoint   string
	Body       []byte
}

func (e *APIError) Error() string {
	return fmt.Sprintf("netbox API error [%d %s] on %s %s: %s",
		e.StatusCode, e.Status, e.Method, e.Endpoint, string(e.Body))
}

// Client управляет HTTP-запросами к REST API NetBox.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// Option — функциональная опция для настройки Client.
type Option func(*Client)

// WithHTTPClient позволяет передать полностью настроенный *http.Client.
//
// ВАЖНО: опция заменяет c.HTTP целиком. Если применяете её вместе с
// WithTimeout / WithInsecureTLS, передавайте её ПЕРВОЙ — иначе настройки,
// применённые до неё, будут потеряны при замене c.HTTP.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.HTTP = hc
		}
	}
}

// WithTimeout задаёт таймаут HTTP-запросов.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if c.HTTP != nil {
			c.HTTP.Timeout = d
		}
	}
}

// WithInsecureTLS отключает проверку TLS-сертификата (для самоподписанных).
//
// Работает только если Transport у c.HTTP — *http.Transport. Если вы передали
// кастомный обёрнутый RoundTripper (middleware), опция молча делает no-op —
// в этом случае настройте TLS сами при создании *http.Client.
func WithInsecureTLS(insecure bool) Option {
	return func(c *Client) {
		if c.HTTP == nil {
			return
		}
		if tr, ok := c.HTTP.Transport.(*http.Transport); ok && tr != nil {
			cloned := tr.Clone()
			if cloned.TLSClientConfig == nil {
				cloned.TLSClientConfig = &tls.Config{}
			}
			cloned.TLSClientConfig.InsecureSkipVerify = insecure
			c.HTTP.Transport = cloned
		}
	}
}

// NewClient создаёт HTTP-клиент с безопасными настройками по умолчанию.
func NewClient(baseURL, token string, opts ...Option) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()

	c := &Client{
		BaseURL: baseURL,
		Token:   token,
		HTTP: &http.Client{
			Timeout:   15 * time.Second,
			Transport: tr,
		},
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

// doURL выполняет запрос по полностью готовому URL (включая query).
// Используется для пагинации, когда next-ссылка уже содержит все параметры.
func (c *Client) doURL(ctx context.Context, method, fullURL string, payload any) ([]byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		jsonBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal payload: %w", err)
		}
		bodyReader = bytes.NewBuffer(jsonBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http do: %w", err)
	}
	defer resp.Body.Close()

	// Ограничение на чтение тела ответа — защита от OOM на нетипично больших ответах.
	const maxResponseBytes = 32 << 20 // 32 MiB
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 300 {
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Method:     method,
			Endpoint:   fullURL,
			Body:       respBody,
		}
	}

	return respBody, nil
}

// doRequest склеивает BaseURL + endpoint + query и вызывает doURL.
func (c *Client) doRequest(ctx context.Context, method, endpoint string, query url.Values, payload any) ([]byte, error) {
	fullURL := c.BaseURL + endpoint
	if len(query) > 0 {
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		fullURL += sep + query.Encode()
	}
	return c.doURL(ctx, method, fullURL, payload)
}

// isAlreadyExistsError — эвристика: NetBox вернул 400/409 с "already exists" в теле.
// Используется для retry при гонке GET→POST.
func isAlreadyExistsError(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.StatusCode != http.StatusBadRequest && apiErr.StatusCode != http.StatusConflict {
		return false
	}
	return strings.Contains(strings.ToLower(string(apiErr.Body)), "already exists")
}
