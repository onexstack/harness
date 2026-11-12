{{- $D := or .Job .MQ .MCP -}}
package options

import (
	{{- if .MCP }}
	"fmt"
	{{- end }}

	{{- if eq $D.AppFramework "onex" }}
	"github.com/onexstack/onexstack/pkg/app"
	{{- end }}
	genericoptions "github.com/onexstack/onexstack/pkg/options"
	{{- if .Job }}
	"github.com/onexstack/onexstack/pkg/watch"
	{{- end }}
	"github.com/spf13/pflag"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"

	"{{.M.ModuleName}}/internal/{{$D.Name}}"
)

{{- if .MCP }}
// validTransports is the set of MCP transports accepted by --mcp-transport.
var validTransports = map[string]bool{
    {{$D.Name}}.TransportStdio:          true,
    {{$D.Name}}.TransportSSE:            true,
    {{$D.Name}}.TransportStreamableHTTP: true,
}
{{- end }}

{{- if eq $D.AppFramework "onex" }}
// Ensure ServerOptions implements the app.FlagSetOptions interface.
var _ app.FlagSetOptions = (*ServerOptions)(nil)
{{- end }}

// ServerOptions contains the configuration options for the server.
type ServerOptions struct {
	{{- if .Job }}
	// WatchOptions contains the Watch configuration options.
	WatchOptions *watch.Options `json:"watch" mapstructure:"watch"`
	{{- else if .MQ }}
    {{- if eq .MQ.MQFramework "kafka"}}
    // KafkaOptions specifies whether to create a kafka client.
    KafkaOptions *genericoptions.KafkaOptions `json:"kafka" mapstructure:"kafka"`
    {{- end}}
    {{- if eq .MQ.MQFramework "nsq"}}
    // NSQOptions specifies the nsq connection options.
    NSQOptions *genericoptions.NSQOptions `json:"nsq" mapstructure:"nsq"`
    {{- end}}
    {{- if eq .MQ.MQFramework "rabbitmq"}}
    // RabbitMQOptions specifies the rabbitmq connection options.
    RabbitMQOptions *genericoptions.RabbitMQOptions `json:"rabbitmq" mapstructure:"rabbitmq"`
    {{- end}}
    // ObservabilityOptions contains the observability configuration options.
    ObservabilityOptions *genericoptions.ObservabilityOptions `json:"obs" mapstructure:"obs"`
	{{- else if .MCP }}
    // Transport selects the MCP wire transport: stdio, sse, or streamable-http.
    Transport string `json:"mcp-transport" mapstructure:"mcp-transport"`
    // Addr is the listen address used by the sse and streamable-http
    // transports. It is ignored when Transport is stdio.
    Addr string `json:"addr" mapstructure:"addr"`
	{{- end }}
	{{- if eq $D.StorageType "mariadb"}}
	// MySQLOptions contains the MySQL configuration options.
	MySQLOptions *genericoptions.MySQLOptions `json:"coredb" mapstructure:"coredb"`
	{{- end}}
	{{- if eq $D.StorageType "postgresql"}}
	// PostgreSQLOptions contains the PostgreSQL configuration options.
	PostgreSQLOptions *genericoptions.PostgreSQLOptions `json:"postgresql" mapstructure:"postgresql"`
	{{- end}}
	{{- if eq $D.StorageType "sqlite"}}
	// SQLiteOptions contains the SQLite configuration options.
	SQLiteOptions *genericoptions.SQLiteOptions `json:"sqlite" mapstructure:"sqlite"`
	{{- end}}
	{{- if eq $D.StorageType "redis"}}
	// RedisOptions contains the Redis configuration options.
	RedisOptions *genericoptions.RedisOptions `json:"redis" mapstructure:"redis"`
	{{- end}}
	{{- if eq $D.StorageType "mongo"}}
	// MongoOptions contains the MongoDB configuration options.
	MongoOptions *genericoptions.MongoOptions `json:"mongo" mapstructure:"mongo"`
	{{- end}}
	{{- if eq $D.StorageType "etcd"}}
	// EtcdOptions contains the Etcd configuration options.
	EtcdOptions *genericoptions.EtcdOptions `json:"etcd" mapstructure:"etcd"`
	{{- end}}
	{{- if $D.WithOTel}}
    // OTelOptions used to specify the otel options.
    OTelOptions *genericoptions.OTelOptions `json:"otel" mapstructure:"otel"`
	{{- else}}
    // SlogOptions used to specify the slog options.
    SlogOptions *genericoptions.SlogOptions `json:"slog" mapstructure:"slog"`
	{{- end }}
	{{- range $D.Clients }}
    // {{. | kind}}Options specifies whether to create a {{. | lowerkind}} client.
    {{. | kind}}Options *genericoptions.RestyOptions `json:"{{. | lowerkind}}" mapstructure:"{{. | lowerkind}}"`
	{{- end }}
}

