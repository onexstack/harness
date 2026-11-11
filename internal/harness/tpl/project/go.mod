module {{.M.ModuleName}}

require (
    gorm.io/plugin/dbresolver v1.6.2
    github.com/onexstack/onexstack v1.0.7
{{- if or (hasRESTSDK .WebServers) (hasOneXMesh .WebServers) }}
    github.com/onexstack/onexmesh v0.0.5
{{- end }}
    // Pin the otel family to the version line supported by onexstack v1.0.6.
    // pkg/otelslog uses the otel/log v0.14 API; log v0.22+ switched to
    // attribute.Value, and otel v1.47+ reintroduces an import cycle with log v0.14.
    // Remove these pins once onexstack migrates to otel/log v1.x.
    go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin v0.70.0
    go.opentelemetry.io/otel v1.46.0
    go.opentelemetry.io/otel/metric v1.46.0
    go.opentelemetry.io/otel/trace v1.46.0
    go.opentelemetry.io/otel/log v0.14.0
)

replace google.golang.org/grpc => google.golang.org/grpc v1.64.0 // To compatible with polarismesh/grpc-go-polaris
