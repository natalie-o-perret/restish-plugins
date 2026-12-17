package main

import (
	"fmt"
	"strings"

	high "github.com/pb33f/libopenapi/datamodel/high/arazzo"
)

// stepExtension holds a step's x-restish-confirm and x-restish-foreach.
type stepExtension struct {
	Confirm string
	Foreach *foreach
}

type foreach struct {
	Parameter string `yaml:"parameter"`
	Item      string `yaml:"item"`
}

// indexStepExtensions maps each operation to its step's extensions. The
// executor only sees the operation, so an extended one must belong to one step.
func indexStepExtensions(workflow *high.Workflow) (map[string]stepExtension, error) {
	extensions, seen := map[string]stepExtension{}, map[string]bool{}
	for _, step := range workflow.Steps {
		var extension stepExtension
		if step == nil {
			continue
		} else if step.Extensions != nil {
			if err := decodeStepExtension(step, "x-restish-confirm", &extension.Confirm); err != nil {
				return nil, err
			} else if err := decodeStepExtension(step, "x-restish-foreach", &extension.Foreach); err != nil {
				return nil, err
			}
		}
		if each := extension.Foreach; each != nil && (each.Parameter == "" || each.Item != "" && !strings.HasPrefix(each.Item, "/")) {
			return nil, fmt.Errorf("step %q: x-restish-foreach needs a parameter, and an item starting with /", step.StepId)
		}
		extended := extension != stepExtension{}
		if step.WorkflowId != "" {
			if extended {
				return nil, fmt.Errorf("step %q: x-restish-* needs an operation step", step.StepId)
			}
			continue
		}
		key := operationKey(step.OperationId, step.OperationPath)
		if seen[key] && (extended || extensions[key] != stepExtension{}) {
			return nil, fmt.Errorf("step %q: x-restish-* needs an operation no other step calls", step.StepId)
		}
		seen[key] = true
		if extended {
			extensions[key] = extension
		}
	}
	return extensions, nil
}

func decodeStepExtension(step *high.Step, name string, into any) error {
	if node := step.Extensions.GetOrZero(name); node != nil {
		if err := node.Decode(into); err != nil {
			return fmt.Errorf("step %q: decode %s: %w", step.StepId, name, err)
		}
	}
	return nil
}
