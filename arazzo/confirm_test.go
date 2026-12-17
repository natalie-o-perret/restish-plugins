package main

import (
	"strings"
	"testing"

	"github.com/rest-sh/restish/v2/plugin"
)

func TestConfirmRun(t *testing.T) {
	inputs := inputValues(map[string]any{"petId": "7\x1b[2J"})
	client := &fakeInputClient{answer: &plugin.PromptResponseMsg{Value: " YES\n"}}
	if err := confirmRun(client, "Delete pet {$inputs.petId}?", inputs, false); err != nil {
		t.Fatal(err)
	}
	if want := "Delete pet 7 [2J? [y/N] "; client.prompted != want {
		t.Fatalf("prompt = %q, want %q", client.prompted, want)
	}

	for _, reply := range []string{"", "\n", "n", "yep"} {
		client.answer = &plugin.PromptResponseMsg{Value: reply}
		if err := confirmRun(client, "Delete?", inputs, false); err == nil || !strings.Contains(err.Error(), "--yes") {
			t.Fatalf("reply %q = %v, want cancelled", reply, err)
		}
	}
	client.answer = &plugin.PromptResponseMsg{Error: "no terminal"}
	if err := confirmRun(client, "Delete?", inputs, false); err == nil || !strings.Contains(err.Error(), "no terminal") {
		t.Fatalf("confirm error = %v", err)
	}

	client = new(fakeInputClient)
	for _, tc := range []struct {
		message string
		yes     bool
	}{{"", false}, {"Delete?", true}} {
		if err := confirmRun(client, tc.message, inputs, tc.yes); err != nil || client.prompted != "" {
			t.Fatalf("confirmRun(%q, yes=%t) prompted %q: %v", tc.message, tc.yes, client.prompted, err)
		}
	}
}
