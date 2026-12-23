package desk

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/guide"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

// Member is one user of a pool, as the app's Hook lists them.
type Member struct{ UserID, Name string }

// Membership is what the signed-in user works and leads.
type Membership struct{ Pools, Leads []Pool } // conversation pools the user works and pools they lead

// Hook is the app's answer to who is who. The desk asks Members at the
// moment it assigns, so someone removed from a pool stops getting work at
// once; what they already hold stays theirs.
type Hook interface {
	Me(ctx *filament.Context) Membership
	Members(ctx context.Context, p Pool) ([]Member, error) // stage pools must list exactly the users whose Approver names that stage
}

// Config sets up a Desk. Store, Hook and Support are required.
type Config struct {
	Store        Store
	Hook         Hook
	Support      *support.Service
	Queue        *requests.Queue // nil = no queue screens
	QueueStore   requests.Store  // Queue's store, read only to find a source's recording; nil = no recordings on the approval view
	Guide        guide.Store     // nil = no walks view
	Approver     func(ctx *filament.Context) *requests.Approver
	LanguageWait time.Duration // default 2m
	SweepEvery   time.Duration // default 3m
	Now          func() time.Time

	// UserID names the signed-in user in the desk's records: whose work,
	// status and moves they are. Nil uses the user's auth identifier. Set
	// it when the desk is on several panels (see Screens) whose users come
	// from different tables, or whose IDs repeat between tenants, so two
	// people are never taken for one ("platform:7", "app:7"). Hook.Members
	// and the Approver must name users by the same IDs.
	UserID func(ctx *filament.Context) string
	// NavigationGroup is the desk screens' navigation group (default
	// "Desk").
	NavigationGroup string
}

// Desk is the assignment engine: it assigns arriving work to the least
// loaded qualifying agent of the pool, lets agents take, hand over and
// leads reassign work, and logs every move.
//
// Every change to one piece of work, a (kind, refID), runs one at a time
// in this process; across processes the Store's revision check
// (ErrConflict) decides.
type Desk struct {
	cfg   Config
	locks keyedMutex
}

// byDesk is the LogEntry.By of moves the desk makes itself.
const byDesk = "desk"

