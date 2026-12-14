package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestShopOrderUUIDEdgeCases(t *testing.T) {
	st, h := testServer(t)
	cookie := asAdmin(t, st, h)

	invalidIDs := []string{
		"not-a-uuid",
		"123",
		"12345678-1234-1234-1234-12345678901", // wrong length
	}

	missingIDs := []string{
		"00000000-0000-0000-0000-000000000000",
		uuid.NewString(), // random valid UUID missing in DB
	}

	endpoints := []struct {
		method  string
		pathTpl string
		body    string
	}{
		{http.MethodGet, "/api/shop/orders/%s", ""},
		{http.MethodPost, "/api/shop/orders/%s/status", `{"status":"Диагностика"}`},
		{http.MethodPost, "/api/shop/orders/%s/price", `{"diagnosisAmount":100,"repairAmount":500}`},
		{http.MethodPost, "/api/shop/orders/%s/confirm", ""},
		{http.MethodGet, "/api/shop/orders/%s/messages", ""},
		{http.MethodPost, "/api/shop/orders/%s/messages", `{"body":"hello"}`},
	}

	for _, ep := range endpoints {
		t.Run(ep.method+" "+ep.pathTpl, func(t *testing.T) {
			for _, invalidID := range invalidIDs {
				t.Run("InvalidID_"+invalidID, func(t *testing.T) {
					p := fmt.Sprintf(ep.pathTpl, invalidID)
					res := do(h, ep.method, p, ep.body, cookie)
					if res.Code != http.StatusBadRequest {
						t.Errorf("expected status 400 for invalid ID %q on %s %s, got %d: %s",
							invalidID, ep.method, p, res.Code, res.Body.String())
					}
				})
			}

			for _, missingID := range missingIDs {
				t.Run("MissingID_"+missingID, func(t *testing.T) {
					p := fmt.Sprintf(ep.pathTpl, missingID)
					res := do(h, ep.method, p, ep.body, cookie)
					if res.Code != http.StatusNotFound {
						t.Errorf("expected status 404 for missing ID %q on %s %s, got %d: %s",
							missingID, ep.method, p, res.Code, res.Body.String())
					}
				})
			}
		})
	}
}
