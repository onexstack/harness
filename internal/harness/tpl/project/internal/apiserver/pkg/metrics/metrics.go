{{- $D := or .Web .MQ .Job .MCP -}}
package metrics

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metrics holds the OpenTelemetry instruments for capturing application metrics.
type Metrics struct {
	Meter                     metric.Meter
	RESTResourceCreateCounter metric.Int64Counter
	RESTResourceGetCounter    metric.Int64Counter
	RESTResourceUpdateCounter metric.Int64Counter
	RESTResourceDeleteCounter metric.Int64Counter
	RESTResourceListCounter   metric.Int64Counter
}

var (
	// M is the global metrics instance.
	M *Metrics
	// once ensures the initialization logic runs only once.
	once sync.Once
)

// Init initializes the global metrics instance using the singleton pattern.
func Init(scope string) error {
	once.Do(func() {
		meter := otel.Meter(scope)

		// Define custom metrics.
    	createCounter, _ := meter.Int64Counter(
        	"{{.M.ProjectName | underscore}}_{{$D.Name}}_resources_created_total",
        	metric.WithDescription("Total number of REST resource create requests"),
    	)

    	getCount, _ := meter.Int64Counter(
        	"{{.M.ProjectName | underscore}}_{{$D.Name}}_resources_retrieved_total",
        	metric.WithDescription("Total number of REST resource get requests"),
    	)

    	updateCounter, _ := meter.Int64Counter(
        	"{{.M.ProjectName | underscore}}_{{$D.Name}}_resources_updated_total",
        	metric.WithDescription("Total number of REST resource update requests"),
    	)

    	deleteCounter, _ := meter.Int64Counter(
        	"{{.M.ProjectName | underscore}}_{{$D.Name}}_resources_deleted_total",
        	metric.WithDescription("Total number of REST resource delete requests"),
    	)

    	listCounter, _ := meter.Int64Counter(
        	"{{.M.ProjectName | underscore}}_{{$D.Name}}_resources_listed_total",
        	metric.WithDescription("Total number of REST resource list requests"),
    	)

		// Assign the global singleton.
		M = &Metrics{
			Meter:                     meter,
			RESTResourceCreateCounter: createCounter,
			RESTResourceGetCounter:    getCount,
			RESTResourceUpdateCounter: updateCounter,
			RESTResourceDeleteCounter: deleteCounter,
			RESTResourceListCounter:   listCounter,
		}
	})

	return nil
}

func recordResource(ctx context.Context, counter metric.Int64Counter, resource string) {
	attrs := []attribute.KeyValue{attribute.String("resource", resource)}
	counter.Add(ctx, 1, metric.WithAttributes(attrs...))
}

// RecordResourceCreate increments the counter for a resource creation operation.
func (m *Metrics) RecordResourceCreate(ctx context.Context, resource string) {
	recordResource(ctx, m.RESTResourceCreateCounter, resource)
}

// RecordResourceGet increments the counter for a resource retrieval operation.
func (m *Metrics) RecordResourceGet(ctx context.Context, resource string) {
	recordResource(ctx, m.RESTResourceGetCounter, resource)
}

// RecordResourceUpdate increments the counter for a resource update operation.
func (m *Metrics) RecordResourceUpdate(ctx context.Context, resource string) {
	recordResource(ctx, m.RESTResourceUpdateCounter, resource)
}

// RecordResourceDelete increments the counter for a resource deletion operation.
func (m *Metrics) RecordResourceDelete(ctx context.Context, resource string) {
	recordResource(ctx, m.RESTResourceDeleteCounter, resource)
}

// RecordResourceList increments the counter for a resource list operation.
func (m *Metrics) RecordResourceList(ctx context.Context, resource string) {
	recordResource(ctx, m.RESTResourceListCounter, resource)
}
