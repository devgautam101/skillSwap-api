package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type testPinger struct {
	err error
}

func (p testPinger) Ping(context.Context) error { return p.err }

func TestHealthHandlerRequiresDatabaseAndStorage(t *testing.T) {
	tests := []struct {
		name         string
		databaseErr  error
		storageErr   error
		expectedCode int
	}{
		{name: "healthy", expectedCode: http.StatusOK},
		{name: "database down", databaseErr: errors.New("db down"), expectedCode: http.StatusServiceUnavailable},
		{name: "storage down", storageErr: errors.New("storage down"), expectedCode: http.StatusServiceUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := fiber.New()
			NewHealthHandler(testPinger{err: test.databaseErr}, testPinger{err: test.storageErr}).Register(app)
			responseFromServer, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer responseFromServer.Body.Close()
			if responseFromServer.StatusCode != test.expectedCode {
				t.Fatalf("expected status %d, got %d", test.expectedCode, responseFromServer.StatusCode)
			}
		})
	}
}
