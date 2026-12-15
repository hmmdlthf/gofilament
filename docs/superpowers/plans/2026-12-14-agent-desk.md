# Agent Desk Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A GoFilament agent desk that auto-assigns handed-off support conversations and request-queue work to agents, balances load, and gives web panels resource screens for assignment, approvals, quotes, the developer step and walks.

**Architecture:** A new `pkg/desk` holds the assignment engine (pools, agents, assignments, log, balancing, reconciliation) behind a `desk.Store`, fed by GoLaravel events. Every screen is a GoFilament resource (`filament.NewResource` with `OnList`/`OnFind`, tabs, runnable row actions with forms, infolists, navigation badges). Four general features are added to GoFilament first (audio entry/column, timeline entry, table polling, action conflict notice) so the desk screens use them like any other resource would.

**Tech Stack:** Go, GoFilament (`pkg/filament`, `pkg/tables`, `pkg/infolists`, `pkg/sqlstore`), GoLaravel v1.43.0 (`pkg/support`, `pkg/requests`, `pkg/guide`), HTMX web engine.

**Spec:** `docs/superpowers/specs/2026-12-14-agent-desk-design.md`

## Global Constraints

- Go: `export PATH=/home/steadyahmad/sdk/go/bin:$PATH`. Work only in this worktree (`/home/steadyahmad/Apps/projects/invent/gofilament/.claude/worktrees/agent-desk`), branch `feat/agent-desk`.
- Don't install or download anything, and don't call real outside services. golaravel v1.43.0 is **not** in the module cache (only up to v1.41.0); see Task 1 for how to build against it without downloading.
- Never switch branches in `/home/steadyahmad/Apps/projects/invent/golaravel` or in the main GoFilament checkout. Read GoLaravel files only with `git -C /home/steadyahmad/Apps/projects/invent/golaravel show master:<file>` (or `v1.43.0:<file>`).
- Never push, merge, tag or open a PR without asking the user first.
- Commit by path (`git add -- <paths> && git commit -m "..." -- <paths>`). Every commit message ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Slice 5 does not change GoLaravel and does not change `support.Store`.
- Assignment never grants rights: queue actions run through `requests.Queue` with the signed-in user's own `*requests.Approver`; support reads keep the support guard's checks.
- Web panels only. Flutter panels get the desk screens and the Flutter versions of the four new features in slice 5b (Task 13 records this).
- Language fallback wait default: **2 minutes** (`Config.LanguageWait`). Reconcile sweep: on start and every **3 minutes** (`Config.SweepEvery`).
- Languages are the six support languages GoLaravel defines; take the list from `pkg/support` at v1.43.0, don't retype it.
- Unknown and refused records both answer "not found" (`filament.ErrRecordNotFound`).
- Every subagent dispatched while executing this plan uses model `"opus"`, set explicitly.

## Review Focus

1. **Two agents Take the same waiting work at once:** exactly one owns it; the other sees the conflict notice "Someone else already took this." (test in Task 4, `TestTakeRace`).
2. **An agent removed from a pool between events:** gets no new work, keeps what they hold (test in Task 5, `TestRemovedMemberGetsNothingNew`).
3. **A conversation resolved outside the desk** (GoLaravel staff route, old `/support/*` API): its assignment closes on the next load count, so the agent's open count drops (test in Task 6, `TestReconcileClosesResolvedTicket`).
4. **Two approvers decide the same item:** the loser sees a notice, not an error page, and the item is not decided twice (test in Task 11, `TestApproveConflictShowsNotice`).
5. **A user of another tenant or pool opens a desk record by URL:** gets the same not-found as a missing record (test in Task 10, `TestOtherPoolIsNotFound`).

---

### Task 0: Bring the branch onto current main

`feat/agent-desk` = `chore/golaravel-v1.39.0` (4 commits not on main: 43f4c16, 9ea4366, 55dd1de, 8c34607) + the spec commit. `origin/main` (0725879, v1.87.0, golaravel v1.38.0) has 22 commits this branch lacks.

**Files:** whatever conflicts; expect `go.mod`, `go.sum`, `pkg/support/*`, `CHANGELOG.md`.

