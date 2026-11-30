package payments_test

import (
	"context"
	"strings"
	"testing"

	"github.com/golaravel/golaravel/pkg/payment"
	"github.com/golaravel/golaravel/pkg/privacy"
)

func TestPayoutScreens(t *testing.T) {
	app, m := newApp(t)
	ctx := context.Background()
	if err := m.SaveGateway(ctx, &payment.GatewayConfig{ID: "bank", Driver: "manual_payout", Name: "Bank transfer", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.SaveGateway(ctx, &payment.GatewayConfig{ID: "test", Driver: "test", Name: "Test", Enabled: true,
		Settings: map[string]string{"signing_secret": "s"}}); err != nil {
		t.Fatal(err)
	}

	// the form shows each payout driver's own fields
	code, out := call(t, app, "GET", "payout-accounts/form", nil)
	form := jsonOf(out)
	if code != 200 || !strings.Contains(form, `"name":"manual_payout__account_number"`) || !strings.Contains(form, `"name":"paypal__receiver"`) ||
		!strings.Contains(form, `"visible_when":{"field":"driver","values":["manual_payout"]}`) {
		t.Fatalf("account form: %d %s", code, form)
	}

	// open a bank account; the number is masked from then on
	if code, out = call(t, app, "POST", "payout-accounts", map[string]any{"driver": "test", "gateway_id": "bank",
		"recipient__name": "Reseller A"}); code != 422 {
		t.Fatalf("driver and gateway disagree: %d %v", code, out)
	}
	code, out = call(t, app, "POST", "payout-accounts", map[string]any{"driver": "manual_payout", "gateway_id": "bank",
		"recipient__name": "Reseller A", "recipient__owner_type": "partner", "recipient__owner_id": "7",
		"manual_payout__account_holder": "Reseller A (Pvt) Ltd", "manual_payout__bank_name": "HNB",
		"manual_payout__account_number": "001234567890"})
	if code >= 300 {
		t.Fatalf("create account: %d %v", code, out)
	}
	accts, _, _ := m.PayoutAccounts(ctx, payment.PayoutAccountQuery{})
	if len(accts) != 1 || accts[0].Recipient.OwnerID != "7" {
		t.Fatalf("accounts %+v", accts)
	}
	acct := accts[0]
	_, out = call(t, app, "GET", "payout-accounts/"+acct.ID, nil)
	if s := jsonOf(out); strings.Contains(s, "001234567890") || !strings.Contains(s, "7890") {
		t.Fatalf("account view shows the number: %s", s)
	}

	// send a payout from the panel; the approver is recorded
	if code, out = call(t, app, "POST", "payouts", map[string]any{"account_id": acct.ID, "amount": "abc", "currency": "LKR"}); code != 422 {
		t.Fatalf("bad amount: %d %v", code, out)
	}
	if code, out = call(t, app, "POST", "payouts", map[string]any{"account_id": acct.ID, "amount": "6000.00", "currency": "LKR",
		"reference": "March commission", "key": "stmt:2026-03:7"}); code >= 300 {
		t.Fatalf("send: %d %v", code, out)
	}
	if code, out = call(t, app, "POST", "payouts", map[string]any{"account_id": acct.ID, "amount": "10.00", "currency": "LKR",
		"key": "stmt:2026-03:7"}); code != 422 || !strings.Contains(jsonOf(out), "key") {
		t.Fatalf("reused key: %d %v", code, out)
	}
	list, _, _ := m.Payouts(ctx, payment.PayoutQuery{})
	if len(list) != 1 || list[0].Amount != 600000 || list[0].ApprovedBy == "" || list[0].Status != payment.PayoutProcessing {
		t.Fatalf("payouts %+v", list)
	}
	p := list[0]
	_, out = call(t, app, "GET", "payouts", nil)
	if s := jsonOf(out); !strings.Contains(s, "Reseller A") || !strings.Contains(s, "LKR 6,000.00") {
		t.Fatalf("list: %s", s)
	}
	if code, out = call(t, app, "POST", "payouts/"+p.ID+"/actions/mark_paid", map[string]any{"reference": "HNB-1"}); code != 200 {
		t.Fatalf("mark paid: %d %v", code, out)
	}
	if got, _ := m.Payout(ctx, p.ID); got.Status != payment.PayoutPaid || got.GatewayRef != "HNB-1" {
		t.Fatalf("after mark paid %+v", got)
	}
	_, out = call(t, app, "GET", "payouts/"+p.ID+"/relations/history", nil)
	if s := jsonOf(out); !strings.Contains(s, "marked_paid") {
		t.Fatalf("history: %s", s)
	}

	// a failed payout through the test gateway can be retried
	testAcct, err := m.CreatePayoutAccount(ctx, "test", payment.PayoutAccountRequest{Recipient: payment.Recipient{Name: "Agent"}})
	if err != nil {
		t.Fatal(err)
	}
	failed, _ := m.SendPayout(ctx, payment.PayoutRequest{AccountID: testAcct.ID, Amount: 913, Currency: "USD"})
	if failed.Status != payment.PayoutFailed {
		t.Fatalf("expected a failure: %s", failed.Status)
	}
	_, out = call(t, app, "GET", "payouts", nil)
	if s := jsonOf(out); !strings.Contains(s, "Failed") {
		t.Fatalf("list lacks the failure: %s", s)
	}
	if code, out = call(t, app, "POST", "payouts/"+failed.ID+"/actions/retry", nil); code != 200 {
		t.Fatalf("retry: %d %v", code, out)
	}
	if got, _ := m.Payout(ctx, failed.ID); got.Attempts != 2 {
		t.Fatalf("retry attempts %d", got.Attempts)
	}
	if code, _ = call(t, app, "POST", "payouts/"+failed.ID+"/actions/mark_paid", map[string]any{"reference": "x"}); code == 200 {
		t.Fatal("marked a gateway payout paid by hand")
	}

	// a batch is approved from the panel
	b, err := m.CreatePayoutBatch(ctx, "bank", []payment.PayoutRequest{{AccountID: acct.ID, Amount: 1000, Currency: "LKR", Key: "b1"}}, "April", "app")
	if err != nil {
		t.Fatal(err)
	}
	draft, _, _ := m.Payouts(ctx, payment.PayoutQuery{BatchID: b.ID})
	if code, _ = call(t, app, "POST", "payouts/"+draft[0].ID+"/actions/mark_paid", map[string]any{"reference": "x"}); code == 200 {
		t.Fatal("marked a payout of an unapproved batch paid")
	}
	_, out = call(t, app, "GET", "payout-batches", nil)
	if s := jsonOf(out); !strings.Contains(s, "April") || !strings.Contains(s, "LKR 10.00") {
		t.Fatalf("batches: %s", s)
	}
	if code, out = call(t, app, "POST", "payout-batches/"+b.ID+"/actions/send", nil); code != 200 {
		t.Fatalf("send batch: %d %v", code, out)
	}
	if got, _ := m.PayoutBatch(ctx, b.ID); got.Status != payment.BatchSubmitted || got.ApprovedBy == "" {
		t.Fatalf("batch after send %+v", got)
	}
	_, out = call(t, app, "GET", "payout-batches/"+b.ID+"/relations/payouts", nil)
	if s := jsonOf(out); !strings.Contains(s, "Processing") {
		t.Fatalf("batch payouts: %s", s)
	}
}

func TestPayoutScreensPerTenant(t *testing.T) {
	app, m := tenantApp(t)
	acme := privacy.WithTenantID(context.Background(), "acme")
	if code, out := panelCall(t, app, "shop", "acme", "POST", "payment-gateways", map[string]any{
		"driver": "manual_payout", "name": "Bank", "mode": "test", "enabled": true}); code >= 300 {
		t.Fatalf("gateway: %d %v", code, out)
	}
	gs, _ := m.GatewayConfigs(acme)
	a, err := m.CreatePayoutAccount(acme, gs[0].ID, payment.PayoutAccountRequest{Details: map[string]string{"account_holder": "x", "notes": "cash"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.SendPayout(acme, payment.PayoutRequest{AccountID: a.ID, Amount: 100, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	if _, out := panelCall(t, app, "shop", "globex", "GET", "payouts", nil); strings.Contains(jsonOf(out), p.ID) {
		t.Fatal("globex sees acme's payout")
	}
	if code, _ := panelCall(t, app, "shop", "globex", "POST", "payouts/"+p.ID+"/actions/mark_paid", map[string]any{"reference": "x"}); code == 200 {
		t.Fatal("globex settled acme's payout")
	}
	if _, out := panelCall(t, app, "support", "", "GET", "payouts", nil); !strings.Contains(jsonOf(out), p.ID) {
		t.Fatal("the support view misses acme's payout")
	}
	if code, _ := panelCall(t, app, "support", "", "POST", "payouts/"+p.ID+"/actions/mark_paid", map[string]any{"reference": "x"}); code == 200 {
		t.Fatal("the support view moved money")
	}
	if code, _ := panelCall(t, app, "support", "", "POST", "payouts", map[string]any{"account_id": a.ID, "amount": "1", "currency": "USD"}); code < 400 {
		t.Fatal("the support view sent a payout")
	}
	if code, out := panelCall(t, app, "shop", "acme", "POST", "payouts/"+p.ID+"/actions/mark_paid", map[string]any{"reference": "T-1"}); code != 200 {
		t.Fatalf("acme settles its own payout: %d %v", code, out)
	}
}
