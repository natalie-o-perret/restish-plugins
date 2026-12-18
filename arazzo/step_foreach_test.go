package main

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"
	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

const foreachWorkflow = `arazzo: 1.0.1
info: {title: Test, version: 1.0.0}
sourceDescriptions: [{name: pets, url: https://pets.example/openapi.yaml, type: openapi}]
workflows:
  - workflowId: test
    steps:
      - stepId: getOwner
        operationId: getOwner
        parameters: [{name: id, in: path, value: ada}]
        outputs: {pets: $response.body#/pets}
      - stepId: getPets
        operationId: getPet
        parameters: [{name: id, in: path, value: $steps.getOwner.outputs.pets}]
        successCriteria: [{condition: $statusCode == 200}]
        x-restish-foreach: {parameter: id, item: /petId}
        outputs: {pets: $response.body}
    outputs: {pets: $steps.getPets.outputs.pets}
`

type fakePetClient struct {
	requests []string
	missing  string
}

func (c *fakePetClient) Do(request *plugin.HTTPRequestMsg) (*plugin.HTTPResponseMsg, error) {
	c.requests = append(c.requests, request.URI)
	id := strings.TrimPrefix(request.URI, "pets/pets/")
	switch {
	case request.URI == "pets/owners/ada":
		pet := func(id string) any { return map[string]any{"petId": id} }
		return &plugin.HTTPResponseMsg{Status: 200, Body: map[string]any{"pets": []any{pet("1"), pet("2"), pet("3")}}}, nil
	case id == c.missing:
		return &plugin.HTTPResponseMsg{Status: 404, Body: map[string]any{"message": "not found"}}, nil
	}
	return &plugin.HTTPResponseMsg{Status: 200, Body: map[string]any{"id": id}}, nil
}

func runForeachWorkflow(t *testing.T, workflow, missing string) (*fakePetClient, any, error) {
	t.Helper()
	doc, err := libopenapi.NewArazzoDocument([]byte(workflow))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := indexStepExtensions(doc.Workflows[0])
	if err != nil {
		return nil, nil, err
	}
	client := &fakePetClient{missing: missing}
	exec := &executor{client: client, params: indexParameterLocations(doc, doc.Workflows[0]), steps: steps, confirmed: map[string]bool{},
		sources: []*az.ResolvedSource{testOpenAPISource(t, "pets", `openapi: 3.1.0
info: {title: Pets, version: 1}
paths:
  /owners/{id}: {get: {operationId: getOwner, parameters: [{name: id, in: path, required: true, schema: {type: string}}], responses: {'200': {description: OK}}}}
  /pets/{id}: {get: {operationId: getPet, parameters: [{name: id, in: path, required: true, schema: {type: string}}], responses: {'200': {description: OK}}}}
`)}}
	result, err := az.NewEngine(doc, exec, exec.sources).RunWorkflow(context.Background(), "test", nil)
	if err != nil || !result.Success {
		return client, nil, fmt.Errorf("workflow: %v %v", err, result.Error)
	}
	output, err := workflowOutput(result, exec.output)
	return client, output, err
}

func TestStepForeach(t *testing.T) {
	client, output, err := runForeachWorkflow(t, foreachWorkflow, "")
	pets := []any{map[string]any{"id": "1"}, map[string]any{"id": "2"}, map[string]any{"id": "3"}}
	if err != nil || !reflect.DeepEqual(output, map[string]any{"pets": pets}) || len(client.requests) != 4 {
		t.Fatalf("output = %#v, requests = %q, err = %v", output, client.requests, err)
	}
	client, _, err = runForeachWorkflow(t, foreachWorkflow, "2")
	if want := []string{"pets/owners/ada", "pets/pets/1", "pets/pets/2"}; err == nil || !slices.Equal(client.requests, want) {
		t.Fatalf("404 stops: requests = %q, err = %v", client.requests, err)
	}
	for change, want := range map[[2]string]string{
		{"$steps.getOwner.outputs.pets", "ada"}:             "is not a list",
		{"item: /petId", "item: /nope"}:                     "item 0 has no /nope",
		{"item: /petId", "item: petId"}:                     "item starting with /",
		{"{parameter: id, item: /petId}", "{item: /petId}"}: "needs a parameter",
	} {
		if _, _, err := runForeachWorkflow(t, strings.Replace(foreachWorkflow, change[0], change[1], 1), ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want %q", change[1], err, want)
		}
	}
}
