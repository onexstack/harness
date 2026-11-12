package helper

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/fatih/color"
	"github.com/gobuffalo/flect"

	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/tpl"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

var underscoreReplacer = strings.NewReplacer(".", "_", "-", "_")

// Pre-compile the replacer for better performance
var dotReplacer = strings.NewReplacer("-", ".", "_", ".")

// FileSystem wraps a base path for managing file-related operations.
type FileSystem struct {
	BasePath string
}

// NewFileSystem creates a new instance of FileSystem.
func NewFileSystem(basePath string) *FileSystem {
	return &FileSystem{BasePath: basePath}
}

// Content reads and retrieves the content of a file relative to the base path
// from the embedded filesystem.
func (f *FileSystem) Content(relPath string) (string, error) {
	return ReadFile(filepath.Join(f.BasePath, relPath))
}

// GetKeep retrieves the content of the keep template file.
func (f *FileSystem) GetKeep() (string, error) {
	return ReadFile("/keep.tpl")
}

// ReadFile reads the content of a file from the embedded filesystem.
// It delegates to tpl.ReadFileString. Callers MUST pass paths with a leading "/".
func ReadFile(path string) (string, error) {
	return tpl.ReadFileString(path)
}

// ToUpperCamelCase converts a string to upper CamelCase.
func ToUpperCamelCase(input string) string {
	return strutil.UpperFirst(strutil.CamelCase(input))
}

// ToLowerCamelCase converts a string to lower CamelCase.
func ToLowerCamelCase(input string) string {
	return strutil.LowerFirst(strutil.CamelCase(input))
}

// ToLower converts a string to lower string.
func ToLower(input string) string {
	return strings.ToLower(strutil.CamelCase(input))
}

// EnsureDirectory ensures that the directory for the given path exists.
func EnsureDirectory(path string) error {
	if strings.HasSuffix(path, string(os.PathSeparator)) {
		return os.MkdirAll(path, os.ModePerm)
	}
	dir := filepath.Dir(path) // Get the directory part of the path
	return os.MkdirAll(dir, os.ModePerm)
}

// FileExists checks whether a file or directory exists at the specified path.
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// JoinPaths joins multiple elements into a single valid file system path.
func JoinPaths(elements ...string) string {
	return filepath.Join(elements...)
}

// IsOneXStackProject checks if the current directory is a OneXStack project.
func IsOneXStackProject(file string) bool {
	if _, err := os.Stat(file); err != nil {
		if os.IsNotExist(err) {
			return false
		}
		panic(err)
	}
	return true
}

// PrintGeneratedFile logs that a file has been generated.
func PrintGeneratedFile(file string) {
	fmt.Printf("%s: %s\n", color.GreenString("Generated"), RelativePath(file))
}

// PrintModifiedFile logs that a file has been modified.
func PrintModifiedFile(file string) {
	fmt.Printf("%s: %s\n", color.YellowString("Modified"), RelativePath(file))
}

func RelativePath(path string) string {
	// Get the current working directory.
	currentDir, err := filepath.Abs(".")
	if err != nil {
		fmt.Println("Error getting current directory:", err)
		return ""
	}

	// Use filepath.Rel to compute the target path relative to the current directory.
	relativePath, err := filepath.Rel(currentDir, path)
	if err != nil {
		fmt.Println("Error calculating relative path:", err)
		return ""
	}
	return relativePath
}

// ToUnderscore converts dots (.) and hyphens (-) to underscores (_)
func ToUnderscore() func(string) string {
	return func(s string) string {
		return underscoreReplacer.Replace(s)
	}
}

// ToDot returns a function that converts underscores (_) to dots (.).
// For example: "dms_mqserver_job" -> "dms.mqserver.job".
func ToDot() func(string) string {
	return func(s string) string {
		return dotReplacer.Replace(s)
	}
}

// Kind returns a function to convert strings to upper CamelCase.
func Kind() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return ToUpperCamelCase(input)
	}
}

