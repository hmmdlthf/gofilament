# Plan: SaaS Billing, Resellers & Agents (`gofilament-saas`)

Status: **Phase 0 done 2026-11-30**: golaravel v1.23.0 (payments per tenant, sandbox/live key sets, go-live checklist, conformance suite, test data) and gofilament `pkg/payments` (key sections, go-live actions, `Platform()` / `AllTenants()`). **Phase 0a done 2026-11-30**: golaravel v1.24.0 (`pkg/features` plans, `pkg/ledger`, `pkg/invoice`), with plan badges in gofilament's tenant settings. **Phase 0b done 2026-11-30**: golaravel v1.25 (payouts: Stripe Connect, PayPal Payouts, manual transfers, batches, `paymenttest.RunPayouts`) and gofilament's Payout Accounts, Payouts and Payout Batches screens. **Phase 1 done 2026-12-01**: gofilament-saas v0.1.0 (plans, prices, subscriptions, billing run, invoices, super admin and customer billing screens). **Phase 2 done 2026-12-01**: gofilament-saas v0.2.0 (`partners` package: applications, onboarding, versioned agreements, tiers, agent referrals, commissions with hold and clawback, manual payouts, statements; super admin and agent screens). **Phase 3 done 2026-12-01**: gofilament-saas v0.3.0 (resellers under `platform_bills`: customer invitations with consent, customers the reseller creates, ordering for customers, margin by tier discount; reseller panel and the customer's "Your partner" screen). **Phase 4 done 2026-12-01**: gofilament-saas v0.4.0 (partner-billed subscriptions in billing; price lists and partner cost; monthly consolidated statements from the platform or a distributor; credit limits, overdue suspension and moving customers to direct billing; resellers' own prices, taxed invoices and gateway; partners pay statements by invoice, saved card or prepaid balance; distributor panel). **Phase 5 done 2026-12-01**: gofilament v1.58.0 (`Panel.DelegatedAccess`: delegated sessions in one tenant with one role, verified every request, banner, dual-identity audit) and gofilament-saas v0.5.0 (transfers with consent, disputes and effective dates, completed before renewals; GDAP-style access grants with signed tokens; reseller, customer and staff screens). **Phase 6 done 2026-12-01**: gofilament-saas v0.6.0 (partner payout accounts on golaravel payout gateways with onboarding, draft payout batches per gateway reviewed and sent by staff, in-transit ledger postings settled from payout events). **Phase 7 done 2026-12-01**: gofilament v1.59.0 (web pages use the per-request brand), goplesk v1.6.0 (app domain aliases with certificates, per-app domain tokens) and gofilament-saas v0.7.0 (partner brands with uploads or addresses, tier or global permission, DNS-verified custom domains served on Goplesk, branded customer panels, emails and invoices). Phase 8 (demo and Flutter polish) is next.

Decisions so far:
- Ships as a **separate module** (`gofilament-saas`) on top of gofilament, opt-in.
- **Both billing modes** for resellers: *partner bills* (two-tier buy/sell) and
  *platform bills* (we bill the customer, the partner earns margin). Chosen per partner.
- **Automated payouts** (Stripe Connect, PayPal Payouts) as well as manual ones.
- **Money out is a golaravel feature**: payouts are built in golaravel's
  `pkg/payment` for any app to use, with admin screens in gofilament
  `pkg/payments`. The partner module only wires partners to them.
- **Sandbox first**: every gateway and payout driver can be fully tested in
  its sandbox, and passes a go-live checklist before live keys are used.
  This is Phase 0, before anything else.
- **Payments per tenant**: a tenant (a store in a Shopify-like app, a
  reseller) can have its own gateways, keys and mode, beside the platform's
  own. golaravel's payment layer is global today, so this is also Phase 0.
- **White-label** comes in a later phase. The data model allows for it from the start.

## Goal

Anyone who builds a SaaS on gofilament can switch on a complete partner
program, the way Microsoft 365 (CSP), 3CX and Acronis run theirs:

- **Distributors** buy from the platform and sell to resellers.
- **Resellers** sell to end customers, either buying at wholesale and
  setting their own price, or earning a margin while the platform bills.
- **Agents (referral partners)** don't sell or bill. They refer customers and
  earn commission.

The SaaS builder picks which of these to enable. Everything is controlled from
the **super admin panel**. Distributors, resellers and agents each get their own
panel to see their customers, invoices, commissions and payouts.

## What exists today

