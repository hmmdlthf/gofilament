package brandstudio

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"math"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/ai/describe"
	"github.com/hmmdlthf/golaravel/pkg/ai/images"
	"github.com/hmmdlthf/golaravel/pkg/artwork"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/imaging"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// Advert is a leaflet, poster or online post for one item: drawn here, or
// made elsewhere and uploaded.
type Advert struct {
	brandkit.Ad
	// Item is the ID of what it sells.
	Item string `json:"item"`
	// Picture is an uploaded picture to show in place of the item's photo.
	Picture string `json:"picture"`
	// Upload is a finished design made elsewhere. It is kept as it is, and
	// the words and the price in it can't be checked.
	Upload string `json:"upload"`
	// Scene and Wish say how the AI should make the picture.
	Scene string `json:"scene"`
	Wish  string `json:"wish"`
	// Language is what suggested words are written in.
	Language string `json:"language"`
	// Shown is the price on the copies people have, and the code and the
	// terms of an offer: those at the last download, or when a finished
	// design was uploaded.
	Shown string `json:"shown"`
}

// Items are what the accounts sell. Find and Search are required.
type Items struct {
	// Find is the item as it is now, ErrNoItem when it is gone. Downloads
	// ask for it too, without a signed-in user.
	Find func(ctx context.Context, account, id string) (brandkit.Item, error)
	// Search finds items to choose from; Label names one.
	Search func(ctx context.Context, account, query string, limit int) []forms.Option
	Label  func(ctx context.Context, account, id string) string
	// Word is what the account calls an item ("Product" when empty).
	Word string
	// Texts says that items bring a text of their own (brandkit.Item.Text),
	// which the form then calls the usual one.
	Texts bool

	// Suggest writes a headline and a text, such as with golaravel's
	// describe.Advertise. Its error is shown to the user. nil: no button.
	Suggest func(ctx *filament.Context, account string, ask Suggestion) (describe.Advert, error)
	// CanSuggest hides the button from accounts that can't use it. Optional.
	CanSuggest func(ctx *filament.Context) bool
	// Languages are the languages to suggest words in, the first one being
	// the usual one. Values go to Suggest as they are.
	Languages []forms.Option

	// Picture makes a picture with AI, such as with golaravel's
	// pkg/ai/images. It gets the item's photo, when there is one. Its error
	// is shown to the user. nil: no button; people still get a prompt for
	// their own AI.
	Picture func(ctx *filament.Context, account string, r images.Request) ([]byte, error)
	// CanPicture hides the button from accounts that can't use it. Optional.
	CanPicture func(ctx *filament.Context) bool
	// PictureLock shows the button grey while it returns something, such as
	// for customers who have to ask for it first. Optional.
	PictureLock func(ctx *filament.Context) *forms.ActionLock
	// PictureNote is what the user agrees to before a picture is made, such
	// as its price ("": nobody is asked). Optional.
	PictureNote func(ctx *filament.Context) string

	// Disk keeps uploaded pictures and designs ("local", which is private,
	// when empty), in a folder for each account.
	Disk string
}

// Suggestion is what Items.Suggest is asked for.
type Suggestion struct {
	Item     string
	Language string
	// Unlike are the words already there: suggest something else.
	Unlike []string
}

// ErrNoItem says that what an advert is about is gone.
var ErrNoItem error = &problem{http.StatusNotFound, "What this design is about no longer exists"}

// MaxAdverts is how many leaflets, posters and posts an account can keep.
const MaxAdverts = 500

const (
	madeHere     = "here"
	madeUploaded = "upload"

	maxPictureKB = 10 << 10
	maxUploadKB  = 25 << 10
)

// AdvertRow is a leaflet, poster or post on the screen.
type AdvertRow struct {
	ID        string    `json:"id"`
	Preview   string    `json:"preview"`
	Title     string    `json:"title"`
	KindLabel string    `json:"kind_label"`
	Made      string    `json:"made"`
	Notice    string    `json:"notice"` // something to act on, such as a new price
	Tips      string    `json:"tips"`   // what would make it work better, on its own page only
	UpdatedAt time.Time `json:"updated_at"`
	Advert

	link string
}

func (s *Studio) itemWord() string { return cmp.Or(s.cfg.Items.Word, "Product") }
func (s *Studio) uploads() string  { return cmp.Or(s.cfg.Items.Disk, "local") }