// New returns a Desk. It errors when Store, Hook or Support is nil, and
// fills LanguageWait (2 minutes), SweepEvery (3 minutes) and Now (time.Now)
// when they are zero.
func New(cfg Config) (*Desk, error) {
	switch {
	case cfg.Store == nil:
		return nil, errors.New("desk: Config.Store is required")
	case cfg.Hook == nil:
		return nil, errors.New("desk: Config.Hook is required")
	case cfg.Support == nil:
		return nil, errors.New("desk: Config.Support is required")
	}
	if cfg.LanguageWait <= 0 {
		cfg.LanguageWait = 2 * time.Minute
	}
	if cfg.SweepEvery <= 0 {
		cfg.SweepEvery = 3 * time.Minute
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.NavigationGroup == "" {
		cfg.NavigationGroup = defaultNavGroup
	}
	return &Desk{cfg: cfg}, nil
}

// Arrive puts new work into a pool. Work already open in the same pool at
// the same step is returned unchanged, so a replayed or repeated event
// changes nothing. Any other open assignment for the same (kind, refID) is
// closed first, so work that moves (a conversation handed up to the super
// admin panel, an item approved on to the next stage) is assigned in its
// new pool.
//
// Before it counts load, Arrive brings the pool members' own assignments in
// step with their work (see Reconcile); an error there is logged, not
// returned.
//
// Conversations pick with the ticket's language and keep it on the
// assignment; queue work ignores language. When nobody qualifies the
// assignment waits, unassigned. A price step prefers the agent who approved
// the item at that stage, and a reopened conversation its last agent, when
// Pick would accept them.
func (d *Desk) Arrive(ctx context.Context, kind WorkKind, refID string, step Step, pool Pool, language string) (*Assignment, error) {
	if err := d.reconcilePool(ctx, pool); err != nil {
		log.Printf("desk: reconcile before assigning %s %s: %v", kind, refID, err)
	}
	return d.arriveNow(ctx, kind, refID, step, pool, language, false)
}

// arriveNow is Arrive without the reconcile first. reopen logs the new
// assignment as reopened.
func (d *Desk) arriveNow(ctx context.Context, kind WorkKind, refID string, step Step, pool Pool, language string, reopen bool) (*Assignment, error) {
	language = support.NormalizeLanguage(language)
	if kind != WorkTicket {
		language = ""
	}
	unlock := d.locks.lock(workKey(kind, refID))
	a, freed, err := d.arrive(ctx, kind, refID, step, pool, language, reopen)
	unlock()
	if err != nil {
		return nil, err
	}
	if freed != "" {
		if err := d.Fill(ctx, freed); err != nil {
			return a, err
		}
	}
	return a, nil
}

// arrive runs under the work's lock. It returns the new assignment and the
// agent freed by closing the previous one, if any.
func (d *Desk) arrive(ctx context.Context, kind WorkKind, refID string, step Step, pool Pool, language string, reopen bool) (*Assignment, string, error) {
	st := d.cfg.Store
	hadOpen, freed := false, ""
	prev, err := st.OpenFor(ctx, kind, refID)
	switch {
	case err == nil && prev.Pool == pool && prev.Step == step:
		return prev, "", nil
	case err == nil:
		hadOpen, freed = true, prev.AgentID
		if err := d.closeLocked(ctx, prev, "moved to "+pool.Key()); err != nil {
			return nil, "", err
		}
	case !errors.Is(err, ErrNotFound):
		return nil, "", err
	}

	cands, err := d.candidates(ctx, pool)
	if err != nil {
		return nil, freed, err
	}
	now := d.cfg.Now()
	a := &Assignment{Kind: kind, RefID: refID, Step: step, Pool: pool, Language: language, Open: true, WaitingSince: now}
	pick, err := d.preferred(ctx, a, cands, hadOpen)
	if err != nil {
		return nil, freed, err
	}
	if pick == "" {
		pick = Pick(cands, language)
	}
	if pick != "" {
		a.AgentID, a.AssignedAt = pick, now
	}
	if err := st.CreateAssignment(ctx, a); err != nil {
		return nil, freed, err
	}
	if reopen {
		if err := st.AddLog(ctx, &LogEntry{AssignmentID: a.ID, Action: ActionReopened, By: byDesk, Note: "open again", At: now}); err != nil {
			return a, freed, err
		}
	}
	if pick != "" {
		if err := d.logAndTouch(ctx, a, ActionAssigned, "", byDesk, "", memberOf(cands, pick)); err != nil {
			return a, freed, err
		}
	}
	return a, freed, nil
}

// preferred returns the agent the work should go back to, or "": for a
// price step the agent of the latest closed approve step for the item in
// this pool; for a reopened conversation (nothing was open when it arrived)
// the agent of its latest closed chat step. Either only when Pick would
// accept them among cands.
func (d *Desk) preferred(ctx context.Context, a *Assignment, cands []Candidate, hadOpen bool) (string, error) {
	f := AssignmentFilter{RefID: a.RefID, ClosedOnly: true}
	var step Step
	switch {
	case a.Step == StepPrice:
		step, f.Pools = StepApprove, []Pool{a.Pool}
	case a.Kind == WorkTicket && !hadOpen:
		step = StepChat
	default:
		return "", nil
	}
	past, err := d.cfg.Store.Assignments(ctx, f)
	if err != nil {
		return "", err
	}
	var last *Assignment
	for _, p := range past {
		if p.Kind == a.Kind && p.Step == step && p.AgentID != "" && (last == nil || !p.ClosedAt.Before(last.ClosedAt)) {
			last = p
		}
	}
	if last == nil {
		return "", nil
	}
	for _, c := range cands {
		if c.Agent.UserID == last.AgentID {
			return Pick([]Candidate{c}, a.Language), nil
		}
	}
	return "", nil
}

// Close ends the open assignment for the work, logging reason as the note,
// and gives the freed agent their next work (Fill). Work with nothing open
// is left alone.
func (d *Desk) Close(ctx context.Context, kind WorkKind, refID, reason string) error {
	return d.closeIf(ctx, kind, refID, reason, func(*Assignment) bool { return true })
}

// closeIf is Close for an open assignment that match accepts, checked under
// the work's lock.
func (d *Desk) closeIf(ctx context.Context, kind WorkKind, refID, reason string, match func(*Assignment) bool) error {
	unlock := d.locks.lock(workKey(kind, refID))
	a, err := d.cfg.Store.OpenFor(ctx, kind, refID)
	if err == nil {
		if !match(a) {
			unlock()
			return nil
		}
		err = d.closeLocked(ctx, a, reason)
	}
	unlock()
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case a.AgentID != "":
		return d.Fill(ctx, a.AgentID)
	}
	return nil
}