- [ ] **Step 1:** `git rebase origin/main` in the worktree (this is our own unpushed branch). Resolve conflicts keeping both sides' intent: main's changes plus the v1.39.0 bump and `WithProvider`/`WithSpeechProcessor`.
- [ ] **Step 2:** Run `go build ./... && go test ./...`. Expected: PASS (v1.39.0 is in the module cache). If tests fail that also fail on `origin/main`, note them and move on; don't fix unrelated failures.
- [ ] **Step 3:** Nothing new to commit beyond the rebase. Record in the task report the new base commit.

### Task 1: Move to golaravel v1.43.0 (without downloading)

golaravel v1.43.0's `go.mod` has the same dependencies as v1.39.0 (checked: empty diff), so only the golaravel module itself is missing.

**Files:**
- Modify: `go.mod` (replace line → `github.com/hmmdlthf/golaravel v1.43.0`)
- Create (not committed): `go.work`, and add `go.work`, `go.work.sum` to `.git/info/exclude`
- Modify: whatever breaks

- [ ] **Step 1:** Export the tag's source without touching the GoLaravel checkout: `mkdir -p /tmp/claude-1000/s/179417757606/scratchpad/golaravel-v1.43.0 && git -C /home/steadyahmad/Apps/projects/invent/golaravel archive v1.43.0 | tar -x -C /tmp/claude-1000/s/179417757606/scratchpad/golaravel-v1.43.0`.
- [ ] **Step 2:** Create `go.work` with `use .` and `replace github.com/golaravel/golaravel => /tmp/claude-1000/s/179417757606/scratchpad/golaravel-v1.43.0`; exclude it from git. Change the `go.mod` replace line to `v1.43.0`.
- [ ] **Step 3:** `GOFLAGS=-mod=mod GOPROXY=off go build ./...`. Fix compile errors from API changes between v1.39.0 and v1.43.0 (read `git -C …/golaravel log --oneline v1.39.0..v1.43.0` and the CHANGELOG for what moved).
- [ ] **Step 4:** `GOPROXY=off go test ./...`. Expected: PASS.
- [ ] **Step 5:** `go.sum` needs the v1.43.0 hashes, and computing them means fetching the module. **Stop and ask the user** for permission to run `go mod download github.com/hmmdlthf/golaravel@v1.43.0` (a download). Until they say yes, keep working on `go.work`; don't commit `go.sum`.
- [ ] **Step 6:** Commit `go.mod` (and `go.sum` once allowed) plus the fixes: `chore(deps): golaravel v1.43.0`.

### Task 2: SQL ticket store keeps intakes and recordings

The request queue finds intakes by asserting `support.IntakeStore` on the support store; voice replay asserts `support.RecordingStore`. GoFilament's `pkg/sqlstore` `Tickets` implements neither.

**Files:**
- Modify: `pkg/sqlstore/sqlstore.go` (two tables and their indexes in `Migrate`)
- Modify: `pkg/sqlstore/tickets.go`
- Test: `pkg/sqlstore/sqlstore_test.go`

**Interfaces:**
- Produces: `(*Tickets) AddIntake(ctx, *gsupport.Intake) error`, `ListIntakes(ctx, gsupport.IntakeFilter) ([]*gsupport.Intake, error)` (oldest first), `AddRecording(ctx, ticketID string, *gsupport.VoiceRecording) error`, `GetRecording(ctx, id string) (ticketID string, *gsupport.VoiceRecording, error)`, plus whatever status-setting method the v1.43.0 queue asserts for refusals (mirror `pkg/support/sql.go` at v1.43.0, which lists the full set in its `var _ … = (*SQLStore)(nil)` block).
- Tables `gofilament_support_intakes` (id, ticket_id, tenant_id, kind, status, created_at, data) and `gofilament_support_recordings` (id, ticket_id, data), indexes `(ticket_id)` and `(tenant_id, status)`, following the existing JSON-in-`data` style.