func (s *Studio) read(ref string) ([]byte, error) {
	d := storage.Disk(s.uploads())
	if d == nil {
		return nil, fmt.Errorf("brandstudio: there is no disk %q", s.uploads())
	}
	return d.Get(ref)
}

// drop deletes the files uploaded for a design.
func (s *Studio) drop(ctx context.Context, d Design) {
	for _, ref := range []string{d.Advert.Picture, d.Advert.Upload} {
		if disk := storage.Disk(s.uploads()); ref != "" && disk != nil {
			if err := disk.Delete(ref); err != nil {
				slog.WarnContext(ctx, "brand studio: an uploaded file stays behind", "file", ref, "error", err)
			}
		}
	}
}

// load reads what an advert shows besides its own words: the item as it is
// now and the uploaded files. Other designs have nothing to read.
func (s *Studio) load(ctx context.Context, d *Design) error {
	if d.Group != GroupMarketing {
		return nil
	}
	it, err := s.cfg.Items.Find(ctx, d.Owner, d.Advert.Item)
	switch {
	case errors.Is(err, ErrNoItem):
		d.gone = true
		if d.Advert.Upload == "" {
			return err
		}
	case err != nil:
		return err
	}
	d.item = it
	if d.Advert.Upload != "" {
		d.finished, err = s.read(d.Advert.Upload)
		return err
	}
	if d.Advert.Picture != "" {
		d.item.Photo, err = s.read(d.Advert.Picture)
	}
	return err
}

// notice is what the user should know about an advert that is out there.
func notice(d Design) string {
	price, _, _ := strings.Cut(d.Advert.Shown, "\n")
	switch now := d.Advert.PriceOf(d.item); {
	case d.gone:
		return "No longer available"
	case d.Advert.Shown == "" || shown(d) == d.Advert.Shown:
		return ""
	case now == price && d.Advert.Upload != "":
		return "The offer has changed"
	case now == price:
		return "The offer has changed. Download it again"
	case now == "":
		return ""
	case d.Advert.Upload != "":
		return "Price is now " + now
	default:
		return "Price is now " + now + ". Download it again"
	}
}

// shown is what Advert.Shown keeps.
func shown(d Design) string {
	price := d.Advert.PriceOf(d.item)
	if d.item.Code == "" && d.item.Terms == "" {
		return price
	}
	return price + "\n" + d.item.Code + "\n" + d.item.Terms
}

func uploadType(ref string) (mime, ext string) {
	switch ext = strings.TrimPrefix(strings.ToLower(path.Ext(ref)), "."); ext {
	case "pdf":
		return "application/pdf", ext
	case "png":
		return "image/png", ext
	case "webp":
		return "image/webp", ext
	default:
		return "image/jpeg", "jpg"
	}
}

// uploadPage shows a finished design: its picture, or for a PDF its name.
func uploadPage(d Design) *artwork.Page {
	if _, ext := uploadType(d.Advert.Upload); ext != "pdf" {
		w, h := 100.0, 100.0
		if img, err := imaging.DecodeBytes(d.finished, imaging.Limits{}); err == nil && img.Width() > 0 {
			h = w * float64(img.Height()) / float64(img.Width())
		}
		p := artwork.New(w, h)
		p.Image(d.finished, 0, 0, w, h, artwork.Contain)
		return p
	}
	p := artwork.New(70, 99)
	p.Fill(artwork.Rect(0, 0, 70, 99), "#FFFFFF")
	p.Text("PDF", 35, 50, artwork.Style{Size: 40, Bold: true, Align: artwork.Center, Color: "#94A3B8"})
	return p
}

func advertFiles(d Design) []file {
	if d.Advert.Upload != "" {
		mime, ext := uploadType(d.Advert.Upload)
		return []file{{"file", "Your design", "The file you uploaded", mime, ext, func(d Design, _ brandkit.Business) ([]byte, error) { return d.finished, nil }}}
	}
	if !brandkit.Printed(d.Advert.Size) {
		return []file{{"png", "To post or send", "Picture, 1080 pixels wide", "image/png", "png", picture(brandkit.AdDPI(d.Advert.Size))}}
	}
	if brandkit.Large(d.Advert.Size) {
		print := printFile
		if d.Advert.Scale() > 1 {
			print.about = fmt.Sprintf("PDF at one tenth of the size. Tell them: print at 1000%%, %d × %d cm", d.Advert.Width, d.Advert.Height)
		}
		return []file{print, {"png", "To send", "Picture, for WhatsApp or email", "image/png", "png",
			first(func(p *artwork.Page) ([]byte, error) { return p.PreviewPNG(2000) })}}
	}
	return []file{printFile,
		{"pdf", "To print yourself", "PDF in the real size", "application/pdf", "pdf", pdf(0)},
		{"png", "To send", "Picture, for WhatsApp or email", "image/png", "png", picture(150)},
	}
}

