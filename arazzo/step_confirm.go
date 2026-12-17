package main

import (
	"context"
	"fmt"

	az "github.com/pb33f/libopenapi/arazzo"
	high "github.com/pb33f/libopenapi/datamodel/high/arazzo"
)

// indexStepConfirms maps each operation to its step's x-restish-confirm. The
// executor only sees the operation, so a confirmed one must belong to one step.
func indexStepConfirms(workflow *high.Workflow) (map[string]string, error) {
	confirms, seen := map[string]string{}, map[string]bool{}
	for _, step := range workflow.Steps {
		var message string
		if step == nil {
			continue
		} else if step.Extensions != nil {
			if node := step.Extensions.GetOrZero("x-restish-confirm"); node != nil {
				if err := node.Decode(&message); err != nil {
					return nil, fmt.Errorf("step %q: decode x-restish-confirm: %w", step.StepId, err)
				}
			}
		}
		if step.WorkflowId != "" {
			if message != "" {
				return nil, fmt.Errorf("step %q: x-restish-confirm needs an operation step", step.StepId)
			}
			continue
		}
		key := operationKey(step.OperationId, step.OperationPath)
		if seen[key] && (message != "" || confirms[key] != "") {
			return nil, fmt.Errorf("step %q: x-restish-confirm needs an operation no other step calls", step.StepId)
		}
		seen[key] = true
		if message != "" {
			confirms[key] = message
		}
	}
	return confirms, nil
}

// confirmStep asks before a confirmed step's 1st request. Retries reuse the answer.
func (e *executor) confirmStep(request *az.ExecutionRequest) error {
	key := operationKey(request.OperationID, request.OperationPath)
	if e.confirms[key] == "" || e.confirmed[key] {
		return nil
	}
	values := map[string]any{}
	for _, parameter := range request.ResolvedParameters {
		values["$request."+parameter.In+"."+parameter.Name] = parameter.Value
	}
	if err := e.confirm(e.confirms[key], values); err != nil {
		return err
	}
	e.confirmed[key] = true
	return nil
}

// stepConfirmer stops the whole run on a "no", so failure actions can't retry
// the step or jump past it.
func stepConfirmer(client selectionClient, inputs map[string]any, yes bool, cancel context.CancelCauseFunc) func(string, map[string]any) error {
	return func(message string, values map[string]any) error {
		for name, value := range inputValues(inputs) {
			values[name] = value
		}
		err := confirmRun(client, message, values, yes)
		if err != nil {
			cancel(err)
		}
		return err
	}
}

func inputValues(inputs map[string]any) map[string]any {
	values := make(map[string]any, len(inputs))
	for name, value := range inputs {
		values["$inputs."+name] = value
	}
	return values
}
