package create

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/spec/openapi"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

// TestGenerateSpecRendering renders the field/operation-aware model and proto
// templates from a parsed petstore spec and asserts the emitted source.
func TestGenerateSpecRendering(t *testing.T) {
	s, err := openapi.Parse("../../spec/openapi/testdata/petstore.yaml")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(s.Resources) == 0 {
		t.Fatal("no resources parsed")
	}

	workDir := t.TempDir()
	proj := &types.Project{
		M: &types.ProjectGen{
			WorkDir:     workDir,
			APIVersion:  "v1",
			ModuleName:  "github.com/acme/demo",
			APIAlias:    "v1",
			ProjectName: "demo",
		},
	}
	ws := &types.WebServer{BinaryName: "mb-apiserver", WebFramework: "gin"}
	ws = ws.Complete(proj)
	ws.PrepareRESTMetadataFromSpec(s.Resources[0])

	pairs := map[string]string{
		filepath.Join(ws.APIDir(), ws.R.SingularLower+".proto"): "/project/pkg/api/apiserver/v1/post_spec.proto",
		filepath.Join(ws.ModelDir(), ws.R.FileName):             "/project/internal/apiserver/model/post_spec.gen.go",
		filepath.Join(ws.StoreDir(), ws.R.FileName):             "/project/internal/apiserver/store/post_spec.go",
		filepath.Join(ws.RESTBizFile()):                         "/project/internal/apiserver/biz/v1/post/post_spec.go",
		filepath.Join(ws.HandlerDir(), ws.R.FileName):           "/project/internal/apiserver/handler/gin/post_spec.go",
		filepath.Join(ws.PkgDir(), "conversion", ws.R.FileName): "/project/internal/apiserver/pkg/conversion/post_spec.go",
		filepath.Join(ws.PkgDir(), "validation", ws.R.FileName): "/project/internal/apiserver/pkg/validation/post_spec.go",
	}

	fm := file.NewFileManager(workDir, true)
	if err := helper.RenderTemplate(fm, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, Web: ws}); err != nil {
		t.Fatalf("RenderTemplate() error = %v", err)
	}

	modelPath := filepath.Join(workDir, ws.ModelDir(), ws.R.FileName)
	model, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read model: %v", err)
	}
	ms := string(model)
	for _, want := range []string{
		"type PetM struct",
		"Name string",
		"Status string",
		"Tags []string",
		"Address json.RawMessage",
		"CreatedAt time.Time",
		"func (*PetM) TableName() string",
	} {
		if !strings.Contains(ms, want) {
			t.Errorf("model missing %q\n---model---\n%s", want, ms)
		}
	}

	protoPath := filepath.Join(workDir, ws.APIDir(), ws.R.SingularLower+".proto")
	proto, err := os.ReadFile(protoPath)
	if err != nil {
		t.Fatalf("read proto: %v", err)
	}
	ps := string(proto)
	for _, want := range []string{
		"message Pet {",
		"string name",
		"string status",
		"repeated string tags",
		"google.protobuf.Struct address",
		"message CreatePetRequest {",
		"message ListPetResponse {",
		"message AdoptPetRequest {",
		"message AdoptPetResponse {",
	} {
		if !strings.Contains(ps, want) {
			t.Errorf("proto missing %q\n---proto---\n%s", want, ps)
		}
	}

	// biz Expansion should contain the custom op method with a TODO stub.
	bizPath := filepath.Join(workDir, ws.RESTBizFile())
	biz, err := os.ReadFile(bizPath)
	if err != nil {
		t.Fatalf("read biz: %v", err)
	}
	bs := string(biz)
	for _, want := range []string{
		"type PetExpansion interface {",
		"AdoptPet(ctx context.Context, rq *v1.AdoptPetRequest) (*v1.AdoptPetResponse, error)",
		"func (b *petBiz) AdoptPet(",
		"errno.ErrNotImplemented",
		// Create/Update field mapping (json + scalar).
		"petM.Name = rq.Name",
		"petM.Address = b",
	} {
		if !strings.Contains(bs, want) {
			t.Errorf("biz missing %q\n---biz---\n%s", want, bs)
		}
	}

	// store Expansion should mirror the custom op.
	storePath := filepath.Join(workDir, ws.StoreDir(), ws.R.FileName)
	storeSrc, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	ss := string(storeSrc)
	for _, want := range []string{
		"type PetExpansion interface {",
		"func (s *petStore) AdoptPet(",
		"errno.ErrNotImplemented",
	} {
		if !strings.Contains(ss, want) {
			t.Errorf("store missing %q\n---store---\n%s", want, ss)
		}
	}

	// gin handler should register the custom route and dispatch to biz.
	handlerPath := filepath.Join(workDir, ws.HandlerDir(), ws.R.FileName)
	handlerSrc, err := os.ReadFile(handlerPath)
	if err != nil {
		t.Fatalf("read handler: %v", err)
	}
	hs := string(handlerSrc)
	for _, want := range []string{
		"func (h *Handler) AdoptPet(",
		"h.biz.PetV1().AdoptPet",
		`rg.POST(":petId/adopt", handler.AdoptPet)`,
	} {
		if !strings.Contains(hs, want) {
			t.Errorf("handler missing %q\n---handler---\n%s", want, hs)
		}
	}

	// conversion should map json.RawMessage <-> structpb.Struct and timestamps.
	convPath := filepath.Join(workDir, ws.PkgDir(), "conversion", ws.R.FileName)
	convSrc, err := os.ReadFile(convPath)
	if err != nil {
		t.Fatalf("read conversion: %v", err)
	}
	cs := string(convSrc)
	for _, want := range []string{
		"func PetMToPetV1(petM *model.PetM) *v1.Pet",
		"pet.CreatedAt = timestamppb.New(petM.CreatedAt)",
		"petM.Address = b",
		"s.UnmarshalJSON(petM.Address)",
	} {
		if !strings.Contains(cs, want) {
			t.Errorf("conversion missing %q\n---conversion---\n%s", want, cs)
		}
	}

	// validation should emit field-level rules for required/enum/maxLength.
	valPath := filepath.Join(workDir, ws.PkgDir(), "validation", ws.R.FileName)
	valSrc, err := os.ReadFile(valPath)
	if err != nil {
		t.Fatalf("read validation: %v", err)
	}
	vs := string(valSrc)
	for _, want := range []string{
		`"Name": func(value any) error {`,
		"Name is required",
		"must be at most 100 characters",
		`"Status": func(value any) error {`,
		"must be one of [available pending sold]",
	} {
		if !strings.Contains(vs, want) {
			t.Errorf("validation missing %q\n---validation---\n%s", want, vs)
		}
	}
}

