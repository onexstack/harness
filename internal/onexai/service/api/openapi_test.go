// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// TestTheDocumentAndTheRoutesAgree is what stands in for generating the
// document.
//
// A hand-written spec's failure mode is not that it is wrong on the day it is
// written; it is that it stops being right. So the comparison is in both
// directions — an endpoint that exists and is undocumented fails, and one that
// is documented and does not exist fails — and the summaries are compared
// exactly, because a document that describes the endpoints approximately is a
// document a reader has to check against the code anyway.
func TestTheDocumentAndTheRoutesAgree(t *testing.T) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(spec)
	if err != nil {
		t.Fatalf("openapi.yaml does not parse: %v", err)
	}
	if err := doc.Validate(loader.Context); err != nil {
		t.Fatalf("openapi.yaml is not a valid document: %v", err)
	}

	documented := map[string]map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if documented[path] == nil {
				documented[path] = map[string]bool{}
			}
			documented[path][method] = true

			if op.OperationID == "" {
				t.Errorf("%s %s has no operationId", method, path)
			}
			if strings.TrimSpace(op.Summary) == "" {
				t.Errorf("%s %s has no summary", method, path)
			}
		}
	}

	for _, rt := range Routes() {
		item := doc.Paths.Find(rt.Path)
		if item == nil {
			t.Errorf("the route %s %s is not in the document", rt.Method, rt.Path)
			continue
		}
		op := item.GetOperation(rt.Method)
		if op == nil {
			t.Errorf("the route %s %s is in the document under another method", rt.Method, rt.Path)
			continue
		}
		if op.Summary != rt.Summary {
			t.Errorf("%s %s is described two ways:\n  document: %s\n  route:    %s",
				rt.Method, rt.Path, op.Summary, rt.Summary)
		}
		delete(documented[rt.Path], rt.Method)
	}

	for path, methods := range documented {
		for method := range methods {
			t.Errorf("the document promises %s %s, which no route serves", method, path)
		}
	}
}