func (s *Studio) advertRow(d Design, b brandkit.Business, user string, side int) *AdvertRow {
	made, kind := madeHere, label(brandkit.AdSizes, d.Advert.Size)
	if brandkit.Large(d.Advert.Size) {
		kind += fmt.Sprintf(", %d × %d cm", d.Advert.Width, d.Advert.Height)
	}
	tips := ""
	if d.Advert.Upload != "" {
		made, kind = madeUploaded, "Your own design"
	} else if side == pageSide {
		if list, err := d.Advert.Advice(b, d.item); err == nil && len(list) > 0 {
			tips = strings.Join(list, ". ")
		}
	}
	return &AdvertRow{Tips: tips, ID: d.ID, Preview: s.preview(d, b, side), Title: d.Name, KindLabel: kind, Made: made, Notice: notice(d),
		UpdatedAt: d.UpdatedAt, Advert: d.Advert, link: s.link(d, user)}
}

// Marketing is the screen of leaflets, posters and online posts. It needs
// Config.Items. Link to filament.CreateLink(panel, SlugMarketing,
// map[string]string{"item": id}) to start one from an item.
func (s *Studio) Marketing() *filament.BaseResource[*AdvertRow] {
	if s.cfg.Items.Find == nil || s.cfg.Items.Search == nil {
		panic("brandstudio: Marketing needs Config.Items with Find and Search")
	}
	res := resource(s, screen[*AdvertRow]{
		slug: SlugMarketing, group: GroupMarketing, access: s.cfg.Marketing, limit: MaxAdverts, perPage: 12,
		row: s.advertRow, form: s.advertForm, fill: s.fillAdvert,
		id: func(r *AdvertRow) string { return r.ID }, link: func(r *AdvertRow) string { return r.link },
		title: func(r *AdvertRow) string { return r.Title }, kind: func(r *AdvertRow) string { return r.KindLabel },
		notice: func(r *AdvertRow) string { return r.Notice }, tips: true,
	})
	return res.ModelName("Marketing design").PluralModelName("Leaflets & banners").NavigationIcon("heroicon-megaphone")
}

func (s *Studio) fillAdvert(d *Design, _ brandkit.Business, data map[string]any) error {
	a, made := &d.Advert, madeHere
	before := a.Upload
	if before != "" {
		made = madeUploaded
	}
	fill(data, map[string]*string{"item": &a.Item, "size": &a.Size, "style": &a.Style, "color": &a.Color, "headline": &a.Headline, "text": &a.Text,
		"action": &a.Action, "price": &a.Price, "language": &a.Language, "scene": &a.Scene, "wish": &a.Wish, "picture": &a.Picture, "upload": &a.Upload, "made": &made},
		map[string]*bool{"serif": &a.Serif, "hide_price": &a.HidePrice, "hide_logo": &a.HideLogo, "hide_qr": &a.HideQR, "whole_photo": &a.WholePhoto})
	for name, side := range map[string]*int{"width": &a.Width, "height": &a.Height} {
		v, ok := data[name]
		if !ok {
			continue
		}
		*side = 0
		if text := strings.TrimSpace(fmt.Sprint(v)); v != nil && text != "" {
			cm, err := strconv.ParseFloat(text, 64)
			if err != nil || !(math.Abs(cm) < 1e6) {
				return &forms.ValidationError{Errors: map[string]string{name: "Type a number of centimetres"}}
			}
			*side = int(math.Round(cm))
		}
	}
	switch {
	case a.Item == "":
		return &forms.ValidationError{Errors: map[string]string{"item": "Choose a " + strings.ToLower(s.itemWord())}}
	case made == madeUploaded && a.Upload == "":
		return &forms.ValidationError{Errors: map[string]string{"upload": "Upload the finished design, or let us draw it"}}
	case made != madeUploaded:
		a.Upload = ""
	}
	if a.Upload != before {
		a.Shown = "" // set again by saved
	}
	return nil
}