| Piece | Where | Good enough? |
|---|---|---|
| Multi-panel, tenancy (path, domain, header), tenant switcher | gofilament `Panel.Tenancy` | Yes. A partner panel is a tenant panel whose tenant is a partner org. |
| "Central" panel | `TenantFeaturesAdmin`, `support.ScopeSuperAdmin` | Partly. It is just a panel with `CanAccess`, with no plans, no subscriptions and no customer list. |
| Roles & permissions per panel/tenant, impersonation, audit log | gofilament | Yes. Delegated admin access builds on these. |
| Payment gateways, one-off payments, recurring subscriptions, saved cards, refunds, webhooks | golaravel `pkg/payment`, gofilament `pkg/payments` | Yes for collecting money. There are **no payouts** (sending money out), so these are added to golaravel as a feature of their own (Phase 0b). |
| Per-tenant features & settings | golaravel `pkg/features` | Yes, but the **plan layer (Phase 5a) was deferred**. It is needed so a plan sets features. |
| Plans, tenant subscriptions, invoices, ledger, commissions, partners | — | **Missing.** goplesk-saas built its own Stripe-only version, which this generalises. |

So the partner program depends on a **SaaS billing core** that isn't there yet.
That core comes first.

## How the industry does it (and what we take from it)

| Program | Model | What we copy |
|---|---|---|
| Microsoft CSP | *Direct bill partner* buys from Microsoft. *Indirect provider* (distributor) sells to *indirect resellers*. The customer must **accept a reseller relationship** invitation. Partners get **GDAP**: time-limited, role-scoped admin access to the customer's tenant. A customer can **change partner**; existing subscriptions transfer, usually at term or with a billing transfer. | Two tiers, customer consent, delegated access, partner transfer |
| 3CX | Distributor → reseller with **partner levels** (Bronze/Silver/Gold/Titanium) that set the discount off list price. Resellers buy licences at partner cost and price them freely. Resellers have a **credit limit** with their distributor. | Tiers → discounts, price lists, credit limits |
| Acronis Cyber Protect Cloud | **Hierarchical tenants** (partner → folder → customer). Pay-as-you-go with a monthly **consolidated usage invoice** to the partner, and white-labelling per partner. | Consolidated partner invoices, branding per partner |
| Affiliate platforms (PartnerStack, Rewardful, FirstPromoter) | Referral links/codes, **attribution windows** (cookie, first/last touch), commission rules (one-time, recurring N months, lifetime), **hold period**, **clawback** on refund, payout thresholds, Stripe Connect / PayPal payouts | The whole agent program |

## Vocabulary

| Term | Meaning |
|---|---|
| **Platform** | The SaaS builder. Owns the super admin panel. |
| **Partner** | An organisation in the program. `kind`: `distributor`, `reseller` or `agent`. Has users, a tier and a payout account. |
| **Customer** | An end customer = a gofilament tenant using the product. |
| **Partner of record** | The partner a customer subscription is attributed to *for a given period*. Kept as history, never overwritten. |
| **Billing mode** | Per partner (overridable per customer): `partner_bills` or `platform_bills`. |
| **Plan / Price** | What is sold (`starter`, `pro`) and its price per interval and currency. A plan sets features through golaravel's plan layer. |
| **Price list** | What a tier of partner pays: list price minus the tier discount, or explicit wholesale prices. |
| **Program** | Commission rules for agents (and margin rules under `platform_bills`). |
| **Ledger** | Double-entry record of every amount owed between platform, partners and customers: invoices, commissions, clawbacks, payouts. |

### Hierarchy

```
Platform ─┬─ Distributor ── Reseller ── Customer      (two tiers, partner_bills)
          ├─ Reseller ── Customer                     (direct reseller, either mode)
          ├─ Agent ┄┄ refers ┄┄ Customer              (platform bills, agent earns commission)
          └─ Customer                                 (direct customer)
```

The depth is limited to these shapes in v1, so there are no resellers of
resellers. A customer has **at most one** partner of record at a time. A
reseller's customer can't also be credited to an agent. The reseller wins,
and the conflict is logged.

## Panels

The module ships ready-made panel builders. The app mounts the ones it wants:

| Panel | Who | Tenant | Main screens |
|---|---|---|---|
| **Super admin** `saas.SuperAdminPanel(...)` | Platform staff | none (central) | Dashboard (MRR, churn, partner revenue), Plans & prices, Customers, Subscriptions, Invoices, Partners (applications, tiers, terms), Programs & commission rules, Ledger, Payout batches, Partner transfers, Program settings |
| **Partner** `partners.PartnerPanel(...)` | Distributor & reseller users | the partner org | Customers (invite or create), Subscriptions (order, upgrade, cancel), Price list, *My prices* (partner_bills), Invoices from platform/distributor, Invoices to my customers, Commissions/margin, Payouts, Resellers (distributors only), Delegated access, Team |
| **Agent** `partners.AgentPanel(...)` | Agents | the agent org | Referral links & codes, Referred customers (with limited, privacy-safe details), Commissions, Payouts, Marketing assets |
| **Customer billing** `saas.CustomerBilling(panel)` | Tenant admins in the existing app panel | the customer | Plan, upgrade/downgrade, invoices, payment methods, *Your partner* (accept invitation, change partner, revoke access) |

