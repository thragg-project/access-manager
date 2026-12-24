// Command docs serves the OpenAPI sources locally without a running API or database.
package main

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	swaggerFiles "github.com/swaggo/files/v2"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(swaggerFiles.FS))
	for _, name := range []string{"openapi.yml", "internal.yml"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/yaml")
			http.ServeFile(w, r, "api/"+name)
		})
	}
	mux.HandleFunc("GET /swagger-initializer.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = io.WriteString(w, `
window.ui = SwaggerUIBundle({
  dom_id: '#swagger-ui',
  urls: [
    {name: '/api/v1', url: '/openapi.yml'},
    {name: '/internal/v1', url: '/internal.yml'}
  ],
  presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
  layout: 'StandaloneLayout',
  validatorUrl: null,
  supportedSubmitMethods: []
})
`)
	})
	srv := &http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("OpenAPI documentation", slog.String("url", "http://"+srv.Addr))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("serve documentation", slog.Any("error", err))
		os.Exit(1)
	}
}