// Kinds returns a function to convert strings to plural upper CamelCase.
func Kinds() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return flect.Pluralize(ToUpperCamelCase(input))
	}
}

// Capitalize returns a function to capitalize the first character of a string.
func Capitalize() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return strings.ToUpper(input[:1]) + input[1:]
	}
}

// MiddlewarePkg returns the middleware package (directory) name for a web framework.
// It normalizes framework names that are not valid Go package identifiers
// (e.g. "grpc-gateway" reuses "grpc", "go-zero" becomes "gozero").
func MiddlewarePkg() func(string) string {
	return func(fw string) string {
		switch fw {
		case known.WebFrameworkGRPCGateway:
			return known.WebFrameworkGRPC
		case known.WebFrameworkGoZero:
			return "gozero"
		default:
			return fw
		}
	}
}

// ServerCtor returns the server constructor name for a web framework (e.g. NewGinServer).
func ServerCtor() func(string) string {
	return func(fw string) string {
		switch fw {
		case known.WebFrameworkGin:
			return "NewGinServer"
		case known.WebFrameworkGRPC, known.WebFrameworkGRPCGateway:
			return "NewGRPCServer"
		case known.WebFrameworkKratos:
			return "NewKratosServer"
		case known.WebFrameworkGoZero:
			return "NewGoZeroServer"
		case known.WebFrameworkKitex:
			return "NewKitexServer"
		case known.WebFrameworkOneXMesh:
			return "NewOneXMeshServer"
		case known.WebFrameworkHertz:
			return "NewHertzServer"
		case known.WebFrameworkFiber:
			return "NewFiberServer"
		case known.WebFrameworkEcho:
			return "NewEchoServer"
		case known.WebFrameworkIris:
			return "NewIrisServer"
		default:
			return "NewGRPCServer"
		}
	}
}

// IsRPC returns whether a web framework is proto/gRPC-based.
func IsRPC() func(string) bool {
	return func(fw string) bool {
		return known.IsRPCWebFramework(fw)
	}
}

// HasHTTP returns whether a web framework serves an HTTP endpoint
// (HTTP-style frameworks, plus the grpc-gateway reverse proxy).
func HasHTTP() func(string) bool {
	return func(fw string) bool {
		return !known.IsRPCWebFramework(fw) || fw == known.WebFrameworkGRPCGateway
	}
}

// SingularLower returns a function to convert strings to lower CamelCase.
func SingularLower() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return strings.ToLower(ToUpperCamelCase(input))
	}
}

// SingularLowers returns a function to convert strings to plural lower CamelCase.
func SingularLowers() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return strings.ToLower(flect.Pluralize(ToUpperCamelCase(input)))
	}
}

// ToUpper returns a function to convert strings to upper case.
// For example: "helloWorld" -> "HELLOWORLD".
func ToUpper() func(string) string {
	return func(input string) string {
		if len(input) == 0 {
			return input
		}
		return strings.ToUpper(input)
	}
}

func CurrentYear() func() int {
	return func() int {
		return time.Now().Year()
	}
}

func HasServiceRegistry() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.ServiceRegistry != "none" {
				return true
			}
		}
		return false
	}
}

// RegistryKind returns the capitalized registry name used to build the
// genericoptions struct name (e.g. "consul" -> "Consul", "nacos" -> "Nacos").
// It is used to avoid repeating per-registry branches in the options/server
// templates for the kratos-backed registries (consul/eureka/nacos).
func RegistryKind() func(string) string {
	return func(sr string) string {
		switch sr {
		case known.ServiceRegistryConsul:
			return "Consul"
		case known.ServiceRegistryEureka:
			return "Eureka"
		case known.ServiceRegistryNacos:
			return "Nacos"
		case known.ServiceRegistryPolaris:
			return "Polaris"
		default:
			return strutil.UpperFirst(sr)
		}
	}
}

func HasGRPC() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if known.IsRPCWebFramework(server.WebFramework) {
				return true
			}
		}
		return false
	}
}

