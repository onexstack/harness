// Package dict holds the embedded dictionaries and naming formulas extracted
// from the fz-new 00a spec (the single source of truth). It is a leaf package:
// it imports only the standard types package, never the wider harness codebase.
//
// The authoritative data lives in dictionaries.yaml and formulas.yaml, embedded
// with go:embed. A user overlay (a YAML/JSON file under ~/.harness/standard/ or
// passed via --spec-path) is merged on top so enterprises can extend the
// dictionaries without editing the binary — matching the spec's own rule that
// enumerations should live in configuration tables, not be hard-coded.
package dict

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed dictionaries.yaml
var defaultDictionaries []byte

//go:embed formulas.yaml
var defaultFormulas []byte

//go:embed spec.schema.json
var schemaJSON []byte

// BU is a first-level business unit (00a §8, the closed set).
type BU struct {
	ID           string        `yaml:"id" json:"id"`
	Name         string        `yaml:"name" json:"name"`
	ProductLines []ProductLine `yaml:"product_lines" json:"product_lines"`
}

// ProductLine is an L3 product line under a BU.
type ProductLine struct {
	ID         string      `yaml:"id" json:"id"`
	Subdomains []Subdomain `yaml:"subdomains" json:"subdomains"`
}

// Subdomain is an L4 subdomain (technical domain / system domain).
type Subdomain struct {
	ID        string   `yaml:"id" json:"id"`
	Namespace string   `yaml:"namespace" json:"namespace"`
	Services  []string `yaml:"services,omitempty" json:"services,omitempty"`
}

// EnvEntry is an environment id (00a §4, fixed dictionary).
type EnvEntry struct {
	ID    string   `yaml:"id" json:"id"`
	Name  string   `yaml:"name,omitempty" json:"name,omitempty"`
	Alias []string `yaml:"alias,omitempty" json:"alias,omitempty"`
}

// RegionEntry is a region id (00a §4, extensible).
type RegionEntry struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
}

// ResourceType is a component-type abbreviation (00a §2, fixed dictionary).
type ResourceType struct {
	ID           string `yaml:"id" json:"id"`
	Name         string `yaml:"name,omitempty" json:"name,omitempty"`
	SeqExempt    bool   `yaml:"seq_exempt,omitempty" json:"seq_exempt,omitempty"`
	GlobalUnique bool   `yaml:"global_unique,omitempty" json:"global_unique,omitempty"`
}

// AbbrevEntry is a common abbreviation (00a §3).
type AbbrevEntry struct {
	ID   string `yaml:"id" json:"id"`
	Full string `yaml:"full" json:"full"`
}

// GradeTable is one grading table (00a §6): business P0~P3, alert S0~S3, or
// data D1~D4. Columns is the header row; Rows are the data rows.
type GradeTable struct {
	Columns []string   `yaml:"columns" json:"columns"`
	Rows    [][]string `yaml:"rows" json:"rows"`
}

// Grade holds the three grading tables (00a §6.1~6.3).
type Grade struct {
	Business GradeTable `yaml:"business" json:"business"`
	Alert    GradeTable `yaml:"alert" json:"alert"`
	Data     GradeTable `yaml:"data" json:"data"`
}

// Dictionary is the full closed-dictionary set.
type Dictionary struct {
	BU           []BU           `yaml:"bu" json:"bu"`
	Env          []EnvEntry     `yaml:"env" json:"env"`
	Region       []RegionEntry  `yaml:"region" json:"region"`
	ResourceType []ResourceType `yaml:"resource_type" json:"resource_type"`
	Role         []string       `yaml:"role" json:"role"`
	Abbrev       []AbbrevEntry  `yaml:"abbrev" json:"abbrev"`
	Tier         []string       `yaml:"tier" json:"tier"`
	Grade        Grade          `yaml:"grade" json:"grade"`
}

// Formula is the naming formula, regex and length budget for one kind.
type Formula struct {
	Formula       string   `yaml:"formula,omitempty" json:"formula,omitempty"`
	FormatSingle  string   `yaml:"format_single,omitempty" json:"format_single,omitempty"`
	FormatMulti   string   `yaml:"format_multi,omitempty" json:"format_multi,omitempty"`
	Regex         string   `yaml:"regex,omitempty" json:"regex,omitempty"`
	RegexSingle   string   `yaml:"regex_single,omitempty" json:"regex_single,omitempty"`
	RegexMulti    string   `yaml:"regex_multi,omitempty" json:"regex_multi,omitempty"`
	MaxLen        int      `yaml:"max_len,omitempty" json:"max_len,omitempty"`
	RecLen        int      `yaml:"rec_len,omitempty" json:"rec_len,omitempty"`
	ScopeMaxLen   int      `yaml:"scope_max_len,omitempty" json:"scope_max_len,omitempty"`
	ScopeStripped int      `yaml:"scope_stripped_max,omitempty" json:"scope_stripped_max,omitempty"`
	SeqRequired   bool     `yaml:"seq_required,omitempty" json:"seq_required,omitempty"`
	Suffix        []string `yaml:"suffix,omitempty" json:"suffix,omitempty"`
}

