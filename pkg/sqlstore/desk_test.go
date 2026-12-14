package sqlstore_test

import (
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/desk/desktest"
)

func TestDeskStore(t *testing.T) {
	desktest.Run(t, func() desk.Store {
		s, _ := open(t)
		return s.Desk()
	})
}
