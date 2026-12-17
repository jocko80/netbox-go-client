package netbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// FetchAll загружает все страницы объектов типа T с автоматическим обходом
// пагинации NetBox.
//
// Переданный query не мутируется: внутри создаётся копия. Если limit не задан,
// выставляется limit=200.
//
// Для первой страницы URL собирается из BaseURL + endpoint + query. Для
// последующих используется поле next из ответа как есть (в нём уже все
// параметры, включая offset).
func FetchAll[T any](ctx context.Context, c *Client, endpoint string, query url.Values) ([]T, error) {
	// Копируем query — не мутируем вызывающего.
	q := url.Values{}
	for k, v := range query {
		q[k] = append([]string(nil), v...)
	}
	if q.Get("limit") == "" {
		q.Set("limit", "200")
	}

	firstURL := c.BaseURL + endpoint
	if len(q) > 0 {
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		firstURL += sep + q.Encode()
	}

	var allResults []T
	nextURL := firstURL

	for nextURL != "" {
		raw, err := c.doURL(ctx, http.MethodGet, nextURL, nil)
		if err != nil {
			return nil, fmt.Errorf("fetch page %s: %w", nextURL, err)
		}

		var page PaginatedResponse[T]
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("unmarshal page: %w", err)
		}

		if allResults == nil && page.Count > 0 {
			allResults = make([]T, 0, page.Count)
		}
		allResults = append(allResults, page.Results...)

		if page.Next == nil || *page.Next == "" {
			break
		}
		nextURL = *page.Next
	}

	if allResults == nil {
		allResults = []T{}
	}
	return allResults, nil
}
