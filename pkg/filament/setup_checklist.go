package filament

import (
	"math"
	"net/http"
	"strconv"

	"github.com/golaravel/gofilament/pkg/forms"
)

// SetupChecklist shows an account what is still missing in its profile and
// lets it fill that in one step at a time: a page of steps, each a small form
// of its own that is saved before the next one opens, and a dashboard notice
// (Widget) with how complete the profile is, which goes away by itself when
// nothing required is missing.
//
// Whether a step is done is read from the app's own data on every request, so
// a value filled in on another screen counts too and nothing extra is stored.
//
//	profile := filament.NewSetupChecklist("shop-profile", "Shop profile").
//		Steps(
//			filament.NewSetupStep("address", "Address").Icon("map-pin").
//				Form(forms.Textarea("address").Label("Address").Required()).
//				Load(func(ctx *filament.Context) (map[string]any, error) { … }).
//				Done(func(ctx *filament.Context) (bool, error) { … }).
//				Save(func(ctx *filament.Context, data map[string]any) error { … }),
//		)
//	panel.Page(profile)
//	panel.Widgets(profile.Widget().Heading("Complete your shop profile"))
//
// The Flutter admin draws both: give the app an AdminPage with the same id
// whose builder is SetupChecklistPage. The web engine shows neither.
type SetupChecklist struct {
	*FlutterPageDef
	description string
	steps       []*SetupStep
}

// NewSetupChecklist starts a checklist. id is the page's id and slug.
func NewSetupChecklist(id, label string) *SetupChecklist {
	return &SetupChecklist{FlutterPageDef: FlutterPage(id, label).Icon("clipboard-list")}
}

// Description is the text at the top of the page.
func (s *SetupChecklist) Description(d string) *SetupChecklist { s.description = d; return s }

// Steps adds steps, in the order they are asked.
func (s *SetupChecklist) Steps(steps ...*SetupStep) *SetupChecklist {
	s.steps = append(s.steps, steps...)
	return s
}

// SetupStep is one thing to fill in.
type SetupStep struct {
	key, title, description, icon string
	optional                      bool
	form                          []forms.Component
	visible                       func(ctx *Context) bool
	load                          func(ctx *Context) (map[string]any, error)
	done                          func(ctx *Context) (bool, error)
	save                          func(ctx *Context, data map[string]any) error
	link                          func(ctx *Context) (label, url string, err error)
}

// NewSetupStep starts a step. key is part of its address.
func NewSetupStep(key, title string) *SetupStep { return &SetupStep{key: key, title: title} }

// Description says why the step matters, above its form.
func (s *SetupStep) Description(d string) *SetupStep { s.description = d; return s }

// Icon sets the step's icon.
func (s *SetupStep) Icon(i string) *SetupStep { s.icon = i; return s }

// Optional keeps the step out of the percentage and the dashboard notice.
func (s *SetupStep) Optional() *SetupStep { s.optional = true; return s }

// Form sets the step's fields. File fields upload as on a resource's form.
func (s *SetupStep) Form(components ...forms.Component) *SetupStep { s.form = components; return s }

// Visible hides the step from users fn rejects, such as those who may not
// change what it saves. Saving a hidden step is refused.
func (s *SetupStep) Visible(fn func(ctx *Context) bool) *SetupStep { s.visible = fn; return s }

// Load returns the current values of the step's fields.
func (s *SetupStep) Load(fn func(ctx *Context) (map[string]any, error)) *SetupStep {
	s.load = fn
	return s
}

// Done says whether the step has what it needs.
func (s *SetupStep) Done(fn func(ctx *Context) (bool, error)) *SetupStep { s.done = fn; return s }

// Save stores the step's validated values. A *forms.ValidationError shows on
// the fields.
func (s *SetupStep) Save(fn func(ctx *Context, data map[string]any) error) *SetupStep {
	s.save = fn
	return s
}

// Link makes it a step that is done on another page, such as reading and
// signing a document: a button that opens url in place of a form. The step's
// Done is read again when the user comes back. Without a url the button can't
// be pressed.
func (s *SetupStep) Link(fn func(ctx *Context) (label, url string, err error)) *SetupStep {
	s.link = fn
	return s
}