- [ ] **Step 1: Write the failing test** `TestTicketsIntakeStore`: compile-time `var _ gsupport.IntakeStore = (*sqlstore.Tickets)(nil)` and `var _ gsupport.RecordingStore = …`; add three intakes with different `CreatedAt`, `Kind`, `Status`; `ListIntakes` with `TenantID`+`Status` returns only matches, oldest first; `Since` excludes older ones; a recording round-trips with its ticket ID; an unknown recording returns an error.
- [ ] **Step 2:** Run `go test ./pkg/sqlstore -run TestTicketsIntakeStore`. Expected: FAIL (does not compile).
- [ ] **Step 3:** Implement on SQLite, MySQL, Postgres via the existing `s.q`, `s.key()`, `s.longText()`, `sortableTS` helpers.
- [ ] **Step 4:** Run the package tests. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(sqlstore): ticket store keeps intakes and recordings`.

### Task 3: Four new GoFilament features

Split into four commits, one per feature, each with its own test-first cycle. No desk code here.

**Files:**
- Create: `pkg/infolists/audio_entry.go`, `pkg/infolists/timeline_entry.go`, `pkg/tables/audio_column.go`
- Modify: `pkg/tables/table.go` (polling), `pkg/filament/actions_api.go`, `pkg/filament/web_actions.go`, the client API list response in `pkg/filament/api.go` (polling meta), `pkg/support/resource.go` (use the audio pieces)
- Create: `pkg/filament/action_conflict.go`
- Tests: `tests/infolists_audio_timeline_test.go`, `tests/table_polling_test.go`, `tests/action_conflict_test.go`
- Modify: `DOCUMENTATION.md` (one section each), `CHANGELOG.md`

**Interfaces (Produces):**
- `infolists.AudioEntry(name string) *AudioEntryDef`; `.Label(string)`, `.Source(func(record any) (src string, mime string))`. Renders `<audio controls preload="none">` with an escaped `src`; renders nothing when `src == ""`.
- `tables.AudioColumn[T any](name string) *AudioColumnDef[T]`; `.Label(string)`, `.Source(func(record T) (src, mime string))`. Same output, compact height.
- `infolists.TimelineItem{At time.Time; Title, Body, Color string}`; `infolists.TimelineEntry(name string) *TimelineEntryDef`; `.Label(string)`, `.Items(func(record any) []TimelineItem)`. Renders items newest first, all text escaped, `At` as `2006-01-02 15:04`.
- `(*tables.Table[T]) Poll(interval string) *Table[T]` and `GetPoll() string`. Web list: the table wrapper carries `hx-get` of the current list URL (keeping search, sort, filters, tab, page) with `hx-trigger="every <interval>"` and swaps only the table. Client API list meta gains `"poll": "<interval>"` (omitted when empty).
- `filament.ActionConflict(message string) error` returning `*ActionConflictError{Message string}` (`errors.As`-able). Web `handleActionRun`: on it, redirect to `basePath` with a flash warning notice of `Message` (HTTP 303), not the 422 form page. Client API action endpoint: HTTP 409 with `{"message": Message}`.

- [ ] **Step 1 (audio):** Test `TestAudioEntryAndColumn`: entry and column render an `<audio` tag with the escaped src and `type` = mime; empty src renders no `<audio`; a src containing `"><script>` is escaped. Run, see FAIL. Implement. Move `pkg/support/resource.go`'s hand-written players (around lines 211 and 485) onto `AudioColumn`/`AudioEntry`; existing support tests still pass. Commit `feat(infolists,tables): audio entry and audio column`.
- [ ] **Step 2 (timeline):** Test `TestTimelineEntry`: three items out of order render newest first; titles with `<b>` are escaped; no items renders an empty-state line "Nothing yet". Run FAIL, implement, PASS. Commit `feat(infolists): timeline entry`.
- [ ] **Step 3 (polling):** Test `TestTablePolling`: a resource whose table calls `.Poll("10s")` renders `hx-trigger="every 10s"` on its list page, the poll URL keeps `?tab=…&search=…`, and the client API list JSON has `"poll":"10s"`; without `Poll` neither appears. Run FAIL, implement, PASS. Commit `feat(tables): table polling`.
- [ ] **Step 4 (conflict):** Test `TestActionConflictNotice`: a runnable row action whose `Handle` returns `filament.ActionConflict("Someone else already took this.")`; web POST → 303 to the list, and the next page shows the notice text; client API POST → 409 with that message; an ordinary error still gives 422. Run FAIL, implement, PASS. Commit `feat(filament): conflict notice for actions`.

### Task 4: Desk core types, store, and memory store

**Files:**
- Create: `pkg/desk/desk.go` (package doc, types), `pkg/desk/store.go`, `pkg/desk/memory.go`
- Test: `pkg/desk/memory_test.go`

