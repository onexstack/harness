// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package render provides the table/json/yaml output shared by commands that
// print a list of records. Machine-readable results (json/yaml) are written to
// the caller's writer (stdout) so MCP tools and scripts get a clean payload;
// the human-facing table is styled with tablewriter for terminal use.
//
// It lives here rather than under a feature package because more than one
// feature renders lists: the naming-standard commands and the local-service
// commands both need exactly this contract.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"gopkg.in/yaml.v3"
)

// Format is a supported output format.
type Format string

const (
	FormatTable Format = "table"
	// FormatWide is the table plus the columns that did not fit. It is a
	// pseudo-format, not a serialisation: it renders through the same table
	// path, and the caller decides what "wider" means for its own records.
	FormatWide Format = "wide"
	FormatJSON Format = "json"
	FormatYAML Format = "yaml"
)

// Formats lists every format that every command supports (for help and shell
// completion). wide is deliberately absent: a command that has no extra column
// to show would be promising something it cannot deliver. Such a command
// registers FormatsWide instead.
var Formats = []string{string(FormatTable), string(FormatJSON), string(FormatYAML)}

// FormatsWide is Formats plus wide, for commands that do add columns.
var FormatsWide = []string{
	string(FormatTable), string(FormatWide), string(FormatJSON), string(FormatYAML),
}

// ParseFormat normalises a user-supplied format string to a Format, defaulting
// to table. Unknown values fall back to table so a typo never crashes a run.
func ParseFormat(s string) Format {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "wide":
		return FormatWide
	case "json":
		return FormatJSON
	case "yaml", "yml":
		return FormatYAML
	default:
		return FormatTable
	}
}

// IsTable reports whether format renders as a human-facing table — true for
// table and for wide, which is a table with more columns. A caller uses it to
// tell "a person is reading this" from "a machine is", which decides both
// whether progress lines may be interleaved and whether the record is rendered
// as a row at all.
func IsTable(format string) bool {
	f := ParseFormat(format)
	return f == FormatTable || f == FormatWide
}

// Render writes v in the requested format. For table it renders headers+rows;
// for json/yaml it marshals v (the structured value) so the machine payload is
// a faithful, tagged representation independent of the table layout.
func Render(w io.Writer, format string, v any, headers []string, rows [][]string) error {
	return RenderColor(w, format, v, headers, rows, true)
}

// RenderColor is Render with explicit control over ANSI colour in the table.
//
// Colour has to be switched off when the writer is not a terminal. An MCP tool
// call captures the command's stdout into a buffer, so escape sequences survive
// into the tool result, where they are noise a reader has to step around and
// width the renderer cannot account for.
//
// wide falls through to the table path unchanged: it is the caller's headers
// and rows that make it wider, not this function.
func RenderColor(w io.Writer, format string, v any, headers []string, rows [][]string, color bool) error {
	switch ParseFormat(format) {
	case FormatJSON:
		return writeJSON(w, v)
	case FormatYAML:
		return writeYAML(w, v)
	default:
		return writeTable(w, headers, rows, color)
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func writeYAML(w io.Writer, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal yaml: %w", err)
	}
	_, err = w.Write(b)
	return err
}

func writeTable(w io.Writer, headers []string, rows [][]string, color bool) error {
	tw := tablewriter.NewWriter(w)
	tw.SetBorder(false)
	tw.SetAutoFormatHeaders(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetColumnSeparator("")
	tw.SetRowSeparator("")
	tw.SetCenterSeparator("")
	// Flush left, columns two spaces apart — the table convention of this
	// project (cmd/util.TableWriterDefaultConfig sets the same pair).
	//
	// Without it tablewriter draws the gutters itself as " " + cell + " " on
	// both sides of every column, so each line opens with two spaces that mean
	// nothing and push the table one column right wherever it is read on a
	// terminal. noWhiteSpace moves that spacing to tablePadding, which is the
	// only thing printed between two cells.
	tw.SetTablePadding("  ")
	tw.SetNoWhiteSpace(true)
	// No separator line under the header. With the border off and the row
	// separator empty, that "line" renders as a blank row — which reads as an
	// accidental gap between the heading and the data it labels.
	tw.SetHeaderLine(false)
	if len(headers) > 0 {
		tw.SetHeader(coloredHeaders(headers, color))
	}
	tw.AppendBulk(rows)
	tw.Render()
	return nil
}

// headerColor is the colour of the heading row: every cell of it, all of them
// green, so the row reads as a single band rather than six decisions.
const headerColor color.Attribute = color.FgGreen

// coloredHeaders paints the headings, returning them untouched when the caller
// asked for a plain table (RenderColor's colour argument, which the caller
// decides from the writer: see its doc).
//
// The colour is applied here rather than through tablewriter's SetHeaderColor
// because that route wraps each heading in escapes *after* measuring it and
// pads it with a space that the rows do not have — so a coloured table drifts
// one column per column to the right of its own data. A heading painted here is
// measured by tablewriter with its escapes stripped (DisplayWidth), and laid
// out exactly like a cell of data.
func coloredHeaders(headers []string, paint bool) []string {
	if !paint {
		return headers
	}
	out := make([]string, len(headers))
	// EnableColor is what colorEnabled already decided, re-stated to fatih/color
	// so a second, global answer (see colorEnabled) cannot override it.
	col := color.New(headerColor)
	col.EnableColor()
	for i, h := range headers {
		out[i] = col.Sprint(h)
	}
	return out
}