All four are ordinary gofilament panels, so the Flutter admin gets them for free.

### Turning programs on and off

Two levels:
1. **Code** (what the app supports): `partners.Config{Distributors: true, Resellers: true, Agents: true, BillingModes: ...}`.
   Anything off isn't mounted at all.
2. **Super admin settings** (what is live): stored as `features.SuperAdmin`
   features (`partners.agents.enabled`, `partners.signup.open`,
   `partners.default_hold_days` ...). Pausing a program stops new sign-ups and
   new attribution, and leaves existing relations and the money already owed
   untouched.

## Partner lifecycle: applications, onboarding, agreements, tiers

This applies to every partner kind (distributor, reseller, agent). Each
kind has its own forms, agreement, checklist and tiers.

### Applications

- **How partners join**, set per kind by the super admin: *open sign-up*
  (a public application form), *invitation only* (staff send an invite
  link), or both.
- **Application form**: the fields are configurable per kind, using the
  gofilament form builder:
  - company, contact, country, website, tax ID, expected volume;
  - for resellers, the regions or industries they cover;
  - uploaded documents (business registration).
- **States**: `applied → under_review → approved | rejected`, then
  `onboarding → active`, and later `suspended` or `terminated`. The applicant
  is emailed at each step. Rejections keep a reason, and the applicant can
  reapply after a waiting period.
- The super admin's **Applications** queue shows the details, documents,
  duplicate checks (same email domain, tax ID or payout account as an
  existing partner), and *Approve* (picking the starting tier and agreement)
  or *Reject*.

### Onboarding

After approval, the partner panel opens with an **onboarding checklist**.
Staff see the same progress. The partner can only do the things whose
steps are complete, for example no commissions are paid out before the
payout account is verified. The steps are configurable per kind:

| Step | Kinds | Done when |
|---|---|---|
| Accept the partner agreement | all | the current version is accepted (see below) |
| Company profile & tax details | all | the required fields are filled; tax ID validated where a validator exists (EU VAT/VIES) |
| Payout account | agents, platform-bills resellers | the golaravel payout account is `active` (Stripe/PayPal onboarding finished, or manual bank details approved by staff) |
| Billing setup | partner-bills resellers, distributors | a payment method or credit terms are approved |
| Own payment gateway | partner-bills resellers | their gateway passed the go-live checklist |
| Training / certification | optional, any | a course link is marked complete, or a short quiz is passed |
| First customer or referral | optional | a referred, invited or created customer |

### Agreements

- **Templates** per partner kind, optionally per tier or billing mode,
  written in Markdown with variables: `{{partner.name}}`,
  `{{tier.discount}}`, `{{commission.rate}}`, `{{payment_terms}}`, and so on.
- **Versioned.** Publishing a new version doesn't change what partners
  already accepted. Staff choose whether partners must accept the new
  version. If so, it has a deadline, after which the partner is restricted
  (no new orders or referrals) until they accept.
- **Acceptance record** (clickwrap), never deleted:
  - who accepted and for which partner;
  - the version, and the rendered text with a SHA-256 hash of it;
  - the time, IP address and user agent;
  - a PDF copy stored with golaravel storage.
- **Custom terms per partner**: staff can override variables (a negotiated
  commission, payment terms) for one partner. These produce a partner-specific
  version, and only that partner accepts it. Staff can countersign.
- Other documents use the same mechanism: a data processing agreement, a
  brand guidelines acknowledgement.
- E-signature providers (DocuSign, Dropbox Sign) can plug in later as a
  driver. Clickwrap is the built-in one.

### Tiers and progression

- **Tiers per program and kind** (e.g. Registered → Silver → Gold →
  Platinum), each with benefits:
  - reseller discount off list price, or agent commission rate;
  - credit limit and payment terms;
  - free deal registrations;
  - support level, badge and listing in a partner directory (later);
  - market development funds (later).
- **Criteria** chosen by the super admin, combined with *all of* or *any of*:
  - sales: revenue over the trailing 12 months (live mode only), or new
    revenue in a quarter;
  - active paying customers, or seats;
  - new customers in a period;
  - certification completed;
  - minimum time in the program.
- **Evaluation** runs on a schedule (monthly or quarterly):
  - **Upgrades** apply at once.
  - **Downgrades** apply only after the partner misses the criteria at one
    review (configurable). They get a warning first, so a partner doesn't
    drop tier over one bad month.
- **When a tier change takes effect:**
  - new prices and commission rates apply from the **next billing period**,
    never back-dated;
  - commissions already earned keep the rate they were earned at.
- **Manual override**: staff can pin a partner to a tier with a reason and
  an optional end date, for launch partners or strategic deals.
- **Progress shown to the partner**: "Gold: $8,200 of $10,000 in the last 12
  months, 3 of 5 active customers". Every tier change is kept in the
  partner's history.

