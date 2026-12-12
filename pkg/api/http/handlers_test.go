package http

import (
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EinStack/glide/pkg/routers"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

func TestV1Handlers(t *testing.T) {
	manager, err := routers.NewManager(&routers.Config{}, nil)
	require.NoError(t, err)

	app := fiber.New()
	v1 := app.Group("/v1")
	v1.Get("/language/", LangRoutersHandler(manager))
	v1.Post("/language/:router/chat/", LangChatHandler(manager))
	v1.Use("/language/:router/chatStream", LangStreamRouterValidator(manager))
	v1.Get("/health/", HealthHandler)
	app.Use(NotFoundHandler)

	const (
		chatPath   = "/v1/language/x/chat/"
		streamPath = "/v1/language/x/chatStream"
	)

	jsonHeaders := map[string]string{"Content-Type": "application/json"}
	textHeaders := map[string]string{"Content-Type": "text/plain"}
	wsHeaders := map[string]string{"Connection": "Upgrade", "Upgrade": "websocket"}

	cases := []struct {
		name       string
		method     string
		path       string
		headers    map[string]string
		body       string
		wantStatus int
		wantErr    string
		wantBody   string
	}{
		{
			name:       "non-JSON chat",
			method:     nethttp.MethodPost,
			path:       chatPath,
			headers:    textHeaders,
			body:       "{}",
			wantStatus: nethttp.StatusBadRequest,
			wantErr:    "unsupported_media_type",
		},
		{
			name:       "bad JSON chat",
			method:     nethttp.MethodPost,
			path:       chatPath,
			headers:    jsonHeaders,
			body:       "{",
			wantStatus: nethttp.StatusBadRequest,
			wantErr:    "payload_parse_error",
		},
		{
			name:       "unknown chat router",
			method:     nethttp.MethodPost,
			path:       chatPath,
			headers:    jsonHeaders,
			body:       "{}",
			wantStatus: nethttp.StatusNotFound,
			wantErr:    "router_not_found",
		},
		{
			name:       "no WS upgrade",
			method:     nethttp.MethodGet,
			path:       streamPath,
			wantStatus: nethttp.StatusUpgradeRequired,
		},
		{
			name:       "WS unknown router",
			method:     nethttp.MethodGet,
			path:       streamPath,
			headers:    wsHeaders,
			wantStatus: nethttp.StatusNotFound,
			wantErr:    "router_not_found",
		},
		{
			name:       "empty routers",
			method:     nethttp.MethodGet,
			path:       "/v1/language/",
			wantStatus: nethttp.StatusOK,
			wantBody:   `{"routers":[]}`,
		},
		{
			name:       "health",
			method:     nethttp.MethodGet,
			path:       "/v1/health/",
			wantStatus: nethttp.StatusOK,
			wantBody:   `{"healthy":true}`,
		},
		{
			name:       "unknown path",
			method:     nethttp.MethodGet,
			path:       "/v1/nope",
			wantStatus: nethttp.StatusNotFound,
			wantErr:    "route_not_found",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			resp, err := app.Test(req)
			require.NoError(t, err)
			defer func() { require.NoError(t, resp.Body.Close()) }()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, tc.wantStatus, resp.StatusCode)

			if tc.wantErr != "" {
				var got struct {
					Name string `json:"name"`
				}
				require.NoError(t, json.Unmarshal(body, &got))
				require.Equal(t, tc.wantErr, got.Name)
			} else if tc.wantBody != "" {
				require.JSONEq(t, tc.wantBody, string(body))
			}
		})
	}
}
