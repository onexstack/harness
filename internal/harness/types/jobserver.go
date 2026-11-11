package types

import (
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/known"
)

// JobServer describes a job server component to generate (HTTP/gRPC/etc).
type JobServer struct {
	// BinaryName is the CLI binary name (e.g., "mb-jobserver").
	BinaryName string `yaml:"binaryName"`
	// StorageType selects backing storage (e.g., memory, mysql).
	StorageType string `yaml:"storageType"`
	// Feature flags
	DisableCronJob bool     `yaml:"disableCronJob,omitempty"`
	WithOTel       bool     `yaml:"withOTel,omitempty"`
	WithPreloader  bool     `yaml:"withPreloader,omitempty"`
	Clients        []string `yaml:"clients,omitempty"`
	// AppFramework selects the command entry-point style: "onex" (pkg/app) or "cobra".
	AppFramework string `yaml:"appFramework,omitempty"`

	// Computed/derived fields (not serialized).
	ServerGen `yaml:"-"`
}

// Complete populates derived fields and sensible defaults.
func (job *JobServer) Complete(proj *Project) *JobServer {
	job.ServerGen = NewServerGen(proj, job.BinaryName)

	// Default app entry-point framework to the onexstack pkg/app framework.
	if job.AppFramework == "" {
		job.AppFramework = known.AppFrameworkOneX
	}

	return job
}

// WatcherDir returns the watcher directory for the component.
func (job *JobServer) WatcherDir() string {
	return filepath.Join(job.BaseDir(), "watcher")
}

// GetClients returns the client kinds configured for this component.
func (job *JobServer) GetClients() []string {
	return job.Clients
}