// TestGenerateSpecGRPCHandler verifies the gRPC-family handler template renders
// the non-CRUD operation as a thin pass-through to biz.
func TestGenerateSpecGRPCHandler(t *testing.T) {
	s, err := openapi.Parse("../../spec/openapi/testdata/petstore.yaml")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	workDir := t.TempDir()
	proj := &types.Project{
		M: &types.ProjectGen{
			WorkDir:     workDir,
			APIVersion:  "v1",
			ModuleName:  "github.com/acme/demo",
			APIAlias:    "v1",
			ProjectName: "demo",
		},
	}
	ws := &types.WebServer{BinaryName: "mb-apiserver", WebFramework: "grpc"}
	ws = ws.Complete(proj)
	ws.PrepareRESTMetadataFromSpec(s.Resources[0])

	pairs := map[string]string{
		filepath.Join(ws.HandlerDir(), ws.R.FileName): "/project/internal/apiserver/handler/grpc/post_spec.go",
	}

	fm := file.NewFileManager(workDir, true)
	if err := helper.RenderTemplate(fm, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, Web: ws}); err != nil {
		t.Fatalf("RenderTemplate() error = %v", err)
	}

	handlerSrc, err := os.ReadFile(filepath.Join(workDir, ws.HandlerDir(), ws.R.FileName))
	if err != nil {
		t.Fatalf("read handler: %v", err)
	}
	hs := string(handlerSrc)
	for _, want := range []string{
		"func (h *Handler) AdoptPet(ctx context.Context, rq *v1.AdoptPetRequest) (*v1.AdoptPetResponse, error)",
		"h.biz.PetV1().AdoptPet(ctx, rq)",
	} {
		if !strings.Contains(hs, want) {
			t.Errorf("handler missing %q\n---handler---\n%s", want, hs)
		}
	}
}

