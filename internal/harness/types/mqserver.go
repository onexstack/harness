package types

import (
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/known"
)

// MQServer describes a mq server component to generate (HTTP/gRPC/etc).
type MQServer struct {
	// BinaryName is the CLI binary name (e.g., "mb-mqserver").
	BinaryName string `yaml:"binaryName"`
	// MQFramework selects the framework (e.g., gin, grpc).
	MQFramework string `yaml:"mqFramework"`
	// StorageType selects backing storage (e.g., memory, mysql).
	StorageType string `yaml:"storageType"`
	// Feature flags
	WithOTel      bool     `yaml:"withOTel,omitempty"`
	WithPreloader bool     `yaml:"withPreloader,omitempty"`
	Clients       []string `yaml:"clients,omitempty"`
	// AppFramework selects the command entry-point style: "onex" (pkg/app) or "cobra".
	AppFramework string `yaml:"appFramework,omitempty"`

	// Computed/derived fields (not serialized).
	ServerGen `yaml:"-"`
}

// Complete populates derived fields and sensible defaults.
func (mq *MQServer) Complete(proj *Project) *MQServer {
	mq.ServerGen = NewServerGen(proj, mq.BinaryName)

	// Default app entry-point framework to the onexstack pkg/app framework.
	if mq.AppFramework == "" {
		mq.AppFramework = known.AppFrameworkOneX
	}

	return mq
}

// GetClients returns the client kinds configured for this component.
func (mq *MQServer) GetClients() []string {
	return mq.Clients
}

// Pairs returns a map of destination relative paths to template paths.
// It drives file generation for this component.
func (mq *MQServer) Pairs() map[string]string {
	// Local shortcuts to reduce repetition.
	apiDir := filepath.Join("pkg/api", mq.Name, mq.Proj.M.APIVersion)
	internalPkg := mq.Proj.InternalPkg()
	baseDir := mq.BaseDir()
	handlerDir := mq.HandlerDir()
	storeDir := mq.StoreDir()
	modelDir := mq.ModelDir()
	bizDir := mq.BizDir()
	pkgDir := mq.PkgDir()

	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	// Common command and component scaffolding.
	serverTpl, mainTpl := AppCommandTemplates(mq.AppFramework)
	add(filepath.Join("cmd", mq.BinaryName, "main.go"), mainTpl)
	add(filepath.Join("cmd", mq.BinaryName, "app/server.go"), serverTpl)
	add(filepath.Join("cmd", mq.BinaryName, "app/options/options.go"), "project/cmd/mb-mqserver/app/options/options.go")

	add(filepath.Join(mq.Proj.Configs(), mq.BinaryName+".yaml"), "project/configs/mb-mqserver.yaml")

	add(filepath.Join(modelDir, "fake.go"), "project/internal/mqserver/model/fake.go")

	// Core internal packages reused across frameworks.
	add(filepath.Join(storeDir, "doc.go"), "project/internal/mqserver/store/doc.go")
	add(filepath.Join(storeDir, "store.go"), "project/internal/mqserver/store/store.go")
	add(filepath.Join(storeDir, "fake.go"), "project/internal/mqserver/store/fake.go")
	add(filepath.Join(storeDir, "README.md"), "project/internal/mqserver/store/README.md")

	add(filepath.Join(bizDir, "biz.go"), "project/internal/mqserver/biz/biz.go")
	add(filepath.Join(bizDir, "doc.go"), "project/internal/mqserver/biz/doc.go")
	add(filepath.Join(bizDir, "README.md"), "project/internal/mqserver/biz/README.md")

	add(filepath.Join(mq.PkgDir(), "validation/validation.go"), "project/internal/mqserver/pkg/validation/validation.go")

	// Framework-specific engine scaffolding. The consumer engine lives under
	// internal/pkg/<framework> and is selected by the MQ framework.
	switch mq.MQFramework {
	case known.MQFrameworkNSQ:
		add(filepath.Join(internalPkg, "nsq/nsq.go"), "project/internal/pkg/nsq/nsq.go")
	case known.MQFrameworkRabbitMQ:
		add(filepath.Join(internalPkg, "rabbitmq/rabbitmq.go"), "project/internal/pkg/rabbitmq/rabbitmq.go")
	default:
		add(filepath.Join(internalPkg, "kafka/kafka.go"), "project/internal/pkg/kafka/kafka.go")
	}

	add(filepath.Join(baseDir, "server.go"), "project/internal/mqserver/server.go")
	add(filepath.Join(baseDir, "provider.go"), "project/internal/mqserver/provider.go")
	add(filepath.Join(baseDir, "wire.go"), "project/internal/mqserver/wire.go")
	add(filepath.Join(baseDir, "wire_gen.go"), "project/internal/mqserver/wire_gen.go")

	// Default proto for examples.
	add(filepath.Join(apiDir, "example.proto"), "project/pkg/api/mqserver/v1/example.proto")

	AddGenericPackages(pairs, internalPkg)
	GenerateKubernetesManifests(pairs, mq.Proj.Metadata, mq.BinaryName)

	if mq.WithOTel {
		add(filepath.Join(pkgDir, "metrics/metrics.go"), "project/internal/mqserver/pkg/metrics/metrics.go")
	}

	if mq.WithPreloader {
		add(filepath.Join(pkgDir, "asyncstore/asyncstore.go"), "project/internal/mqserver/pkg/asyncstore/asyncstore.go")
		add(filepath.Join(pkgDir, "asyncstore/fake_store.go"), "project/internal/mqserver/pkg/asyncstore/fake_store.go")
		add(filepath.Join(apiDir, "fake.proto"), "project/pkg/api/mqserver/v1/fake.proto")
	}

	// Framework-specific scaffolding. The server constructor and handler wiring
	// are selected by the MQ framework.
	switch mq.MQFramework {
	case known.MQFrameworkNSQ:
		add(filepath.Join(baseDir, "mqserver.go"), "project/internal/mqserver/nsqserver.go")
		add(filepath.Join(handlerDir, "handler.go"), "project/internal/mqserver/handler/nsq/handler.go")
	case known.MQFrameworkRabbitMQ:
		add(filepath.Join(baseDir, "mqserver.go"), "project/internal/mqserver/rabbitmqserver.go")
		add(filepath.Join(handlerDir, "handler.go"), "project/internal/mqserver/handler/rabbitmq/handler.go")
	default:
		add(filepath.Join(baseDir, "mqserver.go"), "project/internal/mqserver/kafkaserver.go")
		add(filepath.Join(handlerDir, "handler.go"), "project/internal/mqserver/handler/kafka/handler.go")
	}

	if len(mq.Clients) > 0 {
		add(filepath.Join(mq.PkgDir(), "clientset/clientset.go"), "project/internal/mqserver/pkg/clientset/clientset.go")
	}

	// Ensure api dir exists in VCS.
	add(filepath.Join("api/.keep"), "keep.tpl")

	return pairs
}
