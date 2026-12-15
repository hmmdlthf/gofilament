// Package desk is GoFilament's agent desk: it assigns support conversations
// handed off to staff, and request-queue work waiting at a stage, to the
// agents of a pool, balances their load and keeps a log of every move.
//
// A pool is either the panel a conversation was handed to (plus its tenant)
// or a request-queue stage (plus its tenant). An assignment ties one piece
// of work, a ticket or a queue item at one step, to a pool and, once taken,
// to an agent. Assignment never grants rights: the agent still needs the
// support routes' or the queue's own permission to read or act.
//
// Everything is kept behind a Store; NewMemoryStore is the in-memory one.
package desk

import "time"

// PoolKind says what a pool is made of.
type PoolKind string

const (
	// PoolConversation is the pool of a panel conversations are handed to.
	PoolConversation PoolKind = "conversation"
	// PoolStage is the pool of a request-queue stage.
	PoolStage PoolKind = "stage"
)

// Pool is a group of agents who share work. A conversation pool sets Panel,
// a stage pool sets Stage; TenantID "" means all tenants: a user whose
// pool (from Hook.Me or their Approver) or led pool has no tenant sees,
// takes and reassigns the panel's or stage's work of every tenant. Work
// itself always carries its ticket's or stage's tenant.
type Pool struct {
	Kind     PoolKind
	Panel    string
	Stage    string
	TenantID string
}

// Key is the pool's identity as text: "conversation:<panel>:<tenant>" or
// "stage:<stage>:<tenant>".
func (p Pool) Key() string {
	name := p.Panel
	if p.Kind == PoolStage {
		name = p.Stage
	}
	return string(p.Kind) + ":" + name + ":" + p.TenantID
}

// covers reports whether the users of pool p work pool w: the same kind
// and panel or stage, and p's tenant is w's or "" (all tenants).
func (p Pool) covers(w Pool) bool {
	return p.Kind == w.Kind && p.Panel == w.Panel && p.Stage == w.Stage &&
		(p.TenantID == "" || p.TenantID == w.TenantID)
}

// coversAny reports whether any of pools covers w.
func coversAny(pools []Pool, w Pool) bool {
	for _, p := range pools {
		if p.covers(w) {
			return true
		}
	}
	return false
}

// Agent is a user's desk record.
type Agent struct {
	UserID, Name   string
	Available      bool
	Languages      []string // support language codes the agent speaks
	Cap            int      // most open assignments at once; 0 = no cap
	LastAssignedAt time.Time
}

// WorkKind says what an assignment's RefID points at.
type WorkKind string

const (
	// WorkTicket is a support conversation; RefID is the ticket ID.
	WorkTicket WorkKind = "ticket"
	// WorkItem is a request-queue item; RefID is the item ID.
	WorkItem WorkKind = "item"
)

// Step is what the assigned agent is asked to do.
type Step string

const (
	StepChat      Step = "chat"      // answer a conversation
	StepApprove   Step = "approve"   // decide an item at its stage
	StepPrice     Step = "price"     // decide a price waiting at a stage
	StepDeveloper Step = "developer" // work an item at the developer stage
)

// Assignment is one piece of work in a pool. AgentID "" means it is
// waiting for someone to take it. Rev counts saved changes and guards
// against two people changing it at once (see Store.UpdateAssignment).
type Assignment struct {
	ID           string
	Kind         WorkKind
	RefID        string // ticket ID or item ID
	Step         Step
	Pool         Pool
	Language     string // conversations only
	AgentID      string // "" = waiting
	Open         bool
	WaitingSince time.Time
	AssignedAt   time.Time
	ClosedAt     time.Time
	Rev          int
}

// Log actions.
const (
	ActionAssigned   = "assigned"
	ActionTaken      = "taken"
	ActionHandedOver = "handed_over"
	ActionReassigned = "reassigned"
	ActionClosed     = "closed"
	ActionReopened   = "reopened"
)

// LogEntry records one move of an assignment: who moved it (By), from whom,
// to whom, when, and the note given.
type LogEntry struct {
	ID, AssignmentID   string
	Action             string // "assigned" "taken" "handed_over" "reassigned" "closed" "reopened"
	From, To, By, Note string
	At                 time.Time
}