func (d *Desk) closeLocked(ctx context.Context, a *Assignment, reason string) error {
	now := d.cfg.Now()
	c := *a
	c.Open, c.ClosedAt = false, now
	if err := d.cfg.Store.UpdateAssignment(ctx, &c, a.Rev); err != nil {
		return err
	}
	*a = c
	return d.cfg.Store.AddLog(ctx, &LogEntry{AssignmentID: a.ID, Action: ActionClosed, From: a.AgentID, By: byDesk, Note: reason, At: now})
}

// Take gives waiting work to a member of its pool who asks for it.
// ErrNotMember when the user is not in the pool now; ErrConflict when the
// work is no longer waiting (someone else took it, or it closed).
func (d *Desk) Take(ctx context.Context, userID, assignmentID string) error {
	a, unlock, err := d.lockAssignment(ctx, assignmentID)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := d.member(ctx, a.Pool, userID)
	if err != nil {
		return err
	}
	if !a.Open || a.AgentID != "" {
		return ErrConflict
	}
	return d.assignLocked(ctx, a, m, ActionTaken, userID, "")
}

// HandOver passes open work from its current assignee to another member of
// the pool, whatever their availability and cap. ErrNotAssignee when
// fromUserID does not hold it, ErrNotMember when toUserID is not in the
// pool, ErrConflict when it is closed.
func (d *Desk) HandOver(ctx context.Context, fromUserID, assignmentID, toUserID, note string) error {
	a, unlock, err := d.lockAssignment(ctx, assignmentID)
	if err != nil {
		return err
	}
	defer unlock()
	if !a.Open {
		return ErrConflict
	}
	if a.AgentID != fromUserID {
		return ErrNotAssignee
	}
	m, err := d.member(ctx, a.Pool, toUserID)
	if err != nil {
		return err
	}
	if toUserID == fromUserID {
		return nil
	}
	return d.assignLocked(ctx, a, m, ActionHandedOver, fromUserID, note)
}

// Reassign moves open work, held or waiting, to a member of its pool on a
// lead's say. The caller checks the lead's rights (Hook.Me(ctx).Leads); the
// desk checks only that toUserID is in the pool (ErrNotMember) and logs
// leadUserID as By. ErrConflict when the work is closed.
func (d *Desk) Reassign(ctx context.Context, leadUserID, assignmentID, toUserID, note string) error {
	return d.reassign(ctx, leadUserID, assignmentID, toUserID, note, nil)
}

// reassignFrom is Reassign of work fromUserID holds: ErrConflict when it
// is no longer theirs (it moved on since the caller read it).
func (d *Desk) reassignFrom(ctx context.Context, leadUserID, assignmentID, fromUserID, toUserID, note string) error {
	return d.reassign(ctx, leadUserID, assignmentID, toUserID, note, func(a *Assignment) bool { return a.AgentID == fromUserID })
}

// reassign runs Reassign; held, when set, must accept the work as it is
// under the lock (ErrConflict otherwise).
func (d *Desk) reassign(ctx context.Context, leadUserID, assignmentID, toUserID, note string, held func(*Assignment) bool) error {
	a, unlock, err := d.lockAssignment(ctx, assignmentID)
	if err != nil {
		return err
	}
	defer unlock()
	if !a.Open || (held != nil && !held(a)) {
		return ErrConflict
	}
	m, err := d.member(ctx, a.Pool, toUserID)
	if err != nil {
		return err
	}
	if toUserID == a.AgentID {
		return nil
	}
	return d.assignLocked(ctx, a, m, ActionReassigned, leadUserID, note)
}

