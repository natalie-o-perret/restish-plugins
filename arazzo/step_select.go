package main

import (
	"context"
	"maps"
	"slices"

	az "github.com/pb33f/libopenapi/arazzo"
)

// selectParameter asks which item of a list parameter to use, for
// x-restish-select. Retries reuse the answer.
func (e *executor) selectParameter(request *az.ExecutionRequest) (*az.ExecutionRequest, error) {
	key := operationKey(request.OperationID, request.OperationPath)
	pick := e.steps[key].Select
	if pick == nil {
		return request, nil
	}
	value, ok := e.selected[key]
	if !ok {
		list, err := decodeValue(request.Parameters[pick.Parameter])
		if err != nil {
			return nil, err
		}
		if value, err = e.choose(list, &selection{Input: pick.Parameter, Label: pick.Label, Value: pick.Value}); err != nil {
			return nil, err
		}
		e.selected[key] = value
	}
	chosen := *request
	chosen.Parameters = maps.Clone(request.Parameters)
	chosen.Parameters[pick.Parameter] = value
	chosen.ResolvedParameters = slices.Clone(request.ResolvedParameters)
	for i := range chosen.ResolvedParameters {
		if chosen.ResolvedParameters[i].Name == pick.Parameter {
			chosen.ResolvedParameters[i].Value = value
		}
	}
	return &chosen, nil
}

// stepChooser stops the whole run when a step select fails, like a confirm "no".
func stepChooser(client selectionClient, cancel context.CancelCauseFunc) func(any, *selection) (any, error) {
	return func(list any, cfg *selection) (any, error) {
		value, err := choose(client, list, cfg)
		if err != nil {
			cancel(err)
		}
		return value, err
	}
}
