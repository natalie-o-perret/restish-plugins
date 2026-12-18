package main

import (
	"maps"
	"strings"
	"testing"

	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

type fakeInputClient struct {
	fakeSelectionClient
	answer   *plugin.PromptResponseMsg
	prompted string
}

func (c *fakeInputClient) Prompt(message string, hidden bool) (*plugin.PromptResponseMsg, error) {
	c.prompted = message
	if c.answer != nil {
		return c.answer, nil
	}
	return c.fakeSelectionClient.Prompt(message, hidden)
}

func TestParseRunArgs(t *testing.T) {
	file, inputs, yes, err := parseRunArgs([]string{"run", "pets.yaml", "petId=42", "--yes", "note=a=b", "empty="})
	if err != nil || file != "pets.yaml" || !yes {
		t.Fatalf("file=%q yes=%t err=%v", file, yes, err)
	}
	if want := map[string]any{"petId": "42", "note": "a=b", "empty": ""}; !maps.Equal(inputs, want) {
		t.Fatalf("inputs = %#v, want %#v", inputs, want)
	}
	for _, args := range [][]string{nil, {"run"}, {"list", "pets.yaml"}, {"run", "pets.yaml", "petId"}, {"run", "pets.yaml", "=42"}, {"run", "pets.yaml", "petId=1", "petId=2"}} {
		if _, _, _, err := parseRunArgs(args); err == nil {
			t.Fatalf("parseRunArgs(%q) accepted", args)
		}
	}
}

func TestCheckInputNames(t *testing.T) {
	schema := inputSchema{Required: []string{"petId"}, Properties: map[string]any{"note": nil}}
	if err := checkInputNames(schema, map[string]any{"petId": "42", "note": ""}); err != nil {
		t.Fatal(err)
	}
	if err := checkInputNames(schema, map[string]any{"petid": "42"}); err == nil || !strings.Contains(err.Error(), `"petid"`) {
		t.Fatalf("typo accepted: %v", err)
	}
}

func TestCollectInputs(t *testing.T) {
	schema := inputSchema{Required: []string{"petId", "owner"}}
	meta := workflowMeta{Select: selections{{Input: "petId", Source: "pets", Path: "/pets", Items: "pets", Label: "name", Value: "id"}}}
	sources := []*az.ResolvedSource{{Name: "pets"}}

	client := new(fakeInputClient)
	inputs := map[string]any{"petId": "42", "owner": "Ada"}
	if err := collectInputs(client, schema, meta, sources, inputs); err != nil {
		t.Fatal(err)
	}
	if client.request != nil || inputs["petId"] != "42" || inputs["owner"] != "Ada" {
		t.Fatalf("given inputs not kept: request=%v inputs=%v", client.request, inputs)
	}

	inputs = map[string]any{}
	if err := collectInputs(client, schema, meta, sources, inputs); err != nil {
		t.Fatal(err)
	}
	if client.request == nil || inputs["petId"] != "7" || inputs["owner"] != "2" {
		t.Fatalf("selector and prompt not used: inputs=%v", inputs)
	}
}
