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

const confirmWorkflow = `arazzo: 1.0.1
info: {title: Test, version: 1.0.0}
sourceDescriptions: [{name: pets, url: https://pets.example/openapi.yaml, type: openapi}]
workflows:
  - workflowId: test
    steps:
      - stepId: findOwner
        operationId: getPet
        parameters: [{name: petId, in: path, value: $inputs.petId}]
        outputs: {owner: $response.body#/owner}
      - stepId: givePet
        operationId: givePet
        parameters: [{name: petId, in: path, value: $inputs.petId}, {name: owner, in: query, value: $steps.findOwner.outputs.owner}]
        successCriteria: [{condition: $statusCode == 202}]
        onFailure: [{name: again, type: retry, retryAfter: 0, retryLimit: 2}]
        x-restish-confirm: "Give pet {$request.path.petId} to {$request.query.owner}?"
`

type fakeConfirmClient struct {
	fakeInputClient
	requests []string
	prompts  int
}

func (c *fakeConfirmClient) Do(request *plugin.HTTPRequestMsg) (*plugin.HTTPResponseMsg, error) {
	c.requests = append(c.requests, request.Method+" "+request.URI)
	return &plugin.HTTPResponseMsg{Status: 200, Body: map[string]any{"owner": "ada"}}, nil
}

func (c *fakeConfirmClient) Prompt(message string, hidden bool) (*plugin.PromptResponseMsg, error) {
	c.prompts++
	return c.fakeInputClient.Prompt(message, hidden)
}

func runConfirmWorkflow(t *testing.T, workflow, answer string, yes bool) (*fakeConfirmClient, error) {
	t.Helper()
	doc, err := libopenapi.NewArazzoDocument([]byte(workflow))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := indexStepExtensions(doc.Workflows[0])
	if err != nil {
		return nil, err
	}
	client := &fakeConfirmClient{fakeInputClient: fakeInputClient{answer: &plugin.PromptResponseMsg{Value: answer}}}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	inputs := map[string]any{"petId": "42"}
	exec := &executor{client: client, params: indexParameterLocations(doc, doc.Workflows[0]), steps: steps,
		confirm: stepConfirmer(client, inputs, yes, cancel), confirmed: map[string]bool{},
		sources: []*az.ResolvedSource{testOpenAPISource(t, "pets", `openapi: 3.1.0
info: {title: Pets, version: 1}
paths:
  /pets/{petId}:
    parameters: [{name: petId, in: path, required: true, schema: {type: string}}]
    get: {operationId: getPet, responses: {'200': {description: OK}}}
    put: {operationId: givePet, parameters: [{name: owner, in: query, schema: {type: string}}], responses: {'200': {description: OK}}}
`)}}
	if _, err := az.NewEngine(doc, exec, exec.sources).RunWorkflow(ctx, "test", inputs); err != nil {
		t.Fatal(err)
	}
	return client, context.Cause(ctx)
}

func TestStepConfirm(t *testing.T) {
	get, put := "GET pets/pets/42", "PUT pets/pets/42?owner=ada"
	client, err := runConfirmWorkflow(t, confirmWorkflow, "y", false)
	if want := []string{get, put, put, put}; err != nil || client.prompts != 1 || !slices.Equal(client.requests, want) {
		t.Fatalf("yes: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	if want := "Give pet 42 to ada? [y/N] "; client.prompted != want {
		t.Fatalf("prompt = %q, want %q", client.prompted, want)
	}
	client, err = runConfirmWorkflow(t, confirmWorkflow, "", false)
	if err == nil || !strings.Contains(err.Error(), "--yes") || client.prompts != 1 || !slices.Equal(client.requests, []string{get}) {
		t.Fatalf("no: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	if client, err = runConfirmWorkflow(t, confirmWorkflow, "", true); err != nil || client.prompts != 0 || len(client.requests) != 4 {
		t.Fatalf("--yes: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	twice := strings.Replace(confirmWorkflow, "operationId: getPet", "operationId: givePet", 1)
	if _, err := runConfirmWorkflow(t, twice, "y", false); err == nil || !strings.Contains(err.Error(), "no other step") {
		t.Fatalf("shared operation = %v", err)
	}
}