// Formulas is the naming formula set keyed by kind.
type Formulas struct {
	Kinds      map[string]Formula `yaml:"kinds" json:"kinds"`
	Transforms []Transform        `yaml:"transforms" json:"transforms"`
}

// Transform is an input normalisation rule applied before generation (e.g. map
// the env alias "pre" to "stg", or the Chinese region name to its id).
type Transform struct {
	Field string   `yaml:"field" json:"field"`
	Op    string   `yaml:"op" json:"op"`
	From  []string `yaml:"from,omitempty" json:"from,omitempty"`
	To    []string `yaml:"to,omitempty" json:"to,omitempty"`
	Limit int      `yaml:"limit,omitempty" json:"limit,omitempty"`
}

// Set is a fully-resolved (merged) dictionary + formula set.
type Set struct {
	Dictionary Dictionary
	Formulas   Formulas
}

// OverlayDir is the directory scanned for user overlay files.
const OverlayDir = ".harness/standard"

var (
	loadOnce sync.Once
	loaded   *Set
	loadErr  error
)

// Load returns the merged dictionary set: the embedded defaults with any user
// overlays (from OverlayDir) merged on top. The result is cached for the process
// lifetime; the cache is bypassed when specPaths is non-empty so tests and
// --spec-path callers get a fresh merge.
func Load(specPaths ...string) (*Set, error) {
	if len(specPaths) == 0 {
		loadOnce.Do(func() {
			loaded, loadErr = load(overlayPaths())
		})
		return loaded, loadErr
	}
	return load(specPaths)
}

// overlayPaths returns the YAML/JSON files under the user overlay dir.
func overlayPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(home, OverlayDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".yaml", ".yml", ".json":
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths
}

// load parses the embedded defaults and merges each overlay path on top.
func load(specPaths []string) (*Set, error) {
	var dict Dictionary
	if err := yaml.Unmarshal(defaultDictionaries, &dict); err != nil {
		return nil, fmt.Errorf("parse embedded dictionaries: %w", err)
	}
	var formulas Formulas
	if err := yaml.Unmarshal(defaultFormulas, &formulas); err != nil {
		return nil, fmt.Errorf("parse embedded formulas: %w", err)
	}

	for _, p := range specPaths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read overlay %q: %w", p, err)
		}
		if err := mergeOverlay(raw, &dict, &formulas); err != nil {
			return nil, fmt.Errorf("merge overlay %q: %w", p, err)
		}
	}
	return &Set{Dictionary: dict, Formulas: formulas}, nil
}

// mergeOverlay decodes raw (YAML or JSON) and merges its dictionaries/formulas
// fields over the defaults. Missing fields keep the default; list-valued
// dictionaries are appended (append wins for id collisions handled by callers).
func mergeOverlay(raw []byte, dict *Dictionary, formulas *Formulas) error {
	var overlay struct {
		Dictionaries map[string]yaml.Node `yaml:"dictionaries"`
		Formulas     Formulas             `yaml:"formulas"`
		Transforms   []Transform          `yaml:"transforms"`
	}
	if err := yaml.Unmarshal(raw, &overlay); err != nil {
		return err
	}
	// Re-marshal the dictionaries map to a plain struct and merge field by field.
	if len(overlay.Dictionaries) > 0 {
		b, err := yaml.Marshal(overlay.Dictionaries)
		if err != nil {
			return err
		}
		var d Dictionary
		if err := yaml.Unmarshal(b, &d); err != nil {
			return fmt.Errorf("parse dictionaries: %w", err)
		}
		mergeDictionary(dict, &d)
	}
	if len(overlay.Formulas.Kinds) > 0 {
		if formulas.Kinds == nil {
			formulas.Kinds = map[string]Formula{}
		}
		for k, v := range overlay.Formulas.Kinds {
			formulas.Kinds[k] = v
		}
	}
	if len(overlay.Formulas.Transforms) > 0 || len(overlay.Transforms) > 0 {
		formulas.Transforms = append(formulas.Transforms, overlay.Formulas.Transforms...)
		formulas.Transforms = append(formulas.Transforms, overlay.Transforms...)
	}
	return nil
}