### Later, on the same base

- **Deal registration**: a reseller registers an opportunity and, once
  approved, gets a protection period during which no other partner can
  claim that customer.
- **Partner directory**: a public "find a partner" page, filtered by region
  and tier.
- **Market development funds**: budgets per tier, claims and approvals.
- **Partner scorecards and NPS.**

## Money flows

### Direct customer
Platform invoices the customer at list price → payment through `pkg/payment`.

### Agent referral (platform bills)
1. The visitor arrives through `?ref=CODE` or `/r/CODE`. The attribution is
   stored in a first-party cookie (window set by the program, e.g. 60 days,
   last touch by default). A code typed at signup also counts.
2. On signup the customer's **attribution** is fixed: agent, program, source.
3. Each paid customer invoice creates a **commission** in the ledger:
   `percent` or `flat`, for `first_payment`, `recurring N months` or
   `lifetime`, per plan and per tier. Its state is `pending`.
4. After the **hold period** (refund window) it becomes `approved`. A refund
   or chargeback before that **voids** it. One after it creates a **clawback**
   (negative entry), netted against the next payout.
5. Approved balance ≥ threshold → into a **payout batch**.

### Reseller, `platform_bills`
Like an agent, but the reseller also manages the customer: creates them,
orders subscriptions, has delegated access. The platform invoices the customer
at list price (or at a price the reseller is allowed to set within limits). The
reseller earns `list − partner cost` as margin, recorded in the ledger like
commission.

### Reseller, `partner_bills` (two-tier buy/sell, CSP/3CX style)
1. The reseller orders a subscription for their customer at **partner cost**
   (price list for their tier).
2. The platform sends the reseller **one consolidated invoice per billing
   period**, with a line per customer subscription, proration included.
   Prepaid, card on file or **credit limit** with payment terms (net 15/30).
3. The reseller sets **their own price** for the customer. The module issues
   reseller → customer invoices, collected through **the reseller's own payment
   gateway** (a `pkg/payments` gateway set up in their partner panel). The
   platform never touches that money. White-label branding is applied to
   these invoices later.
4. Reseller overdue past the grace period → reseller **suspended** (no new
   orders). Customers keep service for a configurable grace period, then get
   suspended or offered a move to direct billing.

### Distributor → reseller
The same as `partner_bills`, one level up. The platform invoices the
distributor at distributor cost. The distributor keeps price lists for its
resellers and invoices them. The resellers invoice customers. Each issuer has
its own **invoice number sequence** and tax details.

## Changing partner mid-way

Modelled on CSP partner transfers:

1. **Request**: the customer chooses *Change partner* in their billing page
   (or *go direct*), or the new partner sends a transfer request.
2. **Consent**: the customer must accept. The old partner is notified and
   can't block it, but can raise a dispute for the super admin, e.g. for
   unpaid invoices.
3. **Effective date**: the **next renewal** by default. Super admin can allow
   *immediate*, with proration split between the two partners.
4. **On the effective date**:
   - The old partner-of-record period is closed and a new one opened.
   - Commissions/margin stop for the old partner and start for the new one.
     Under `partner_bills`, the subscription moves to the new partner's
     consolidated invoice at their tier's cost.
   - The old partner's delegated access is revoked. The new partner has to be
     granted access separately.
   - Invoices already issued stay with whoever issued them. Debts don't move.
5. Every step is in the audit log and in the transfer record visible to
   all three parties.

A partner leaving the program goes through the same flow in bulk, with the
platform (direct) or another partner as the target.

## Delegated admin access (GDAP-style)

