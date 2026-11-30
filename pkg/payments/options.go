package payments

import (
	"context"

	"github.com/golaravel/golaravel/pkg/payment"
	"github.com/golaravel/golaravel/pkg/privacy"
)

// Option configures the payment resources.
type Option func(*options)

type options struct {
	scope func(context.Context) context.Context
	all   bool
	money bool
}

func newOptions(opts []Option) *options {
	o := &options{scope: func(ctx context.Context) context.Context { return ctx }, money: true}
	for _, fn := range opts {
		fn(o)
	}
	return o
}

// ctx scopes a request's context for the payment manager.
func (o *options) ctx(ctx context.Context) context.Context { return o.scope(ctx) }

// Platform makes the resources manage the platform's own gateways and
// payments (payment.ForPlatform), for a central panel whose requests carry
// no tenant. Without an option the resources work in the panel's tenant, so
// on a tenant panel each tenant sets up its own gateways.
func Platform() Option {
	return func(o *options) { o.scope = payment.ForPlatform }
}

// AllTenants makes the resources a support view over every tenant's
// gateways and payments (privacy.WithBypassTenancy), with a Tenant column.
// Gateways can't be added or edited from it, secrets are never shown, and
// actions that move money (refund, capture, void, charge, cancel) are left
// out unless AllowMoneyActions is given too.
func AllTenants() Option {
	return func(o *options) {
		o.scope, o.all, o.money = privacy.WithBypassTenancy, true, false
	}
}

// AllowMoneyActions keeps refund, capture, void and cancel actions on an
// AllTenants view.
func AllowMoneyActions() Option {
	return func(o *options) { o.money = true }
}
