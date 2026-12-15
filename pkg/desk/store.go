package desk

import (
	"context"
	"errors"
)

var (
	// ErrNotFound is returned for an unknown agent or assignment.
	ErrNotFound = errors.New("desk: not found")
	// ErrConflict is returned when an assignment changed since it was read.
	ErrConflict = errors.New("desk: changed by someone else")
	// ErrNotMember is returned when a user is not in the assignment's pool.
	ErrNotMember = errors.New("desk: not a member of the pool")
	// ErrNotAssignee is returned when a user hands over work they do not hold.
	ErrNotAssignee = errors.New("desk: not assigned to this user")
)

// AssignmentFilter narrows Store.Assignments. Zero fields match everything.
type AssignmentFilter struct {
	Pools      []Pool // any of these pools; empty = every pool
	AgentID    string // assigned to this agent; "" = anyone
	Waiting    bool   // only open work with AgentID == ""; implies open
	OpenOnly   bool
	RefID      string // only this ticket or item ID; "" = any
	ClosedOnly bool   // only closed work
}

// Store keeps the desk's agents, assignments, log and walk links.
//
// Records go in and come out as copies. CreateAssignment and AddLog fill an
// empty ID ("asg-…", "log-…"). CreateAssignment starts Rev at 1;
// UpdateAssignment saves only when the stored Rev equals rev, and then sets
// both the stored and the passed a.Rev to rev+1. Work has at most one open
// assignment: a create or an update that would open a second one for the
// same (Kind, RefID) is refused with ErrConflict.
type Store interface {
	Agent(ctx context.Context, userID string) (*Agent, error) // ErrNotFound
	SaveAgent(ctx context.Context, a *Agent) error
	Agents(ctx context.Context, userIDs []string) ([]*Agent, error)                // known ones, in the order asked
	OpenFor(ctx context.Context, kind WorkKind, refID string) (*Assignment, error) // ErrNotFound
	Assignment(ctx context.Context, id string) (*Assignment, error)                // ErrNotFound
	CreateAssignment(ctx context.Context, a *Assignment) error                     // ErrConflict when a.Open and (Kind, RefID) already has an open assignment
	UpdateAssignment(ctx context.Context, a *Assignment, rev int) error            // ErrConflict when Rev moved or it would reopen work open elsewhere; bumps Rev
	Assignments(ctx context.Context, f AssignmentFilter) ([]*Assignment, error)    // WaitingSince oldest first
	OpenCounts(ctx context.Context, userIDs []string) (map[string]int, error)      // open, assigned work per user
	AddLog(ctx context.Context, e *LogEntry) error
	Logs(ctx context.Context, assignmentID string) ([]*LogEntry, error) // At oldest first
	AddWalk(ctx context.Context, ticketID, walkID string) error         // a repeat is ignored
	Walks(ctx context.Context, ticketID string) ([]string, error)       // oldest first
}
