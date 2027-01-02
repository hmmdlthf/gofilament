// Package training is the screen where people learn an app: short lessons to
// read, with a few questions at the end that are asked until they are answered
// right (golaravel's pkg/training). Each person has progress of their own.
//
//	s, err := training.New(training.Config{Training: t, Lessons: lessons, Owner: tenantOf})
//	s.Screens(panel)
//	panel.Widgets(s.Progress("Your training"))
package training

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/training"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slug is the slug of the screen when Config.Slug is empty.
const Slug = "training"

// The states of a lesson.
const (
	StateDone  = "Finished"
	StateToDo  = "To do"
	StateExtra = "Extra"
)

// Config configures the screen. Training and Owner are required, and Lessons or
// More.
type Config struct {
	Training *training.Training
	// Lessons in the order they are learned. They are checked by New.
	Lessons []training.Lesson
	// More are lessons that come after Lessons and are only known when someone
	// looks, such as the ones a shop writes itself. They are for reading:
	// questions are only asked in Lessons. Optional.
	More func(ctx *filament.Context) ([]training.Lesson, error)
	// Owner is the company or shop of the signed-in user ("": no training).
	Owner func(ctx *filament.Context) string
	// Learner is who learns. nil: the ID of the signed-in user.
	Learner func(ctx *filament.Context) string
	// CanSee decides who sees the lessons. nil: everyone with an Owner.
	CanSee func(ctx *filament.Context) bool
	// Values are what placeholders such as {app} in titles and texts become.
	// Questions have none.
	Values func(ctx *filament.Context) map[string]string
	// OnFinished runs when someone finished the last lesson that counts.
	OnFinished func(ctx *filament.Context, owner, learner string) error

	// Slug, Label, Group, Icon and Sort are how the panel shows it.
	Slug, Label, Group, Icon string
	Sort                     int
}

// Screens is the training of one Config.
type Screens struct{ cfg Config }

// New checks the configuration and the lessons.
func New(cfg Config) (*Screens, error) {
	if cfg.Training == nil || len(cfg.Lessons) == 0 && cfg.More == nil || cfg.Owner == nil {
		return nil, errors.New("training: Training and Owner are required, and Lessons or More")
	}
	if err := training.Validate(cfg.Lessons); err != nil {
		return nil, err
	}
	if cfg.Learner == nil {
		cfg.Learner = func(ctx *filament.Context) string { return ctx.User().GetAuthIdentifier() }
	}
	cfg.Slug, cfg.Label, cfg.Icon = cmp.Or(cfg.Slug, Slug), cmp.Or(cfg.Label, "Training"), cmp.Or(cfg.Icon, "heroicon-academic-cap")
	return &Screens{cfg}, nil
}

// Row is a lesson as the signed-in user sees it.
type Row struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	About   string          `json:"about"`
	Minutes int             `json:"minutes"`
	Time    string          `json:"time"`
	State   string          `json:"state"`
	Done    string          `json:"done"`
	Next    string          `json:"next"`
	Parts   []training.Part `json:"-"`
	lesson  training.Lesson
}

// who is the signed-in learner and their owner ("", "": nobody's training).
func (s *Screens) who(ctx *filament.Context) (owner, learner string) {
	if ctx == nil || ctx.User() == nil || s.cfg.CanSee != nil && !s.cfg.CanSee(ctx) {
		return "", ""
	}
	if owner = s.cfg.Owner(ctx); owner == "" {
		return "", ""
	}
	if learner = s.cfg.Learner(ctx); learner == "" {
		return "", ""
	}
	return owner, learner
}

func (s *Screens) sees(ctx *filament.Context) bool {
	owner, _ := s.who(ctx)
	return owner != ""
}

// lessons are the ones of the signed-in user.
func (s *Screens) lessons(ctx *filament.Context) ([]training.Lesson, error) {
	if s.cfg.More == nil {
		return s.cfg.Lessons, nil
	}
	more, err := s.cfg.More(ctx)
	if err != nil {
		return nil, err
	}
	all := slices.Clip(s.cfg.Lessons)
	for _, l := range more {
		l.Questions = nil // their form would not be there
		all = append(all, l)
	}
	return all, training.Validate(all)
}