A partner asks for access with a **role** (from the customer panel's roles)
and a **duration** (≤ max set by super admin, e.g. 90 days). The customer
approves in their billing page. Partner users then *open* the customer's panel
through gofilament impersonation, as a **delegated session**: restricted to
that role, a banner shows "Acting as partner X", and every action is audited
with both identities. The customer can revoke at any time. Access is revoked
automatically on expiry or partner change.

## Payouts

- **Payout accounts** per partner: `manual` (bank details shown to staff,
  marked paid by hand), `stripe_connect` (Express account onboarding link,
  KYC status from webhooks) or `paypal_payouts` (email/payer id).
- **Batches**: super admin creates one from approved balances ≥ the threshold,
  reviews and approves it. Manual items are marked paid. Automated items
  are sent through the payout driver and reconciled from webhooks
  (`paid`, `failed` → the balance is restored, the partner is notified).
- **Statements**: a monthly PDF per partner (commissions, clawbacks, payouts).
- Tax forms and identity documents stay with Stripe/PayPal. We only keep their status.

## Where the code goes

### golaravel (released first, then gofilament bumps to it, as always)

1. **`pkg/features` plan layer** (the deferred Phase 5a):
   `value = tenant override ?? plan value ?? default`. A tenant's plan is set
   by a resolver the app provides.
2. **`pkg/ledger`**: double-entry accounts and transactions, idempotency
   keys, balances per account and currency, SQL store (SQLite/MySQL/Postgres
   like `pkg/payment`).
3. **`pkg/invoice`**: issuers with their own number sequences, invoices and
   lines, tax rates (inclusive/exclusive, reverse charge note), credit notes,
   status machine, templ-rendered HTML/PDF, SQL store.
4. **Payouts (money out)** in `pkg/payment`. See *Payouts in golaravel* below.

These are generic: any golaravel app can use them without partners.

### Sandbox first, then go live (payments and payouts)

Payment code lives in golaravel so that it is written and fixed **once**:
a fix in a golaravel driver reaches every gofilament app on the next bump.
To keep that promise, every app must be able to run its whole money flow
against the gateways' **sandboxes** first, then switch to live keys without
changing code.

**What golaravel has today:** each gateway has a `Mode` (`test` or `live`,
default `test`). Drivers pick the sandbox API from it (PayPal, PayHere,
Tamara), and payments and subscriptions record the mode they ran in.

**Gaps, closed in Phase 0:**

1. **Two key sets per gateway.** A gateway keeps `test` and `live`
   credentials (and webhook secrets) side by side, both encrypted and
   write-only. Switching mode doesn't wipe the other set, so going back to
   the sandbox to debug takes one click. Existing single-set gateways migrate
   their settings into the set matching their current mode.
2. **Key/mode mismatch detection.** Each driver can check a key before
   saving it (`KeyChecker`). Examples: Stripe `sk_test_`/`pk_test_` vs
   `sk_live_`, a PayPal token request against the other environment failing,
   or a PayHere merchant id not known to the sandbox. Live keys in the test
   set, or the reverse, are refused with a clear message.
3. **Go-live checklist** before a gateway can be switched to `live`, shown in
   gofilament and available as `Manager.ReadyForLive(gatewayID)`:
   - the live keys are filled in and pass **Test connection**;
   - the webhook URL is registered, and a signed webhook was received in
     test mode (or a *Send test webhook* round-trip succeeded where the
     gateway offers one);
   - at least one sandbox payment reached `paid` and was refunded, plus a
     subscription charge and a payout if the gateway is used for them;
   - the app's public URL is HTTPS (callbacks and redirects).

   Staff with the right permission can override an item, with a reason that
   goes in the audit log.
4. **Environment guard.** Outside production (`APP_ENV`), live mode is
   refused unless `PAYMENT_ALLOW_LIVE=true`. In production, a gateway left in
   test mode shows a warning on the gateways screen and at startup in the log.
5. **Test data stays apart.** Every payment, subscription, saved card,
   payout, ledger entry and invoice carries its mode. Lists default to the
   current mode with a toggle. Dashboards, MRR, commissions and partner
   statements count **live only**. Test invoices use their own number
   sequence (`TEST-…`), so going live doesn't leave gaps in the live
   numbering. A **Clear test data** action deletes test-mode records only.
6. **Visible test mode.** Checkout and payment pages show a "Test mode, no
   real money" banner. gofilament panels show a *Test mode* badge in the
   top bar while any enabled gateway is in test mode. The Flutter admin
   does the same from `/api/schema`.
7. **Sandbox helpers in the panel.** Each driver can describe its sandbox
   (`SandboxInfo`): where to get sandbox keys, its test cards and accounts
   (Stripe `4242…`, decline and 3-D Secure cards, PayPal sandbox buyers,
   PayHere test cards), and how to point webhooks at a local machine
   (Stripe CLI, a tunnel). The gateway form shows it while the gateway is
   in test mode.
8. **Scenario test gateway.** The built-in test gateway gets named
   scenarios: success, decline, insufficient funds, 3-D Secure challenge,
   delayed webhook, duplicate webhook, refund fails, subscription renewal
   fails, payout returned. Apps can then test every path with no account
   anywhere, in CI too.
9. **Driver conformance suite** (`payment/paymenttest`). This is how a driver
   "never goes wrong": one suite every driver must pass, covering checkout,
   callback verification, capture, refund, recurring, webhooks (valid,
   forged, replayed, out of order) and payouts:
   - **always** against recorded sandbox HTTP fixtures, so it runs offline
     in CI on every commit;
   - **optionally** against the real sandboxes when the driver's
     `*_SANDBOX_*` env keys are set, in a nightly CI job. A gateway changing
     its API shows up there before an app hits it, and the fixtures are
     re-recorded from that run.

   Third-party drivers can run the same suite.

**Payouts follow the same rules from day one**: Stripe Connect test mode,
the PayPal Payouts sandbox, the test driver's payout scenarios, two key
sets, the checklist (a sandbox payout reached `paid` and a returned one was
handled), and test-mode separation in the ledger.

**In the SaaS module**: the super admin can run the whole platform in test
mode (plans, subscriptions, invoices, commissions, payouts) before launch.
Each reseller's own gateway (`partner_bills`) goes through the same
sandbox → checklist → live steps in their partner panel.

### Payments per tenant (Shopify-style apps)

Take a Shopify-like app built on gofilament. The platform is multi-tenant,
and **two kinds of money** run through it at once:

- the **platform's own billing**: merchants pay the platform for their plan,
  through the *platform's* gateways;
- **each store's checkout**: shoppers pay the merchant, through *that
  merchant's own* gateways and keys (their Stripe, their PayHere), in their
  own test or live mode.

The partner program has the same need: a `partner_bills` reseller collects
from their customers through their own gateway.

**Today this doesn't work.** golaravel's `pkg/payment` has no tenant
concept. Gateways, payments, subscriptions and saved cards are global, and so
is the webhook route (`/payments/webhooks/{gateway}`). Every store admin would
see and use the same gateways. gofilament's `pkg/payments` resources aren't
scoped either. So this is a change in golaravel, done in Phase 0 together
with the two key sets (both change the same tables).

**Design**

1. **Owner scope on every payment record.** Gateways, payments,
   subscriptions, saved methods, payout accounts, payouts, batches and
   history get a `tenant_id`. `""` means the **platform** scope. Existing
   rows migrate to the platform scope, so current single-tenant apps keep
   working unchanged.
2. **Scope comes from the context and fails closed**, like `pkg/privacy` and
   `pkg/features`:
   - with tenancy on, `Manager` reads and writes only the tenant in the
     context (`privacy.WithTenantID`); no tenant → `privacy.ErrTenantMissing`;
   - the platform scope is chosen explicitly with `payment.ForPlatform(ctx)`,
     never by accident;
   - every lookup by id also checks the scope, so tenant A can't load,
     refund, capture or charge tenant B's payment or saved card by guessing
     an id.
3. **Webhooks and returns resolve the tenant from the record, not the
   request.** Gateway ids become unguessable (ULIDs), and the webhook URL
   stays `/payments/webhooks/{gateway}`. The manager loads the gateway,
   takes its tenant, verifies the signature with *that tenant's* secret, and
   only then touches that tenant's payments. Return URLs work the same way
   from the payment id. A forged or misrouted webhook can't cross tenants.
4. **Per-tenant URLs.** The return, cancel and webhook URLs a driver sends to
   the gateway use the tenant's own base URL (custom domain or subdomain,
   from gofilament `TenantDomainScoping`) through a `BaseURLFor(tenant)`
   resolver. Shoppers stay on the store's domain.
