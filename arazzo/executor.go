package main

import (
	"context"

	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

type executor struct {
	client  requestClient
	sources []*az.ResolvedSource
	params  parameterLocations
	output  any

	steps     map[string]stepExtension // operation key -> x-restish-* settings
	confirm   func(message string, values map[string]any) error
	confirmed map[string]bool
	choose    func(list any, cfg *selection) (any, error)
	selected  map[string]any
}

type requestClient interface {
	Do(*plugin.HTTPRequestMsg) (*plugin.HTTPResponseMsg, error)
}

func (e *executor) Execute(_ context.Context, request *az.ExecutionRequest) (*az.ExecutionResponse, error) {
	operation, err := resolveOperation(request, e.sources)
	if err != nil {
		return nil, err
	}
	if err := validateParameterLocations(operationKey(request.OperationID, request.OperationPath), request.Parameters, operation, e.params); err != nil {
		return nil, err
	}
	if request, err = e.selectParameter(request); err != nil {
		return nil, err
	}
	requests, err := e.httpRequests(operation, request)
	if err != nil {
		return nil, err
	}
	if err := e.confirmStep(request); err != nil {
		return nil, err
	}
	response, err := e.send(requests, e.steps[operationKey(request.OperationID, request.OperationPath)].Foreach != nil)
	if err != nil {
		return nil, err
	}
	e.output = response.Body
	return &az.ExecutionResponse{StatusCode: response.Status, Headers: response.Headers, Body: response.Body, URL: response.URL, Method: operation.method}, nil
}