// List is every lesson with the signed-in user's progress.
func (s *Screens) List(ctx *filament.Context) ([]*Row, error) {
	owner, learner := s.who(ctx)
	if owner == "" {
		return nil, nil
	}
	p, err := s.cfg.Training.Progress(ctx.GoContext(), owner, learner)
	if err != nil {
		return nil, err
	}
	var pairs []string
	if s.cfg.Values != nil {
		for k, v := range s.cfg.Values(ctx) {
			pairs = append(pairs, "{"+k+"}", v)
		}
	}
	fill := strings.NewReplacer(pairs...).Replace
	lessons, err := s.lessons(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*Row, len(lessons))
	for i, l := range lessons {
		r := &Row{ID: l.ID, Title: strconv.Itoa(i+1) + ". " + fill(l.Title), About: fill(l.About), Minutes: l.Minutes, State: StateToDo, lesson: l}
		if l.Minutes > 0 {
			r.Time = strconv.Itoa(l.Minutes) + " min"
		}
		if l.Optional {
			r.State = StateExtra
		}
		if p.Has(l.ID) {
			r.State, r.Done = StateDone, p.Done[l.ID].Format(time.DateOnly)
		}
		for _, part := range l.Parts {
			r.Parts = append(r.Parts, training.Part{Title: fill(part.Title), Text: fill(part.Text)})
		}
		switch n := len(l.Questions); {
		case r.Done != "":
		case n == 1:
			r.Next = "Press " + answerLabel + ", the tick at the top. There is one question."
		case n > 1:
			r.Next = fmt.Sprintf("Press %s, the tick at the top. There are %d questions, and you can try as often as you like.", answerLabel, n)
		default:
			r.Next = "Press " + readLabel + ", the tick at the top."
		}
		out[i] = r
	}
	return out, nil
}

const (
	answerLabel = "Answer the questions"
	readLabel   = "I have read it"
)

// Screens adds the screen to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) { p.Resources(s.resource()) }