// saved finishes an advert that is about to be saved: a finished design
// carries the price of today.
func saved(d *Design) {
	if d.Group == GroupMarketing && d.Advert.Upload != "" && d.Advert.Shown == "" {
		d.Advert.Shown = shown(*d)
	}
}

// fromForm is the design a form holds before it is saved, for the buttons.
func (s *Studio) fromForm(ctx context.Context, in forms.FieldActionInput) (Design, brandkit.Business, error) {
	fctx := filament.FromContext(ctx)
	d := Design{Owner: s.account(fctx), Group: GroupMarketing}
	if fctx == nil || !s.manages(s.cfg.Marketing)(fctx) {
		return d, brandkit.Business{}, filament.ErrForbidden
	}
	state := map[string]any{}
	for k, v := range in.State {
		if k != "picture" && k != "upload" { // the browser may name any file
			state[k] = v
		}
	}
	state["made"] = madeHere
	if err := s.fillAdvert(&d, brandkit.Business{}, state); err != nil {
		return d, brandkit.Business{}, &problem{http.StatusUnprocessableEntity, "Choose a " + strings.ToLower(s.itemWord()) + " first"}
	}
	b, err := s.cfg.Business(ctx, d.Owner)
	if err == nil {
		err = s.load(ctx, &d)
	}
	return d, b, err
}

func (s *Studio) suggest(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
	d, _, err := s.fromForm(ctx, in)
	if err != nil {
		return forms.FieldActionResult{}, err
	}
	ask := Suggestion{Item: d.Advert.Item, Language: d.Advert.Language}
	if ask.Language == "" && len(s.cfg.Items.Languages) > 0 {
		ask.Language = s.cfg.Items.Languages[0].Value
	}
	if had := strings.TrimSpace(d.Advert.Headline + " " + d.Advert.Text); had != "" {
		ask.Unlike = []string{had}
	}
	w, err := s.cfg.Items.Suggest(filament.FromContext(ctx), d.Owner, ask)
	if err != nil {
		return forms.FieldActionResult{}, err
	}
	return forms.FieldActionResult{Set: map[string]any{"headline": w.Headline, "text": w.Text},
		Message: "Read the words before you print them. Press again for another idea."}, nil
}

// makePicture is "Make with AI": a new picture of the item, put into the form
// as if the user had uploaded it.
func (s *Studio) makePicture(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
	d, b, err := s.fromForm(ctx, in)
	if err != nil {
		return forms.FieldActionResult{}, err
	}
	p := d.Advert.PicturePrompt(b, d.item, d.Advert.Scene, d.Advert.Wish)
	ask := images.Request{Prompt: p.Text, Width: p.Width, Height: p.Height}
	message := "Look at the picture closely before you use it: AI can change small things. Press again for another one."
	switch photo, err := forAI(d.item.Photo); {
	case err == nil:
		ask.Photos = [][]byte{photo}
	case len(d.item.Photo) > 0:
		return forms.FieldActionResult{}, &problem{http.StatusUnprocessableEntity, "The photo of this " + strings.ToLower(s.itemWord()) + " can't be read. Upload it again first"}
	default:
		message = "It has no photo, so the AI made one up. Use it only if it looks like the real thing."
	}
	data, err := s.cfg.Items.Picture(filament.FromContext(ctx), d.Owner, ask)
	if err != nil {
		return forms.FieldActionResult{}, err
	}
	jpeg, err := asJPEG(data, 0)
	if err != nil {
		return forms.FieldActionResult{}, fmt.Errorf("brandstudio: the AI's picture: %w", err)
	}
	return forms.FieldActionResult{Files: map[string]forms.ActionFile{"picture": {Name: "ai-picture.jpg", Data: jpeg}}, Message: message}, nil
}

// forAI is a photo small enough to send.
func forAI(photo []byte) ([]byte, error) { return asJPEG(photo, 1600) }

// asJPEG is a picture as a JPEG, its longer side at most side pixels (0: as
// it is).
func asJPEG(data []byte, side int) ([]byte, error) {
	img, err := imaging.DecodeBytes(data, imaging.Limits{})
	if err != nil {
		return nil, err
	}
	var out image.Image = img
	if side > 0 && max(img.Width(), img.Height()) > side {
		out = imaging.Resize(img, side, side, imaging.Fit)
	}
	var buf bytes.Buffer
	err = imaging.Encode(&buf, out, imaging.JPEG, 92)
	return buf.Bytes(), err
}

