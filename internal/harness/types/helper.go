package types

import (
	"fmt"
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/known"
	stringsutil "github.com/onexstack/onexstack/pkg/util/strings"
)

// frameworkDir returns the normalized directory name for a web framework. It is used
// both as the handler template subdirectory and the middleware package directory in
// generated projects. Frameworks whose names are not valid Go identifiers are mapped
// to a clean name ("grpc-gateway" reuses "grpc", "go-zero" becomes "gozero").
func frameworkDir(fw string) string {
	return known.FrameworkDir(fw)
}

// AppCommandTemplates returns the (server, main) template paths for the command
// entry point based on the configured app framework.
//
// The returned server template is rendered into cmd/<binary>/app/server.go and
// the main template into cmd/<binary>/main.go. The "cobra" framework keeps the
// raw cobra command wiring; the default "onex" framework uses the onexstack
// pkg/app application framework.
func AppCommandTemplates(appFramework string) (serverTpl, mainTpl string) {
	if appFramework == known.AppFrameworkCobra {
		return "project/cmd/mb-apiserver/app/server.go", "project/cmd/mb-apiserver/main.go"
	}
	return "project/cmd/mb-apiserver/app/server_onex.go", "project/cmd/mb-apiserver/main_onex.go"
}

func AddGenericPackages(pairs map[string]string, internalPkg string) {
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	add(filepath.Join(internalPkg, "contextx/contextx.go"), "project/internal/pkg/contextx/contextx.go")
	add(filepath.Join(internalPkg, "contextx/doc.go"), "project/internal/pkg/contextx/doc.go")
	add(filepath.Join(internalPkg, "known/doc.go"), "project/internal/pkg/known/doc.go")
	add(filepath.Join(internalPkg, "known/known.go"), "project/internal/pkg/known/known.go")

	add(filepath.Join(internalPkg, "rid/doc.go"), "project/internal/pkg/rid/doc.go")
	add(filepath.Join(internalPkg, "rid/example_test.go"), "project/internal/pkg/rid/example_test.go")
	add(filepath.Join(internalPkg, "rid/rid.go"), "project/internal/pkg/rid/rid.go")
	add(filepath.Join(internalPkg, "rid/rid_test.go"), "project/internal/pkg/rid/rid_test.go")
	add(filepath.Join(internalPkg, "rid/salt.go"), "project/internal/pkg/rid/salt.go")

	add(filepath.Join(internalPkg, "errno/doc.go"), "project/internal/pkg/errno/doc.go")
	add(filepath.Join(internalPkg, "errno/code.go"), "project/internal/pkg/errno/code.go")
}

func GenerateKubernetesManifests(pairs map[string]string, meta *Metadata, binaryName string) {
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	if stringsutil.StringIn(meta.DeploymentMethod, []string{known.DeploymentModeDocker, known.DeploymentModeKubernetes}) {
		dockerDir := "project/build/docker/mb-apiserver"

		switch meta.Image.DockerfileMode {
		case known.DockerfileModeNone:
			add(filepath.Join("build", "docker", binaryName, ".keep"), "keep.tpl")
		case known.DockerfileModeRuntimeOnly:
			add(filepath.Join("build", "docker", binaryName, "Dockerfile"), fmt.Sprintf("%s/Dockerfile.runtime-only", dockerDir))
		case known.DockerfileModeMultiStage:
			add(filepath.Join("build", "docker", binaryName, "Dockerfile"), fmt.Sprintf("%s/Dockerfile.multi-stage", dockerDir))
		case known.DockerfileModeCombined:
			add(filepath.Join("build", "docker", binaryName, "Dockerfile"), fmt.Sprintf("%s/Dockerfile.multi-stage", dockerDir))
			add(filepath.Join("build", "docker", binaryName, "Dockerfile.runtime-only"), fmt.Sprintf("%s/Dockerfile.runtime-only", dockerDir))
		default:
		}
	}

	if meta.DeploymentMethod == known.DeploymentModeKubernetes {
		manifestDir := "project/manifests/mb-apiserver"
		add(filepath.Join("manifests", binaryName, "deployment.yaml"), fmt.Sprintf("%s/deployment.yaml", manifestDir))
		add(filepath.Join("manifests", binaryName, "service.yaml"), fmt.Sprintf("%s/service.yaml", manifestDir))
		add(filepath.Join("manifests", binaryName, "create-configmap.sh"), fmt.Sprintf("%s/create-configmap.sh", manifestDir))
		add(filepath.Join("manifests", "nettool.deployment.yaml"), "project/manifests/nettool.deployment.yaml")
		add(filepath.Join("manifests", "nginx.deployment.yaml"), "project/manifests/nginx.deployment.yaml")
	}
}
