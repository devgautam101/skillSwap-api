package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"go.yaml.in/yaml/v3"
)

func TestSwaggerRoutesServeUIAndOpenAPISpec(t *testing.T) {
	app := fiber.New()
	RegisterSwagger(app)

	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{path: "/swagger", contentType: "text/html", contains: "/openapi.yaml"},
		{path: "/openapi.yaml", contentType: "application/yaml", contains: "/api/v1/admin/audit-logs:"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response, err := app.Test(httptest.NewRequest(http.MethodGet, test.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
			}
			if contentType := response.Header.Get("Content-Type"); !strings.Contains(contentType, test.contentType) {
				t.Fatalf("Content-Type = %q, want it to contain %q", contentType, test.contentType)
			}
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), test.contains) {
				t.Fatalf("response does not contain %q", test.contains)
			}
		})
	}
}

func TestOpenAPISpecDocumentsEveryEndpoint(t *testing.T) {
	var document struct {
		OpenAPI string                    `yaml:"openapi"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(openAPISpec, &document); err != nil {
		t.Fatalf("parse OpenAPI spec: %v", err)
	}
	if document.OpenAPI != "3.0.3" {
		t.Fatalf("OpenAPI version = %q, want 3.0.3", document.OpenAPI)
	}

	operations := 0
	for _, pathItem := range document.Paths {
		for method := range pathItem {
			switch method {
			case "get", "post", "put", "patch", "delete":
				operations++
			}
		}
	}
	if operations != 68 {
		t.Fatalf("documented operations = %d, want all 68 registered endpoints", operations)
	}
}
