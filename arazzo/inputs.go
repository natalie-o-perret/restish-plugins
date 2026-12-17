package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	az "github.com/pb33f/libopenapi/arazzo"
)

const usage = "usage: restish workflow run FILE [--yes] [NAME=VALUE ...]"

type inputSchema struct {
	Required   []string       `yaml:"required"`
	Properties map[string]any `yaml:"properties"`
}

// parseRunArgs reads `run FILE [--yes] [NAME=VALUE ...]`.
func parseRunArgs(args []string) (string, map[string]any, bool, error) {
	if len(args) < 2 || args[0] != "run" {
		return "", nil, false, errors.New(usage)
	}
	inputs, yes := map[string]any{}, false
	for _, arg := range args[2:] {
		name, value, ok := strings.Cut(arg, "=")
		switch {
		case arg == "--yes" || arg == "-y":
			yes = true
		case !ok || name == "":
			return "", nil, false, fmt.Errorf("unexpected argument %q\n%s", arg, usage)
		case inputs[name] != nil:
			return "", nil, false, fmt.Errorf("workflow input %q given twice", name)
		default:
			inputs[name] = value
		}
	}
	return args[1], inputs, yes, nil
}

// checkInputNames rejects arguments the workflow doesn't declare, such as typos.
func checkInputNames(schema inputSchema, inputs map[string]any) error {
	for name := range inputs {
		if _, ok := schema.Properties[name]; !ok && !slices.Contains(schema.Required, name) {
			return fmt.Errorf("unknown workflow input %q", name)
		}
	}
	return nil
}

// collectInputs fills missing inputs with the selector, then prompts for the
// remaining required ones. Inputs given as arguments skip both.
func collectInputs(client selectionClient, schema inputSchema, meta workflowMeta, sources []*az.ResolvedSource, inputs map[string]any) error {
	if meta.Select != nil && inputs[meta.Select.Input] == nil {
		value, err := selectInput(client, meta.Select, sources)
		if err != nil {
			return err
		}
		inputs[meta.Select.Input] = value
	}
	for _, name := range schema.Required {
		if inputs[name] != nil {
			continue
		}
		answer, err := client.Prompt(name+": ", false)
		if err != nil {
			return err
		} else if answer.Error != "" {
			return fmt.Errorf("prompt: %s", answer.Error)
		}
		inputs[name] = answer.Value
	}
	return nil
}

// confirmRun asks before running a workflow or a step. Placeholders such as
// {$inputs.NAME} show values. It reads the answer with Prompt because Restish
// 2.3.0's Confirm treats Enter at a terminal as yes.
func confirmRun(client selectionClient, message string, values map[string]any, yes bool) error {
	if message == "" || yes {
		return nil
	}
	pairs := make([]string, 0, 2*len(values))
	for expression, value := range values {
		pairs = append(pairs, "{"+expression+"}", printable(fmt.Sprint(value)))
	}
	message = strings.NewReplacer(pairs...).Replace(message)
	answer, err := client.Prompt(message+" [y/N] ", false)
	if err != nil {
		return err
	} else if answer.Error != "" {
		return fmt.Errorf("confirm: %s", answer.Error)
	}
	if reply := strings.ToLower(strings.TrimSpace(answer.Value)); reply != "y" && reply != "yes" {
		return errors.New("workflow cancelled, pass --yes to skip the confirmation")
	}
	return nil
}
