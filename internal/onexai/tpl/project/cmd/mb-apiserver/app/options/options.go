package options

import (
	{{- if isRPC .Web.WebFramework }}
	{{- if .Web.WithOTel}}
	"fmt"
    {{- end}}
    {{- end}}

	{{- if .Web.WithUser}}
    "time"
    "errors"
    {{- end}}
	{{- if ne .Web.ServiceRegistry "none" }}
    "net"
    "strconv"
    {{- end}}
	{{- if eq .Web.AppFramework "onex" }}
	"github.com/onexstack/onexstack/pkg/app"
	{{- end }}
	genericoptions "github.com/onexstack/onexstack/pkg/options"
	"github.com/spf13/pflag"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}"
)

{{- if eq .Web.AppFramework "onex" }}

// Ensure ServerOptions implements the app.FlagSetOptions interface.
var _ app.FlagSetOptions = (*ServerOptions)(nil)
{{- end }}

// ServerOptions contains the configuration options for the server.
type ServerOptions struct {
	{{- if .Web.WithUser}}
    // JWTKey 定义 JWT 密钥.
    JWTKey string `json:"jwt-key" mapstructure:"jwt-key"`
    // Expiration 定义 JWT Token 的过期时间.
    Expiration time.Duration `json:"expiration" mapstructure:"expiration"`
    {{- end}}
   	// SecureServingOptions contains the TLS configuration options.
    SecureServingOptions *genericoptions.SecureServingOptions `json:"secure" mapstructure:"secure"`
	{{- if hasHTTP .Web.WebFramework }}
   	// InsecureServingOptions contains the HTTP configuration options.
    InsecureServingOptions *genericoptions.InsecureServingOptions `json:"insecure" mapstructure:"insecure"`
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	// GRPCOptions contains the gRPC configuration options.
	GRPCOptions *genericoptions.GRPCOptions `json:"grpc" mapstructure:"grpc"`
	{{- end}}
	{{- if eq .Web.StorageType "mariadb"}}
	// MySQLOptions contains the MySQL configuration options.
	MySQLOptions *genericoptions.MySQLOptions `json:"coredb" mapstructure:"coredb"`
	{{- end}}
	{{- if eq .Web.StorageType "postgresql"}}
	// PostgreSQLOptions contains the PostgreSQL configuration options.
	PostgreSQLOptions *genericoptions.PostgreSQLOptions `json:"postgresql" mapstructure:"postgresql"`
	{{- end}}
	{{- if eq .Web.StorageType "sqlite"}}
	// SQLiteOptions contains the SQLite configuration options.
	SQLiteOptions *genericoptions.SQLiteOptions `json:"sqlite" mapstructure:"sqlite"`
	{{- end}}
	{{- if eq .Web.StorageType "redis"}}
	// RedisOptions contains the Redis configuration options.
	RedisOptions *genericoptions.RedisOptions `json:"redis" mapstructure:"redis"`
	{{- end}}
	{{- if eq .Web.StorageType "mongo"}}
	// MongoOptions contains the MongoDB configuration options.
	MongoOptions *genericoptions.MongoOptions `json:"mongo" mapstructure:"mongo"`
	{{- end}}
	{{- if eq .Web.StorageType "etcd"}}
	// EtcdOptions contains the Etcd configuration options.
	EtcdOptions *genericoptions.EtcdOptions `json:"etcd" mapstructure:"etcd"`
	{{- end}}
	{{- if eq .Web.ServiceRegistry "polaris" }}
	// PolarisOptions used to specify the polaris options.
    PolarisOptions *genericoptions.PolarisOptions `json:"polaris" mapstructure:"polaris"`
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	// {{ registryKind .Web.ServiceRegistry }}Options contains the {{ .Web.ServiceRegistry }} registry options.
    {{ registryKind .Web.ServiceRegistry }}Options *genericoptions.{{ registryKind .Web.ServiceRegistry }}Options `json:"{{ .Web.ServiceRegistry }}" mapstructure:"{{ .Web.ServiceRegistry }}"`
	{{- end}}
	{{- if .Web.WithOTel}}
    // OTelOptions used to specify the otel options.
    OTelOptions *genericoptions.OTelOptions `json:"otel" mapstructure:"otel"`
	{{- if isRPC .Web.WebFramework }}
    // MetricsAddr specifies the address for Prometheus metrics endpoint.
    MetricsAddr string `json:"metrics-addr" mapstructure:"metrics-addr"`
	{{- end}}
	{{- else}}
    // SlogOptions used to specify the slog options.
    SlogOptions *genericoptions.SlogOptions `json:"slog" mapstructure:"slog"`
	{{- end }}
	{{- range .Web.Clients }}
    // {{. | kind}}Options specifies whether to create a {{. | lowerkind}} client.
    {{. | kind}}Options *genericoptions.RestyOptions `json:"{{. | lowerkind}}" mapstructure:"{{. | lowerkind}}"`
	{{- end }}
}

