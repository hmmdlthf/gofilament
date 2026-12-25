// Package visitors is the screens of golaravel's pkg/visits: at which step
// people stop, where they come from, which pages they open, and the path of
// each visitor.
//
//	s, _ := visitors.New(visitors.Config{Recorder: rec, CanSee: isStaff})
//	s.Screens(platformPanel)
//
// Everything is about people who first came in the chosen period.
package visitors

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/visits"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugSteps    = "visit-steps"    // where people stop
	SlugSources  = "visit-sources"  // where they come from
	SlugPages    = "visit-pages"    // what they look at
	SlugVisitors = "visit-visitors" // each visitor's path
)

// Config configures the screens. Recorder and CanSee are required, and the
// Recorder needs a funnel.
type Config struct {
	Recorder *visits.Recorder
	// CanSee decides who sees the screens and may delete a visitor.
	CanSee func(ctx *filament.Context) bool
	// Name names a page, button, part, form, field or goal for people, by its
	// kind (visits.Page and so on). "" shows the recorded name.
	Name func(kind, name string) string
	// Location is the time zone of the days and of the web panel's times (nil:
	// UTC). The Flutter admin shows times in the zone of the device.
	Location *time.Location
	// Now is the clock (nil: time.Now).
	Now func() time.Time

	NavigationGroup string // "Visitors" when empty
}

// Screens is the screens of one Recorder.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Recorder == nil || cfg.CanSee == nil {
		return nil, errors.New("visitors: Recorder and CanSee are required")
	}
	if len(cfg.Recorder.Funnels()) == 0 {
		return nil, errors.New("visitors: the Recorder needs a funnel")
	}
	if cfg.NavigationGroup == "" {
		cfg.NavigationGroup = "Visitors"
	}
	if cfg.Location == nil {
		cfg.Location = time.UTC
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.steps(), s.sources(), s.pages(), s.visitors())
}

func (s *Screens) sees(ctx *filament.Context) bool { return ctx != nil && s.cfg.CanSee(ctx) }

func (s *Screens) name(kind, name string) string {
	if s.cfg.Name != nil {
		if n := s.cfg.Name(kind, name); n != "" {
			return n
		}
	}
	return name
}

func readOnly[T any](s *Screens, res *filament.BaseResource[T]) {
	res.NavigationGroup(s.cfg.NavigationGroup).
		CanViewAny(s.sees).
		CanView(func(*filament.Context, T) bool { return false }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, T) bool { return false }).
		CanDelete(func(*filament.Context, T) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

func (s *Screens) funnelTabs() []*filament.ResourceTab {
	var out []*filament.ResourceTab
	for _, f := range s.cfg.Recorder.Funnels() {
		t := filament.Tab(f.Name)
		t.Query = map[string]string{"funnel": f.Key}
		out = append(out, t)
	}
	return out
}

// funnel is the chosen tab's, the first one without a choice.
func (s *Screens) funnel(filters map[string]string) string {
	if k := filters["funnel"]; k != "" {
		return k
	}
	return s.cfg.Recorder.Funnels()[0].Key
}

func periodFilter() tables.FilterInterface {
	return tables.SelectFilter("period").Label("First came").OptionList(
		tables.FilterOption{Value: "1", Label: "Today"},
		tables.FilterOption{Value: "7", Label: "Last 7 days"},
		tables.FilterOption{Value: "30", Label: "Last 30 days"},
		tables.FilterOption{Value: "90", Label: "Last 90 days"},
	)
}

func (s *Screens) query(filters map[string]string) visits.Query {
	var q visits.Query
	if days := map[string]int{"1": 1, "7": 7, "30": 30, "90": 90}[filters["period"]]; days > 0 {
		y, m, d := s.cfg.Now().In(s.cfg.Location).Date()
		q.From = time.Date(y, m, d-days+1, 0, 0, 0, 0, s.cfg.Location)
	}
	return q
}

func percent(n, of int) string {
	if of == 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", (n*100+of/2)/of)
}

// page cuts one page out of a whole list.
func page[T any](list []T, page, perPage int) []T {
	if perPage <= 0 {
		perPage = 50
	}
	from := min((max(page, 1)-1)*perPage, len(list))
	return list[from:min(from+perPage, len(list))]
}

// StepRow is one step: who got there, and who stopped there.
type StepRow struct {
	ID      string `json:"id"`
	Step    string `json:"step"`
	Reached int    `json:"reached"`
	Share   string `json:"share"`
	Stopped int    `json:"stopped"`
	Lost    string `json:"lost"`
}

func (s *Screens) steps() filament.ResourceInterface {
	res := filament.NewResource[*StepRow](SlugSteps)
	res.ModelName("Step").PluralModelName("Where people stop").NavigationIcon("heroicon-funnel").
		RecordID(func(r *StepRow) string { return r.ID }).Tabs(s.funnelTabs()...)
	readOnly(s, res)
	res.Table(func(t *tables.Table[*StepRow]) *tables.Table[*StepRow] {
		return t.Columns(
			tables.TextColumn[*StepRow]("step").Label("Step").Weight("bold").Value(func(r *StepRow) any { return r.Step }),
			tables.TextColumn[*StepRow]("reached").Label("People who got here").Value(func(r *StepRow) any { return r.Reached }),
			tables.TextColumn[*StepRow]("share").Label("Of all").Value(func(r *StepRow) any { return r.Share }),
			tables.TextColumn[*StepRow]("stopped").Label("Stopped here").Value(func(r *StepRow) any { return r.Stopped }),
			tables.TextColumn[*StepRow]("lost").Label("Of those who got here").Value(func(r *StepRow) any { return r.Lost }),
		).Filters(periodFilter())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, filters map[string]string) ([]*StepRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		list, err := s.cfg.Recorder.Funnel(ctx.GoContext(), s.funnel(filters), s.query(filters))
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*StepRow, len(list))
		for i, c := range list {
			rows[i] = &StepRow{ID: c.Key, Step: fmt.Sprintf("%d. %s", i+1, c.Name), Reached: c.Reached,
				Share: percent(c.Reached, list[0].Reached), Stopped: c.Stopped, Lost: percent(c.Stopped, c.Reached)}
			if i == len(list)-1 { // the goal: nobody is lost there
				rows[i].Stopped, rows[i].Lost = 0, "Finished"
			}
		}
		return rows, len(rows), nil
	})
	return res
}

