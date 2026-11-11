package file

import (
	"fmt"
	"os"
	"strings"
)

// SubAppRegistration describes a sub-application entry to insert into the main
// app's useSubAppConfig.ts. The fields mirror nexus's SubAppConfig interface.
type SubAppRegistration struct {
	Name        string
	URL         string
	Title       string
	Icon        string
	Category    string
	SubCategory string
	Description string
}

// subAppConfigsAnchor is the exact text that precedes the subAppConfigs array
// in apps/main/src/hooks/useSubAppConfig.ts.
const subAppConfigsAnchor = "const subAppConfigs: SubAppConfig[] = ["

// RegisterSubApp inserts a sub-application entry into the main app's
// useSubAppConfig.ts. It is idempotent: if an entry with the same name already
// exists, the file is left unchanged.
func (fm *FileManager) RegisterSubApp(filePath string, reg SubAppRegistration) error {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read %s: %w", filePath, err)
	}
	content := string(b)

	// Idempotency: skip if an entry with this name is already registered.
	if strings.Contains(content, fmt.Sprintf("name: '%s'", reg.Name)) {
		return nil
	}

	idx := strings.Index(content, subAppConfigsAnchor)
	if idx < 0 {
		return fmt.Errorf("anchor %q not found in %s", subAppConfigsAnchor, filePath)
	}

	// Insert the entry right after the opening bracket, making it the first
	// element of the array. Works for both empty ([]) and populated arrays.
	entry := buildSubAppEntry(reg)
	updated := content[:idx+len(subAppConfigsAnchor)] + "\n" + entry + content[idx+len(subAppConfigsAnchor):]

	if err := os.WriteFile(filePath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", filePath, err)
	}

	fm.Print(Updated, filePath)
	return nil
}

// buildSubAppEntry renders a SubAppConfig object literal (with two-space
// indentation and a trailing comma) suitable for insertion into subAppConfigs.
func buildSubAppEntry(reg SubAppRegistration) string {
	var sb strings.Builder
	sb.WriteString("  {\n")
	sb.WriteString(fmt.Sprintf("    name: '%s',\n", reg.Name))
	sb.WriteString(fmt.Sprintf("    url: '%s',\n", reg.URL))
	sb.WriteString(fmt.Sprintf("    title: '%s',\n", reg.Title))
	sb.WriteString(fmt.Sprintf("    icon: '%s',\n", reg.Icon))
	sb.WriteString(fmt.Sprintf("    category: '%s',\n", reg.Category))
	sb.WriteString(fmt.Sprintf("    subCategory: '%s',\n", reg.SubCategory))
	sb.WriteString(fmt.Sprintf("    description: '%s',\n", reg.Description))
	sb.WriteString("  },\n")
	return sb.String()
}
