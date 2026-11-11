package known

import "strings"

// Web framework identifiers used across the project (YAML/config values).
const (
	// Gin HTTP framework.
	WebFrameworkGin = "gin"
	// gRPC server framework.
	WebFrameworkGRPC = "grpc"
	// gRPC-Gateway (HTTP ↔ gRPC proxy).
	WebFrameworkGRPCGateway = "grpc-gateway"
	// Kratos microservice framework.
	WebFrameworkKratos = "kratos"
	// Go-Zero microservice framework.
	WebFrameworkGoZero = "go-zero"
	// Kitex RPC framework.
	WebFrameworkKitex = "kitex"
	// Hertz high-performance HTTP framework.
	WebFrameworkHertz = "hertz"
	// Fiber Express-inspired web framework.
	WebFrameworkFiber = "fiber"
	// Echo high-performance, minimalist web framework.
	WebFrameworkEcho = "echo"
	// Iris expressive web framework.
	WebFrameworkIris = "iris"
	// OneX framework (project-specific).
	WebFrameworkOneX = "onex"
	// OneXMesh service mesh framework (service discovery + resilience).
	WebFrameworkOneXMesh = "onexmesh"
)

// Supported message queue frameworks.
const (
	// Kafka distributed streaming platform.
	MQFrameworkKafka = "kafka"
	// RabbitMQ AMQP message broker.
	MQFrameworkRabbitMQ = "rabbitmq"
	// NSQ realtime distributed messaging platform.
	MQFrameworkNSQ = "nsq"
)

// Deployment modes for releases and runtime.
const (
	DeploymentModeNone       = "none"
	DeploymentModeSystemd    = "systemd"
	DeploymentModeDocker     = "docker"
	DeploymentModeKubernetes = "kubernetes"
)

// Supported storage backends.
const (
	StorageTypeMemory     = "memory"
	StorageTypeMariaDB    = "mariadb"
	StorageTypeMySQL      = "mysql"
	StorageTypePostgreSQL = "postgresql"
	StorageTypeSQLite     = "sqlite"
	StorageTypeRedis      = "redis"
	StorageTypeMongo      = "mongo"
	StorageTypeEtcd       = "etcd"
)

// Scaffold/application style presets.
const (
	AppStyleOneX       = "onex"
	AppStyleKubernetes = "kubernetes"
)

// Application command entry-point frameworks.
const (
	// AppFrameworkOneX uses the onexstack pkg/app application framework.
	AppFrameworkOneX = "onex"
	// AppFrameworkCobra uses a raw cobra command (manual wiring).
	AppFrameworkCobra = "cobra"
)

// Application component types.
const (
	// Web server (HTTP/gRPC) application.
	ApplicationTypeWebServer = "webserver"
	// Background job / watcher.
	ApplicationTypeJob = "job"
	// Command-line interface application.
	ApplicationTypeCLI = "cli"
)

// SDK generation types (enum-like string constants).
const (
	// SDKTypeGRPC means generate a gRPC SDK only (via protoc-gen-go-grpc).
	SDKTypeGRPC = "grpc"
	// SDKTypeREST means generate a REST SDK only (via protoc-gen-onexmesh-client).
	SDKTypeREST = "rest"
	// SDKTypeBoth means generate both gRPC and REST SDKs.
	SDKTypeBoth = "both"
)

// Makefile generation modes (enum-like string constants).
const (
	// MakefileModeNone means no Makefile will be generated or used.
	MakefileModeNone = "none"

	// MakefileModeUnstructured means using an "unstructured" (simple) Makefile layout,
	// usually a single file or a few targets for quick start scenarios.
	// Note: the identifier is "Unstructed" while the value is "unstructured".
	MakefileModeUnstructured = "unstructured"

	// MakefileModeStructured means using a "structured" Makefile layout,
	// typically organized by modules/targets for better extensibility and reuse.
	MakefileModeStructured = "structured"
)

// Define dockerfile generation modes.
const (
	// DockerfileModeNone means do not generate a Dockerfile. Users must provide
	// build/docker/<component_name>/Dockerfile manually
	DockerfileModeNone = "none"
	// DockerfileModeRuntimeOnly means generate a runtime-only Dockerfile (expects an external build artifact).
	// Suitable for local debugging or when CI/CD produces binaries separately.
	DockerfileModeRuntimeOnly = "runtime-only"
	// DockerfileModeMultiStage means generate a builder + runtime multi-stage Dockerfile.
	DockerfileModeMultiStage = "multi-stage"
	// DockerfileModeCombined means generate both variants:
	// Multi-stage: saved as "Dockerfile"
	// Runtime-only: saved as "Dockerfile.runtime-only"
	DockerfileModeCombined = "combined"
)