func prompts(title, help string, make func(d Design, b brandkit.Business) []brandkit.Prompt, s *Studio) func(context.Context, forms.FieldActionInput) (forms.FieldActionResult, error) {
	return func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
		d, b, err := s.fromForm(ctx, in)
		if err != nil {
			return forms.FieldActionResult{}, err
		}
		out := &forms.CopyTexts{Title: title, Help: help}
		for _, p := range make(d, b) {
			out.Texts = append(out.Texts, forms.CopyText{Label: p.Name, Description: p.About, Text: p.Text})
		}
		return forms.FieldActionResult{Copy: out}, nil
	}
}

func (s *Studio) advertForm(f *forms.Form) *forms.Form {
	items, word := s.cfg.Items, s.itemWord()
	account := func(ctx context.Context) string { return s.account(filament.FromContext(ctx)) }
	item := forms.Select("item").Label(word).Required().SearchUsing(
		func(ctx context.Context, q string, limit int) []forms.Option {
			return items.Search(ctx, account(ctx), q, limit)
		},
		func(ctx context.Context, id string) string {
			if items.Label == nil {
				return id
			}
			return cmp.Or(items.Label(ctx, account(ctx), id), id)
		})
	item.HelperText("Its photo and price come from the " + strings.ToLower(word) + ", and stay up to date")

	headline := forms.TextInput("headline").Label("Headline").MaxLength(80).HelperText("Left empty, the name of the " + strings.ToLower(word))
	textHelp := "A sentence or two"
	if items.Texts {
		textHelp += ". Left empty, the usual one of the " + strings.ToLower(word)
	}
	first := []forms.Component{headline}
	if items.Suggest != nil {
		may := func(ctx context.Context) bool {
			fc := filament.FromContext(ctx)
			return items.CanSuggest == nil || fc != nil && items.CanSuggest(fc)
		}
		headline.Actions(forms.FieldAction{Name: "suggest", Label: "Suggest words", Icon: "sparkles", Feature: may, Run: s.suggest})
		if len(items.Languages) > 1 {
			lang := forms.Select("language").Label("Suggest in").OptionList(items.Languages...).Default(items.Languages[0].Value).RequiresFeature(may)
			first = append(first, lang)
		}
	}
	upload := func(name string, maxKB int64) *forms.FileUploadField {
		return forms.FileUpload(name).Disk(s.uploads()).MaxSize(maxKB).DirectoryUsing(func(ctx context.Context) string {
			return path.Join("brand-studio", path.Base(path.Clean("/"+account(ctx))))
		})
	}
	photo := upload("picture", maxPictureKB).AcceptedFileTypes("image/jpeg", "image/png", "image/webp").ImagePreview().Label("Another picture").
		HelperText("Used in place of the " + strings.ToLower(word) + "'s photo").
		Actions(s.pictureActions(forms.FieldAction{Name: "prompt", Label: "Get a prompt for a new picture", Icon: "clipboard-document",
			Run: prompts("Make a picture with your own AI", "Copy a prompt into ChatGPT, Gemini or another AI that makes pictures, together with a photo of the real thing. Save the picture and upload it here.",
				func(d Design, b brandkit.Business) []brandkit.Prompt { return d.Advert.PicturePrompts(b, d.item) }, s)})...)
	look := []forms.Component{
		forms.Select("style").Label("Look").OptionList(options(brandkit.AdStyles)...).Default(brandkit.PhotoAd),
		forms.ColorPicker("color").Label("Colour").DefaultUsing(func(ctx context.Context) any { return brandkit.NewAd(s.business(ctx)).Color }),
	}
	if items.Picture != nil {
		looks := options(brandkit.PictureLooks())
		look = append(look,
			forms.Select("scene").Label("Picture made with AI").OptionList(looks...).Default(looks[0].Value).RequiresFeature(s.unlocked),
			forms.TextInput("wish").Label("Anything special in it").MaxLength(300).Placeholder("On a table with tea and flowers").RequiresFeature(s.unlocked))
	}
	look = append(look, photo,
		forms.Toggle("whole_photo").Label("Show the whole picture").HelperText("Otherwise its edges may be cut to fill the space"),
		forms.Toggle("serif").Label("Classic letters"),
		forms.Toggle("hide_logo").Label("Leave the logo out"),
		forms.Toggle("hide_qr").Label("Leave the QR code out").VisibleWhen("size", brandkit.A5, brandkit.A4, brandkit.A3, brandkit.Banner, brandkit.RollUp))
	finished := upload("upload", maxUploadKB).AcceptedFileTypes("image/jpeg", "image/png", "image/webp", "application/pdf").Openable().Label("Finished design").
		HelperText("A picture or PDF. We keep it as it is and can't check the words or the price in it").
		Actions(forms.FieldAction{Name: "prompt", Label: "Get a prompt for this design", Icon: "clipboard-document",
			Run: prompts("Make the design with your own AI", "Copy the prompt into ChatGPT, Gemini or another AI that makes pictures, together with a photo and your logo. Save the picture and upload it here.",
				func(d Design, b brandkit.Business) []brandkit.Prompt {
					return []brandkit.Prompt{d.Advert.DesignPrompt(b, d.item)}
				}, s)})

	return f.Schema(
		forms.Section("What for").Columns(2).Schema(
			item,
			forms.Select("size").Label("Size").Required().OptionList(options(brandkit.AdSizes)...).Default(brandkit.A5),
			forms.Grid(2).VisibleWhen("size", brandkit.Banner, brandkit.RollUp, brandkit.Billboard).Schema(
				forms.TextInput("width").Label("Width").Numeric().Suffix("cm").HelperText("A foot is 30.5 cm"),
				forms.TextInput("height").Label("Height").Numeric().Suffix("cm").HelperText("Left empty, the usual size"),
			),
			forms.TextInput("title").Label("Name in your list").MaxLength(100),
		),
		forms.Section("Words").Columns(2).Schema(append(first,
			forms.Textarea("text").Label("Text").Rows(2).HelperText(textHelp),
			forms.TextInput("action").Label("What to do now").MaxLength(40).Placeholder("Order today"),
			forms.TextInput("price").Label("Price").MaxLength(40).HelperText("Left empty, always the current price"),
			forms.Toggle("hide_price").Label("Leave the price out"),
		)...),
		forms.Section("Design").Columns(2).Schema(
			forms.Select("made").Label("Who makes it").Required().OptionList(
				forms.Option{Value: madeHere, Label: "Draw it for me"},
				forms.Option{Value: madeUploaded, Label: "I upload a finished design"}).Default(madeHere),
			forms.Grid(1).VisibleWhen("made", madeUploaded).Schema(finished),
		),
		forms.Section("Look").Columns(2).VisibleWhen("made", madeHere).Schema(look...),
	)
}