5. **Everything else is per tenant too**: the two key sets, test/live mode,
   the go-live checklist, the test-mode banner, *Clear test data*, and the
   environment guard. One store going live doesn't affect another, and a
   store can test in the sandbox while others are live.
6. **The platform decides what a tenant may use.** Which drivers a tenant
   may enable, and how many gateways it may have, are features
   (`payments.drivers`, `payments.max_gateways`), so a plan can allow them,
   for example PayPal only on Pro. Driver registration stays global (code);
   only the configured gateways are per tenant.
7. **Platform fees (optional, later in Phase 0b).** Shopify-style apps often
   take a cut of each sale. Two ways, both on the payout work:
   - **Connected gateway**: the store onboards to the platform's Stripe
     Connect (like Shopify Payments). Charges are made on the store's
     connected account with an `application_fee`, so the fee is taken
     automatically.
   - **Own gateway**: the store uses its own keys, and the platform bills
     the fee afterwards as usage on the store's platform invoice
     (Phase 1 metered billing).
8. **Isolation is tested.** The conformance suite gets a tenant suite: two
   tenants with the same driver and different keys. Each tenant's webhook
   only verifies with its own secret. Cross-tenant ids return *not found*
   (never *forbidden*, which would leak that the id exists). Platform-scope
   records are invisible to tenants, and the reverse.

**In gofilament `pkg/payments`**
- On a tenant panel, the Payment Gateways, Payments, Subscriptions, Saved
  Payment Methods and payout resources are **scoped to the panel's tenant**
  automatically. A store admin sets up their own Stripe there.
- On the central (super admin) panel, they list **all tenants** with a Tenant
  column and filter, in a support view: statuses, totals, go-live state,
  *Sync*. **No secrets**, and actions with money (refund, capture, payout)
  only where the super admin is explicitly allowed to take them.
- The platform's own gateways (scope `""`) are managed on the central panel only.

### Payouts in golaravel

Today `pkg/payment` only moves money **in**: payments, recurring billing,
saved cards and refunds. Paying partners needs money **out**, and any
golaravel app could use it on its own: marketplaces paying sellers, platforms
paying drivers, refunds to a bank account. So payouts are built as a full
golaravel feature, beside payments and with the same shape: a `Manager`,
drivers, a SQL store, HTTP routes and webhooks.

