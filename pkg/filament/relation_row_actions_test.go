package filament_test

import (
	"context"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

type testChildRow struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

func TestRelationRowActions(t *testing.T) {
	rm := filament.NewRelationManager[*testChildRow]("users", "Users")
	var resetTo string
	rm.Table(func(tb *tables.Table[*testChildRow]) *tables.Table[*testChildRow] {
		return tb.
			Columns(tables.TextColumn[*testChildRow]("username")).
			Actions(
				tables.Action[*testChildRow]("reset_password").
					Label("Reset Password").
					Form(func(f *forms.Form) *forms.Form {
						return f.Schema(forms.TextInput("password").Password().Required().MinLength(8))
					}).
					Handle(func(ctx context.Context, r *testChildRow, data map[string]any) error {
						resetTo = data["password"].(string)
						return nil
					}).
					SuccessMessage("Password updated"),
			)
	})
	rm.OnFind(func(_ *filament.Context, parentID, childID string) (*testChildRow, error) {
		return &testChildRow{ID: 7, Username: "owner"}, nil
	})

	ctx := &filament.Context{}
	schema, err := rm.DescribeRowActionForm(ctx, "parent-1", "7", "reset_password")
	if err != nil {
		t.Fatalf("DescribeRowActionForm failed: %v", err)
	}
	nodes, ok := schema["schema"].([]forms.Node)
	if !ok || len(nodes) != 1 || nodes[0].Name != "password" {
		t.Fatalf("unexpected action form schema: %#v", schema)
	}

	// Too short password should fail form validation.
	if _, err := rm.InvokeRowAction(ctx, "parent-1", "7", "reset_password", map[string]any{"password": "short"}); err == nil {
		t.Fatalf("expected validation error for short password")
	}

	msg, err := rm.InvokeRowAction(ctx, "parent-1", "7", "reset_password", map[string]any{"password": "newpassword123"})
	if err != nil {
		t.Fatalf("InvokeRowAction failed: %v", err)
	}
	if msg != "Password updated" || resetTo != "newpassword123" {
		t.Fatalf("unexpected result msg=%q resetTo=%q", msg, resetTo)
	}
}
