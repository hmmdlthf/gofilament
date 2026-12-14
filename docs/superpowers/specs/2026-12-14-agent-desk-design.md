# Agent desk for GoFilament (slice 5)

Date: 2026-12-14
Status: approved 2026-12-14
Builds on: GoLaravel v1.43.0 (`pkg/support`, `pkg/requests`, `pkg/guide`).
Background specs in GoLaravel: `2026-12-13-ai-support-chatbot-design.md`,
`2026-12-13-request-queue-design.md`, `2026-12-13-guide-and-do-it-design.md`.

## Why

Slices 1 to 4 gave GoLaravel an AI support chat that hands conversations to
people, a request queue that sends feature requests up a ladder of approvers,
and walks where the AI guides a user through a screen or does it for them.
Nobody decides *which* person picks up a handed-off conversation or a queue
item, and GoFilament panels have no screens for approving or quoting queue
items. The agent desk fills that gap for GoFilament apps: work reaches a
person automatically and fairly, people can move it, and the approval and
quote steps get proper panel screens.

## Scope

In slice 5:

- Assigning handed-off support conversations and request-queue items to
  agents, automatically, with override.
- Load balancing across the agents of a pool, with language matching for
  conversations.
- Approval and quote screens for the request queue, plus the developer's
  screen when there is no GitHub tracker.
