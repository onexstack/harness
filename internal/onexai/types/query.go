package types

import (
	"path/filepath"
)

// FindWebServer returns the first web server whose BinaryName matches.
// If binaryName is empty, it returns the first available WebServer.
func (p *Project) FindWebServer(binaryName string) *WebServer {
	ws, _ := p.WebServerByBinary(binaryName)
	return ws
}

// WebServerByBinary returns a web server and a boolean indicating if it was found.
// If binaryName is empty, it defaults to the first non-nil WebServer in the list.
func (p *Project) WebServerByBinary(binaryName string) (*WebServer, bool) {
	for _, ws := range p.WebServers {
		// Skip nil entries to ensure safety
		if ws == nil {
			continue
		}

		// Logic:
		// 1. If binaryName is empty (""), return the first valid server encountered.
		// 2. Otherwise, return the server that strictly matches the binaryName.
		if binaryName == "" || ws.BinaryName == binaryName {
			return ws, true
		}
	}
	return nil, false
}

// FindMQServer returns the first mq server whose BinaryName matches.
func (p *Project) FindMQServer(binaryName string) *MQServer {
	ws, _ := p.MQServerByBinary(binaryName)
	return ws
}

// MQServerByBinary returns a mq server and a boolean indicating if it was found.
func (p *Project) MQServerByBinary(binaryName string) (*MQServer, bool) {
	for _, mq := range p.MQServers {
		// Skip nil entries to ensure safety
		if mq == nil {
			continue
		}

		if binaryName == "" || mq.BinaryName == binaryName {
			return mq, true
		}
	}
	return nil, false
}

// FindJobServer returns the first job server whose BinaryName matches.
func (p *Project) FindJobServer(binaryName string) *JobServer {
	job, _ := p.JobServerByBinary(binaryName)
	return job
}

// JobServerByBinary returns a job server and a boolean indicating if it was found.
func (p *Project) JobServerByBinary(binaryName string) (*JobServer, bool) {
	for _, job := range p.JobServers {
		// Skip nil entries to ensure safety
		if job == nil {
			continue
		}

		if binaryName == "" || job.BinaryName == binaryName {
			return job, true
		}
	}
	return nil, false
}

// FindMCPServer returns the first MCP server whose BinaryName matches.
func (p *Project) FindMCPServer(binaryName string) *MCPServer {
	mcp, _ := p.MCPServerByBinary(binaryName)
	return mcp
}

// MCPServerByBinary returns an MCP server and a boolean indicating if it was found.
func (p *Project) MCPServerByBinary(binaryName string) (*MCPServer, bool) {
	for _, mcp := range p.MCPServers {
		if mcp == nil {
			continue
		}
		if binaryName == "" || mcp.BinaryName == binaryName {
			return mcp, true
		}
	}
	return nil, false
}

// FindCLITool returns the first CLI tool whose BinaryName matches.
// Deprecated: use CLIToolByBinary to get an ok flag and avoid nil-struct ambiguity.
func (p *Project) FindCLITool(binaryName string) *CLITool {
	cli, _ := p.CLIToolByBinary(binaryName)
	return cli
}

// CLIToolByBinary returns a CLI tool and a boolean indicating if it was found.
func (p *Project) CLIToolByBinary(binaryName string) (*CLITool, bool) {
	for _, cli := range p.CLITools {
		// Skip nil entries to ensure safety
		if cli == nil {
			continue
		}

		if binaryName == "" || cli.BinaryName == binaryName {
			return cli, true
		}
	}
	return nil, false
}

// FindDeclServer returns the first declarative API server whose BinaryName matches.
func (p *Project) FindDeclServer(binaryName string) *DeclServer {
	ds, _ := p.DeclServerByBinary(binaryName)
	return ds
}

// FirstDeclServer returns the project's first declarative API server, or nil.
func (p *Project) FirstDeclServer() *DeclServer {
	ds, _ := p.DeclServerByBinary("")
	return ds
}

// DeclServerByBinary returns a declarative API server and a boolean indicating
// whether it was found. If binaryName is empty, it returns the first valid server.
func (p *Project) DeclServerByBinary(binaryName string) (*DeclServer, bool) {
	for _, ds := range p.DeclServers {
		if ds == nil {
			continue
		}
		if binaryName == "" || ds.BinaryName == binaryName {
			return ds, true
		}
	}
	return nil, false
}

// FindControllerManager returns the first controller-manager whose BinaryName matches.
func (p *Project) FindControllerManager(binaryName string) *ControllerManager {
	cm, _ := p.ControllerManagerByBinary(binaryName)
	return cm
}

// ControllerManagerByBinary returns a controller-manager and a boolean indicating
// whether it was found. If binaryName is empty, it returns the first valid one.
func (p *Project) ControllerManagerByBinary(binaryName string) (*ControllerManager, bool) {
	for _, cm := range p.ControllerManagers {
		if cm == nil {
			continue
		}
		if binaryName == "" || cm.BinaryName == binaryName {
			return cm, true
		}
	}
	return nil, false
}

// FindOperator returns the first operator whose BinaryName matches.
func (p *Project) FindOperator(binaryName string) *Operator {
	op, _ := p.OperatorByBinary(binaryName)
	return op
}

// OperatorByBinary returns an operator and a boolean indicating whether it was
// found. If binaryName is empty, it returns the first valid one.
func (p *Project) OperatorByBinary(binaryName string) (*Operator, bool) {
	for _, op := range p.Operators {
		if op == nil {
			continue
		}
		if binaryName == "" || op.BinaryName == binaryName {
			return op, true
		}
	}
	return nil, false
}

// Join builds a path under the project root (WorkDir).
// If WorkDir is empty, it joins the elements as-is.
func (p *Project) Join(elements ...string) string {
	base := ""
	if p != nil && p.M != nil {
		base = p.M.WorkDir
	}
	parts := elements
	if base != "" {
		parts = append([]string{base}, elements...)
	}
	return filepath.Join(parts...)
}

// Root returns the project root directory (WorkDir). Empty if not set.
func (p *Project) Root() string {
	if p == nil || p.M == nil {
		return ""
	}
	return p.M.WorkDir
}

// InternalPkg returns the path to the shared internal package directory.
func (p *Project) InternalPkg() string {
	return filepath.Join("internal", "pkg")
}

// Configs returns the path of configs.
func (p *Project) Configs() string {
	return "configs"
}

// Scripts returns the path to the scripts directory.
func (p *Project) Scripts() string {
	return filepath.Join("scripts")
}

// Examples returns the path to the examples directory.
func (p *Project) Examples() string {
	return filepath.Join("examples")
}
