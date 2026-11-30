// Package payments puts golaravel's payment gateways (pkg/payment) in a
// panel:
//
//   - "Payment Gateways": configure any installed driver (Stripe, PayHere,
//     OnePay, Tabby, Tamara, the test gateway or your own plugin). The form
//     shows the selected driver's own settings, keeps secrets write-only, and
//     each gateway has a "Test connection" action and shows its webhook URL.
//
//   - "Payments": every payment, with filters by status, gateway and mode, its
//     history, and Refund / Capture / Void / Sync actions where the gateway
//     supports them.
//
//   - "Subscriptions": gateway-run and saved-card subscriptions with their
//     period payments and history, and Retry / Sync / Cancel actions.
//
//   - "Saved Payment Methods": cards customers saved for later charges,
//     with Revoke.
//
//   - "Payout Accounts", "Payouts" and "Payout Batches": money out through
//     Stripe Connect, PayPal Payouts or manual transfers, with onboarding
//     links, Mark paid / Retry / Cancel / Sync, and batch approval.
//
//     payments.Register(panel, mgr)
//
// The resources are returned too, so access can be narrowed like any other
// resource (CanViewAny, AuthorizeWithGate, Policy, ...).
package payments

import (
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/payment"
)

// Group is the navigation group both resources go in.
var Group = "Payments"

// Resources are the payment and payout resources.
type Resources struct {
	Gateways      *filament.BaseResource[*GatewayRow]
	Payments      *filament.BaseResource[*PaymentRow]
	Subscriptions *filament.BaseResource[*SubscriptionRow]
	Methods       *filament.BaseResource[*MethodRow]
	// Payouts
	PayoutAccounts *filament.BaseResource[*PayoutAccountRow]
	Payouts        *filament.BaseResource[*PayoutRow]
	PayoutBatches  *filament.BaseResource[*PayoutBatchRow]
}

// Register adds the gateway, payment, subscription, saved payment method
// and payout resources to a panel.
//
// With a payment manager that keeps payments per tenant (Options.Tenancy),
// the resources work in the panel's tenant: on a tenant panel each tenant
// sets up its own gateways. On a central panel pass Platform() for the
// platform's own gateways, or AllTenants() for a support view of every
// tenant's.
func Register(p *filament.Panel, m *payment.Manager, opts ...Option) Resources {
	r := Resources{Gateways: GatewaysResource(m, opts...), Payments: PaymentsResource(m, opts...),
		Subscriptions: SubscriptionsResource(m, opts...), Methods: MethodsResource(m, opts...),
		PayoutAccounts: PayoutAccountsResource(m, opts...), Payouts: PayoutsResource(m, opts...),
		PayoutBatches: PayoutBatchesResource(m, opts...)}
	p.Resource(r.Gateways).Resource(r.Payments).Resource(r.Subscriptions).Resource(r.Methods).
		Resource(r.PayoutAccounts).Resource(r.Payouts).Resource(r.PayoutBatches)
	return r
}