// SetupStepLink is the button of a step with a Link.
type SetupStepLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// SetupStepState is a step as the current user sees it.
type SetupStepState struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Optional    bool   `json:"optional,omitempty"`
	Done        bool   `json:"done"`
	// Link is set on a step that is done on another page.
	Link *SetupStepLink `json:"link,omitempty"`
}

// SetupState is how far the current user's account is.
type SetupState struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Percent, DoneCount and Total count the required steps only.
	Percent   int              `json:"percent"`
	DoneCount int              `json:"done"`
	Total     int              `json:"total"`
	Steps     []SetupStepState `json:"steps"`
}

// Complete reports that nothing required is missing.
func (s SetupState) Complete() bool { return s.DoneCount == s.Total }

// visibleSteps are the steps the user may fill in: none when
// Panel.ScreenAccess doesn't let them change this screen.
func (s *SetupChecklist) visibleSteps(ctx *Context) []*SetupStep {
	var out []*SetupStep
	if p := ctx.Panel(); p != nil && p.AccessTo(ctx, s.ID()) < ScreenFull {
		return nil
	}
	for _, st := range s.steps {
		if st.visible == nil || st.visible(ctx) {
			out = append(out, st)
		}
	}
	return out
}

// State reads which of the steps the user may see are done.
func (s *SetupChecklist) State(ctx *Context) (SetupState, error) {
	out := SetupState{Label: s.Title(), Description: s.description, Percent: 100, Steps: []SetupStepState{}}
	for _, st := range s.visibleSteps(ctx) {
		done := false
		if st.done != nil {
			var err error
			if done, err = st.done(ctx); err != nil {
				return out, err
			}
		}
		row := SetupStepState{Key: st.key, Title: st.title, Description: st.description, Icon: st.icon, Optional: st.optional, Done: done}
		if st.link != nil {
			label, url, err := st.link(ctx)
			if err != nil {
				return out, err
			}
			row.Link = &SetupStepLink{Label: label, URL: url}
		}
		out.Steps = append(out.Steps, row)
		if st.optional {
			continue
		}
		out.Total++
		if done {
			out.DoneCount++
		}
	}
	if out.Total > 0 {
		// rounded down, so 100 always means complete
		out.Percent = int(math.Floor(float64(out.DoneCount) * 100 / float64(out.Total)))
	}
	return out, nil
}

// NavigationItem returns nil for users who may see none of the steps.
func (s *SetupChecklist) NavigationItem(ctx *Context) *NavigationItem {
	item := s.FlutterPageDef.NavigationItem(ctx)
	if item == nil || len(s.visibleSteps(ctx)) == 0 {
		return nil
	}
	return item
}

// ClientRoutes implements ClientRouter: the state, and each step's form, its
// uploads and searched options, and saving it.
func (s *SetupChecklist) ClientRoutes() []ClientRoute {
	base := "/setup/" + s.ID()
	step := base + "/steps/:step"
	return []ClientRoute{
		{http.MethodGet, base, s.serveState},
		{http.MethodPost, step, s.serveSave},
		{http.MethodGet, step + "/form", s.serveForm},
		{http.MethodGet, step + "/form/options", s.serveOptions},
		{http.MethodPost, step + "/uploads", s.serveUpload},
	}
}

func (s *SetupChecklist) serveState(ctx *Context) error {
	state, err := s.State(ctx)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, state)
}

func (s *SetupChecklist) step(ctx *Context) (*SetupStep, error) {
	for _, st := range s.visibleSteps(ctx) {
		if st.key == ctx.Param("step") {
			return st, nil
		}
	}
	return nil, &endpointError{status: http.StatusNotFound, msg: "There is no such step"}
}

// scope names the step's temporary upload area.
func (s *SetupChecklist) scope(st *SetupStep) string { return s.ID() + "." + st.key }

func (st *SetupStep) values(ctx *Context) (map[string]any, error) {
	if st.load == nil {
		return map[string]any{}, nil
	}
	return st.load(ctx)
}

func (s *SetupChecklist) serveForm(ctx *Context) error {
	st, err := s.step(ctx)
	if err != nil {
		return err
	}
	state, err := st.values(ctx)
	if err != nil {
		return err
	}
	nodes := forms.Describe(ctx.GoContext(), st.form)
	find := func(ctx *Context, name string) forms.Component {
		return forms.FindFieldFor(ctx.GoContext(), st.form, name)
	}
	out := map[string]any{
		"mode": "edit", "schema": nodes, "state": state,
		"option_labels": remoteLabels(ctx, find, nodes, state),
		"abilities":     map[string]bool{"update": st.save != nil},
	}
	if files := formFiles(ctx, st.form, state); len(files) > 0 {
		out["files"] = files
	}
	return ctx.JSON(http.StatusOK, out)
}

