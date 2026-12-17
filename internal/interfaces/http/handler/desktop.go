package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	app "signweb/internal/application/checkin"
)

type desktopSessionKey struct{}

// NewDesktop creates a passwordless API for the in-process Wails asset server.
// It must not be attached to a TCP listener. Trust is granted by this Go wrapper,
// never by an HTTP header, URL parameter, browser storage value or JWT.
func NewDesktop(service *app.Service, logger *slog.Logger) (http.Handler, error) {
	if service == nil || logger == nil {
		return nil, errors.New("missing desktop API dependency")
	}
	h := &Handler{service: service, logger: logger, desktop: true}
	routes := h.Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), desktopSessionKey{}, h)
		routes.ServeHTTP(w, r.WithContext(ctx))
	}), nil
}