func (s *Screens) resource() *filament.BaseResource[*Row] {
	never := func(*filament.Context) bool { return false }
	res := filament.NewResource[*Row](s.cfg.Slug)
	res.ModelName("Lesson").PluralModelName(s.cfg.Label).NavigationGroup(s.cfg.Group).NavigationIcon(s.cfg.Icon).
		NavigationSort(s.cfg.Sort).Pagination(50).
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *Row) bool { return s.sees(ctx) }).
		CanCreate(never).CanDeleteAny(never).
		CanEdit(func(*filament.Context, *Row) bool { return false }).CanDelete(func(*filament.Context, *Row) bool { return false })
	colors := map[string]string{StateDone: "success", StateToDo: "warning", StateExtra: "gray"}
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			tables.TextColumn[*Row]("title").Label("Lesson").Weight("bold"),
			tables.BadgeColumn[*Row]("state").Label("Status").Colors(colors),
			tables.TextColumn[*Row]("about").Label("What you learn"),
			tables.TextColumn[*Row]("time").Label("Takes"),
			tables.TextColumn[*Row]("done").Label("Finished on").Toggleable().ToggledHiddenByDefault(),
		).Actions(append([]*tables.TableAction[*Row]{tables.ViewAction[*Row]()}, s.actions()...)...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		parts := infolists.TimelineEntry("parts").Label("Lesson").Items(func(record any) []infolists.TimelineItem {
			r, _ := record.(*Row)
			if r == nil {
				return nil
			}
			var out []infolists.TimelineItem
			for _, p := range r.Parts {
				out = append(out, infolists.TimelineItem{Title: p.Title, Body: p.Text, Color: "primary"})
			}
			if r.Next != "" {
				out = append(out, infolists.TimelineItem{Title: "Finish this lesson", Body: r.Next, Color: "success"})
			}
			return out
		})
		return il.Schema(infolists.TextEntry("title").Label("Lesson").Weight("bold"), infolists.TextEntry("about").Label("What you learn"), parts)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*Row, int, error) {
		list, err := s.List(ctx)
		if err != nil {
			return nil, 0, err
		}
		if q := strings.ToLower(strings.TrimSpace(search)); q != "" {
			var found []*Row
			for _, r := range list {
				if strings.Contains(strings.ToLower(r.text()), q) {
					found = append(found, r)
				}
			}
			list = found
		}
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		return list, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := s.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

func (r *Row) text() string {
	var b strings.Builder
	b.WriteString(r.Title + " " + r.About)
	for _, p := range r.Parts {
		b.WriteString(" " + p.Title + " " + p.Text)
	}
	return b.String()
}

// actions finish a lesson. A form belongs to an action, not to a record, so
// every lesson with questions has an action of its own.
func (s *Screens) actions() []*tables.TableAction[*Row] {
	may := func(ctx context.Context, _ *Row) bool { return s.sees(filament.FromContext(ctx)) }
	finish := func(ctx context.Context, r *Row, _ map[string]any) error {
		return s.finish(filament.FromContext(ctx), r.lesson)
	}
	out := []*tables.TableAction[*Row]{
		tables.Action[*Row]("read").Label(readLabel).Icon("heroicon-check-circle").Color("success").
			Visible(func(r *Row) bool { return r.Done == "" && len(r.lesson.Questions) == 0 }).Authorize(may).
			SuccessMessage("Well done! This lesson is finished.").Handle(finish),
	}
	for _, l := range s.cfg.Lessons {
		if len(l.Questions) == 0 {
			continue
		}
		out = append(out, tables.Action[*Row]("answer-"+l.ID).Label(answerLabel).Icon("heroicon-check-circle").Color("success").
			ModalHeading(answerLabel).ModalDescription("Take your time. You can try as often as you like.").
			Visible(func(r *Row) bool { return r.Done == "" && r.ID == l.ID }).Authorize(may).
			SuccessMessage("Well done! This lesson is finished.").
			Form(func(f *forms.Form) *forms.Form {
				var fields []forms.Component
				for _, q := range l.Questions {
					fields = append(fields, forms.Radio("q_"+q.ID).Label(q.Ask).OptionsUsing(func(context.Context) []forms.Option {
						options := make([]forms.Option, len(q.Options))
						for i, o := range q.Options {
							options[i] = forms.Option{Value: strconv.Itoa(i), Label: o}
						}
						return options
					}))
				}
				return f.Schema(fields...)
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				answers := map[string]int{}
				for _, q := range l.Questions {
					if n, err := strconv.Atoi(fmt.Sprint(data["q_"+q.ID])); err == nil {
						answers[q.ID] = n
					}
				}
				if wrong := l.Check(answers); len(wrong) > 0 {
					fields := make(map[string]string, len(wrong))
					for id, msg := range wrong {
						fields["q_"+id] = msg
					}
					return &forms.ValidationError{Errors: fields}
				}
				return finish(ctx, r, nil)
			}))
	}
	return out
}

func (s *Screens) finish(ctx *filament.Context, l training.Lesson) error {
	owner, learner := s.who(ctx)
	if owner == "" {
		return filament.ErrForbidden
	}
	lessons, err := s.lessons(ctx)
	if err != nil {
		return err
	}
	before, err := s.cfg.Training.Progress(ctx.GoContext(), owner, learner)
	if err != nil {
		return err
	}
	p, err := s.cfg.Training.Finish(ctx.GoContext(), owner, learner, l.ID)
	if err != nil || s.cfg.OnFinished == nil {
		return err
	}
	_, was := before.All(lessons)
	if _, all := p.All(lessons); all && !was {
		return s.cfg.OnFinished(ctx, owner, learner)
	}
	return nil
}

// Progress is a dashboard widget with how far the signed-in user is. It is
// hidden from who has nothing left to learn.
func (s *Screens) Progress(heading string) *widgets.ProgressWidget {
	count := func(ctx *filament.Context) (done, of int, next string) {
		list, err := s.List(ctx)
		if err != nil {
			return 0, 0, ""
		}
		for _, r := range list {
			if r.lesson.Optional {
				continue
			}
			of++
			if r.Done != "" {
				done++
			} else if next == "" {
				next = r.Title
			}
		}
		return done, of, next
	}
	w := widgets.NewProgressWidget(heading).Items(func(ctx *filament.Context) []widgets.ProgressItem {
		done, of, next := count(ctx)
		if of == 0 {
			return nil
		}
		it := widgets.ProgressItem{Label: "Lessons", Current: float64(done), Max: float64(of), Color: "emerald", Subtitle: "All finished"}
		if next != "" {
			it.Subtitle = "Next: " + next
		}
		return []widgets.ProgressItem{it}
	})
	w.Key(s.cfg.Slug + "-progress").VisibleWhen(func(ctx *filament.Context) bool {
		done, of, _ := count(ctx)
		return done < of
	})
	return w
}