**Concepts**

| Type | Meaning |
|---|---|
| `Recipient` | Who gets paid: the app's own reference (`owner_type`, `owner_id`), country, currency, email. |
| `PayoutAccount` | A recipient's account at one driver: `stripe_connect` account id, PayPal email/payer id, or bank details for manual payouts (encrypted with the manager's `Encrypter`, shown masked). Status: `pending_onboarding`, `pending_verification`, `active`, `restricted`, `disabled`, with the gateway's "requirements due" list. |
| `Payout` | One amount to one account: amount, currency, reference, idempotency key, metadata. Status: `pending → processing → paid`, or `failed`, `canceled` or `returned` (bank bounced it after `paid`). Holds the gateway fee and the gateway reference. |
| `PayoutBatch` | Many payouts submitted together, e.g. PayPal's batch payouts. Sums per status. |
| `PayoutEvent` | History row for every status change and webhook, like payment history. |

**Driver interface** (optional capabilities, the way `Preapprover` and `Charger` are today):

```go
type Payouter interface {
    CreateAccount(ctx, *Recipient, AccountRequest) (*GatewayAccount, error)
    AccountStatus(ctx, *PayoutAccount) (*GatewayAccount, error)
    SendPayout(ctx, *Payout, *PayoutAccount) (*GatewayPayout, error)
    PayoutStatus(ctx, *Payout) (*GatewayPayout, error)
}
type Onboarder interface {   // hosted KYC/onboarding page
    OnboardingLink(ctx, *PayoutAccount, returnURL, refreshURL string) (string, error)
}
type BatchPayouter interface { SendBatch(ctx, *PayoutBatch, []*Payout) error }
type PayoutCanceler interface { CancelPayout(ctx, *Payout) error }
```

**Drivers**

| Driver | How | Notes |
|---|---|---|
| `stripe` | Stripe Connect Express accounts. A **transfer** to the connected account, after which Stripe pays it out to their bank on its schedule. | Onboarding link, `account.updated`, `transfer.*` and `payout.*` webhooks. Needs the platform's Connect to be enabled. |
| `paypal` | PayPal Payouts API (batch), to an email or PayPal ID | `PAYMENT.PAYOUTSBATCH.*` and `PAYMENT.PAYOUTS-ITEM.*` webhooks. Unclaimed items are returned after 30 days → `returned`. |
| `manual` | No API. Staff transfer the money by bank, cash or cheque and mark the payout `paid` with a reference. | The fallback for regions the gateways don't cover (e.g. Sri Lanka bank transfers, since PayHere has no payout API). |
| test gateway | Deterministic outcomes chosen by amount or metadata | For tests and demos |