**Interfaces (Produces):**
```go
type PoolKind string // "conversation" | "stage"
type Pool struct{ Kind PoolKind; Panel, Stage, TenantID string }
func (p Pool) Key() string // "conversation:<panel>:<tenant>" / "stage:<stage>:<tenant>"

type Agent struct {
    UserID, Name   string
    Available      bool
    Languages      []string
    Cap            int       // 0 = no cap
    LastAssignedAt time.Time
}

type WorkKind string // "ticket" | "item"
type Step string     // "chat" | "approve" | "price" | "developer"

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

type LogEntry struct {
    ID, AssignmentID         string
    Action                   string // "assigned" "taken" "handed_over" "reassigned" "closed" "reopened"
    From, To, By, Note       string
    At                       time.Time
}

type AssignmentFilter struct {
    Pools   []Pool
    AgentID string
    Waiting bool // only AgentID == ""
    OpenOnly bool
}

var ErrNotFound = errors.New("desk: not found")
var ErrConflict = errors.New("desk: changed by someone else")

type Store interface {
    Agent(ctx context.Context, userID string) (*Agent, error) // ErrNotFound
    SaveAgent(ctx context.Context, a *Agent) error
    Agents(ctx context.Context, userIDs []string) ([]*Agent, error)
    OpenFor(ctx context.Context, kind WorkKind, refID string) (*Assignment, error) // ErrNotFound
    Assignment(ctx context.Context, id string) (*Assignment, error)
    CreateAssignment(ctx context.Context, a *Assignment) error
    UpdateAssignment(ctx context.Context, a *Assignment, rev int) error // ErrConflict when Rev moved; bumps Rev
    Assignments(ctx context.Context, f AssignmentFilter) ([]*Assignment, error) // WaitingSince oldest first
    OpenCounts(ctx context.Context, userIDs []string) (map[string]int, error)
    AddLog(ctx context.Context, e *LogEntry) error
    Logs(ctx context.Context, assignmentID string) ([]*LogEntry, error)
    AddWalk(ctx context.Context, ticketID, walkID string) error
    Walks(ctx context.Context, ticketID string) ([]string, error) // oldest first
}
func NewMemoryStore() *MemoryStore
```

- [ ] **Step 1: Write the failing tests** `TestMemoryStore*`: agent round-trip; `OpenFor` finds only the open one; `UpdateAssignment` with a stale rev returns `ErrConflict`; `Assignments{Waiting:true}` ordered by `WaitingSince`; `OpenCounts` counts only open, assigned ones; walks keep order and ignore duplicates; **`TestTakeRace`**: two goroutines `UpdateAssignment` the same waiting assignment from the same rev, exactly one succeeds.
- [ ] **Step 2:** Run `go test ./pkg/desk`. Expected: FAIL.
- [ ] **Step 3:** Implement `MemoryStore` with a mutex; copy records in and out.
- [ ] **Step 4:** Run. Expected: PASS (also with `-race`).
- [ ] **Step 5:** Commit: `feat(desk): assignment types and memory store`.

### Task 5: Balancing and the assignment engine

**Files:**
- Create: `pkg/desk/balance.go`, `pkg/desk/engine.go`
- Test: `pkg/desk/balance_test.go`, `pkg/desk/engine_test.go`

**Interfaces:**
- Consumes: Task 4 types.
- Produces:
```go
type Member struct{ UserID, Name string }
type Membership struct{ Pools, Leads []Pool } // conversation pools the user works and pools they lead
type Hook interface {
    Me(ctx *filament.Context) Membership
    Members(ctx context.Context, p Pool) ([]Member, error) // stage pools must list exactly the users whose Approver names that stage
}
type Config struct {
    Store        Store
    Hook         Hook
    Support      *support.Service
    Queue        *requests.Queue       // nil = no queue screens
    Guide        guide.Store           // nil = no walks view
    Approver     func(ctx *filament.Context) *requests.Approver
    LanguageWait time.Duration          // default 2m
    SweepEvery   time.Duration          // default 3m
    Now          func() time.Time
}
type Desk struct{ /* … */ }
func New(cfg Config) (*Desk, error) // errors when Store, Hook or Support is nil

// Pick returns the agent to assign, or "" when none qualifies.
// language == "" means no language rule.
func Pick(cands []Candidate, language string) string
type Candidate struct{ Agent *Agent; Open int }

func (d *Desk) Arrive(ctx context.Context, kind WorkKind, refID string, step Step, pool Pool, language string) (*Assignment, error)
func (d *Desk) Close(ctx context.Context, kind WorkKind, refID, reason string) error
func (d *Desk) Take(ctx context.Context, userID, assignmentID string) error            // ErrConflict when already taken
func (d *Desk) HandOver(ctx context.Context, fromUserID, assignmentID, toUserID, note string) error
func (d *Desk) Reassign(ctx context.Context, leadUserID, assignmentID, toUserID, note string) error
func (d *Desk) SetStatus(ctx context.Context, userID string, available bool, languages []string, cap int) error
func (d *Desk) Fill(ctx context.Context, userID string) error // give a newly free agent the oldest waiting work it qualifies for
```

