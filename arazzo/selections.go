package main

import (
	"fmt"

	"github.com/pb33f/go-yaml"
	az "github.com/pb33f/libopenapi/arazzo"
)

// selections accepts one selector or a list of them.
type selections []selection

func (s *selections) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		*s = make(selections, 1)
		return node.Decode(&(*s)[0])
	}
	if err := node.Decode((*[]selection)(s)); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, selector := range *s {
		if seen[selector.Input] {
			return fmt.Errorf("select: input %q has more than one selector", selector.Input)
		}
		seen[selector.Input] = true
	}
	return nil
}

// selectInputs runs the selectors in order, skipping inputs that are already set.
func selectInputs(client selectionClient, selectors selections, sources []*az.ResolvedSource, inputs map[string]any) error {
	for i := range selectors {
		if inputs[selectors[i].Input] != nil {
			continue
		}
		value, err := selectInput(client, &selectors[i], sources)
		if err != nil {
			return err
		}
		inputs[selectors[i].Input] = value
	}
	return nil
}