// Define distroless usage modes.
const (
	// DistrolessModeAlways forces distroless images for all environments (Docker builds).
	// Scenario: Extreme security and minimal size requirements, exposing environmental differences early in dev.
	DistrolessModeAlways = "always"

	// DistrolessModeNever forces standard distribution (dist) images (e.g., debian:bookworm) for all environments.
	// Scenario: Need Shell for debugging inside containers, or app depends on system libraries missing in distroless.
	DistrolessModeNever = "never"

	// DistrolessModeAuto (Recommended Default) Smart mode.
	// Logic:
	// - Use distroless for production builds (e.g., multi-stage final stage).
	// - Use dist images for non-production builds (e.g., runtime-only or dev targets) for easier debugging.
	DistrolessModeAuto = "auto"
)

// Supported service registry types (used in project configuration or scaffolding).
const (
	// No service registry integration.
	ServiceRegistryNone = "none"
	// Polaris (Tencent Cloud Service Discovery/Registry).
	ServiceRegistryPolaris = "polaris"
	// Eureka service registry (Netflix OSS).
	ServiceRegistryEureka = "eureka"
	// Consul registry (HashiCorp).
	ServiceRegistryConsul = "consul"
	// Nacos registry (Alibaba Cloud).
	ServiceRegistryNacos = "nacos"
)

// Default project manifest file name.
const ProjectFileName = "PROJECT"

// Default author and email used across all create commands.
const (
	DefaultAuthor = "孔令飞"
	DefaultEmail  = "colin404@foxmail.com"
)

// Centralized value lists (exported) and fast lookup sets (unexported)
var (
	// AllWebFrameworks lists all supported web frameworks.
	AllWebFrameworks = []string{
		WebFrameworkGin,
		WebFrameworkGRPC,
		WebFrameworkGRPCGateway,
		WebFrameworkKratos,
		WebFrameworkGoZero,
		WebFrameworkKitex,
		WebFrameworkHertz,
		WebFrameworkFiber,
		WebFrameworkEcho,
		WebFrameworkIris,
		WebFrameworkOneX,
		WebFrameworkOneXMesh,
	}
	// AllDeploymentModes lists all supported deployment modes.
	AllDeploymentModes = []string{
		DeploymentModeNone,
		DeploymentModeSystemd,
		DeploymentModeDocker,
		DeploymentModeKubernetes,
	}
	// AllApplicationTypes lists all supported application types.
	AllApplicationTypes = []string{
		ApplicationTypeWebServer,
		ApplicationTypeJob,
		ApplicationTypeCLI,
	}
	// AllStorageTypes lists all supported storage backends.
	AllStorageTypes = []string{
		StorageTypeMemory,
		StorageTypeMariaDB,
		StorageTypeMySQL,
		StorageTypePostgreSQL,
		StorageTypeSQLite,
		StorageTypeRedis,
		StorageTypeMongo,
		StorageTypeEtcd,
	}
	// AllAppStyles lists all supported scaffold styles.
	AllAppStyles = []string{
		AppStyleOneX,
		AppStyleKubernetes,
	}

	// AllSDKTypes lists all supported SDK generation types.
	AllSDKTypes = []string{
		SDKTypeGRPC,
		SDKTypeREST,
		SDKTypeBoth,
	}

	// AllMakefileModes lists all supported Makefile generation modes.
	AllMakefileModes = []string{
		MakefileModeNone,
		MakefileModeUnstructured,
		MakefileModeStructured,
	}

	// AllDockerfileModes lists all supported Dockerfile generation modes.
	AllDockerfileModes = []string{
		DockerfileModeNone,
		DockerfileModeRuntimeOnly,
		DockerfileModeMultiStage,
		DockerfileModeCombined,
	}

	// AllDistrolessModes lists all supported distroless usage modes.
	AllDistrolessModes = []string{
		DistrolessModeAlways,
		DistrolessModeNever,
		DistrolessModeAuto,
	}

	// AllServiceRegistryTypes lists all supported service registries.
	AllServiceRegistryTypes = []string{
		ServiceRegistryNone,
		ServiceRegistryPolaris,
		ServiceRegistryEureka,
		ServiceRegistryConsul,
		ServiceRegistryNacos,
	}

	// AllMQFrameworks lists all supported message queue frameworks.
	AllMQFrameworks = []string{
		MQFrameworkKafka,
		MQFrameworkRabbitMQ,
		MQFrameworkNSQ,
	}

	serviceRegistrySet = newSet(AllServiceRegistryTypes)
	webFrameworkSet    = newSet(AllWebFrameworks)
	deploymentModeSet  = newSet(AllDeploymentModes)
	applicationTypeSet = newSet(AllApplicationTypes)
	storageTypeSet     = newSet(AllStorageTypes)
	appStyleSet        = newSet(AllAppStyles)
	makefileModeSet    = newSet(AllMakefileModes)
	distrolessModeSet  = newSet(AllDistrolessModes)
	sdkTypeSet         = newSet(AllSDKTypes)
	mqFrameworkSet     = newSet(AllMQFrameworks)
	rpcWebFrameworkSet = newSet([]string{
		WebFrameworkGRPC,
		WebFrameworkGRPCGateway,
		WebFrameworkKratos,
		WebFrameworkGoZero,
		WebFrameworkKitex,
		WebFrameworkOneXMesh,
	})
)