Rules, from the spec's "Assignment rules" (keep these exact):
- `Pick`: candidates must be `Available` and (`Cap == 0` or `Open < Cap`). If `language != ""`, only agents whose `Languages` contain it. Fewest `Open` wins; tie → earliest `LastAssignedAt` (zero time first).
- `Arrive`: closes any open assignment for the same `(kind, refID)` first (a conversation moved to the super admin panel re-arrives in a new pool). Candidates = `Hook.Members(pool)` ∩ agents (members with no agent record get a default one: available, no languages, no cap). Conversations pick with the ticket's language; if nobody qualifies, the assignment waits with `Language` set, and the sweep re-tries it without the language once `Now - WaitingSince >= LanguageWait`. Queue work picks with `language = ""`. For `StepPrice`, prefer the agent logged as approving that item at that stage if `Pick` would accept them. A reopened ticket prefers its last agent if they qualify.
- `Take`: the user must be in `Hook.Members(pool)` now; waiting only; `UpdateAssignment` CAS → `ErrConflict` on a race.
- `HandOver`: only the current assignee; `toUserID` must be in `Members(pool)`; ignores availability and cap.
- `Reassign`: the calling resource checks lead rights with `Hook.Me(ctx).Leads` before calling (the engine has no `filament.Context`); the engine checks only `toUserID ∈ Members(pool)` and logs `leadUserID` as `By`.
- Every assign, take, hand-over, reassign, close writes a `LogEntry`. Assigning sets the agent's `LastAssignedAt`.
- `SetStatus` to available, or any `Close`, calls `Fill` for the freed agent.

- [ ] **Step 1: Write the failing tests.** `TestPickLeastLoaded`, `TestPickTieLongestWaiting`, `TestPickSkipsAwayAndCapped`, `TestPickLanguage`; engine: `TestArriveAssigns`, `TestArriveWaitsWhenNobody`, `TestFillTakesOldestFirst`, `TestLanguageFallbackAfterWait` (fake clock: at 1m59s still waiting, at 2m assigned to a non-speaker), **`TestRemovedMemberGetsNothingNew`** (hook drops a user; next `Arrive` skips them; their open assignment stays), `TestHandOverIgnoresCap`, `TestTakeNotMemberRefused`, `TestEscalateToSuperAdminMovesPool`, `TestPriceStepPrefersApprover`, `TestEveryChangeLogged`.
- [ ] **Step 2:** Run `go test ./pkg/desk`. Expected: FAIL.
- [ ] **Step 3:** Implement `balance.go` and `engine.go`.
- [ ] **Step 4:** Run with `-race`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(desk): balancing and assignment engine`.

### Task 6: Events, reconciliation and the sweep

**Files:**
- Create: `pkg/desk/events.go`, `pkg/desk/reconcile.go`
- Test: `pkg/desk/events_test.go`, `pkg/desk/reconcile_test.go`

**Interfaces:**
- Consumes: Task 5 `Desk` methods; GoLaravel `support.TicketEscalatedEvent{Ticket, Reason, TargetPanel, Timestamp}`, `requests.ItemArrivedEvent{Item, Stage}`, `requests.ItemChangedEvent{Item, From, To}`, `requests.PriceOfferedEvent`, `guide.WalkStartedEvent{Walk}`.
- Produces: `func (d *Desk) Attach()` (subscribes with `Support.OnEvent`, `Queue.OnEvent`, and the guide's event hook at v1.43.0); `func (d *Desk) Reconcile(ctx context.Context, userIDs []string) error`; `func (d *Desk) Run(ctx context.Context)` (sweep on start, then every `SweepEvery`, until ctx is done).

Mapping:
- Ticket escalated → `Arrive(ticket, t.ID, StepChat, Pool{conversation, TargetPanel, t.TenantID}, t.Language)`.
- Item arrived at a ladder stage → `StepApprove`; at the developer stage (`Stage.Name == "developer"`, confirm the constant at v1.43.0) → `StepDeveloper`.
- Item changed: leaving the stage (approved, rejected, merged, moved on) → `Close`. A price waiting for a stage's decision → `Arrive(..., StepPrice, stage pool, "")`; that stage's decision → `Close`. Read v1.43.0 `pkg/requests/pricing.go` for which state change or `PriceOfferedEvent` marks "waiting for stage X" and which marks the decision.
- Walk started → `Store.AddWalk(ticketID, walkID)`.
- `Reconcile`: for each open `StepChat` assignment of those users, read the ticket via `Support.Store().GetTicket`; status resolved/closed → `Close`; a closed assignment whose ticket is open again and live → re-`Arrive` (preferring the last agent). It also re-tries waiting work, including the language fallback.
- `Arrive` and the resources call `Reconcile` for the candidates before counting load.

- [ ] **Step 1: Write the failing tests** with GoLaravel's memory support store, fake AI provider and memory request store (all from v1.43.0; no network): `TestEscalationAssigns`, `TestItemArrivedAssigns`, `TestItemApprovedCloses`, `TestDeveloperStageAssigns`, `TestPriceWaitingAssignsAndDecisionCloses`, `TestWalkStartedRecorded`, **`TestReconcileClosesResolvedTicket`** (resolve via `Service.ResolveTicket`, not the desk; agent's open count drops after `Reconcile`), `TestReopenedTicketReassigns`, `TestRunSweepsLanguageFallback`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run with `-race`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(desk): follow support, queue and guide events`.