// Pairs returns a map of destination relative paths to template paths.
// It drives file generation for this component.
func (job *JobServer) Pairs() map[string]string {
	// Local shortcuts to reduce repetition.
	apiDir := filepath.Join("pkg/api", job.Name, job.Proj.M.APIVersion)
	internalPkg := job.Proj.InternalPkg()
	baseDir := job.BaseDir()
	watcherDir := job.WatcherDir()
	modelDir := job.ModelDir()
	// handlerDir := job.HandlerDir()
	storeDir := job.StoreDir()
	// bizDir := job.BizDir()
	pkgDir := job.PkgDir()

	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	// Common command and component scaffolding.
	serverTpl, mainTpl := AppCommandTemplates(job.AppFramework)
	add(filepath.Join("cmd", job.BinaryName, "main.go"), mainTpl)
	add(filepath.Join("cmd", job.BinaryName, "app/server.go"), serverTpl)
	add(filepath.Join("cmd", job.BinaryName, "app/options/options.go"), "project/cmd/mb-jobserver/app/options/options.go")

	add(filepath.Join(baseDir, "wire.go"), "project/internal/jobserver/wire.go")
	add(filepath.Join(baseDir, "server.go"), "project/internal/jobserver/server.go")
	add(filepath.Join(baseDir, "provider.go"), "project/internal/jobserver/provider.go")
	add(filepath.Join(baseDir, "jobserver.go"), "project/internal/jobserver/jobserver.go")
	add(filepath.Join(baseDir, "wire_gen.go"), "project/internal/jobserver/wire_gen.go")

	add(filepath.Join(modelDir, "fake.go"), "project/internal/jobserver/model/fake.go")

	add(filepath.Join(storeDir, "doc.go"), "project/internal/jobserver/store/doc.go")
	add(filepath.Join(storeDir, "store.go"), "project/internal/jobserver/store/store.go")
	add(filepath.Join(storeDir, "fake.go"), "project/internal/jobserver/store/fake.go")
	add(filepath.Join(storeDir, "README.md"), "project/internal/jobserver/store/README.md")

	if job.WithOTel {
		add(filepath.Join(pkgDir, "metrics/metrics.go"), "project/internal/jobserver/pkg/metrics/metrics.go")
	}
	if job.WithPreloader {
		add(filepath.Join(pkgDir, "asyncstore/asyncstore.go"), "project/internal/jobserver/pkg/asyncstore/asyncstore.go")
		add(filepath.Join(pkgDir, "asyncstore/fake_store.go"), "project/internal/jobserver/pkg/asyncstore/fake_store.go")
		add(filepath.Join(apiDir, "fake.proto"), "project/pkg/api/jobserver/v1/fake.proto")
	}
	if len(job.Clients) > 0 {
		add(filepath.Join(pkgDir, "clientset/clientset.go"), "project/internal/jobserver/pkg/clientset/clientset.go")
	}

	// Add watchers
	add(filepath.Join(watcherDir, "config.go"), "project/internal/jobserver/watcher/config.go")
	add(filepath.Join(watcherDir, "initializer.go"), "project/internal/jobserver/watcher/initializer.go")
	add(filepath.Join(watcherDir, "interface.go"), "project/internal/jobserver/watcher/interface.go")
	add(filepath.Join(watcherDir, "all/all.go"), "project/internal/jobserver/watcher/all/all.go")

	if !job.DisableCronJob {
		add(filepath.Join(apiDir, "cronjob.proto"), "project/pkg/api/jobserver/v1/cronjob.proto")
		add(filepath.Join(apiDir, "job.proto"), "project/pkg/api/jobserver/v1/job.proto")

		add(filepath.Join(modelDir, "cronjob.go"), "project/internal/jobserver/model/cronjob.go")
		add(filepath.Join(modelDir, "hook_cronjob.go"), "project/internal/jobserver/model/hook_cronjob.go")
		add(filepath.Join(modelDir, "job.go"), "project/internal/jobserver/model/job.go")
		add(filepath.Join(modelDir, "hook_job.go"), "project/internal/jobserver/model/hook_job.go")
		add(filepath.Join(modelDir, "model.go"), "project/internal/jobserver/model/model.go")
		add(filepath.Join(storeDir, "cronjob.go"), "project/internal/jobserver/store/cronjob.go")
		add(filepath.Join(storeDir, "job.go"), "project/internal/jobserver/store/job.go")

		add(filepath.Join(pkgDir, "path/path.go"), "project/internal/jobserver/pkg/path/path.go")
		add(filepath.Join(pkgDir, "clientset/typed/fakeminio/fakeminio.go"), "project/internal/jobserver/pkg/clientset/typed/fakeminio/fakeminio.go")
		add(filepath.Join(pkgDir, "clientset/typed/minio/minio.go"), "project/internal/jobserver/pkg/clientset/typed/minio/minio.go")
		add(filepath.Join(pkgDir, "clientset/typed/train/train.go"), "project/internal/jobserver/pkg/clientset/typed/train/train.go")
		add(filepath.Join(watcherDir, "cronjob/cronjob/history.go"), "project/internal/jobserver/watcher/cronjob/cronjob/history.go")
		add(filepath.Join(watcherDir, "cronjob/cronjob/watcher.go"), "project/internal/jobserver/watcher/cronjob/cronjob/watcher.go")
		add(filepath.Join(watcherDir, "cronjob/statesync/watcher.go"), "project/internal/jobserver/watcher/cronjob/statesync/watcher.go")
		add(filepath.Join(watcherDir, "job/llmtrain/event.go"), "project/internal/jobserver/watcher/job/llmtrain/event.go")
		add(filepath.Join(watcherDir, "job/llmtrain/fsm.go"), "project/internal/jobserver/watcher/job/llmtrain/fsm.go")
		add(filepath.Join(watcherDir, "job/llmtrain/helper.go"), "project/internal/jobserver/watcher/job/llmtrain/helper.go")
		add(filepath.Join(watcherDir, "job/llmtrain/watcher.go"), "project/internal/jobserver/watcher/job/llmtrain/watcher.go")
	}
	add(filepath.Join(watcherDir, "customized/fake/watcher.go"), "project/internal/jobserver/watcher/customized/fake/watcher.go")

	// Add other files
	if !job.DisableCronJob {
		add(filepath.Join(job.Proj.Configs(), "cronjob.sql"), "project/configs/cronjob.sql")
	}
	add(filepath.Join(job.Proj.Configs(), job.BinaryName+".yaml"), "project/configs/mb-jobserver.yaml")
	add(filepath.Join(job.Proj.Examples(), "jobserver/cronjob/insert_job.sh"), "project/examples/jobserver/cronjob/insert_job.sh")

	add(filepath.Join(internalPkg, "embedding/embedder/fake/fake.go"), "project/internal/pkg/embedding/embedder/fake/fake.go")
	add(filepath.Join(internalPkg, "known/job/doc.go"), "project/internal/pkg/known/job/doc.go")
	add(filepath.Join(internalPkg, "known/job/job.go"), "project/internal/pkg/known/job/job.go")
	add(filepath.Join(internalPkg, "known/job/llmtrain.go"), "project/internal/pkg/known/job/llmtrain.go")
	add(filepath.Join(internalPkg, "util/fsm/fsm.go"), "project/internal/pkg/util/fsm/fsm.go")
	if !job.DisableCronJob {
		add(filepath.Join(internalPkg, "util/jobconditions/getter.go"), "project/internal/pkg/util/jobconditions/getter.go")
		add(filepath.Join(internalPkg, "util/jobconditions/setter.go"), "project/internal/pkg/util/jobconditions/setter.go")
	}

	// Core internal packages reused across frameworks.
	AddGenericPackages(pairs, internalPkg)
	GenerateKubernetesManifests(pairs, job.Proj.Metadata, job.BinaryName)

	return pairs
}
