package desk_test

import (
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/desk/desktest"
)

var (
	convPool  = desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t1"}
	stagePool = desk.Pool{Kind: desk.PoolStage, Stage: "finance", TenantID: "t1"}
	t0        = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
)

func TestPoolKey(t *testing.T) {
	if got := convPool.Key(); got != "conversation:admin:t1" {
		t.Fatalf("conversation key = %q", got)
	}
	if got := stagePool.Key(); got != "stage:finance:t1" {
		t.Fatalf("stage key = %q", got)
	}
	all := desk.Pool{Kind: desk.PoolConversation, Panel: "super"}
	if got := all.Key(); got != "conversation:super:" {
		t.Fatalf("all-tenants key = %q", got)
	}
}

func TestMemoryStore(t *testing.T) {
	desktest.Run(t, func() desk.Store { return desk.NewMemoryStore() })
}