### Task 7: SQL desk store

**Files:**
- Create: `pkg/sqlstore/desk.go`
- Modify: `pkg/sqlstore/sqlstore.go` (`Migrate`: tables `desk_agents`, `desk_assignments`, `desk_log`, `desk_walks`; indexes `desk_assignments (kind, ref_id)`, `(agent_id, open)`, `(pool_key, agent_id, waiting_since)`, `desk_log (assignment_id)`)
- Test: `pkg/sqlstore/desk_test.go`

**Interfaces:**
- Produces: `func (s *Store) Desk() *DeskStore`, implementing `desk.Store`. `UpdateAssignment` is `UPDATE … WHERE id = ? AND rev = ?` and returns `desk.ErrConflict` when no row changed.

- [ ] **Step 1:** Make the Task 4 store tests a shared suite `desktest.Run(t, func() desk.Store)` in `pkg/desk/desktest`, and call it from `memory_test.go` and `pkg/sqlstore/desk_test.go` (SQLite, as the other sqlstore tests do).
- [ ] **Step 2:** Run `go test ./pkg/sqlstore -run Desk`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run both packages. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(sqlstore): desk store`.

### Task 8: Attach the desk to a panel; My work resource

**Files:**
- Create: `pkg/desk/attach.go`, `pkg/desk/mywork.go`
- Test: `tests/desk_mywork_test.go` (follow `tests/client_actions_test.go` for panel/test-server setup)

**Interfaces:**
- Produces: `func Attach(p *filament.Panel, d *Desk)`: registers the desk resources with `p.Resources(...)` (only the queue ones when `Queue != nil`; walks only when `Guide != nil`), calls `d.Attach()`, and starts `d.Run` with the app's context. Resource slugs: `desk-work`, `desk-team`, `desk-approvals`, `desk-developer`, `desk-boundaries`, `desk-refusals`. Navigation group "Desk".
- `type WorkRow struct{ Assignment *Assignment; Title, Subtitle, Link string }` — the My work record; `Title` is the ticket subject or item summary, `Link` opens the conversation or the approval view.

My work (`desk-work`), for users with any pool (`Hook.Me` non-empty, or an `Approver`):
- Tabs `Mine` (open, `AgentID == me`) and `Waiting` (waiting in my pools: conversation pools from `Me`, the stage pool from my `Approver`).
- Columns: title, kind, step, language, waiting since / assigned at.
- Row action `take` (Waiting tab; `Take`; on `desk.ErrConflict` return `filament.ActionConflict("Someone else already took this.")`).
- Row action `open` (link to `Link`).
- Header action `status` with form: Available (toggle), Languages (multi-select of the six), Cap (number ≥ 0) → `SetStatus`.
- `Table.Poll("15s")`. `NavigationBadge`: my open count, empty when 0.
- `OnList` calls `Reconcile` for me first.

- [ ] **Step 1: Write the failing tests:** `TestMyWorkTabs` (mine vs waiting, other pools absent), `TestTakeFromWaiting`, `TestTakeRaceShowsNotice` (second take → 303 + "Someone else already took this."), `TestStatusAction`, `TestMyWorkBadge`, `TestMyWorkPolls`, `TestNoPoolNoDesk` (a user with no pools doesn't see the Desk group).
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(desk): attach to a panel and My work screen`.

