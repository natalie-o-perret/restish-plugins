package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pb33f/libopenapi"
	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

func main() {
	plugin.Run(plugin.Manifest{Name: "arazzo", Version: "0.1.0", RestishAPIVersion: 2, Hooks: []string{"command"}}, []plugin.CommandDecl{{Name: "workflow", Short: "Run Arazzo workflows"}}, run)
}
func run(_ string, args []string, client *plugin.CommandClient) error {
	file, inputs, yes, err := parseRunArgs(args)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	doc, err := libopenapi.NewArazzoDocument(raw)
	if err != nil {
		return fmt.Errorf("parse Arazzo document: %w", err)
	}
	if !strings.HasPrefix(doc.Arazzo, "1.0.") {
		return fmt.Errorf("unsupported Arazzo version %q: expected 1.0.x", doc.Arazzo)
	}
	if len(doc.SourceDescriptions) == 0 || len(doc.Workflows) != 1 {
		return fmt.Errorf("one-workflow Arazzo document with at least one source required")
	}
	workflow := doc.Workflows[0]
	if result := az.Validate(doc); result != nil && result.HasErrors() {
		return result
	}
	var inputsDoc inputSchema
	var meta workflowMeta
	if workflow.Inputs != nil {
		if err := workflow.Inputs.Decode(&inputsDoc); err != nil {
			return fmt.Errorf("decode workflow inputs: %w", err)
		}
	}
	if workflow.Extensions != nil {
		if node := workflow.Extensions.GetOrZero("x-restish-workflow"); node != nil {
			if err := node.Decode(&meta); err != nil {
				return fmt.Errorf("decode x-restish-workflow: %w", err)
			}
		}
	}
	if err := checkInputNames(inputsDoc, inputs); err != nil {
		return err
	}
	sources, err := loadSources(client, doc)
	if err != nil {
		return err
	}
	steps, err := indexStepExtensions(workflow)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	exec := &executor{client: client, sources: sources, params: indexParameterLocations(doc, workflow),
		steps: steps, confirm: stepConfirmer(client, inputs, yes, cancel), confirmed: map[string]bool{},
		choose: stepChooser(client, cancel), selected: map[string]any{}}
	if err := collectInputs(client, inputsDoc, meta, sources, inputs); err != nil {
		return err
	}
	if err := confirmRun(client, meta.Confirm, inputValues(inputs), yes); err != nil {
		return err
	}
	result, err := az.NewEngine(doc, exec, sources).RunWorkflow(ctx, workflow.WorkflowId, inputs)
	if cause := context.Cause(ctx); cause != nil {
		return cause
	} else if err != nil {
		return fmt.Errorf("run workflow: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("workflow failed: %v", result.Error)
	}
	output, err := workflowOutput(result, exec.output)
	if err != nil {
		return err
	}
	if meta.Format == "table" && os.Getenv("RSH_OUTPUT_FORMAT") == "" {
		formatted, err := table(output, meta.Columns)
		if err != nil {
			return err
		}
		return client.WriteStdout(formatted)
	}
	return client.Response(200, nil, output)
}
