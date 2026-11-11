package types

// MergeServices appends services from new into p, skipping duplicates by BinaryName.
// Existing p.Metadata is preserved (not overwritten by new). Use this when adding a
// second service type to a project that already has services from a previous create
// command (e.g., adding "create jobserver" after "create webserver").
//
// Returns p for convenience, so callers can chain:
//
//	proj = existing.MergeServices(new).Complete(...)
func (p *Project) MergeServices(new *Project) *Project {
	if new == nil {
		return p
	}

	// Collect existing binary names per service type for dedup.
	webNames := make(map[string]bool, len(p.WebServers))
	for _, ws := range p.WebServers {
		if ws != nil {
			webNames[ws.BinaryName] = true
		}
	}
	for _, ws := range new.WebServers {
		if ws != nil && !webNames[ws.BinaryName] {
			p.WebServers = append(p.WebServers, ws)
			webNames[ws.BinaryName] = true
		}
	}

	jobNames := make(map[string]bool, len(p.JobServers))
	for _, js := range p.JobServers {
		if js != nil {
			jobNames[js.BinaryName] = true
		}
	}
	for _, js := range new.JobServers {
		if js != nil && !jobNames[js.BinaryName] {
			p.JobServers = append(p.JobServers, js)
			jobNames[js.BinaryName] = true
		}
	}

	mqNames := make(map[string]bool, len(p.MQServers))
	for _, mq := range p.MQServers {
		if mq != nil {
			mqNames[mq.BinaryName] = true
		}
	}
	for _, mq := range new.MQServers {
		if mq != nil && !mqNames[mq.BinaryName] {
			p.MQServers = append(p.MQServers, mq)
			mqNames[mq.BinaryName] = true
		}
	}

	mcpNames := make(map[string]bool, len(p.MCPServers))
	for _, mcp := range p.MCPServers {
		if mcp != nil {
			mcpNames[mcp.BinaryName] = true
		}
	}
	for _, mcp := range new.MCPServers {
		if mcp != nil && !mcpNames[mcp.BinaryName] {
			p.MCPServers = append(p.MCPServers, mcp)
			mcpNames[mcp.BinaryName] = true
		}
	}

	cliNames := make(map[string]bool, len(p.CLITools))
	for _, cli := range p.CLITools {
		if cli != nil {
			cliNames[cli.BinaryName] = true
		}
	}
	for _, cli := range new.CLITools {
		if cli != nil && !cliNames[cli.BinaryName] {
			p.CLITools = append(p.CLITools, cli)
			cliNames[cli.BinaryName] = true
		}
	}

	declNames := make(map[string]bool, len(p.DeclServers))
	for _, ds := range p.DeclServers {
		if ds != nil {
			declNames[ds.BinaryName] = true
		}
	}
	for _, ds := range new.DeclServers {
		if ds != nil && !declNames[ds.BinaryName] {
			p.DeclServers = append(p.DeclServers, ds)
			declNames[ds.BinaryName] = true
		}
	}

	cmNames := make(map[string]bool, len(p.ControllerManagers))
	for _, cm := range p.ControllerManagers {
		if cm != nil {
			cmNames[cm.BinaryName] = true
		}
	}
	for _, cm := range new.ControllerManagers {
		if cm != nil && !cmNames[cm.BinaryName] {
			p.ControllerManagers = append(p.ControllerManagers, cm)
			cmNames[cm.BinaryName] = true
		}
	}

	opNames := make(map[string]bool, len(p.Operators))
	for _, op := range p.Operators {
		if op != nil {
			opNames[op.BinaryName] = true
		}
	}
	for _, op := range new.Operators {
		if op != nil && !opNames[op.BinaryName] {
			p.Operators = append(p.Operators, op)
			opNames[op.BinaryName] = true
		}
	}

	return p
}
