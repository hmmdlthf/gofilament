# Presentations

Sales presentations from JSON. The engine draws every slide; a JSON file decides what each slide says. A new presentation is a new JSON file, and its link (`/p/<slug>`) comes with it.

Each deck is one self-contained HTML page (styles and script inside it, nothing loaded from elsewhere) that works on a projector, a laptop and a phone:

- **Navigation:** arrow keys, Space, Page Up/Down, Home/End, click (right three-quarters forward, left quarter back), swipe on touch screens, the trackpad, and the buttons. `#5` or `#slide-id` in the address opens a slide.
- **Motion:** slides slide in, their parts appear one after another, numbers count up, timelines draw. All of it is off for people who ask their system for reduced motion.
- **Presenter view:** `P` opens a second window with the notes, the next slide, a timer and the clock. The two windows move together. A link in the notes, `https://…` or a page of the same site such as `/app/students`, opens in a new tab and has a **Copy link** button that copies its full address.
- **Overview:** `O` shows every slide; pick one to go to it.
- **Print / PDF:** print the page (or open `?print`) for one slide per page, everything shown.
- **Fit:** on wide screens a slide that is too full shrinks to fit; on phones it scrolls.

## Serving decks

```go
//go:embed presentations
var decks embed.FS

sub, _ := fs.Sub(decks, "presentations")
lib, err := presentations.Load(sub) // every *.json at the top; pictures in assets/
if err != nil {
	log.Fatal(err) // names the file, the slide and the field
}
presentations.Mount(app.Router, "/p", lib, presentations.Options{
	// Optional: brand a deck per viewer (a tenant's or an affiliate's own name, logo, colours, contact).
	Brand: func(r *http.Request, d *presentations.Deck) *presentations.Branding { return nil },
})
```

`presentations.Handler(lib, "/p", opts)` is the same for `net/http`. `lib.Links("https://sales.example.com", "/p")` lists every deck's address, for an affiliate sales kit.

**A deck that fits who shares it.** `Options.Prepare` returns the deck for one request. Start from `d.Map(fn)`, a copy with every text passed through `fn`, fill in names and today's prices, or add slides. `nil` is "not found". `lib.UseAssets(fsys)` serves the pictures from another folder than `assets/`.

**Referral codes.** `/p/<slug>?ref=CODE` puts the code into the deck's buttons: `{ref}` in a URL becomes the code, and http(s) links and paths also get `?ref=CODE`. Affiliates share their own link and the sign-up keeps their attribution.

## Writing a deck

Preview while you write; it reloads the folder on every request and shows problems in the browser:

```bash
go run github.com/golaravel/gofilament/cmd/present -dir presentations          # http://127.0.0.1:8090/p
go run github.com/golaravel/gofilament/cmd/present -dir presentations -check   # validate only, for CI
```

A deck:

```json
{
  "slug": "gopos",                      // optional: the file name without .json
  "title": "GoPOS for restaurants",
  "description": "One sentence for lists and link previews.",
  "product": "GoPOS",
  "language": "en",
  "theme": {"name": "GoPOS", "logo": "assets/logo.png", "brand": "#4f46e5", "accent": "#22d3ee", "mode": "dark"},
  "contact": {"name": "Sales", "role": "", "email": "sales@example.com", "phone": "+94 11 000 0000", "url": "https://example.com"},
  "slides": [ ... ]
}
```

(JSON has no comments; they are here only to explain.)

Every slide has `type`, and may have `id` (an anchor), `eyebrow` (the small line above the title), `title`, `subtitle`, `body`, `notes` (presenter notes), `footnote` (small print, e.g. "Illustration only") and `background` (`"brand"` or `"contrast"`). In any text, `*words*` are highlighted and a line break (`\n`) breaks the line.

| Type | Draws | Needs |
|---|---|---|
| `title` | The opening: a big headline, a pill above it, buttons | `title`; optional `actions` |
| `statement` | One big sentence | `title` |
| `problem` | Pain points as numbered cards with warning icons | `title`, 1–6 `items` with `title` |
| `before_after` | Two columns: crosses before, ticks after | `title`, `before` and `after`: `{"title", "items": ["…"]}` |
| `stats` | Big numbers that count up | `title`, 1–6 `items` with `title` and `value` (a number); `prefix`, `suffix`, `decimals` |
| `steps` | A timeline that draws itself (vertical on phones) | `title`, 2–8 `items` with `title`; `tag` names who does it |
| `features` | A grid of cards with icons | `title`, 1–9 `items` with `title` |
| `screenshot` | A picture in a browser frame, with up to 4 numbered callouts | `title`, `image`: `{"src", "alt", "caption", "frame": true}` |
| `quote` | A large quote | `quote`: `{"text", "author", "role"}`. Only real, attributable quotes |
| `pricing` | Up to 4 plans | `title`, `plans`: `{"name", "price", "period", "text", "features": [], "featured": true}` |
| `cta` | The close: numbered next steps, buttons and the contact | `title`; optional `items`, `actions` |

An item is `{"title", "text", "icon", "tag", "value", "prefix", "suffix", "decimals"}`; which fields show depends on the slide. An action is `{"label", "url", "primary": true}` with an http(s), path, `mailto:` or `tel:` URL.

Icons: `alert`, `arrow`, `bank`, `book`, `calendar`, `cash`, `chart`, `check`, `clock`, `cloud`, `eye`, `file`, `git-branch`, `globe`, `hourglass`, `layers`, `link`, `lock`, `mail`, `phone`, `receipt`, `refresh`, `scale`, `search`, `shield`, `spark`, `table`, `user`, `users`, `x`.

Pictures: an http(s) URL, or a file in the library's `assets/` folder written as `assets/name.png`.

## What is checked

Loading fails, naming every problem at once, for: bad JSON (with line and column), a field the engine doesn't know (a typo would otherwise drop a line from a slide), an unknown slide type or icon, a missing required field, too many or too few items, a colour that isn't `#rgb`/`#rrggbb`, a link that isn't http(s), a path, `mailto:` or `tel:` (no `javascript:`), a picture outside `assets/`, and two decks or two slides with the same slug or id.

See `testdata/decks/every-slide.json` for a deck that uses every slide type.