func HasGin() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.WebFramework == "gin" {
				return true
			}
		}
		return false
	}
}

// HasGRPCSDK reports whether any web server generates a gRPC SDK.
func HasGRPCSDK() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.HasGRPCSDK() {
				return true
			}
		}
		return false
	}
}

// HasRESTSDK reports whether any web server generates a REST SDK.
func HasRESTSDK() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.HasRESTSDK() {
				return true
			}
		}
		return false
	}
}

// HasOneXMesh reports whether any web server uses the onexmesh framework.
func HasOneXMesh() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.WebFramework == known.WebFrameworkOneXMesh {
				return true
			}
		}
		return false
	}
}

func HasOTel() func([]*types.WebServer) bool {
	return func(servers []*types.WebServer) bool {
		for _, server := range servers {
			if server.WithOTel {
				return true
			}
		}
		return false
	}
}

// HasMemoryStorageType returns a template helper function.
// It accepts interface{} so it can support both WebServers and MQServices slices.
func HasMemoryStorageType() func(interface{}) bool {
	return func(items interface{}) bool {
		// 1. Get the reflect.Value of the passed-in object.
		val := reflect.ValueOf(items)

		// 2. Ensure the input is a valid slice. text/template passes a zero
		// reflect.Value when a field lookup fails, and Len on that panics.
		if !val.IsValid() || val.Kind() != reflect.Slice {
			return false
		}

		// 3. Iterate over the slice.
		for i := 0; i < val.Len(); i++ {
			// Get the slice element (e.g. *types.WebServer or *types.MQService).
			item := val.Index(i)

			// If it is a pointer, get the struct it points to.
			if item.Kind() == reflect.Ptr {
				item = item.Elem()
			}

			// 4. Dynamically look up the "StorageType" field.
			field := item.FieldByName("StorageType")

			// Check that the field exists and is valid.
			if field.IsValid() && field.String() == known.StorageTypeMemory {
				return true
			}
		}
		return false
	}
}

func GetTemplateFuncMap() template.FuncMap {
	return template.FuncMap{
		"kind":                 Kind(),
		"kinds":                Kinds(),
		"capitalize":           Capitalize(),
		"toupper":              ToUpper(),
		"lowerkind":            SingularLower(),
		"lowerkinds":           SingularLowers(),
		"currentYear":          CurrentYear(),
		"underscore":           ToUnderscore(),
		"toDot":                ToDot(),
		"hasGRPC":              HasGRPC(),
		"hasGin":               HasGin(),
		"hasGRPCSDK":           HasGRPCSDK(),
		"hasRESTSDK":           HasRESTSDK(),
		"hasOneXMesh":          HasOneXMesh(),
		"hasOTel":              HasOTel(),
		"hasServiceRegistry":   HasServiceRegistry(),
		"hasMemoryStorageType": HasMemoryStorageType(),
		"registryKind":         RegistryKind(),
		"midpkg":               MiddlewarePkg(),
		"serverCtor":           ServerCtor(),
		"isRPC":                IsRPC(),
		"hasHTTP":              HasHTTP(),
		"add":                  func(a, b int) int { return a + b },
	}
}

func Tree(path string, dir string) {
	_ = filepath.Walk(path, func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			fmt.Printf("%s %s (%v bytes)\n", color.GreenString("CREATED"), strings.Replace(path, dir+"/", "", -1), info.Size())
		}
		return nil
	})
}

func Merge[K comparable, V any](m1, m2 map[K]V) map[K]V {
	out := maps.Clone(m1) // Clone m1
	maps.Copy(out, m2)    // Merge m2 in; on conflict, m2 wins
	return out
}

// deprecatedTokenEnv is the environment variable that used to carry the metering
// service's identity.
//
// It is not mapped onto the OneX credential and must not be: the two are
// credentials for different systems, with different audiences, and silently
// reinterpreting one as the other would send a secret to a service it was never
// issued by. It is reported once and ignored.
const deprecatedTokenEnv = "HARNESS_TOKEN"

