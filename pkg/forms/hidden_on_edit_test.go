package forms_test

import (
	"context"
	"testing"

	"github.com/golaravel/gofilament/pkg/forms"
)

func TestHiddenOnEditSchemaAndValidation(t *testing.T) {
	components := []forms.Component{
		forms.TextInput("name").Required(),
		forms.Section("Plan and owner").HiddenOnEdit().Schema(
			forms.Select("plan").Options(map[string]string{"lite": "Lite", "pro": "Pro"}).Required(),
			forms.TextInput("owner_username").Required(),
		),
		forms.TextInput("secret").HiddenOnEdit().Required(),
	}

	nodes := forms.Describe(context.Background(), components)
	if len(nodes) != 3 {
		t.Fatalf("expected 3 top-level nodes, got %d", len(nodes))
	}
	if !nodes[1].HiddenOnEdit {
		t.Fatalf("expected section node to have HiddenOnEdit=true")
	}
	if !nodes[2].HiddenOnEdit {
		t.Fatalf("expected field node to have HiddenOnEdit=true")
	}

	// Create validates and keeps all fields.
	if _, err := forms.Validate(context.Background(), components, map[string]any{
		"name": "Acme",
	}, true); err == nil {
		t.Fatalf("expected validation error on create when hiddenOnEdit fields are missing")
	}

	outCreate, err := forms.Validate(context.Background(), components, map[string]any{
		"name":           "Acme",
		"plan":           "lite",
		"owner_username": "owner",
		"secret":         "s3cr3t",
	}, true)
	if err != nil {
		t.Fatalf("create validate failed: %v", err)
	}
	if outCreate["owner_username"] != "owner" || outCreate["plan"] != "lite" || outCreate["secret"] != "s3cr3t" {
		t.Fatalf("unexpected create output: %v", outCreate)
	}

	// Update skips validation and drops hiddenOnEdit fields.
	outUpdate, err := forms.Validate(context.Background(), components, map[string]any{
		"name":           "Acme Updated",
		"plan":           "pro",
		"owner_username": "hacked",
		"secret":         "ignored",
	}, false)
	if err != nil {
		t.Fatalf("update validate failed: %v", err)
	}
	if outUpdate["name"] != "Acme Updated" {
		t.Fatalf("expected name to be kept, got %v", outUpdate)
	}
	for _, dropped := range []string{"plan", "owner_username", "secret"} {
		if _, ok := outUpdate[dropped]; ok {
			t.Fatalf("expected %q to be dropped on update, got %v", dropped, outUpdate)
		}
	}
}
