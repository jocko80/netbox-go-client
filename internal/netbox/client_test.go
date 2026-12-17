package netbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestClient_BearerAuth проверяет, что клиент отправляет заголовок Authorization: Bearer <token>
func TestClient_BearerAuth(t *testing.T) {
	const testToken = "nbt_testkey.secret123"

	// Поднимаем локальный тестовый HTTP-сервер
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth := r.Header.Get("Authorization")
		wantAuth := "Bearer " + testToken
		if gotAuth != wantAuth {
			t.Errorf("неверный заголовок Authorization: получили %q, ожидали %q", gotAuth, wantAuth)
			w.WriteHeader(http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"count":0,"next":null,"results":[]}`))
	}))
	defer srv.Close()

	// Передаём http.Client тестового сервера через функциональную опцию WithHTTPClient
	client := NewClient(srv.URL, testToken, WithHTTPClient(srv.Client()))

	site, created, err := client.EnsureSite(context.Background(), SiteRequest{
		Name: "Болдина, 29",
		Slug: "boldina-29",
	})
	// EnsureSite после пустого GET попытается сделать POST (наш мок вернёт пустой список, этого достаточно для проверки GET-заголовка)
	_ = site
	_ = created
	if err != nil {
		t.Fatalf("неожиданная ошибка запроса: %v", err)
	}
}

// TestFetchAll_Pagination проверяет склейку нескольких страниц через поле Next
func TestFetchAll_Pagination(t *testing.T) {
	var srv *httptest.Server

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		offset := r.URL.Query().Get("offset")

		if offset == "" {
			// Первая страница: отдаём 1 объект и ссылку next на вторую страницу
			nextURL := srv.URL + "/api/dcim/sites/?limit=200&offset=1"
			resp := PaginatedResponse[SiteResponse]{
				Count: 2,
				Next:  &nextURL,
				Results: []SiteResponse{
					{ID: 1, Name: "Болдина, 29", Slug: "boldina-29"},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		// Вторая (последняя) страница: Next = nil
		resp := PaginatedResponse[SiteResponse]{
			Count: 2,
			Next:  nil,
			Results: []SiteResponse{
				{ID: 2, Name: "Кауля, 20б", Slug: "kaulya-20b"},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "nbt_token", WithHTTPClient(srv.Client()))

	sites, err := FetchAll[SiteResponse](context.Background(), client, "/api/dcim/sites/", nil)
	if err != nil {
		t.Fatalf("ошибка FetchAll: %v", err)
	}

	if len(sites) != 2 {
		t.Fatalf("ожидалось 2 площадки со всех страниц, получено %d", len(sites))
	}
	if sites[0].Slug != "boldina-29" || sites[1].Slug != "kaulya-20b" {
		t.Errorf("неверные данные после склейки страниц: %+v", sites)
	}
}

// TestClient_APIError проверяет корректную обработку HTTP-ошибок (например, 400 Bad Request)
func TestClient_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"slug":["site with this slug already exists."]} `))
	}))
	defer srv.Close()

	// Заодно проверяем защиту от nil (Вариант C): создаём Client вручную без NewClient
	client := &Client{
		BaseURL: srv.URL,
		Token:   "nbt_token",
	}

	_, _, err := client.EnsureSite(context.Background(), SiteRequest{Name: "Test", Slug: "test"})
	if err == nil {
		t.Fatal("ожидалась ошибка при статусе 400, но получили nil")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("текст ошибки должен содержать код 400, получили: %v", err)
	}
}