// SetStatus saves an agent's availability, languages and cap, creating
// their record if needed. Languages must be support languages
// (support.SupportedLanguages); cap 0 means no cap. Going available gives
// them waiting work (Fill).
func (d *Desk) SetStatus(ctx context.Context, userID string, available bool, languages []string, cap int) error {
	if cap < 0 {
		return fmt.Errorf("desk: cap %d is negative", cap)
	}
	var langs []string
	for _, l := range languages {
		l = support.NormalizeLanguage(l)
		if _, ok := support.SupportedLanguages[l]; !ok {
			return fmt.Errorf("desk: %q is not a support language", l)
		}
		if !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	err := d.withAgent(ctx, Member{UserID: userID}, func(a *Agent) {
		a.Available, a.Languages, a.Cap = available, langs, cap
	})
	if err != nil || !available {
		return err
	}
	return d.Fill(ctx, userID)
}

// Fill gives a newly free agent the oldest waiting work they qualify for,
// in the pools they are a member of now, and keeps going, oldest first,
// until they reach their cap or nothing more qualifies.
func (d *Desk) Fill(ctx context.Context, userID string) error {
	waiting, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{Waiting: true})
	if err != nil {
		return err
	}
	inPool := map[string]*Member{}
	for _, w := range waiting {
		key := w.Pool.Key()
		m, seen := inPool[key]
		if !seen {
			got, err := d.member(ctx, w.Pool, userID)
			switch {
			case err == nil:
				m = &got
			case !errors.Is(err, ErrNotMember):
				return err
			}
			inPool[key] = m
		}
		if m == nil {
			continue
		}
		if err := d.offer(ctx, w.ID, *m); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return nil
}

// offer assigns waiting work to m if it is still waiting and Pick accepts
// them for it.
func (d *Desk) offer(ctx context.Context, assignmentID string, m Member) error {
	a, unlock, err := d.lockAssignment(ctx, assignmentID)
	if err != nil {
		return err
	}
	defer unlock()
	if !a.Open || a.AgentID != "" {
		return nil
	}
	cands, err := d.candidatesOf(ctx, []Member{m})
	if err != nil {
		return err
	}
	if Pick(cands, d.language(a)) == "" {
		return nil
	}
	return d.assignLocked(ctx, a, m, ActionAssigned, byDesk, "")
}

// retryWaiting tries every waiting assignment again, oldest first, among
// its pool's members now. Speakers of a conversation's language always come
// first; once it has waited LanguageWait and no speaker qualifies, it is
// open to members who do not speak it. The sweep calls it.
func (d *Desk) retryWaiting(ctx context.Context) error {
	waiting, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{Waiting: true})
	if err != nil {
		return err
	}
	var errs []error
	for _, w := range waiting {
		if err := d.retry(ctx, w.ID); err != nil && !errors.Is(err, ErrConflict) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d *Desk) retry(ctx context.Context, assignmentID string) error {
	a, unlock, err := d.lockAssignment(ctx, assignmentID)
	if err != nil {
		return err
	}
	defer unlock()
	if !a.Open || a.AgentID != "" {
		return nil
	}
	cands, err := d.candidates(ctx, a.Pool)
	if err != nil {
		return err
	}
	pick := Pick(cands, a.Language)
	if pick == "" && a.Language != "" && d.language(a) == "" {
		pick = Pick(cands, "")
	}
	if pick == "" {
		return nil
	}
	return d.assignLocked(ctx, a, memberOf(cands, pick), ActionAssigned, byDesk, "")
}

// memberOf is the candidate userID as a Member, named as the pool names
// them.
func memberOf(cands []Candidate, userID string) Member {
	for _, c := range cands {
		if c.Agent.UserID == userID {
			return Member{UserID: userID, Name: c.Agent.Name}
		}
	}
	return Member{UserID: userID}
}

// language is the language rule for waiting work now: the conversation's
// language until it has waited LanguageWait, then none.
func (d *Desk) language(a *Assignment) string {
	if a.Language != "" && d.cfg.Now().Sub(a.WaitingSince) < d.cfg.LanguageWait {
		return a.Language
	}
	return ""
}

// assignLocked gives the work (read under its lock) to m, logs the move as
// action by by, and sets m's LastAssignedAt.
func (d *Desk) assignLocked(ctx context.Context, a *Assignment, m Member, action, by, note string) error {
	from := a.AgentID
	c := *a
	c.AgentID, c.AssignedAt = m.UserID, d.cfg.Now()
	if err := d.cfg.Store.UpdateAssignment(ctx, &c, a.Rev); err != nil {
		return err
	}
	*a = c
	return d.logAndTouch(ctx, a, action, from, by, note, m)
}

func (d *Desk) logAndTouch(ctx context.Context, a *Assignment, action, from, by, note string, to Member) error {
	err := d.cfg.Store.AddLog(ctx, &LogEntry{AssignmentID: a.ID, Action: action, From: from, To: to.UserID, By: by, Note: note, At: a.AssignedAt})
	if err != nil {
		return err
	}
	return d.withAgent(ctx, to, func(ag *Agent) { ag.LastAssignedAt = a.AssignedAt })
}

// lockAssignment locks the work of an assignment and returns it read under
// that lock. The caller must call unlock.
func (d *Desk) lockAssignment(ctx context.Context, id string) (*Assignment, func(), error) {
	a, err := d.cfg.Store.Assignment(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	unlock := d.locks.lock(workKey(a.Kind, a.RefID))
	if a, err = d.cfg.Store.Assignment(ctx, id); err != nil {
		unlock()
		return nil, nil, err
	}
	return a, unlock, nil
}

// member returns the pool member with userID, or ErrNotMember.
func (d *Desk) member(ctx context.Context, p Pool, userID string) (Member, error) {
	members, err := d.cfg.Hook.Members(ctx, p)
	if err != nil {
		return Member{}, err
	}
	for _, m := range members {
		if m.UserID == userID && userID != "" {
			return m, nil
		}
	}
	return Member{}, ErrNotMember
}

// candidates are the pool's members now, with their desk records (default
// ones made for members who have none) and open counts.
func (d *Desk) candidates(ctx context.Context, p Pool) ([]Candidate, error) {
	members, err := d.cfg.Hook.Members(ctx, p)
	if err != nil {
		return nil, err
	}
	return d.candidatesOf(ctx, members)
}

func (d *Desk) candidatesOf(ctx context.Context, members []Member) ([]Candidate, error) {
	var ids []string
	byID := map[string]Member{}
	for _, m := range members {
		if _, dup := byID[m.UserID]; dup || m.UserID == "" {
			continue
		}
		byID[m.UserID] = m
		ids = append(ids, m.UserID)
	}
	known, err := d.cfg.Store.Agents(ctx, ids)
	if err != nil {
		return nil, err
	}
	agents := make(map[string]*Agent, len(known))
	for _, a := range known {
		agents[a.UserID] = a
	}
	counts, err := d.cfg.Store.OpenCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		a := agents[id]
		if a == nil {
			if a, err = d.ensureAgent(ctx, byID[id]); err != nil {
				return nil, err
			}
		} else if name := byID[id].Name; name != "" && name != a.Name {
			a = copyAgent(a)
			a.Name = name // the pool's name for them; saved once they are assigned
		}
		out = append(out, Candidate{Agent: a, Open: counts[id]})
	}
	return out, nil
}

// ensureAgent returns m's desk record, saving a default one (available, no
// languages, no cap) when they have none.
func (d *Desk) ensureAgent(ctx context.Context, m Member) (*Agent, error) {
	var out *Agent
	err := d.withAgent(ctx, m, func(a *Agent) { out = copyAgent(a) })
	return out, err
}

// withAgent reads m's desk record (or a default one) under the agent's
// lock, lets change edit it, and saves it. A non-empty m.Name replaces the
// record's name, so a record first made without one (SetStatus) gets the
// name the pool gives.
func (d *Desk) withAgent(ctx context.Context, m Member, change func(*Agent)) error {
	unlock := d.locks.lock("agent:" + m.UserID)
	defer unlock()
	a, err := d.cfg.Store.Agent(ctx, m.UserID)
	switch {
	case errors.Is(err, ErrNotFound):
		a = &Agent{UserID: m.UserID, Name: m.Name, Available: true}
	case err != nil:
		return err
	}
	if m.Name != "" {
		a.Name = m.Name
	}
	change(a)
	return d.cfg.Store.SaveAgent(ctx, a)
}

func workKey(kind WorkKind, refID string) string { return "work:" + string(kind) + ":" + refID }

// keyedMutex is a set of mutexes by key, made on first use and dropped
// when nobody holds or waits for them.
type keyedMutex struct {
	mu sync.Mutex
	m  map[string]*keyedLock
}

type keyedLock struct {
	mu   sync.Mutex
	refs int
}

func (k *keyedMutex) lock(key string) (unlock func()) {
	k.mu.Lock()
	if k.m == nil {
		k.m = map[string]*keyedLock{}
	}
	l := k.m[key]
	if l == nil {
		l = &keyedLock{}
		k.m[key] = l
	}
	l.refs++
	k.mu.Unlock()

	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		k.mu.Lock()
		if l.refs--; l.refs == 0 {
			delete(k.m, key)
		}
		k.mu.Unlock()
	}
}
