// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package syncproto implements the `harness sync-proto` command, which
// incrementally syncs newly added scalar fields from protoc-generated .pb.go
// files into their corresponding model structs. It only adds missing fields
// and never deletes or rewrites existing ones.
package syncproto

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/create"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	specproto "code.feizaonet.com/ai/harness/internal/harness/spec/proto"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

var syncProtoLongDesc = templates.LongDesc(`
	Sync protobuf fields into model structs.

	Reads the protoc-generated .pb.go files under pkg/api and appends any newly
	added scalar fields to the corresponding model structs under
	internal/<name>/model. Fields already present in the model are left
	untouched, and fields removed from the proto are preserved (add-only).`)

// SyncProtoOptions holds flags and runtime state for the 'sync-proto' command.
type SyncProtoOptions struct {
	RootDir    string
	BinaryName string

	Project *types.Project

	genericiooptions.IOStreams
}

// NewSyncProtoOptions returns default options for sync-proto.
func NewSyncProtoOptions(ioStreams genericiooptions.IOStreams) *SyncProtoOptions {
	return &SyncProtoOptions{IOStreams: ioStreams}
}

// NewCmdSyncProto builds the 'sync-proto' cobra command.
func NewCmdSyncProto(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewSyncProtoOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "sync-proto",
		DisableFlagsInUseLine: true,
		Short:                 "Sync protobuf fields into model structs",
		Long:                  syncProtoLongDesc,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(cmd))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run())
		},
	}

	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target web server binary name (e.g., mb-apiserver).")
	_ = cmd.MarkFlagRequired("binary-name")

	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	_ = cmd.Flags().MarkHidden("root-dir")

	return cmd
}

// Complete resolves the root directory and loads project metadata.
func (o *SyncProtoOptions) Complete(cmd *cobra.Command) error {
	if o.RootDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		o.RootDir = wd
	}

	proj, err := loadCompletedProject(o.RootDir)
	if err != nil {
		return err
	}
	o.Project = proj
	return nil
}

// Validate checks required inputs and project state.
func (o *SyncProtoOptions) Validate(_ *cobra.Command) error {
	if o.Project.FindWebServer(o.BinaryName) == nil {
		return fmt.Errorf("web server/binary %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run syncs fields for every resource model of the target web server.
func (o *SyncProtoOptions) Run() error {
	ws := o.Project.FindWebServer(o.BinaryName).Complete(o.Project)
	fm := file.NewFileManager(o.RootDir, false)

	entries, err := os.ReadDir(ws.ModelDir())
	if err != nil {
		return fmt.Errorf("read model dir: %w", err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".gen.go") {
			continue
		}

		singularLower := strings.TrimSuffix(name, "_spec.gen.go")
		if singularLower == name {
			singularLower = strings.TrimSuffix(name, ".gen.go")
		}
		singularName := strutil.UpperFirst(strutil.CamelCase(singularLower))
		modelStruct := singularName + "M"

		pbGoFile := filepath.Join(ws.APIDir(), singularLower+".pb.go")
		if _, err := os.Stat(pbGoFile); err != nil {
			// The .pb.go is produced by protoc; skip until it exists.
			continue
		}

		fields, err := specproto.Parse(pbGoFile, singularName)
		if err != nil {
			return fmt.Errorf("sync %s: %w", singularLower, err)
		}

		specs := make([]file.FieldSpec, 0, len(fields))
		for _, f := range fields {
			specs = append(specs, file.FieldSpec{
				Name:     f.Name,
				GoType:   f.GoType(),
				GormTag:  f.GormTag(),
				JSONName: f.JSONName,
			})
		}

		if err := fm.AddStructFields(filepath.Join(ws.ModelDir(), name), modelStruct, specs); err != nil {
			return fmt.Errorf("sync %s model: %w", singularLower, err)
		}
	}
	return nil
}

// loadCompletedProject loads the PROJECT file and derives metadata, mirroring
// the create command's project loading.
func loadCompletedProject(rootDir string) (*types.Project, error) {
	proj, err := create.LoadProjectFromFile(filepath.Join(rootDir, known.ProjectFileName))
	if err != nil {
		return nil, err
	}
	proj.M = (&types.ProjectGen{
		WorkDir:    rootDir,
		APIVersion: "v1",
		APIAlias:   "v1",
		ModuleName: create.MustModulePath(proj.Metadata.ModulePath, rootDir),
	}).Complete()
	proj.M.ProjectName = filepath.Base(rootDir)
	proj.M.RegistryPrefix = proj.Metadata.Image.RegistryPrefix
	return proj, nil
}