func newSet(values []string) map[string]struct{} {
	m := make(map[string]struct{}, len(values))
	for _, v := range values {
		m[v] = struct{}{}
	}
	return m
}

func has(set map[string]struct{}, v string) bool {
	_, ok := set[v]
	return ok
}

// IsValidWebFramework reports whether v is a supported web framework.
func IsValidWebFramework(v string) bool { return has(webFrameworkSet, v) }

// IsRPCWebFramework reports whether v is a proto/gRPC-based framework
// (as opposed to an HTTP-style framework). Used to gate protobuf codegen.
func IsRPCWebFramework(v string) bool { return has(rpcWebFrameworkSet, v) }

// FrameworkDir returns the normalized directory/package name for a web framework.
// It maps framework names that are not valid Go package identifiers to a clean
// name: "grpc-gateway" reuses "grpc", "go-zero" becomes "gozero".
func FrameworkDir(fw string) string {
	switch fw {
	case WebFrameworkGRPCGateway:
		return WebFrameworkGRPC
	case WebFrameworkGoZero:
		return "gozero"
	default:
		return fw
	}
}

// IsValidDeploymentMode reports whether v is a supported deployment mode.
func IsValidDeploymentMode(v string) bool { return has(deploymentModeSet, v) }

// IsValidApplicationType reports whether v is a supported application type.
func IsValidApplicationType(v string) bool { return has(applicationTypeSet, v) }

// IsValidStorageType reports whether v is a supported storage backend.
func IsValidStorageType(v string) bool { return has(storageTypeSet, v) }

// IsValidAppStyle reports whether v is a supported scaffold style.
func IsValidAppStyle(v string) bool { return has(appStyleSet, v) }

// IsValidMakefileMode reports whether v is a supported makefile mode.
func IsValidMakefileMode(v string) bool { return has(makefileModeSet, v) }

// IsValidDistrolessMode reports whether v is a supported distroless mode.
func IsValidDistrolessMode(v string) bool { return has(distrolessModeSet, v) }

// IsValidSDKType reports whether v is a supported SDK generation type.
func IsValidSDKType(v string) bool { return has(sdkTypeSet, v) }

// CanonicalSDKType normalizes common inputs to a supported SDK generation type.
func CanonicalSDKType(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "grpc":
		return SDKTypeGRPC, true
	case "rest":
		return SDKTypeREST, true
	case "both", "grpc+rest", "grpcrest":
		return SDKTypeBoth, true
	default:
		return "", false
	}
}

// DefaultSDKType derives the SDK generation type from a web framework:
// grpc-gateway produces both gRPC and REST SDKs; other RPC frameworks produce
// gRPC only; HTTP frameworks produce REST only.
func DefaultSDKType(framework string) string {
	if framework == WebFrameworkGRPCGateway {
		return SDKTypeBoth
	}
	if IsRPCWebFramework(framework) {
		return SDKTypeGRPC
	}
	return SDKTypeREST
}

