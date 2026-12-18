package main

import (
	"strings"
	"testing"

	"github.com/pb33f/go-yaml"
	az "github.com/pb33f/libopenapi/arazzo"
)

func decodeMeta(t *testing.T, src string) (workflowMeta, error) {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(src), &node); err != nil {
		t.Fatal(err)
	}
	var meta workflowMeta
	err := node.Content[0].Decode(&meta)
	return meta, err
}

func TestSelections(t *testing.T) {
	one, err := decodeMeta(t, "select: {input: petId, source: pets, path: /pets}")
	if err != nil || len(one.Select) != 1 || one.Select[0].Input != "petId" {
		t.Fatalf("one selector = %#v, %v", one.Select, err)
	}
	meta, err := decodeMeta(t, `select:
  - {input: petId, source: pets, path: /pets, items: pets, label: name, value: id}
  - {input: friendId, source: pets, path: /pets, items: pets, label: name, value: id}
  - {input: ownerId, source: pets, path: /pets, items: pets, label: name, value: id}
`)
	if err != nil || len(meta.Select) != 3 || meta.Select[2].Input != "ownerId" {
		t.Fatalf("selector list = %#v, %v", meta.Select, err)
	}
	if _, err := decodeMeta(t, "select: [{input: petId}, {input: petId}]"); err == nil || !strings.Contains(err.Error(), "more than one selector") {
		t.Fatalf("duplicate input = %v", err)
	}

	client := new(fakeSelectionClient)
	inputs := map[string]any{"friendId": "42"}
	if err := selectInputs(client, meta.Select, []*az.ResolvedSource{{Name: "pets"}}, inputs); err != nil {
		t.Fatal(err)
	}
	if inputs["petId"] != "7" || inputs["friendId"] != "42" || inputs["ownerId"] != "7" || strings.Count(client.output, "Mochi") != 2 {
		t.Fatalf("inputs = %v, listed:\n%s", inputs, client.output)
	}
}
