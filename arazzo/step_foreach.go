package main

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	az "github.com/pb33f/libopenapi/arazzo"
	"github.com/rest-sh/restish/v2/plugin"
)

// httpRequests builds the step's request, or one per list item for x-restish-foreach.
func (e *executor) httpRequests(operation *resolvedOperation, request *az.ExecutionRequest) ([]*plugin.HTTPRequestMsg, error) {
	body, err := decodeValue(request.RequestBody)
	if err != nil {
		return nil, err
	}
	sets := []map[string]any{request.Parameters}
	if each := e.steps[operationKey(request.OperationID, request.OperationPath)].Foreach; each != nil {
		if sets, err = foreachParameters(request.Parameters, each); err != nil {
			return nil, err
		}
	}
	requests := make([]*plugin.HTTPRequestMsg, 0, len(sets))
	for _, parameters := range sets {
		item := *request
		item.Parameters = parameters
		uri, headers, err := buildRequest(operation, &item)
		if err != nil {
			return nil, err
		}
		requests = append(requests, &plugin.HTTPRequestMsg{Method: operation.method, URI: uri, Headers: headers, Body: body, ContentType: request.ContentType})
	}
	return requests, nil
}

func foreachParameters(parameters map[string]any, each *foreach) ([]map[string]any, error) {
	value, err := decodeValue(parameters[each.Parameter])
	list, ok := value.([]any)
	if err != nil || !ok {
		return nil, fmt.Errorf("x-restish-foreach: parameter %q is not a list", each.Parameter)
	}
	sets := make([]map[string]any, 0, len(list))
	for i, item := range list {
		if item, ok = pointer(item, each.Item); !ok {
			return nil, fmt.Errorf("x-restish-foreach: item %d has no %s", i, each.Item)
		}
		set := maps.Clone(parameters)
		set[each.Parameter] = item
		sets = append(sets, set)
	}
	return sets, nil
}

// pointer reads a JSON pointer such as /owner/id. "" is the value itself.
func pointer(value any, path string) (any, bool) {
	if path == "" {
		return value, true
	}
	for _, token := range strings.Split(path[1:], "/") {
		token = strings.NewReplacer("~1", "/", "~0", "~").Replace(token)
		switch node := value.(type) {
		case map[string]any:
			if value = node[token]; value == nil {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(token)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}
			value = node[i]
		default:
			return nil, false
		}
	}
	return value, true
}

// send makes the requests in order and stops at the 1st one that isn't 2xx, so
// criteria see it. A foreach step's body is the list of all the bodies.
func (e *executor) send(requests []*plugin.HTTPRequestMsg, foreach bool) (*plugin.HTTPResponseMsg, error) {
	combined, bodies := plugin.HTTPResponseMsg{Status: 200}, []any{}
	for _, request := range requests {
		response, err := e.client.Do(request)
		if err != nil {
			return nil, err
		} else if response.Error != "" {
			return nil, fmt.Errorf("request: %s", response.Error)
		} else if !foreach || response.Status < 200 || response.Status > 299 {
			return response, nil
		}
		combined, bodies = *response, append(bodies, response.Body)
	}
	combined.Body = bodies
	return &combined, nil
}