// TestGenerateSpecEchoHandler verifies an HTTP (echo) framework renders the
// non-CRUD handler method with path-param binding and route registration.
func TestGenerateSpecEchoHandler(t *testing.T) {
	s, err := openapi.Parse("../../spec/openapi/testdata/petstore.yaml")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	workDir := t.TempDir()
	proj := &types.Project{
		M: &types.ProjectGen{
			WorkDir:     workDir,
			APIVersion:  "v1",
			ModuleName:  "github.com/acme/demo",
			APIAlias:    "v1",
			ProjectName: "demo",
		},
	}
	ws := &types.WebServer{BinaryName: "mb-apiserver", WebFramework: "echo"}
	ws = ws.Complete(proj)
	ws.PrepareRESTMetadataFromSpec(s.Resources[0])

	pairs := map[string]string{
		filepath.Join(ws.HandlerDir(), ws.R.FileName): "/project/internal/apiserver/handler/echo/post_spec.go",
	}

	fm := file.NewFileManager(workDir, true)
	if err := helper.RenderTemplate(fm, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, Web: ws}); err != nil {
		t.Fatalf("RenderTemplate() error = %v", err)
	}

	handlerSrc, err := os.ReadFile(filepath.Join(workDir, ws.HandlerDir(), ws.R.FileName))
	if err != nil {
		t.Fatalf("read handler: %v", err)
	}
	hs := string(handlerSrc)
	for _, want := range []string{
		"func (h *Handler) AdoptPet(c echo.Context) error",
		"rq.PetId = c.Param(\"petId\")",
		"h.biz.PetV1().AdoptPet(c.Request().Context(), &rq)",
		`rg.POST("/:petId/adopt", handler.AdoptPet)`,
	} {
		if !strings.Contains(hs, want) {
			t.Errorf("handler missing %q\n---handler---\n%s", want, hs)
		}
	}
}

// TestGenerateSpecAllFrameworks ensures every framework's post_spec handler
// template renders to valid, gofumpt-formatted Go.
func TestGenerateSpecAllFrameworks(t *testing.T) {
	frameworks := map[string]string{
		"gin":     "/project/internal/apiserver/handler/gin/post_spec.go",
		"grpc":    "/project/internal/apiserver/handler/grpc/post_spec.go",
		"kratos":  "/project/internal/apiserver/handler/kratos/post_spec.go",
		"go-zero": "/project/internal/apiserver/handler/gozero/post_spec.go",
		"kitex":   "/project/internal/apiserver/handler/kitex/post_spec.go",
		"echo":    "/project/internal/apiserver/handler/echo/post_spec.go",
		"fiber":   "/project/internal/apiserver/handler/fiber/post_spec.go",
		"hertz":   "/project/internal/apiserver/handler/hertz/post_spec.go",
		"iris":    "/project/internal/apiserver/handler/iris/post_spec.go",
	}

	s, err := openapi.Parse("../../spec/openapi/testdata/petstore.yaml")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	for fw, tpl := range frameworks {
		fw := fw
		t.Run(fw, func(t *testing.T) {
			workDir := t.TempDir()
			proj := &types.Project{
				M: &types.ProjectGen{
					WorkDir:     workDir,
					APIVersion:  "v1",
					ModuleName:  "github.com/acme/demo",
					APIAlias:    "v1",
					ProjectName: "demo",
				},
			}
			ws := &types.WebServer{BinaryName: "mb-apiserver", WebFramework: fw}
			ws = ws.Complete(proj)
			ws.PrepareRESTMetadataFromSpec(s.Resources[0])

			pairs := map[string]string{
				filepath.Join(ws.HandlerDir(), ws.R.FileName): tpl,
			}
			fm := file.NewFileManager(workDir, true)
			if err := helper.RenderTemplate(fm, pairs, helper.GetTemplateFuncMap(), &types.TemplateData{Project: proj, Web: ws}); err != nil {
				t.Fatalf("RenderTemplate(%s) error = %v", fw, err)
			}
		})
	}
}
