package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"
	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

const selectWorkflow = `arazzo: 1.0.1
info: {title: Test, version: 1.0.0}
sourceDescriptions: [{name: pets, url: https://pets.example/openapi.yaml, type: openapi}]
workflows:
  - workflowId: test
    steps:
      - stepId: getOwner
        operationId: getOwner
        parameters: [{name: id, in: path, value: ada}]
        outputs: {pets: $response.body#/pets}
      - stepId: getPet
        operationId: getPet
        parameters: [{name: id, in: path, value: $steps.getOwner.outputs.pets}]
        successCriteria: [{condition: $statusCode == 202}]
        onFailure: [{name: again, type: retry, retryAfter: 0, retryLimit: 2}]
        x-restish-select: {parameter: id, label: name, value: id}
        x-restish-confirm: "Show pet {$request.path.id}?"
`

type fakeAnswerClient struct {
	fakeSelectionClient
	answers, prompts, requests []string
}

func (c *fakeAnswerClient) Do(request *plugin.HTTPRequestMsg) (*plugin.HTTPResponseMsg, error) {
	c.requests = append(c.requests, request.URI)
	return &plugin.HTTPResponseMsg{Status: 200, Body: map[string]any{"pets": []any{
		map[string]any{"id": "1", "name": "Mochi"}, map[string]any{"id": "2", "name": "Pixel"}}}}, nil
}

func (c *fakeAnswerClient) Prompt(message string, _ bool) (*plugin.PromptResponseMsg, error) {
	c.prompts = append(c.prompts, message)
	answer := c.answers[0]
	c.answers = c.answers[1:]
	return &plugin.PromptResponseMsg{Value: answer}, nil
}

func runSelectWorkflow(t *testing.T, workflow string, answers ...string) (*fakeAnswerClient, error) {
	t.Helper()
	doc, err := libopenapi.NewArazzoDocument([]byte(workflow))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := indexStepExtensions(doc.Workflows[0])
	if err != nil {
		return nil, err
	}
	client := &fakeAnswerClient{answers: answers}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	exec := &executor{client: client, params: indexParameterLocations(doc, doc.Workflows[0]), steps: steps,
		confirm: stepConfirmer(client, nil, false, cancel), confirmed: map[string]bool{},
		choose: stepChooser(client, cancel), selected: map[string]any{},
		sources: []*az.ResolvedSource{testOpenAPISource(t, "pets", `openapi: 3.1.0
info: {title: Pets, version: 1}
paths:
  /owners/{id}: {get: {operationId: getOwner, parameters: [{name: id, in: path, required: true, schema: {type: string}}], responses: {'200': {description: OK}}}}
  /pets/{id}: {get: {operationId: getPet, parameters: [{name: id, in: path, required: true, schema: {type: string}}], responses: {'200': {description: OK}}}}
`)}}
	if _, err := az.NewEngine(doc, exec, exec.sources).RunWorkflow(ctx, "test", nil); err != nil {
		t.Fatal(err)
	}
	return client, context.Cause(ctx)
}

func TestStepSelect(t *testing.T) {
	client, err := runSelectWorkflow(t, selectWorkflow, "2", "y")
	owner, pet := "pets/owners/ada", "pets/pets/2"
	if want := []string{owner, pet, pet, pet}; err != nil || !slices.Equal(client.requests, want) || client.output != "1) Mochi\n2) Pixel\n" {
		t.Fatalf("requests = %q, listed %q, err = %v", client.requests, client.output, err)
	}
	if want := []string{"Select id [1-2]: ", "Show pet 2? [y/N] "}; !slices.Equal(client.prompts, want) {
		t.Fatalf("prompts = %q, want %q", client.prompts, want)
	}
	client, err = runSelectWorkflow(t, selectWorkflow, "9")
	if err == nil || !strings.Contains(err.Error(), "from 1 to 2") || len(client.prompts) != 1 || len(client.requests) != 1 {
		t.Fatalf("bad pick: prompts = %q, requests = %q, err = %v", client.prompts, client.requests, err)
	}
	for _, change := range [][2]string{
		{"label: name, ", ""},
		{"x-restish-confirm", "x-restish-foreach: {parameter: id}\n        x-restish-confirm"},
	} {
		if _, err := runSelectWorkflow(t, strings.Replace(selectWorkflow, change[0], change[1], 1)); err == nil || !strings.Contains(err.Error(), "x-restish-select needs") {
			t.Fatalf("%q accepted: %v", change[1], err)
		}
	}
}
