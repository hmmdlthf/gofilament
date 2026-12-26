package campaigns

import (
	"github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/qrcode"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// PageRow is the owner's page on the screen.
type PageRow struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	On        bool   `json:"on"`
	Topic     string `json:"topic"`
	About     string `json:"about"`
	Headline  string `json:"headline"`
	Text      string `json:"text"`
	Thanks    string `json:"thanks"`
	Prices    bool   `json:"prices"`
	Link      string `json:"link"`
	QR        string `json:"qr"`
	Opened    int    `json:"opened"`
	Leads     int    `json:"leads"`
	Customers int    `json:"customers"`
}

// Page is the page of the signed-in user, with what came of it without a
// campaign.
func (s *Screens) Page(ctx *filament.Context) (*PageRow, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	counts, results, err := s.numbers(ctx)
	if err != nil {
		return nil, err
	}
	r := &PageRow{ID: campaigns.PageID, State: "Off", On: p.On, Topic: p.Topic, About: about(s.topics(ctx), p.Topic), Headline: p.Headline, Text: p.Text, Thanks: p.Thanks,
		Prices: !p.HidePrices, Opened: counts[campaigns.PageID][campaigns.Opened], Leads: results[campaigns.PageID].Leads, Customers: results[campaigns.PageID].Customers}
	if p.On {
		r.State = "On"
	}
	if r.Link, err = s.cfg.Link(ctx, ""); err != nil {
		return nil, err
	}
	r.QR, err = qrcode.PNGDataURI(r.Link, qrcode.Size(600))
	return r, err
}

func (s *Screens) page() *filament.BaseResource[*PageRow] {
	res := filament.NewResource[*PageRow](SlugPage)
	res.ModelName("My page").PluralModelName("My page").NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-globe-alt").
		NavigationSort(s.cfg.Sort).
		RecordID(func(r *PageRow) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *PageRow) bool { return s.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(ctx *filament.Context, _ *PageRow) bool { return s.edits(ctx) }).
		CanDelete(func(*filament.Context, *PageRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	states := map[string]string{"On": "success", "Off": "gray"}
	res.Table(func(t *tables.Table[*PageRow]) *tables.Table[*PageRow] {
		cols := []tables.ColumnRenderer[*PageRow]{
			tables.TextColumn[*PageRow]("link").Label("Your page").Weight("bold").Copyable(),
			tables.BadgeColumn[*PageRow]("state").Label("Everyone can open it").Colors(states),
			tables.TextColumn[*PageRow]("opened").Label("Opened without a campaign"),
		}
		if s.cfg.Results != nil {
			cols = append(cols, tables.TextColumn[*PageRow]("leads").Label("Left their details"), tables.TextColumn[*PageRow]("customers").Label("Customers"))
		}
		return t.Columns(cols...).Actions(
			tables.EditAction[*PageRow]().Label("Change or turn on"),
			tables.Action[*PageRow]("open").Label("Look at it").Icon("heroicon-arrow-top-right-on-square").URL(func(r *PageRow) string { return r.Link + "?look=1" }).
				Visible(func(r *PageRow) bool { return r.On }),
			tables.ViewAction[*PageRow]().Label("Link and QR code").Icon("heroicon-qr-code"))
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(states)
		state.Label("Everyone can open it")
		qr := infolists.ImageEntry("qr").Large()
		qr.Label("QR code")
		return il.Schema(infolists.Section("Your page").Schema(state, infolists.TextEntry("link").Label("Link").Copyable(), qr))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		on := forms.Toggle("on").Label("Everyone can open my page")
		on.HelperText("Off: links to it, also of campaigns, say that it isn't there")
		headline := forms.TextInput("headline").Label("Headline").MaxLength(120)
		headline.HelperText("Empty: we write one about the topic, and also for each campaign")
		words := forms.Textarea("text").Label("A few sentences about it").Rows(4)
		words.HelperText("Empty: we write them")
		thanks := forms.Textarea("thanks").Label("What they read after sending the form").Rows(2)
		thanks.HelperText("Empty: that you got their message and will get back to them soon")
		first := []forms.Component{on}
		if s.cfg.Topics != nil {
			topic := s.topicField()
			topic.HelperText("Campaigns can have a page about something else")
			first = append(first, topic)
		}
		prices := forms.Toggle("prices").Label("Show my prices")
		return f.Schema(forms.Section("My page").Description(s.cfg.Hint).Schema(append(first, prices)...),
			forms.Section("Your own words").Schema(headline, words, thanks))
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*PageRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		r, err := s.Page(ctx)
		return []*PageRow{r}, 1, err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PageRow, error) {
		if id != campaigns.PageID {
			return nil, filament.ErrRecordNotFound
		}
		return s.Page(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return err
		}
		for k, to := range map[string]*string{"topic": &p.Topic, "headline": &p.Headline, "text": &p.Text, "thanks": &p.Thanks} {
			if v, ok := data[k]; ok {
				*to = text(v)
			}
		}
		if data["topic"] != nil && p.Topic != "" && about(s.topics(ctx), p.Topic) == "" {
			return &forms.ValidationError{Errors: map[string]string{"topic": "Choose what the page is about."}}
		}
		if v, ok := data["on"].(bool); ok {
			p.On = v
		}
		if v, ok := data["prices"].(bool); ok {
			p.HidePrices = !v
		}
		return explain(s.cfg.Campaigns.SavePage(ctx.GoContext(), s.owner(ctx), p))
	})
	return res
}