Third-party drivers (Wise, Payoneer, a local bank's bulk-transfer file)
register the same way payment drivers do today.

**Manager behaviour**
- `Send` is **idempotent** on the idempotency key, so retrying never pays twice.
- Status changes are checked against a transition table, as subscriptions are.
- Webhooks are verified per driver, recorded and applied in order. Replays and
  out-of-order events are harmless.
- A scheduled `SyncPending` job polls payouts that are stuck in `processing`.
- The manager fires events (`PayoutPaid`, `PayoutFailed`, `PayoutReturned`,
  `AccountUpdated`) that apps listen to. `gofilament-saas` uses them to post
  the ledger entries, restore a partner's balance when a payout fails, and
  notify the partner.
- Limits: a minimum amount per driver and currency, and an optional
  per-recipient daily cap, to limit the damage from a bug or a compromised
  admin account.
- Every send is attributed to the user who approved it, for the audit log.

**HTTP**: `POST /payouts/webhooks/{gateway}`, plus onboarding return and
refresh routes that update the account status and redirect back to the app.

**gofilament `pkg/payments`** gets the admin side, as for payments:
- a **Payout Accounts** resource (status, requirements due, *Send onboarding
  link*, *Sync*);
- a **Payouts** resource (filters, History tab, *Retry*, *Cancel*, *Mark paid*
  for manual payouts, *Sync*);
- a **Payout Batches** resource;
- a navigation badge for failed payouts.

**Docs**: `docs/payouts.md` in golaravel and a *Payouts* section in gofilament's
DOCUMENTATION.md, including what each gateway needs enabled on the
merchant's side (Stripe Connect activation, PayPal Payouts approval).

### gofilament core (small changes only)

- **Delegated sessions**: impersonation into another panel's tenant with a
  restricted role, an expiry, a banner and dual-identity audit.
- **Cross-panel links**: a panel can link to a record in another panel (for
  example "open this customer's partner").
- Anything the module needs that turns out to be generic: hooks, a panel
  kind for the schema/Flutter.

### `gofilament-saas` (new repo `hmmdlthf/gofilament-saas`, module `github.com/golaravel/gofilament-saas` with a replace, like golaravel)

```
saas/         plans, prices, customers (tenant link), subscriptions, proration,
              dunning, customer invoices, SuperAdminPanel, CustomerBilling
partners/     partners, users, tiers, price lists, relations & partner-of-record
              history, transfers, delegated access requests, PartnerPanel, AgentPanel
referrals/    links/codes, attribution cookie middleware, signup hook
commissions/  programs & rules, accrual from paid invoices, hold, clawback
payouts/      payout accounts, batches, statements, driver reconciliation
store/        store interfaces + SQL implementations and migrations
```

The storage follows `pkg/payment`: interfaces plus SQL stores, so the app can
use any Ent schema of its own and isn't forced to adopt ours.

## Phases

Each phase ends with tests (SQLite, MySQL, Postgres), docs and a release.

| # | Phase | Repo | Delivers |
|---|---|---|---|
| 0 | Sandbox, go-live & per-tenant payments | golaravel + gofilament `pkg/payments` | tenant scope on all payment records (platform scope `""` for existing data), webhooks and returns resolved from the record, per-tenant base URLs, driver limits as features, tenant-scoped and central views in `pkg/payments`, tenant isolation suite; two key sets per gateway, key/mode checks, go-live checklist, environment guard, test data separation and clearing, test-mode banners and badge, sandbox info per driver, scenario test gateway, driver conformance suite (fixtures in CI, real sandboxes nightly) for all existing drivers. **Done first**: 0a and 0b build on it. |
| 0a | Foundations | golaravel | features plan layer, `pkg/ledger`, `pkg/invoice`. Release, bump gofilament. |
| 0b | Payouts (money out) | golaravel + gofilament `pkg/payments` | payout manager, store, webhooks, `manual` and test drivers, then `stripe` Connect and `paypal` Payouts; admin resources for accounts, payouts, batches. Release golaravel, bump gofilament, release gofilament. Independent of 0a, so it can run in parallel. |
| 1 | SaaS billing core | gofilament-saas (+ gofilament) | plans & prices → features, customer subscriptions on `pkg/payment`, proration, dunning, customer invoices, super admin panel, customer billing page |
| 2 | Partner lifecycle + agents | gofilament-saas | the lifecycle shared by all kinds: applications (open or invite), review queue, onboarding checklist, versioned agreements with acceptance records, tiers with scheduled evaluation and overrides. Then for agents: agent panel, links/codes, attribution, programs & commission rules, hold/clawback, statements, **manual** payouts |
| 3 | Resellers, `platform_bills` | gofilament-saas | reseller application form, checklist, agreement and tiers (discount by sales) on the Phase 2 lifecycle, partner panel, customer invitation & consent, ordering for customers, margin in ledger |
| 4 | Resellers `partner_bills` + distributors | gofilament-saas | price lists, consolidated partner invoices, credit limits & suspension, reseller's own prices/gateway/invoices, distributor → reseller tier |
| 5 | Partner change & delegated access | gofilament core + saas | transfer workflow with consent/disputes/proration, delegated sessions |
| 6 | Automated partner payouts | gofilament-saas | wire partners to golaravel payouts (from 0b): onboarding from the partner and agent panels, batches sent through the drivers, ledger postings from payout events |
| 7 | White-label | gofilament core + saas | partner brand (logo, colours, domain via `TenantDomainScoping`, email sender, invoice template) |
| 8 | Demo & Flutter polish | all | demo app with all four panels, Flutter screens that need more than CRUD (share referral link, payout onboarding) |

Phases 2 and 3 are independent after 1, so they can run in parallel.

## Edge cases to cover in tests

- Refund after a commission was paid → clawback, negative balance carried
  forward, never paid out below zero.
- Plan change mid-period → prorated invoice lines and prorated commission.
- Trial → paid conversion: attribution kept from the trial signup.
- Self-referral (agent refers their own email, card or tenant) → blocked or flagged.
- Customer referred by an agent later signs with a reseller → reseller becomes partner of record, agent commission stops, logged.
- Partner suspended or terminated with customers still active.
- Currency: prices per currency, and a partner's price list in its own currency (no FX conversion in v1).
- Webhooks replayed or out of order → idempotent ledger postings.
- Every money operation in the audit log, and no hard deletes on ledger, invoice or payout rows.

## Open questions (don't block Phase 0)

1. Usage-based (metered) pricing as well as per-seat/flat, or later?
2. Which tax rules matter first (VAT reverse charge, Sri Lanka VAT, US sales tax via a provider)?
3. Which tier criteria matter most for your first programs (revenue, customer count, certification)? All are planned; this sets which ship first.
4. Repo/module name: `gofilament-saas` OK?