func (s *Studio) mayPicture(ctx context.Context) bool {
	fc := filament.FromContext(ctx)
	return s.cfg.Items.CanPicture == nil || fc != nil && s.cfg.Items.CanPicture(fc)
}

func (s *Studio) pictureLock(ctx context.Context) *forms.ActionLock {
	if fc := filament.FromContext(ctx); fc != nil && s.cfg.Items.PictureLock != nil {
		return s.cfg.Items.PictureLock(fc)
	}
	return nil
}

func (s *Studio) unlocked(ctx context.Context) bool {
	return s.mayPicture(ctx) && s.pictureLock(ctx) == nil
}

// pictureActions are the buttons of the picture: "Make with AI", when the app
// has it, then more.
func (s *Studio) pictureActions(more ...forms.FieldAction) []forms.FieldAction {
	if s.cfg.Items.Picture == nil {
		return more
	}
	make := forms.FieldAction{Name: "make", Label: "Make with AI", Icon: "sparkles", Feature: s.mayPicture, Lock: s.pictureLock, Run: s.makePicture,
		Confirm: func(ctx context.Context) string {
			if fc := filament.FromContext(ctx); fc != nil && s.cfg.Items.PictureNote != nil {
				return s.cfg.Items.PictureNote(fc)
			}
			return ""
		}}
	return append([]forms.FieldAction{make}, more...)
}

// shown remembers the price on a downloaded advert.
func (s *Studio) shown(ctx context.Context, d Design) error {
	price := shown(d)
	if d.Group != GroupMarketing || d.Advert.Upload != "" || d.Advert.Shown == price {
		return nil
	}
	now, err := s.cfg.Store.Find(ctx, d.Owner, d.Group, d.ID) // it may have changed while it was drawn
	if err != nil || now.Advert.Shown == price {
		return err
	}
	now.Advert.Shown = price
	_, err = s.cfg.Store.Save(ctx, now, 0)
	return err
}