// NewServerOptions creates a ServerOptions instance with default values.
func NewServerOptions() *ServerOptions {
	opts := &ServerOptions{
		{{- if .Job }}
		WatchOptions:  watch.NewOptions(),
		{{- else if .MQ }}
        ObservabilityOptions: genericoptions.NewObservabilityOptions(),
        {{- if eq .MQ.MQFramework "kafka"}}
        KafkaOptions:         genericoptions.NewKafkaOptions(),
        {{- end}}
        {{- if eq .MQ.MQFramework "nsq"}}
        NSQOptions:           genericoptions.NewNSQOptions(),
        {{- end}}
        {{- if eq .MQ.MQFramework "rabbitmq"}}
        RabbitMQOptions:      genericoptions.NewRabbitMQOptions(),
        {{- end}}
		{{- else if .MCP }}
        Transport:   {{$D.Name}}.TransportStdio,
        Addr:        ":8081",
		{{- end}}
		{{- if eq $D.StorageType "mariadb"}}
		MySQLOptions:      genericoptions.NewMySQLOptions(),
		{{- end}}
		{{- if eq $D.StorageType "postgresql"}}
		PostgreSQLOptions:      genericoptions.NewPostgreSQLOptions(),
		{{- end}}
		{{- if eq $D.StorageType "sqlite"}}
		SQLiteOptions:      genericoptions.NewSQLiteOptions(),
		{{- end}}
		{{- if eq $D.StorageType "redis"}}
		RedisOptions:      genericoptions.NewRedisOptions(),
		{{- end}}
		{{- if eq $D.StorageType "mongo"}}
		MongoOptions:      genericoptions.NewMongoOptions(),
		{{- end}}
		{{- if eq $D.StorageType "etcd"}}
		EtcdOptions:      genericoptions.NewEtcdOptions(),
		{{- end}}
		{{- if $D.WithOTel }}
		OTelOptions: genericoptions.NewOTelOptions(),
		{{- else}}
		SlogOptions: genericoptions.NewSlogOptions(),
		{{- end}}
		{{- range $D.Clients }}
		{{. | kind}}Options: genericoptions.NewRestyOptions(),
		{{- end}}
	}

	return opts
}

