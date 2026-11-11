package engine

import (
	"context"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
)

func fakeLLM(output string) LLMCaller {
	return func(_ context.Context, _ string) (string, error) {
		return suggestMarkerOpen + output + suggestMarkerClose, nil
	}
}

func TestSuggestValid(t *testing.T) {
	s := testSet(t)
	llm := fakeLLM(`{"kind":"resource","scope":"pay","env":"prod","region":"sh","type":"mysql","seq":"01"}`)
	res, err := Suggest(s, llm, "生产环境上海的支付服务要一台 MySQL")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("expected OK, got issues %v", res.Issues)
	}
	if len(res.Generated) == 0 || res.Generated[0].Name != "pay-prod-sh-mysql-01" {
		t.Errorf("generated = %v", res.Generated)
	}
}

func TestSuggestInvalidEnum(t *testing.T) {
	s := testSet(t)
	llm := fakeLLM(`{"kind":"resource","scope":"pay","env":"prod","region":"us-west-1","type":"s3","seq":"01"}`)
	res, err := Suggest(s, llm, "an s3 bucket in us-west-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected not OK")
	}
	if !hasCode(res.Issues, CodeEnumType) {
		t.Errorf("expected enum.type, got %v", res.Issues)
	}
	if !hasCode(res.Issues, CodeEnumRegion) {
		t.Errorf("expected enum.region, got %v", res.Issues)
	}
	if len(res.Suggestions) == 0 {
		t.Errorf("expected nearest-match suggestions")
	}
}

func TestParseSuggestParams(t *testing.T) {
	text := "some chat text " + suggestMarkerOpen + `{"kind":"resource","type":"mysql"}` + suggestMarkerClose + " trailing"
	p, err := parseSuggestParams(text)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != standard.KindResource || p.Type != "mysql" {
		t.Errorf("parsed %+v", p)
	}

	if _, err := parseSuggestParams("no markers here"); err == nil {
		t.Errorf("expected error for missing markers")
	}
}

func TestNearest(t *testing.T) {
	if got, ok := nearest("msql", []string{"mysql", "mongo", "redis"}); !ok || got != "mysql" {
		t.Errorf("nearest(msql) = %q, %v", got, ok)
	}
	if _, ok := nearest("", []string{"mysql"}); ok {
		t.Errorf("nearest with empty input should not match")
	}
}