// SourceRow is where some visitors came from.
type SourceRow struct {
	ID       string         `json:"id"`
	Source   string         `json:"source"`
	Campaign string         `json:"campaign"`
	Steps    map[string]int `json:"steps"`
}

func sourceName(source, medium string) string {
	if source == visits.Direct {
		return "Direct or unknown"
	}
	if known := map[string]string{"whatsapp": "WhatsApp", "tiktok": "TikTok", "youtube": "YouTube", "linkedin": "LinkedIn"}[source]; known != "" {
		source = known
	} else {
		source = strings.ToUpper(source[:1]) + source[1:]
	}
	if medium != "" && medium != "link" {
		source += " (" + medium + ")"
	}
	return source
}

func (s *Screens) sources() filament.ResourceInterface {
	res := filament.NewResource[*SourceRow](SlugSources)
	res.ModelName("Source").PluralModelName("Where people come from").NavigationIcon("heroicon-megaphone").
		RecordID(func(r *SourceRow) string { return r.ID }).Tabs(s.funnelTabs()...)
	readOnly(s, res)
	res.Table(func(t *tables.Table[*SourceRow]) *tables.Table[*SourceRow] {
		cols := []tables.ColumnRenderer[*SourceRow]{
			tables.TextColumn[*SourceRow]("source").Label("Came from").Weight("bold").Value(func(r *SourceRow) any { return r.Source }),
			tables.TextColumn[*SourceRow]("campaign").Label("Ad campaign").Value(func(r *SourceRow) any { return r.Campaign }),
		}
		// each step of any funnel once; a funnel without it shows nothing there
		for _, st := range s.allSteps() {
			cols = append(cols, tables.TextColumn[*SourceRow]("step_"+st.Key).Label(st.Name).Value(func(r *SourceRow) any {
				if n, ok := r.Steps[st.Key]; ok {
					return n
				}
				return ""
			}))
		}
		return t.Columns(cols...).Filters(periodFilter())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, filters map[string]string) ([]*SourceRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		key := s.funnel(filters)
		list, err := s.cfg.Recorder.Sources(ctx.GoContext(), key, s.query(filters))
		if err != nil {
			return nil, 0, err
		}
		var steps []visits.Step
		for _, f := range s.cfg.Recorder.Funnels() {
			if f.Key == key {
				steps = f.Steps
			}
		}
		var rows []*SourceRow
		for _, c := range page(list, n, perPage) {
			r := &SourceRow{ID: strings.Join([]string{c.Source, c.Medium, c.Campaign}, "|"),
				Source: sourceName(c.Source, c.Medium), Campaign: c.Campaign, Steps: map[string]int{}}
			for i, st := range steps {
				r.Steps[st.Key] = c.Reached[i]
			}
			rows = append(rows, r)
		}
		return rows, len(list), nil
	})
	return res
}

func (s *Screens) allSteps() []visits.Step {
	var out []visits.Step
	seen := map[string]bool{}
	for _, f := range s.cfg.Recorder.Funnels() {
		for _, st := range f.Steps {
			if !seen[st.Key] {
				seen[st.Key] = true
				out = append(out, st)
			}
		}
	}
	return out
}

