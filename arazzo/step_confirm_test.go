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
sourceDescriptions: [{name: hosts, url: https://hosts.example/openapi.yaml, type: openapi}]
workflows:
  - workflowId: test
    steps:
      - stepId: findZone
        operationId: getHost
        parameters: [{name: name, in: path, value: $inputs.host}]
        outputs: {zone: $response.body#/zone}
      - stepId: power
        operationId: setPower
        parameters: [{name: name, in: path, value: $inputs.host}, {name: zone, in: query, value: $steps.findZone.outputs.zone}]
        successCriteria: [{condition: $statusCode == 202}]
        onFailure: [{name: again, type: retry, retryAfter: 0, retryLimit: 2}]
        x-restish-confirm: "Power off {$request.path.name} in {$request.query.zone}?"
`

type fakeConfirmClient struct {
	fakeInputClient
	requests []string
	prompts  int
}

func (c *fakeConfirmClient) Do(request *plugin.HTTPRequestMsg) (*plugin.HTTPResponseMsg, error) {
	c.requests = append(c.requests, request.Method+" "+request.URI)
	return &plugin.HTTPResponseMsg{Status: 200, Body: map[string]any{"zone": "zone-a"}}, nil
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
	confirms, err := indexStepConfirms(doc.Workflows[0])
	if err != nil {
		return nil, err
	}
	client := &fakeConfirmClient{fakeInputClient: fakeInputClient{answer: &plugin.PromptResponseMsg{Value: answer}}}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	inputs := map[string]any{"host": "web-1"}
	exec := &executor{client: client, params: indexParameterLocations(doc, doc.Workflows[0]), confirms: confirms,
		confirm: stepConfirmer(client, inputs, yes, cancel), confirmed: map[string]bool{},
		sources: []*az.ResolvedSource{testOpenAPISource(t, "hosts", `openapi: 3.1.0
info: {title: Hosts, version: 1}
paths:
  /hosts/{name}:
    parameters: [{name: name, in: path, required: true, schema: {type: string}}]
    get: {operationId: getHost, responses: {'200': {description: OK}}}
    put: {operationId: setPower, parameters: [{name: zone, in: query, schema: {type: string}}], responses: {'200': {description: OK}}}
`)}}
	if _, err := az.NewEngine(doc, exec, exec.sources).RunWorkflow(ctx, "test", inputs); err != nil {
		t.Fatal(err)
	}
	return client, context.Cause(ctx)
}

func TestStepConfirm(t *testing.T) {
	get, put := "GET hosts/hosts/web-1", "PUT hosts/hosts/web-1?zone=zone-a"
	client, err := runConfirmWorkflow(t, confirmWorkflow, "y", false)
	if want := []string{get, put, put, put}; err != nil || client.prompts != 1 || !slices.Equal(client.requests, want) {
		t.Fatalf("yes: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	if want := "Power off web-1 in zone-a? [y/N] "; client.prompted != want {
		t.Fatalf("prompt = %q, want %q", client.prompted, want)
	}
	client, err = runConfirmWorkflow(t, confirmWorkflow, "", false)
	if err == nil || !strings.Contains(err.Error(), "--yes") || client.prompts != 1 || !slices.Equal(client.requests, []string{get}) {
		t.Fatalf("no: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	if client, err = runConfirmWorkflow(t, confirmWorkflow, "", true); err != nil || client.prompts != 0 || len(client.requests) != 4 {
		t.Fatalf("--yes: prompts=%d requests=%q err=%v", client.prompts, client.requests, err)
	}
	twice := strings.Replace(confirmWorkflow, "operationId: getHost", "operationId: setPower", 1)
	if _, err := runConfirmWorkflow(t, twice, "y", false); err == nil || !strings.Contains(err.Error(), "no other step") {
		t.Fatalf("shared operation = %v", err)
	}
}