// NewServerOptions creates a ServerOptions instance with default values.
func NewServerOptions() *ServerOptions {
	opts := &ServerOptions{
	    {{- if .Web.WithUser}}
        JWTKey:            "",
        Expiration:        2 * time.Hour,
		{{- end}}
		SecureServingOptions:      genericoptions.NewSecureServingOptions(),
		{{- if hasHTTP .Web.WebFramework }}
		InsecureServingOptions:    genericoptions.NewInsecureServingOptions(),
		{{- end}}
		{{- if isRPC .Web.WebFramework }}
		GRPCOptions:       genericoptions.NewGRPCOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "mariadb"}}
		MySQLOptions:      genericoptions.NewMySQLOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "postgresql"}}
		PostgreSQLOptions:      genericoptions.NewPostgreSQLOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "sqlite"}}
		SQLiteOptions:      genericoptions.NewSQLiteOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "redis"}}
		RedisOptions:      genericoptions.NewRedisOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "mongo"}}
		MongoOptions:      genericoptions.NewMongoOptions(),
		{{- end}}
		{{- if eq .Web.StorageType "etcd"}}
		EtcdOptions:      genericoptions.NewEtcdOptions(),
		{{- end}}
	    {{- if eq .Web.ServiceRegistry "polaris" }}
		PolarisOptions: genericoptions.NewPolarisOptions(),
		{{- end}}
		{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
		{{ registryKind .Web.ServiceRegistry }}Options: genericoptions.New{{ registryKind .Web.ServiceRegistry }}Options(),
		{{- end}}
		{{- if .Web.WithOTel }}
		OTelOptions: genericoptions.NewOTelOptions(),
		{{- if isRPC .Web.WebFramework }}
    	MetricsAddr: "0.0.0.0:29090",
		{{- end}}
		{{- else}}
		SlogOptions: genericoptions.NewSlogOptions(),
		{{- end}}
		{{- range .Web.Clients }}
		{{. | kind}}Options: genericoptions.NewRestyOptions(),
		{{- end}}
	}
	{{- if hasHTTP .Web.WebFramework }}
	opts.InsecureServingOptions.Addr = ":8080"
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	opts.GRPCOptions.Addr = ":9090"
	{{- end}}

	{{- if eq .Web.ServiceRegistry "polaris" }}
	// If enable polaris register
	{{- if hasHTTP .Web.WebFramework }}
	_, port, _:= net.SplitHostPort(opts.InsecureServingOptions.Addr)
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	_, port, _:= net.SplitHostPort(opts.GRPCOptions.Addr)
	{{- end}}
	intPort, _ := strconv.Atoi(port)
	opts.PolarisOptions.Provider.Port = intPort
	{{- end}}

	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	// If enable {{ .Web.ServiceRegistry }} register
	{{- if hasHTTP .Web.WebFramework }}
	_, port, _:= net.SplitHostPort(opts.InsecureServingOptions.Addr)
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	_, port, _:= net.SplitHostPort(opts.GRPCOptions.Addr)
	{{- end}}
	intPort, _ := strconv.Atoi(port)
	opts.{{ registryKind .Web.ServiceRegistry }}Options.ServiceName = "{{ .Web.BinaryName }}"
	opts.{{ registryKind .Web.ServiceRegistry }}Options.Port = intPort
	{{- if isRPC .Web.WebFramework }}
	opts.{{ registryKind .Web.ServiceRegistry }}Options.EndpointScheme = "grpc"
	{{- end}}
	{{- end}}

	return opts
}

// AddFlags binds the options in ServerOptions to command-line flags.
func (o *ServerOptions) AddFlags(fs *pflag.FlagSet) {
	{{- if .Web.WithUser}}
    fs.StringVar(&o.JWTKey, "jwt-key", o.JWTKey, "JWT signing key. Must be at least 6 characters long.")
    // 绑定 JWT Token 的过期时间选项到命令行标志。
    // 参数名称为 `--expiration`，默认值为 o.Expiration
    fs.DurationVar(&o.Expiration, "expiration", o.Expiration, "The expiration duration of JWT tokens.")
	{{- end}}
	// Add command-line flags for sub-options.
	o.SecureServingOptions.AddFlags(fs, "secure")
	{{- if hasHTTP .Web.WebFramework }}
    o.InsecureServingOptions.AddFlags(fs, "insecure")
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	o.GRPCOptions.AddFlags(fs, "grpc")
	{{- end}}
	{{- if eq .Web.StorageType "mariadb"}}
	o.MySQLOptions.AddFlags(fs, "coredb")
	{{- end}}
	{{- if eq .Web.StorageType "postgresql"}}
	o.PostgreSQLOptions.AddFlags(fs, "postgresql")
	{{- end}}
	{{- if eq .Web.StorageType "sqlite"}}
	o.SQLiteOptions.AddFlags(fs, "sqlite")
	{{- end}}
	{{- if eq .Web.StorageType "redis"}}
	o.RedisOptions.AddFlags(fs, "redis")
	{{- end}}
	{{- if eq .Web.StorageType "mongo"}}
	o.MongoOptions.AddFlags(fs, "mongo")
	{{- end}}
	{{- if eq .Web.StorageType "etcd"}}
	o.EtcdOptions.AddFlags(fs, "etcd")
	{{- end}}
	{{- if eq .Web.ServiceRegistry "polaris" }}
	o.PolarisOptions.AddFlags(fs, "polaris")
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	o.{{ registryKind .Web.ServiceRegistry }}Options.AddFlags(fs, "{{ .Web.ServiceRegistry }}")
	{{- end}}
    {{- if .Web.WithOTel}}
	o.OTelOptions.AddFlags(fs, "otel")
	{{- if isRPC .Web.WebFramework }}
	fs.StringVar(&o.MetricsAddr, "metrics-addr", o.MetricsAddr, "The address to expose the Prometheus /metrics endpoint.")
    {{- end}}
    {{- else}}
	o.SlogOptions.AddFlags(fs, "slog")
    {{- end}}
	{{- range .Web.Clients }}
	o.{{. | kind}}Options.AddFlags(fs, "{{. | lowerkind}}")
    {{- end}}
}