// IsValidMQFramework reports whether v is a supported message queue framework.
func IsValidMQFramework(v string) bool { return has(mqFrameworkSet, v) }

// CanonicalMQFramework normalizes common inputs to a supported message queue framework.
func CanonicalMQFramework(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "kafka":
		return MQFrameworkKafka, true
	case "rabbitmq", "rabbit-mq", "rabbit":
		return MQFrameworkRabbitMQ, true
	case "nsq":
		return MQFrameworkNSQ, true
	default:
		return "", false
	}
}

// CanonicalWebFramework normalizes common inputs to a supported framework.
func CanonicalWebFramework(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "gin":
		return WebFrameworkGin, true
	case "grpc":
		return WebFrameworkGRPC, true
	case "grpc-gateway", "grpcgateway":
		return WebFrameworkGRPCGateway, true
	case "kratos":
		return WebFrameworkKratos, true
	case "go-zero", "gozero":
		return WebFrameworkGoZero, true
	case "kitex":
		return WebFrameworkKitex, true
	case "hertz", "heartz": // accept legacy misspelling
		return WebFrameworkHertz, true
	case "fiber":
		return WebFrameworkFiber, true
	case "echo":
		return WebFrameworkEcho, true
	case "iris":
		return WebFrameworkIris, true
	case "onex":
		return WebFrameworkOneX, true
	case "onexmesh", "mesh":
		return WebFrameworkOneXMesh, true
	default:
		return "", false
	}
}

// CanonicalDeploymentMode normalizes inputs to a supported deployment mode.
func CanonicalDeploymentMode(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "none":
		return DeploymentModeNone, true
	case "systemd":
		return DeploymentModeSystemd, true
	case "docker":
		return DeploymentModeDocker, true
	case "kubernetes", "k8s":
		return DeploymentModeKubernetes, true
	default:
		return "", false
	}
}

// CanonicalApplicationType normalizes inputs to a supported application type.
func CanonicalApplicationType(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "webserver", "apiserver":
		return ApplicationTypeWebServer, true
	case "job", "watch":
		return ApplicationTypeJob, true
	case "cli":
		return ApplicationTypeCLI, true
	default:
		return "", false
	}
}

// CanonicalStorageType normalizes inputs to a supported storage backend.
func CanonicalStorageType(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "memory":
		return StorageTypeMemory, true
	case "mariadb", "maria":
		return StorageTypeMariaDB, true
	case "mysql":
		return StorageTypeMySQL, true
	case "redis":
		return StorageTypeRedis, true
	case "sqlite", "sqlite3":
		return StorageTypeSQLite, true
	case "postgresql", "postgres", "pgsql":
		return StorageTypePostgreSQL, true
	case "mongo", "mongodb":
		return StorageTypeMongo, true
	case "etcd":
		return StorageTypeEtcd, true
	default:
		return "", false
	}
}

// IsValidServiceRegistry reports whether v is a supported service registry type.
func IsValidServiceRegistry(v string) bool {
	return has(serviceRegistrySet, v)
}

// CanonicalServiceRegistry normalizes common inputs to a supported service registry type.
func CanonicalServiceRegistry(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "none":
		return ServiceRegistryNone, true
	case "polaris", "tencent-polaris":
		return ServiceRegistryPolaris, true
	case "eureka":
		return ServiceRegistryEureka, true
	case "consul":
		return ServiceRegistryConsul, true
	case "nacos":
		return ServiceRegistryNacos, true
	default:
		return "", false
	}
}

// CanonicalAppStyle normalizes inputs to a supported scaffold style.
func CanonicalAppStyle(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "onex":
		return AppStyleOneX, true
	case "kubernetes", "k8s":
		return AppStyleKubernetes, true
	default:
		return "", false
	}
}

// CanonicalDistrolessMode normalizes inputs to a supported distroless mode.
func CanonicalDistrolessMode(s string) (string, bool) {
	k := normalize(s)
	switch k {
	case "always", "true", "yes", "on":
		return DistrolessModeAlways, true
	case "never", "false", "no", "off":
		return DistrolessModeNever, true
	case "auto":
		return DistrolessModeAuto, true
	default:
		return "", false
	}
}

func normalize(s string) string {
	return strings.ToLower(s)
}