// PageRow is how one page was used.
type PageRow struct {
	ID     string `json:"id"`
	Page   string `json:"page"`
	People int    `json:"people"`
	Views  int    `json:"views"`
	Time   string `json:"time"`
	Last   int    `json:"last"`
}

func (s *Screens) pages() filament.ResourceInterface {
	res := filament.NewResource[*PageRow](SlugPages)
	res.ModelName("Page").PluralModelName("Pages people open").NavigationIcon("heroicon-document-text").
		RecordID(func(r *PageRow) string { return r.ID })
	readOnly(s, res)
	res.Table(func(t *tables.Table[*PageRow]) *tables.Table[*PageRow] {
		return t.Columns(
			tables.TextColumn[*PageRow]("page").Label("Page").Weight("bold").Value(func(r *PageRow) any { return r.Page }),
			tables.TextColumn[*PageRow]("people").Label("People").Value(func(r *PageRow) any { return r.People }),
			tables.TextColumn[*PageRow]("views").Label("Times opened").Value(func(r *PageRow) any { return r.Views }),
			tables.TextColumn[*PageRow]("time").Label("Time on it per person").Value(func(r *PageRow) any { return r.Time }),
			tables.TextColumn[*PageRow]("last").Label("Last page they opened").Value(func(r *PageRow) any { return r.Last }),
		).Filters(periodFilter())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, filters map[string]string) ([]*PageRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		list, err := s.cfg.Recorder.Pages(ctx.GoContext(), s.query(filters))
		if err != nil {
			return nil, 0, err
		}
		var rows []*PageRow
		for _, p := range page(list, n, perPage) {
			rows = append(rows, &PageRow{ID: p.Path, Page: s.name(visits.Page, p.Path), People: p.Visitors, Views: p.Views,
				Time: duration(p.Seconds / max(p.Visitors, 1)), Last: p.Last})
		}
		return rows, len(list), nil
	})
	return res
}

func duration(secs int) string {
	switch {
	case secs < 60:
		return fmt.Sprintf("%d sec", secs)
	case secs < 3600:
		return fmt.Sprintf("%d min %d sec", secs/60, secs%60)
	}
	return fmt.Sprintf("%d h %d min", secs/3600, secs%3600/60)
}

// VisitorRow is one visitor; Path is filled when it is opened.
type VisitorRow struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Source   string    `json:"source"`
	Campaign string    `json:"campaign"`
	Landing  string    `json:"landing"`
	Device   string    `json:"device"`
	Step     string    `json:"step"`
	First    time.Time `json:"first"`
	Last     time.Time `json:"last"`
	path     []infolists.TimelineItem
}

func (s *Screens) visitorRow(v visits.Visitor, funnel string) *VisitorRow {
	r := &VisitorRow{ID: v.ID, Name: v.Who.Name, Source: sourceName(v.Source, v.Medium), Campaign: v.Campaign,
		Landing: s.name(visits.Page, v.Landing), Device: strings.ToUpper(v.Device[:1]) + v.Device[1:],
		First: v.FirstAt.In(s.cfg.Location), Last: v.LastAt.In(s.cfg.Location)}
	if r.Name == "" {
		r.Name = "Visitor " + v.ID[:4]
	}
	for _, f := range s.cfg.Recorder.Funnels() {
		if f.Key == funnel && v.Reached > 0 {
			r.Step = f.Steps[v.Reached-1].Name
		}
	}
	return r
}