// Complete completes all the required options.
func (o *ServerOptions) Complete() error {
	// TODO: Add the completion logic if needed.
    return nil
}

// Validate checks whether the options in ServerOptions are valid.
func (o *ServerOptions) Validate() error {
	errs := []error{}

	{{- if .Web.WithUser}}
    // 校验 JWTKey 长度
    if len(o.JWTKey) < 6 {
        errs = append(errs, errors.New("JWTKey must be at least 6 characters long"))
    }
	{{- end}}

	// Validate sub-options.
	errs = append(errs, o.SecureServingOptions.Validate()...)
	{{- if hasHTTP .Web.WebFramework }}
	errs = append(errs, o.InsecureServingOptions.Validate()...)
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	errs = append(errs, o.GRPCOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "mariadb"}}
	errs = append(errs, o.MySQLOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "postgresql"}}
	errs = append(errs, o.PostgreSQLOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "sqlite"}}
	errs = append(errs, o.SQLiteOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "redis"}}
	errs = append(errs, o.RedisOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "mongo"}}
	errs = append(errs, o.MongoOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.StorageType "etcd"}}
	errs = append(errs, o.EtcdOptions.Validate()...)
	{{- end}}
	{{- if eq .Web.ServiceRegistry "polaris" }}
	errs = append(errs, o.PolarisOptions.Validate()...)
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	errs = append(errs, o.{{ registryKind .Web.ServiceRegistry }}Options.Validate()...)
	{{- end}}
	{{- if .Web.WithOTel}}
	errs = append(errs, o.OTelOptions.Validate()...)
	{{- if isRPC .Web.WebFramework }}
    // Validate metrics address format.
    if o.MetricsAddr == "" {
        errs = append(errs, fmt.Errorf("metrics-addr cannot be empty"))
    }
    {{- end}}
    {{- else}}

	errs = append(errs, o.SlogOptions.Validate()...)
    {{- end}}
	{{- range .Web.Clients }}
	errs = append(errs, o.{{. | kind}}Options.Validate()...)
    {{- end}}

	// Aggregate all errors and return them.
	return utilerrors.NewAggregate(errs)
}

// Config builds an {{.Web.Name}}.Config based on ServerOptions.
func (o *ServerOptions) Config() (*{{.Web.Name}}.Config, error) {
	return &{{.Web.Name}}.Config{
	    {{- if .Web.WithUser}}
        JWTKey:            o.JWTKey,
        Expiration:        o.Expiration,
	    {{- end}}
	    SecureServingOptions:   o.SecureServingOptions,
		{{- if hasHTTP .Web.WebFramework }}
        InsecureServingOptions: o.InsecureServingOptions,
		{{- end}}
		{{- if isRPC .Web.WebFramework }}
		GRPCOptions:       o.GRPCOptions,
		{{- end}}
		{{- if eq .Web.StorageType "mariadb"}}
		MySQLOptions:      o.MySQLOptions,
		{{- end}}
		{{- if eq .Web.StorageType "postgresql"}}
		PostgreSQLOptions:      o.PostgreSQLOptions,
		{{- end}}
		{{- if eq .Web.StorageType "sqlite"}}
		SQLiteOptions:      o.SQLiteOptions,
		{{- end}}
		{{- if eq .Web.StorageType "redis"}}
		RedisOptions:      o.RedisOptions,
		{{- end}}
		{{- if eq .Web.StorageType "mongo"}}
		MongoOptions:      o.MongoOptions,
		{{- end}}
		{{- if eq .Web.StorageType "etcd"}}
		EtcdOptions:      o.EtcdOptions,
		{{- end}}
		{{- if eq .Web.ServiceRegistry "polaris" }}
	    PolarisOptions: o.PolarisOptions,
		{{- end}}
		{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	    {{ registryKind .Web.ServiceRegistry }}Options: o.{{ registryKind .Web.ServiceRegistry }}Options,
		{{- end}}
		{{- if isRPC .Web.WebFramework }}
		{{- if .Web.WithOTel}}
		MetricsAddr: o.MetricsAddr,
		{{- end}}
		{{- end}}
		{{- range .Web.Clients }}
		{{. | kind}}Options: o.{{. | kind}}Options,
		{{- end}}
	}, nil
}