// mergeDictionary overlays the non-empty fields of src onto dst. List-valued
// dictionaries replace the default entirely when the overlay provides any
// entries (so a user can re-declare the closed set), which is the intended
// "configuration table" override semantics.
func mergeDictionary(dst, src *Dictionary) {
	if len(src.BU) > 0 {
		dst.BU = src.BU
	}
	if len(src.Env) > 0 {
		dst.Env = src.Env
	}
	if len(src.Region) > 0 {
		dst.Region = src.Region
	}
	if len(src.ResourceType) > 0 {
		dst.ResourceType = src.ResourceType
	}
	if len(src.Role) > 0 {
		dst.Role = src.Role
	}
	if len(src.Abbrev) > 0 {
		dst.Abbrev = src.Abbrev
	}
	if len(src.Tier) > 0 {
		dst.Tier = src.Tier
	}
	if len(src.Grade.Business.Rows) > 0 {
		dst.Grade.Business = src.Grade.Business
	}
	if len(src.Grade.Alert.Rows) > 0 {
		dst.Grade.Alert = src.Grade.Alert
	}
	if len(src.Grade.Data.Rows) > 0 {
		dst.Grade.Data = src.Grade.Data
	}
}

// SchemaJSON returns the embedded JSON Schema used by config validate/import.
func SchemaJSON() []byte { return schemaJSON }

// ---------------------------------------------------------------------------
// Accessor helpers used by the engine and commands.
// ---------------------------------------------------------------------------

// BUByID returns the BU with the given id, or nil.
func (d *Dictionary) BUByID(id string) *BU {
	for i := range d.BU {
		if d.BU[i].ID == id {
			return &d.BU[i]
		}
	}
	return nil
}

// HasSubdomain reports whether subdomain belongs to the BU (00a: segment a is unique within b).
func (d *Dictionary) HasSubdomain(buID, subdomain string) bool {
	bu := d.BUByID(buID)
	if bu == nil {
		return false
	}
	for _, pl := range bu.ProductLines {
		for _, sd := range pl.Subdomains {
			if sd.ID == subdomain {
				return true
			}
		}
	}
	return false
}

// SubdomainIDs returns every subdomain id (flat, across all BUs).
func (d *Dictionary) SubdomainIDs() []string {
	var out []string
	seen := map[string]bool{}
	for _, bu := range d.BU {
		for _, pl := range bu.ProductLines {
			for _, sd := range pl.Subdomains {
				if !seen[sd.ID] {
					seen[sd.ID] = true
					out = append(out, sd.ID)
				}
			}
		}
	}
	return out
}

// SubdomainIDsFor returns the subdomain ids of a single BU (00a: segment a is
// unique within b), or nil when the BU is unknown.
func (d *Dictionary) SubdomainIDsFor(buID string) []string {
	bu := d.BUByID(buID)
	if bu == nil {
		return nil
	}
	var out []string
	for _, pl := range bu.ProductLines {
		for _, sd := range pl.Subdomains {
			out = append(out, sd.ID)
		}
	}
	return out
}

// ServicesFor returns the service ids (the s segment) registered under (buID, subdomain),
// or nil when the subdomain is unknown or declares no services. A subdomain with
// no declared services keeps the s segment as a soft-check (the CMDB registry is
// external); a non-empty list enables hard enumeration.
func (d *Dictionary) ServicesFor(buID, subdomain string) []string {
	bu := d.BUByID(buID)
	if bu == nil {
		return nil
	}
	for _, pl := range bu.ProductLines {
		for _, sd := range pl.Subdomains {
			if sd.ID == subdomain {
				return sd.Services
			}
		}
	}
	return nil
}

// EnvIDs returns the canonical environment ids (aliases excluded).
func (d *Dictionary) EnvIDs() []string {
	var out []string
	for _, e := range d.Env {
		out = append(out, e.ID)
	}
	return out
}

// EnvByIDOrAlias resolves an env id or alias to its canonical id.
func (d *Dictionary) EnvByIDOrAlias(v string) (string, bool) {
	for _, e := range d.Env {
		if e.ID == v {
			return e.ID, true
		}
		for _, a := range e.Alias {
			if a == v {
				return e.ID, true
			}
		}
	}
	return "", false
}

// RegionIDs returns the region ids.
func (d *Dictionary) RegionIDs() []string {
	var out []string
	for _, r := range d.Region {
		out = append(out, r.ID)
	}
	return out
}

// ResourceTypeByID returns the resource type with the given id, or nil.
func (d *Dictionary) ResourceTypeByID(id string) *ResourceType {
	for i := range d.ResourceType {
		if d.ResourceType[i].ID == id {
			return &d.ResourceType[i]
		}
	}
	return nil
}

// ResourceTypeIDs returns every resource type id.
func (d *Dictionary) ResourceTypeIDs() []string {
	out := make([]string, 0, len(d.ResourceType))
	for _, r := range d.ResourceType {
		out = append(out, r.ID)
	}
	return out
}