// WarnDeprecatedEnv reports environment variables that no longer do anything.
//
// Called once from the root pre-run, for the reason the platform gives about its
// own removed switches: a variable that is set and silently ignored is a
// configuration whose author believes something false.
func WarnDeprecatedEnv(errOut io.Writer) {
	if os.Getenv(deprecatedTokenEnv) == "" {
		return
	}
	fmt.Fprintf(errOut, "警告：%s 已废弃并被忽略。它曾是旧计量服务的身份凭据，"+
		"与 OneX 平台不是同一套；请改用 HARNESS_USER_ACCESS_KEY/HARNESS_USER_SECRET_KEY "+
		"或 `harness auth login`。\n", deprecatedTokenEnv)
}

// TemplateDataProvider defines an interface for retrieving
// the absolute path information of a template data source.
// It is intended to abstract any type that can provide the
// absolute file or directory path used during template generation.
type TemplateDataProvider interface {
	// AbsPath returns the absolute filesystem path associated with the template data provider.
	AbsPath(relPath string) string
}

// RenderTemplate renders templates to files using the provided FileManager.
func RenderTemplate(fm *file.FileManager, pairs map[string]string, funcs template.FuncMap, data TemplateDataProvider) error {
	fs := NewFileSystem("/")

	sharedPartial, err := sharedConfigPartial()
	if err != nil {
		return err
	}

	for relPath, tplPath := range pairs {
		dstPath := data.AbsPath(relPath)

		// Read and parse template content
		tplContent, err := fs.Content(tplPath)
		if err != nil {
			return fmt.Errorf("read template %q: %w", tplPath, err)
		}
		tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcs).Parse(tplContent)
		if err != nil {
			return fmt.Errorf("parse template %q for %q: %w", tplPath, dstPath, err)
		}

		for _, sharedTpl := range sharedPartial.Templates() {
			if sharedTpl.Tree == nil {
				continue
			}
			if _, err = tmpl.AddParseTree(sharedTpl.Name(), sharedTpl.Tree); err != nil {
				return fmt.Errorf("add shared partial %q to %q: %w", sharedTpl.Name(), tplPath, err)
			}
		}

		// Execute template
		var buf bytes.Buffer
		if err = tmpl.Execute(&buf, data); err != nil {
			return fmt.Errorf("execute template for %q (tpl: %s): %w", dstPath, color.RedString("%s", tplPath), err)
		}

		// Optional Go formatting
		var out []byte
		if isGoFile(dstPath) {
			out, err = format.Source(buf.Bytes())
			if err != nil {
				// Print the unformatted content to aid debugging
				fmt.Print(color.RedString(buf.String()))
				return fmt.Errorf("format go source %q: %w", dstPath, err)
			}
		} else {
			out = buf.Bytes()
		}

		// Write output
		if err = fm.WriteFile(dstPath, out); err != nil {
			return fmt.Errorf("write file %q: %w", dstPath, err)
		}
	}

	return nil
}

// sharedConfigPartialOnce caches the pre-parsed shared "mb-apiserver-config-body"
// template, avoiding both a repeated FS read and repeated Parse for every file.
var (
	sharedConfigPartialOnce sync.Once
	sharedConfigPartialTmpl *template.Template
	sharedConfigPartialErr  error
)

func sharedConfigPartial() (*template.Template, error) {
	sharedConfigPartialOnce.Do(func() {
		content, err := NewFileSystem("/").Content("/project/configs/mb-apiserver.yaml")
		if err != nil {
			sharedConfigPartialErr = fmt.Errorf("read shared config partial: %w", err)
			return
		}
		sharedConfigPartialTmpl, sharedConfigPartialErr = template.New("shared").Funcs(GetTemplateFuncMap()).Parse(content)
	})
	return sharedConfigPartialTmpl, sharedConfigPartialErr
}

func isGoFile(path string) bool {
	return strings.HasSuffix(path, ".go")
}

// SayHello prints a greeting message in Chinese.
func SayHello() {
	fmt.Println("你好")
}