### Task 9: Conversation screen extensions and walks

**Files:**
- Modify: `pkg/support/resource.go` (new option)
- Create: `pkg/desk/conversation.go`
- Test: `tests/desk_conversation_test.go`

**Interfaces:**
- Produces in `pkg/support`: `func WithExtension(fn func(res *filament.BaseResource[*Ticket])) SupportResourceOption`, applied last in `NewSupportResource`; extensions may add infolist entries and row actions.
- Produces in `pkg/desk`: `func (d *Desk) Extension() func(res *filament.BaseResource[*support.Ticket])`, which adds:
  - Infolist entry "Assigned to" (agent name, or "Waiting").
  - Row actions `hand_over` (form: colleague select from `Members(pool)` showing each one's availability and open count/cap, note) for the assignee, and `reassign` (same form) for leads of the pool (`Hook.Me(ctx).Leads`).
  - Timeline entry "Assignment history" from `Logs`.
  - Timeline entry "Walks": for each walk ID from `Store.Walks` (or, with none recorded, `Guide.Latest(ticketID)`), one item per walk: title = screen and mode (guide / do-it), body = its actions in order and how it ended. Read-only.

- [ ] **Step 1: Write the failing tests:** `TestAssignedToShown`, `TestHandOverByAssignee`, `TestHandOverByOtherRefused`, `TestReassignByLead`, `TestWalksTimeline` (two walks via guide memory store + recorded IDs), `TestLatestWalkWithoutRecords`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run, plus `go test ./pkg/support`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(desk): assignment and walks on the conversation screen`.

### Task 10: Team resource

**Files:**
- Create: `pkg/desk/team.go`
- Test: `tests/desk_team_test.go`

**Interfaces:**
- Produces: resource `desk-team` over `*TeamRow{Agent *Agent; Pools []Pool; Open int}`, visible to users with `Me(ctx).Leads` non-empty; lists members of the lead's pools only.
- Columns: name, available, open / cap, languages, pools. Row actions: `edit_status` (same form as My work's status, for that agent), and `reassign_all` (form: colleague) that reassigns every open assignment of that agent in the lead's pools.
- Find of an agent outside the lead's pools → `filament.ErrRecordNotFound`.

- [ ] **Step 1: Write the failing tests:** `TestTeamListsOnlyLeadPools`, `TestTeamEditStatus`, `TestReassignAll`, **`TestOtherPoolIsNotFound`** (lead of pool A opens an agent of pool B by URL → 404, same as an unknown ID; also for `desk-work` rows of another pool).
- [ ] **Step 2–4:** Run FAIL, implement, run PASS.
- [ ] **Step 5:** Commit: `feat(desk): team screen for leads`.

### Task 11: Approvals and quotes resource

**Files:**
- Create: `pkg/desk/approvals.go`
- Test: `tests/desk_approvals_test.go`

**Interfaces:**
- Consumes: `requests.Queue` methods `Waiting`, `Decided`, `Open` (→ `ItemView{Item, Count, History, Sources []SourceView{ID, Original, HasRecording}, CanAct}`), `Approve`, `Reject(reason)`, merge (find the v1.43.0 method behind the `merge` route), `SetQuote(amount int64, free bool)`, `AwaitingPrice`, `PriceFor`, `DecidePrice(choice, price)`; errors `ErrConflict`, `ErrNotFound`, `ErrBelowFloor`, `ErrPricingOff`, `ErrInvalid`.
- Produces: resource `desk-approvals` over `*ApprovalRow{Item *requests.Item; View *requests.ItemView; Assignment *Assignment}`. Every call passes `cfg.Approver(ctx)`; a nil Approver → resource not visible.
- Tabs: `Waiting`, `Decided`, and `Price` when pricing is on (`AwaitingPrice`).
- View infolist: summary, count of askers, assignee, history (`TimelineEntry`), sources (`RepeatableEntry` of original words + `AudioEntry` whose src is the queue's recording route for that source when `HasRecording`).
- Row actions: `approve`; `reject` (form: reason, required); `merge` (form: target item); `quote` (developer only, form: amount, free); `pass_on` (form: price; shows "Price from above: X"; below floor → field error "Can't be lower than the price from above."); `pay`; `decline`. Each visible only when `View.CanAct` and the state allows it.
- `requests.ErrConflict` → `filament.ActionConflict("Someone else already decided this.")`. `requests.ErrNotFound` → not found.

- [ ] **Step 1: Write the failing tests** (GoLaravel memory request store, fake provider, two-stage ladder): `TestWaitingAndDecidedTabs`, `TestApproveMovesOn` (desk assignment closes, next stage's assignment opens), `TestRejectNeedsReason`, `TestMerge`, **`TestApproveConflictShowsNotice`** (two approvers; second gets 303 + notice; item decided once), `TestRecordingPlays`, `TestQuoteAndPassOn`, `TestPassOnBelowFloor`, `TestPricingOffHidesPriceTab`, `TestOtherStageNotFound`.
- [ ] **Step 2–4:** Run FAIL, implement, run PASS.
- [ ] **Step 5:** Commit: `feat(desk): approvals and quotes screen`.

### Task 12: Developer, boundaries and refusals resources

**Files:**
- Create: `pkg/desk/developer.go`, `pkg/desk/boundaries.go`
- Test: `tests/desk_developer_test.go`

**Interfaces:**
- Produces:
  - `desk-developer` over `*ApprovalRow`, visible when `Approver(ctx).Developer` and the queue has no tracker. Tabs by state (`with_developer`, `accepted`, `quoted`, `done`, `rejected`) via `DeveloperItems`. Row actions `accept`, `done`, `reject` (reason), `reopen`, mapped to `Accept`, `Done`, `DeveloperReject`, `Reopen`; `ErrTrackerDecides` hides the resource. A "Failed sends" tab lists the outbox's failed entries with a `retry` action (use the v1.43.0 methods behind the `outbox`/`retry` routes).
  - `desk-boundaries`: one record (the caller's level), edit form → `SetBoundaries`; `desk-refusals`: list from `Refusals(limit, offset)`. Both only for whoever `GetBoundaries` doesn't refuse.

- [ ] **Step 1: Write the failing tests:** `TestDeveloperActions`, `TestDeveloperHiddenWithTracker`, `TestRetryFailedSend`, `TestBoundariesEdit`, `TestRefusalsList`, `TestBoundariesRefusedForOthers`.
- [ ] **Step 2–4:** Run FAIL, implement, run PASS.
- [ ] **Step 5:** Commit: `feat(desk): developer, boundaries and refusals screens`.

### Task 13: Example, docs, and the 5b hand-off note

**Files:**
- Modify: `examples/` (add the desk to an existing example app that already uses support, with `sqlstore` and a hook over its users), `DOCUMENTATION.md` ("Agent desk" section: Config, Hook, Attach, what each screen does, the rights rule), `CHANGELOG.md` (Unreleased)
- Create: `docs/superpowers/notes/2026-12-14-slice-5b-handoff.md`

- [ ] **Step 1:** Example app test: the app boots, the Desk group shows for an agent, and an escalated ticket lands in My work. Run FAIL, wire up, run PASS.
- [ ] **Step 2:** Write the hand-off note for 5b: Flutter panels need the desk screens (My work, Conversation additions, Approvals/Quotes, Developer, Team, Boundaries, Refusals) **and** Flutter versions of the four GoFilament features: audio entry and column, timeline entry, table polling (read `"poll"` from list meta), and the action conflict notice (HTTP 409 `message`). List the API endpoints the resources already serve.
- [ ] **Step 3:** `go vet ./... && go test ./...`. Expected: PASS.
- [ ] **Step 4:** Commit: `docs(desk): agent desk guide, example and 5b hand-off`.
