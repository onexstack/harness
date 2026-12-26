{{- /* Wire provider set for the {{.Web.Name}} server. */ -}}
package {{.Web.Name}}

import (
	"context"
	{{- if .Web.WithPreloader }}
	"log/slog"
	"time"
	{{- end }}

	"github.com/onexstack/onexstack/pkg/server"
	{{- if .Web.WithUser }}
	"github.com/onexstack/onexstack/pkg/store/where"
	{{- end }}
	"gorm.io/gorm"

	{{- if .Web.WithPreloader }}
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/asyncstore"
	{{- end }}
	{{- range .Web.Clients }}
	"{{$.M.ModuleName}}/internal/{{$.Web.Name}}/pkg/clientset/typed/{{. | lowerkind}}"
	{{- end }}
	{{- if .Web.WithUser }}
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/model"
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/store"
	{{- end }}
)

{{- if .Web.WithUser }}
// UserRetriever defines a user data retriever. It is used to get user information.
type UserRetriever struct {
    store store.IStore
}

// GetUser retrieves user information by user ID.
func (r *UserRetriever) GetUser(ctx context.Context, userID string) (*model.UserM, error) {
    return r.store.User().Get(ctx, where.F("user_id", userID))
}
{{- end }}

// ProvideDB provides a database instance based on the configuration.
func ProvideDB(cfg *Config) (*gorm.DB, error) {
	return cfg.NewDB()
}

{{- range .Web.Clients }}
// Provide{{. | kind}}Client creates and returns a {{. | lowerkind}} client instance using the provided configuration.
func Provide{{. | kind}}Client(cfg *Config) {{. | lowerkind}}.Interface {
    return {{. | lowerkind}}.NewForConfig(cfg.{{. | kind}}Options)
}
{{- end }}

{{- if .Web.WithPreloader }}
// ProvideAStore creates and returns an asynchronous store factory.
func ProvideAStore(ctx context.Context) (asyncstore.Factory, error) {
	return asyncstore.NewStore(ctx, 30*time.Minute)
}
{{- end }}

// NewDependencies initializes all components that need to be started but are not directly stored.
// This is typically used for side-effects or warming up caches.
func NewDependencies(ctx context.Context{{- if .Web.WithPreloader }}, factory asyncstore.Factory{{- end -}}) *Dependencies {
	{{- if .Web.WithPreloader }}
	// Simulate cache warmup or check through the injected factory.
	fakeItem, ok := factory.Fake().Get("fixed-item-001")
	if !ok {
		slog.WarnContext(ctx, "fake cache warmup item is missing", "item", "fixed-item-001")
		return &Dependencies{}
	}
	slog.DebugContext(ctx, "successfully retrieved fake cache data", "data", fakeItem.String())
	{{- end }}

	return &Dependencies{}
}

// NewWebServer creates and returns a new web server instance using the provided server configuration.
func NewWebServer(serverConfig *ServerConfig) (server.Server, error) {
	{{- if or (eq .Web.WebFramework "grpc") (eq .Web.WebFramework "grpc-gateway") }}
	{{- if eq .Web.ServiceRegistry "polaris" }}
    return serverConfig.NewPolarisServer()
	{{- else }}
    return serverConfig.NewGRPCServer()
	{{- end }}
	{{- else }}
    return serverConfig.{{serverCtor .Web.WebFramework}}()
	{{- end -}}
}
