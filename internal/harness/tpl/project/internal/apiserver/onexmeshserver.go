package {{.Web.Name}}

import (
	"context"

	onexmeshserver "github.com/onexstack/onexmesh/pkg/server"
	"github.com/onexstack/onexstack/pkg/server"
	"google.golang.org/grpc"

	{{.M.APIAlias}} "{{.M.ModuleName}}/pkg/api/{{.Web.Name}}/{{.M.APIVersion}}"
)

// onexmeshServer defines a onexmesh gRPC server.
type onexmeshServer struct {
	srv *onexmeshserver.MeshServer
}

// Ensure that *onexmeshServer implements the server.Server interface.
var _ server.Server = (*onexmeshServer)(nil)

// NewOneXMeshServer creates and initializes a onexmesh gRPC server.
func (c *ServerConfig) NewOneXMeshServer() (*onexmeshServer, error) {
	return &onexmeshServer{
		srv: onexmeshserver.NewMeshServer(c.MeshOptions,
			onexmeshserver.WithGRPCRegister(func(s grpc.ServiceRegistrar) {
				{{.M.APIAlias}}.Register{{.Web.GRPCServiceName}}Server(s, c.Handler)
			}),
		),
	}, nil
}

// Run starts the gRPC server and blocks until it stops.
func (s *onexmeshServer) Run(ctx context.Context) error {
	return s.srv.Run(ctx)
}

// GracefulStop gracefully stops the gRPC server.
func (s *onexmeshServer) GracefulStop(ctx context.Context) error {
	return s.srv.GracefulStop(ctx)
}