func (s *Screens) visitors() filament.ResourceInterface {
	res := filament.NewResource[*VisitorRow](SlugVisitors)
	known := filament.Tab("Known people")
	known.Query = map[string]string{"known": "1"}
	res.ModelName("Visitor").PluralModelName("Visitors").NavigationIcon("heroicon-users").
		RecordID(func(r *VisitorRow) string { return r.ID }).
		Tabs(append(s.funnelTabs(), known)...)
	readOnly(s, res)
	res.CanView(func(ctx *filament.Context, _ *VisitorRow) bool { return s.sees(ctx) }).
		CanDelete(func(ctx *filament.Context, _ *VisitorRow) bool { return s.sees(ctx) })
	var steps []tables.FilterOption
	for _, st := range s.allSteps() {
		steps = append(steps, tables.FilterOption{Value: st.Key, Label: st.Name})
	}
	text := func(name, label string, v func(r *VisitorRow) string) *tables.TextColumnDef[*VisitorRow] {
		return tables.TextColumn[*VisitorRow](name).Label(label).Value(func(r *VisitorRow) any { return v(r) })
	}
	res.Table(func(t *tables.Table[*VisitorRow]) *tables.Table[*VisitorRow] {
		return t.Columns(
			text("name", "Who", func(r *VisitorRow) string { return r.Name }).Weight("bold").Searchable(),
			text("step", "Got as far as", func(r *VisitorRow) string { return r.Step }),
			text("source", "Came from", func(r *VisitorRow) string { return r.Source }),
			text("campaign", "Ad campaign", func(r *VisitorRow) string { return r.Campaign }),
			text("device", "Device", func(r *VisitorRow) string { return r.Device }),
			tables.TextColumn[*VisitorRow]("first").Label("First came").DateTime().Value(func(r *VisitorRow) any { return r.First }),
			tables.TextColumn[*VisitorRow]("last").Label("Last seen").DateTime().Value(func(r *VisitorRow) any { return r.Last }),
		).Filters(tables.SelectFilter("step").Label("Stopped at").OptionList(steps...), periodFilter()).
			Actions(tables.ViewAction[*VisitorRow](), tables.DeleteAction[*VisitorRow]())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(
			infolists.Section("Visitor").Columns(2).Schema(
				infolists.TextEntry("name").Label("Who"), infolists.TextEntry("step").Label("Got as far as"),
				infolists.TextEntry("source").Label("Came from"), infolists.TextEntry("campaign").Label("Ad campaign"),
				infolists.TextEntry("landing").Label("First page"), infolists.TextEntry("device").Label("Device"),
				infolists.TextEntry("first").Label("First came").DateTime(), infolists.TextEntry("last").Label("Last seen").DateTime(),
			),
			infolists.TimelineEntry("path").Label("What they did, latest first").
				Items(func(rec any) []infolists.TimelineItem {
					if r, ok := rec.(*VisitorRow); ok {
						return r.path
					}
					return nil
				}),
		)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*VisitorRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		if perPage <= 0 {
			perPage = 50
		}
		key := s.funnel(filters)
		if st := filters["step"]; st != "" && !s.hasStep(key, st) {
			return nil, 0, nil
		}
		list, total, err := s.cfg.Recorder.Visitors(ctx.GoContext(), visits.VisitorQuery{Query: s.query(filters), Funnel: key,
			StoppedAt: filters["step"], Known: filters["known"] != "", Search: search, Limit: perPage, Offset: (max(n, 1) - 1) * perPage})
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*VisitorRow, len(list))
		for i, v := range list {
			rows[i] = s.visitorRow(v, key)
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*VisitorRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrRecordNotFound
		}
		key := s.funnel(nil)
		v, events, err := s.cfg.Recorder.Visitor(ctx.GoContext(), id, key)
		if errors.Is(err, visits.ErrNotFound) {
			return nil, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, err
		}
		r := s.visitorRow(*v, key)
		r.path = s.path(events)
		return r, nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.sees(ctx) {
			return filament.ErrForbidden
		}
		return s.cfg.Recorder.Forget(ctx.GoContext(), id)
	})
	return res
}

func (s *Screens) hasStep(funnel, step string) bool {
	for _, f := range s.cfg.Recorder.Funnels() {
		for _, st := range f.Steps {
			if f.Key == funnel && st.Key == step {
				return true
			}
		}
	}
	return false
}

// path tells a visitor's events in words. Fields filled in one after the
// other are one line.
func (s *Screens) path(events []visits.Event) []infolists.TimelineItem {
	var out []infolists.TimelineItem
	fields := -1 // the line that lists fields
	for _, e := range events {
		item := infolists.TimelineItem{At: e.At.In(s.cfg.Location), Color: "gray"}
		name := s.name(e.Kind, e.Name)
		switch e.Kind {
		case visits.Page:
			item.Title, item.Color = "Opened "+name, "info"
		case visits.Leave:
			item.Title = "Looked at " + s.name(visits.Page, e.Name) + " for " + duration(e.Seconds)
		case visits.Click:
			item.Title, item.Color = "Pressed “"+name+"”", "primary"
		case visits.Section:
			item.Title = "Read as far as “" + name + "”"
		case visits.Start:
			item.Title, item.Color = "Started the form “"+name+"”", "warning"
		case visits.Field:
			field := s.name(visits.Field, e.Value)
			if fields >= 0 {
				if !strings.Contains(", "+out[fields].Body+",", ", "+field+",") {
					out[fields].Body += ", " + field
				}
				continue
			}
			fields = len(out)
			out = append(out, infolists.TimelineItem{At: item.At, Title: "Filled in", Body: field, Color: "warning"})
			continue
		case visits.Submit:
			item.Title, item.Color = "Pressed send on the form “"+name+"”", "warning"
		case visits.Goal:
			item.Title, item.Color = name, "success"
		default:
			continue
		}
		fields = -1
		out = append(out, item)
	}
	return out
}
