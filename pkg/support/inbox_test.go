package support

import (
	"testing"
	"time"
)

func TestWaitingSince(t *testing.T) {
	base := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	handed := at(10)
	msg := func(who string, m int) SupportMessage { return SupportMessage{SenderType: who, CreatedAt: at(m)} }
	for name, c := range map[string]struct {
		msgs []SupportMessage
		want time.Time
	}{
		"not answered since the hand-off":  {[]SupportMessage{msg("user", 1), msg("system", 10)}, handed},
		"asked again, still the hand-off":  {[]SupportMessage{msg("user", 1), msg("user", 20)}, handed},
		"answered":                         {[]SupportMessage{msg("user", 1), msg("agent", 20)}, time.Time{}},
		"answered, asked twice more":       {[]SupportMessage{msg("agent", 20), msg("user", 30), msg("user", 40)}, at(30)},
		"answered before it was passed on": {[]SupportMessage{msg("user", 1), msg("agent", 5)}, handed},
	} {
		if got := WaitingSince(&Ticket{Mode: ModeLive, Status: StatusEscalated, EscalatedAt: &handed, Messages: c.msgs}); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	for _, tk := range []*Ticket{nil, {Mode: ModeAI, EscalatedAt: &handed}, {Mode: ModeLive, Status: StatusResolved, EscalatedAt: &handed}} {
		if !WaitingSince(tk).IsZero() {
			t.Errorf("nobody waits: %+v", tk)
		}
	}
}