- A read-only staff view of the walks the AI ran in a conversation.
- Four general GoFilament features the desk needs (see "New GoFilament
  features").
- Groundwork: bring this branch onto current `main`, move to golaravel
  v1.43.0, and make GoFilament's SQL ticket store keep intake records.

Not in slice 5:

- **5b:** GoFilament's Flutter admin reusing GoLaravel's Flutter chat screen
  and walkthrough overlay, the desk screens for Flutter panels, and the
  Flutter versions of the four new GoFilament features (see "Handed to 5b").
- **5c:** the guide catalogue generated from GoFilament resources and forms
  (screens and markers).
- The requester's accept/decline of a price. It stays on the user's side and
  is not a desk screen.
- Email or push notifications for assignments.

Anti-goals: assignment must never grant rights (the support routes and the
queue keep deciding who may read and act); slice 5 must not change GoLaravel
or `support.Store`.

## Approaches considered

- **A. A desk package with custom panel pages.** All screens hand-written as
  `filament.Page`s. One style of screen, but nothing reusable comes out of it.
- **B. Assignment inside GoLaravel.** Any GoLaravel app would get it, but it
  changes the stores slices 1 to 4 just shipped, needs a GoLaravel release
  first, and means working next to someone else's branch in GoLaravel.
- **C. The desk as GoFilament resources (chosen).** Every screen is a
  GoFilament resource, using records from any source (`OnList`/`OnFind`), tabs,
  actions with forms, infolists and navigation badges. Where GoFilament lacks
  a piece, that piece is added to GoFilament as a general feature others can
  reuse. Chosen by the user because it builds on GoFilament's existing
  components and grows them. Resources also already serve the Flutter
  client's API, which 5b builds on.

## Pools, agents and leads

- **Conversation pool:** the panel a conversation was handed to
  (`Ticket.TargetPanel`) plus its tenant. This is the rule GoLaravel's staff
  routes already use; tenant "" means all tenants.
- **Queue pool:** a ladder stage (`requests.Stage{Name, TenantID}`),
  including the developer stage. Membership comes from the queue's own
  rights, not from the desk: the app gives the desk the same
  `Approver(ctx) *requests.Approver` function GoLaravel's `requests.Mount`
  takes, and a user is in the pool of the stage their `Approver` names. An
  `Approver` has one stage, so a user sits in at most one queue pool, as in
  the queue itself. This keeps "assignment never grants rights": only people
  the queue already lets act can be assigned. (My call.)
- **The app's hook** (my call on its shape) answers two questions, because
  assignment runs from events when nobody is signed in:
  - *who is this signed-in user:* their conversation pools and the pools
    they lead;
  - *who is in this pool:* the users of a pool, asked at assignment time.
  The desk only assigns to users the hook lists right then, so someone
  removed from a pool stops getting work at once; what they already hold
  stays until a lead moves it.
- An agent record stores: user ID, availability (available/away), the
  languages they speak (from the six support languages), and an optional cap
  on open assignments. It is created the first time a pool member opens the
  desk, or with defaults (available, no languages, no cap) the first time
  the hook lists them for work. Agents set their own; leads can change them.
  Someone with no languages set counts only in the fallback after the wait.

## Assignment rules

1. **On arrival** (`support.TicketEscalatedEvent` for a conversation,
   `requests.ItemArrivedEvent` for a queue item) the desk picks among agents
   in the pool who are available and under their cap.
2. **Language (conversations only):** only agents who speak the
   conversation's language are considered first. If none is free, the
   conversation waits; after a short wait (default 2 minutes, configurable)
   it is open to anyone in the pool. Queue items ignore language, since
   approvers read the AI's summary.
3. **Least loaded wins:** the agent with the fewest open assignments.
   Conversations and items count the same. Ties go to whoever has waited
   longest since their last assignment.
4. **An assignment is open** until the conversation is resolved or closed,
   or the item leaves that stage (approved, rejected, merged, moved on). A
   reopened conversation goes through assignment again, preferring its last
   agent if they are available. A conversation moved up to the super admin
   panel fires another escalation: the tenant agent's assignment closes and
   it is assigned in the new pool. (My call.)
   - *How the desk sees a conversation end* (my call): GoLaravel's resolved
     and reopened events are unexported and there is no "closed" event, and
     slice 5 doesn't change GoLaravel. So the desk reconciles: before it
     counts anyone's load, and when a desk screen loads, it reads the status
     of the open conversations involved and closes or reopens assignments to
     match; a sweep does the same on start and every few minutes. Queue
     items need none of this, since `ItemChangedEvent` is exported.
   - *Queue work beyond approval* (my call): an item waiting at the
     developer stage is work for the developer pool. With pricing on, a
     price waiting for a stage's decision (pass on, pay, decline) is new
     work at that stage. It goes to whoever approved the item there if they
     are available, otherwise through the normal rules. It ends when that
     stage decides.
5. **Nobody available:** the work waits unassigned, visible to the whole
   pool, and anyone in the pool can Take it. When an agent becomes available
   or drops below their cap, they get the oldest waiting work they qualify
   for.
6. **Away:** an agent who goes away keeps what they hold; a lead can move it.
7. **Override:** a lead can reassign anything in their pools; an agent can
   hand their own work to a colleague in the same pool, with a note. A
   hand-over ignores availability and cap, but the screen shows both.
8. **Log:** every assignment, take, hand-over and reassignment is recorded
   (who, to whom, when, why/note).
9. **No rights:** the assignee still needs the support routes' or queue's
   own permission to read or act. Approve and the other queue actions run as
   the signed-in agent through `requests.Queue`, so the queue's checks and its
   `ErrConflict` (someone decided first) still apply.

Assignment data lives in GoFilament tables keyed by ticket ID or item ID,
because GoLaravel's `Ticket` has no assignee and `support.Store` must not
change.

## Screens

All are GoFilament resources on web panels, shown to the users the pool hook
names. Every screen's records are scoped to the signed-in user's pools.

| Screen | Built as |
|---|---|
| **My work** | Resource over assignments. Tabs: Mine, Waiting in my pools. Take action on waiting rows. Header action "My status" with a form for availability, languages and cap. Table polls so the lists stay current. Navigation badge: my open count. |
| **Conversation** | The existing support ticket resource, extended: an "Assigned to" entry, Hand over and Reassign actions, and a Walks section (timeline of each walk: mode, steps, what was done, how it ended). |
| **Approvals** | Resource over `requests.Queue` for the user's stage. Tabs: Waiting, Decided. View page: AI summary, count of askers, history (timeline), and each source's original words with its recording (audio entry). Actions: Approve, Reject (reason), Merge into another item. |
| **Quotes** (pricing on) | Actions on the approval view. Developer: Quote (amount, or free). Each stage: Pass on at a price not below the price from above, Pay, Decline. Shows the price from above. |
| **Developer** (no tracker) | Resource over the developer's items: Accept, Done, Reject, Reopen. A Failed sends tab with Retry. |
| **Team** (leads) | Resource over agents in the lead's pools: status, open count, languages, cap. Reassign action. |
| **Boundaries** and **Refusals** | One resource each, for whoever the queue allows. |

A losing race (`requests.ErrConflict`, or a ticket another agent already
took) shows a plain notice, not an error page. Unknown and refused records
look the same (not found), as in the queue's own routes.

## Walks view

`pkg/guide`'s store can return a ticket's active or latest walk, not all of
them. The desk listens to `guide.WalkStartedEvent` and records walk IDs per
ticket, then reads each walk and its actions from the guide store. Walks run
before the desk was attached show only the latest one. (Builder's call,
marked as such.)

## New GoFilament features

Each is general, documented and tested on its own, with no desk-specific
code:

1. **Audio entry and audio column** (`infolists`, `tables`): play a recording
   from a URL or data. The support resource's hand-written audio player moves
   to it.
2. **Timeline entry** (`infolists`): a list of dated events on a record view.
3. **Table polling** (`tables`): refresh a resource's table on an interval,
   like widgets' `PollingInterval`.
4. **"Someone else already did this" on actions:** an action can return a
   conflict that shows as a notice and refreshes the record, building on the
   existing edit-conflict handling.

## Handed to 5b (record in the plan)

The user asked that this be carried forward: Flutter panels must get the
same desk screens **and** the Flutter versions of all four new GoFilament
features (audio entry/column, timeline entry, table polling, conflict
notice on actions). Slice 5 serves the desk through resources' existing API
so 5b can build on it; the plan for slice 5 ends with a note listing these
for 5b.

## Groundwork

- This branch starts from `chore/golaravel-v1.39.0`, which has diverged from
  `main` (v1.87.0, golaravel v1.38.0). Bring it onto current `main` first.
- Move the `replace` in `go.mod` to `github.com/hmmdlthf/golaravel v1.43.0`
  and fix what breaks.
- GoFilament's SQL ticket store (`pkg/sqlstore/tickets.go`) does not
  implement `support.IntakeStore`, which the request queue needs. Add it.

## Left to the builder

- Table and column names, migrations, and the exact hook signature.
- The desk's package layout (likely `pkg/desk`) and how an app attaches it
  to a panel.
- How assignment survives a restart (catch-up of unassigned work on start).
- Concurrency: two agents taking the same work at once must end with one
  owner.
- Tests use GoLaravel's fakes and in-memory stores; no outside services.
