package support

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// ticketValues is what each column of the list shows for a ticket.
var ticketValues = map[string]func(*Ticket) any{
	"id": func(tk *Ticket) any {
		return tk.ID
	},
	"category": func(tk *Ticket) any {
		switch tk.Category {
		case CategoryFeatureRequest:
			return "🎙️ Feature Request"
		case CategoryBug:
			return "🐛 Bug Report"
		case CategoryBilling:
			return "💳 Billing"
		default:
			return "💬 Support"
		}
	},
	"mode": func(tk *Ticket) any {
		if tk.Mode == ModeLive {
			return "👨‍💼 Live Agent"
		}
		return "🤖 AI Bot"
	},
	"status": func(tk *Ticket) any {
		if tk.Status == StatusEscalated {
			return "⚡ Escalated"
		}
		return strings.Title(tk.Status)
	},
	"subject": func(tk *Ticket) any {
		return tk.Subject
	},
	"language": func(tk *Ticket) any {
		flag := LanguageFlags[tk.Language]
		if flag == "" {
			flag = "🌐"
		}
		name := SupportedLanguages[tk.Language]
		if name == "" {
			name = tk.Language
		}
		return fmt.Sprintf("%s %s", flag, name)
	},
	"voice_audio": func(tk *Ticket) any {
		if tk.Voice == nil {
			return "—"
		}
		dur := fmt.Sprintf("%.1fs", tk.Voice.DurationSeconds)
		if tk.Voice.AudioBase64 != "" {
			return fmt.Sprintf(`🎙️ Voice (%s) • Transcribed`, dur)
		}
		return fmt.Sprintf(`🎙️ Voice (%s)`, dur)
	},
	"feasibility": func(tk *Ticket) any {
		if tk.Category != CategoryFeatureRequest {
			return "—"
		}
		switch tk.Feasibility {
		case FeasibilityExisting:
			return "Existing in System"
		case FeasibilitySimple:
			return "Simple (Planned)"
		case FeasibilityComplex:
			return "Complex (Review)"
		default:
			return "Under Review"
		}
	},
	"tenant_id": func(tk *Ticket) any {
		if tk.TenantID == "" {
			return "Global"
		}
		return tk.TenantID
	},
	"user_name": func(tk *Ticket) any {
		return tk.UserName
	},
	"preview": func(tk *Ticket) any {
		return tk.LastMessagePreview()
	},
	"created_at": func(tk *Ticket) any {
		return tk.TimeAgo()
	},
}

// sortTickets sorts by what a column shows, so equal values stand together.
// Tickets with the same value, and all of them for an unknown column, stay in
// the order they have.
func sortTickets(list []*Ticket, column, direction string) {
	value := ticketValues[column]
	if value == nil {
		return
	}
	compare := func(a, b *Ticket) int {
		if column == "created_at" { // shown as how long ago
			return a.CreatedAt.Compare(b.CreatedAt)
		}
		x, y := fmt.Sprint(value(a)), fmt.Sprint(value(b))
		return cmp.Or(cmp.Compare(sortText(x), sortText(y)), cmp.Compare(x, y))
	}
	slices.SortStableFunc(list, func(a, b *Ticket) int {
		if direction == "desc" {
			a, b = b, a
		}
		return compare(a, b)
	})
}

// sortText is a value without the picture in front of it, in small letters.
func sortText(s string) string {
	return strings.ToLower(strings.TrimLeftFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }))
}