func (s *SetupChecklist) serveSave(ctx *Context) error {
	st, err := s.step(ctx)
	if err != nil {
		return err
	}
	if st.save == nil {
		return ErrForbidden
	}
	// the whole step is sent, so a missing required value is an error
	data, err := forms.Validate(ctx.GoContext(), st.form, parseRequestData(ctx.Context), true)
	if err != nil {
		return err
	}
	old, err := st.values(ctx)
	if err != nil {
		return err
	}
	files, err := resolveFormFiles(ctx, s.scope(st), st.form, old, data)
	if err != nil {
		return err
	}
	err = st.save(ctx, data)
	if files != nil {
		files.finish(err == nil)
	}
	if err != nil {
		return err
	}
	return s.serveState(ctx)
}

func (s *SetupChecklist) serveOptions(ctx *Context) error {
	st, err := s.step(ctx)
	if err != nil {
		return err
	}
	sel, ok := forms.FindFieldFor(ctx.GoContext(), st.form, ctx.Query("field")).(*forms.SelectField)
	if !ok {
		return &endpointError{status: http.StatusNotFound, msg: "Unknown field"}
	}
	limit, _ := strconv.Atoi(ctx.DefaultQuery("limit", "25"))
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	opts := sel.SearchOptions(ctx.GoContext(), ctx.Query("q"), limit)
	if opts == nil {
		opts = []forms.Option{}
	}
	return ctx.JSON(http.StatusOK, map[string]any{"options": opts})
}

func (s *SetupChecklist) serveUpload(ctx *Context) error {
	st, err := s.step(ctx)
	if err != nil {
		return err
	}
	field, ok := forms.FindFieldFor(ctx.GoContext(), st.form, ctx.Query("field")).(*forms.FileUploadField)
	if !ok || st.save == nil {
		return &endpointError{status: http.StatusNotFound, msg: "Unknown file field"}
	}
	return ctx.Panel().serveUpload(ctx.Context, ctx, field, s.ID(), s.scope(st))
}

// SetupWidget is the dashboard notice of a SetupChecklist.
type SetupWidget struct {
	list    *SetupChecklist
	heading string
	text    string
	button  string
	sort    int
}

// Widget returns the dashboard notice: how complete the profile is, what is
// missing (each opens its step), and a button to the page. Only users who may
// open the page see it, and only while something required is missing.
func (s *SetupChecklist) Widget() *SetupWidget {
	return &SetupWidget{list: s, heading: s.Title(), button: "Continue"}
}

// Heading sets the notice's title (default: the page's).
func (w *SetupWidget) Heading(h string) *SetupWidget { w.heading = h; return w }

// Text is the line under the title.
func (w *SetupWidget) Text(t string) *SetupWidget { w.text = t; return w }

// Button sets the button's label (default "Continue").
func (w *SetupWidget) Button(l string) *SetupWidget { w.button = l; return w }

// SortBy sets the dashboard order.
func (w *SetupWidget) SortBy(n int) *SetupWidget { w.sort = n; return w }

// ID implements WidgetInterface.
func (w *SetupWidget) ID() string { return w.list.ID() + "-notice" }

// Sort implements WidgetInterface.
func (w *SetupWidget) Sort() int { return w.sort }

// ColumnSpan implements WidgetInterface: the whole width.
func (w *SetupWidget) ColumnSpan() int { return 3 }

// CanView hides the notice once the profile is complete. When the state can't
// be read the dashboard goes without it.
func (w *SetupWidget) CanView(ctx *Context) bool {
	if !clientPageVisible(ctx, w.list) {
		return false
	}
	state, err := w.list.State(ctx)
	return err == nil && !state.Complete()
}

// ToWidgetDTO describes the notice for the Flutter admin.
func (w *SetupWidget) ToWidgetDTO(ctx *Context) map[string]any {
	state, err := w.list.State(ctx)
	if err != nil {
		return map[string]any{"type": "setup"}
	}
	return map[string]any{"type": "setup", "page": w.list.ID(), "heading": w.heading, "text": w.text,
		"button": w.button, "setup": state}
}
