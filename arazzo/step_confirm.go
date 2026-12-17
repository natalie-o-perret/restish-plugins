package main

import (
	"context"

	az "github.com/pb33f/libopenapi/arazzo"
)

// confirmStep asks before a confirmed step's 1st request. Retries reuse the answer.
func (e *executor) confirmStep(request *az.ExecutionRequest) error {
	key := operationKey(request.OperationID, request.OperationPath)
	if e.steps[key].Confirm == "" || e.confirmed[key] {
		return nil
	}
	values := map[string]any{}
	for _, parameter := range request.ResolvedParameters {
		values["$request."+parameter.In+"."+parameter.Name] = parameter.Value
	}
	if err := e.confirm(e.steps[key].Confirm, values); err != nil {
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