// AddFlags binds the options in ServerOptions to command-line flags.
func (o *ServerOptions) AddFlags(fs *pflag.FlagSet) {
	// Add command-line flags for sub-options.
	{{- if .Job }}
	o.WatchOptions.AddFlags(fs, "watch")
	{{- else if .MQ }}
    o.ObservabilityOptions.AddFlags(fs, "obs")
    {{- if eq .MQ.MQFramework "kafka"}}
    o.KafkaOptions.AddFlags(fs, "kafka")
    {{- end}}
    {{- if eq .MQ.MQFramework "nsq"}}
    o.NSQOptions.AddFlags(fs, "nsq")
    {{- end}}
    {{- if eq .MQ.MQFramework "rabbitmq"}}
    o.RabbitMQOptions.AddFlags(fs, "rabbitmq")
    {{- end}}
	{{- else if .MCP }}
    fs.StringVarP(&o.Transport, "mcp-transport", "t", o.Transport, "MCP transport to use: stdio, sse, or streamable-http.")
    fs.StringVar(&o.Addr, "addr", o.Addr, "Listen address for the sse and streamable-http transports (ignored for stdio).")
	{{- end}}
	{{- if eq $D.StorageType "mariadb"}}
	o.MySQLOptions.AddFlags(fs, "coredb")
	{{- end}}
	{{- if eq $D.StorageType "postgresql"}}
	o.PostgreSQLOptions.AddFlags(fs, "postgresql")
	{{- end}}
	{{- if eq $D.StorageType "sqlite"}}
	o.SQLiteOptions.AddFlags(fs, "sqlite")
	{{- end}}
	{{- if eq $D.StorageType "redis"}}
	o.RedisOptions.AddFlags(fs, "redis")
	{{- end}}
	{{- if eq $D.StorageType "mongo"}}
	o.MongoOptions.AddFlags(fs, "mongo")
	{{- end}}
	{{- if eq $D.StorageType "etcd"}}
	o.EtcdOptions.AddFlags(fs, "etcd")
	{{- end}}
    {{- if $D.WithOTel}}
	o.OTelOptions.AddFlags(fs, "otel")
    {{- else}}
	o.SlogOptions.AddFlags(fs, "slog")
    {{- end}}
	{{- range $D.Clients }}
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

	// Validate sub-options.
	{{- if .Job }}
	errs = append(errs, o.WatchOptions.Validate()...)
	{{- else if .MQ }}
    errs = append(errs, o.ObservabilityOptions.Validate()...)
    {{- if eq .MQ.MQFramework "kafka"}}
    errs = append(errs, o.KafkaOptions.Validate()...)
    {{- end}}
    {{- if eq .MQ.MQFramework "nsq"}}
    errs = append(errs, o.NSQOptions.Validate()...)
    {{- end}}
    {{- if eq .MQ.MQFramework "rabbitmq"}}
    errs = append(errs, o.RabbitMQOptions.Validate()...)
    {{- end}}
	{{- else if .MCP }}
    if !validTransports[o.Transport] {
        errs = append(errs, fmt.Errorf("invalid --mcp-transport %q: must be one of stdio, sse, streamable-http", o.Transport))
    }
	{{- end}}
	{{- if eq $D.StorageType "mariadb"}}
	errs = append(errs, o.MySQLOptions.Validate()...)
	{{- end}}
	{{- if eq $D.StorageType "postgresql"}}
	errs = append(errs, o.PostgreSQLOptions.Validate()...)
	{{- end}}
	{{- if eq $D.StorageType "sqlite"}}
	errs = append(errs, o.SQLiteOptions.Validate()...)
	{{- end}}
	{{- if eq $D.StorageType "redis"}}
	errs = append(errs, o.RedisOptions.Validate()...)
	{{- end}}
	{{- if eq $D.StorageType "mongo"}}
	errs = append(errs, o.MongoOptions.Validate()...)
	{{- end}}
	{{- if eq $D.StorageType "etcd"}}
	errs = append(errs, o.EtcdOptions.Validate()...)
	{{- end}}
	{{- if $D.WithOTel}}
	errs = append(errs, o.OTelOptions.Validate()...)
    {{- else}}
	errs = append(errs, o.SlogOptions.Validate()...)
    {{- end}}
	{{- range $D.Clients }}
	errs = append(errs, o.{{. | kind}}Options.Validate()...)
    {{- end}}

	// Aggregate all errors and return them.
	return utilerrors.NewAggregate(errs)
}

// Config builds an {{$D.Name}}.Config based on ServerOptions.
func (o *ServerOptions) Config() (*{{$D.Name}}.Config, error) {
	return &{{$D.Name}}.Config{
		{{- if .Job }}
		WatchOptions:  o.WatchOptions,
		{{- else if .MQ }}
        ObservabilityOptions: o.ObservabilityOptions,
        {{- if eq .MQ.MQFramework "kafka"}}
        KafkaOptions:         o.KafkaOptions,
        {{- end}}
        {{- if eq .MQ.MQFramework "nsq"}}
        NSQOptions:           o.NSQOptions,
        {{- end}}
        {{- if eq .MQ.MQFramework "rabbitmq"}}
        RabbitMQOptions:      o.RabbitMQOptions,
        {{- end}}
		{{- else if .MCP }}
        Transport: o.Transport,
        Addr:      o.Addr,
		{{- end}}
		{{- if eq $D.StorageType "mariadb"}}
		MySQLOptions:      o.MySQLOptions,
		{{- end}}
		{{- if eq $D.StorageType "postgresql"}}
		PostgreSQLOptions:      o.PostgreSQLOptions,
		{{- end}}
		{{- if eq $D.StorageType "sqlite"}}
		SQLiteOptions:      o.SQLiteOptions,
		{{- end}}
		{{- if eq $D.StorageType "redis"}}
		RedisOptions:      o.RedisOptions,
		{{- end}}
		{{- if eq $D.StorageType "mongo"}}
		MongoOptions:      o.MongoOptions,
		{{- end}}
		{{- if eq $D.StorageType "etcd"}}
		EtcdOptions:      o.EtcdOptions,
		{{- end}}
		{{- range $D.Clients }}
		{{. | kind}}Options: o.{{. | kind}}Options,
		{{- end}}
	}, nil
}
