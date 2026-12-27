package infolists

import (
	"html"
	"regexp"
	"strings"
)

var (
	formattedItem    = regexp.MustCompile(`^\s*(?:[-*\x{2022}]|(\d{1,3})[.)])\s+(.*)$`)
	formattedHeading = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	formattedBold    = regexp.MustCompile(`\*\*([^\s*](?:[^*\n]*[^\s*])?)\*\*`)
)

// formattedHTML is what an assistant wrote as paragraphs, lists and bold
// words, by the same rules as the help chat. Everything else stays text.
func formattedHTML(text string) string {
	var sb strings.Builder
	words := func(s string) string {
		return formattedBold.ReplaceAllString(html.EscapeString(s), "<strong>$1</strong>")
	}
	open, gap := "", true // the block being written; a blank line came before
	end := func() {
		switch open {
		case "":
		case "p":
			sb.WriteString("</p>")
		default:
			sb.WriteString("</li></" + open + ">")
		}
		open = ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			gap = true
			continue
		}
		if m := formattedItem.FindStringSubmatch(line); m != nil {
			tag := "ul"
			if m[1] != "" {
				tag = "ol"
			}
			if open == tag {
				sb.WriteString("</li><li>")
			} else {
				end()
				open = tag
				start := ""
				if m[1] != "" && m[1] != "1" {
					start = ` start="` + m[1] + `"`
				}
				sb.WriteString("<" + tag + start + "><li>")
			}
			sb.WriteString(words(m[2]))
		} else if m := formattedHeading.FindStringSubmatch(line); m != nil {
			end()
			sb.WriteString("<p><strong>" + html.EscapeString(strings.ReplaceAll(m[1], "**", "")) + "</strong></p>")
			gap = true
			continue
		} else if open != "" && !gap {
			sb.WriteString("<br>" + words(strings.TrimSpace(line)))
		} else {
			end()
			open = "p"
			sb.WriteString("<p>" + words(line))
		}
		gap = false
	}
	end()
	return sb.String()
}
