package infolists

import (
	"fmt"

	"github.com/hmmdlthf/golaravel/pkg/customdomain"
)

// DomainSetupDef tells the user which DNS records connect their own domain.
type DomainSetupDef struct {
	setup func(record any) (domain string, records []customdomain.Record)
	after string
}

// DomainSetup shows, step by step, how to connect a customer's own domain:
// where to add the DNS records, and each record with copy buttons. setup gives
// the record's domain and what to create (customdomain.Config.Records); no
// records hides the entry, e.g. once the domain is connected. Pair it with
// BaseResource.ViewAfterCreate, so the steps open when a domain is added.
func DomainSetup(setup func(record any) (domain string, records []customdomain.Record)) *DomainSetupDef {
	return &DomainSetupDef{setup: setup, after: "Come back here and choose Verify."}
}

// Then replaces the last step, which says how to have the records checked.
func (e *DomainSetupDef) Then(step string) *DomainSetupDef {
	e.after = step
	return e
}

func (e *DomainSetupDef) GetName() string { return "domain_setup" }

type domainSetup struct{ Records []customdomain.Record }

// section is the entry built from the ordinary ones, or nil when hidden.
func (e *DomainSetupDef) section(record any) (*SectionComponent, domainSetup) {
	domain, records := e.setup(record)
	if len(records) == 0 {
		return nil, domainSetup{}
	}
	zone := customdomain.Zone(domain)
	steps := fmt.Sprintf("1. Sign in where you manage %s: usually the company you bought it from, or Cloudflare if you moved it there.\n"+
		"2. Open its DNS settings and add the %d records below. If a record for %s is already there (A, AAAA or CNAME), replace it.\n"+
		"3. %s DNS changes usually show within minutes, but can take a few hours.\n\n"+
		"Some providers want the full name: add .%s after the name shown here. On Cloudflare, set the record to \"DNS only\" (grey cloud).",
		zone, len(records), domain, e.after, zone)
	return Section("Connect " + domain).Description(steps).Schema(
		recordsEntry().Schema(
			TextEntry("Type").Label("Type").Weight("bold"),
			TextEntry("Purpose").Label("What it does"),
			TextEntry("Host").Label("Name (or Host)").Copyable(),
			TextEntry("Value").Label("Value (or Points to)").Copyable(),
		),
	), domainSetup{Records: records}
}

func (e *DomainSetupDef) Render(record any) string {
	s, data := e.section(record)
	if s == nil {
		return ""
	}
	return s.Render(data)
}

func (e *DomainSetupDef) APIData(ac APIContext, record any) (map[string]any, bool) {
	s, data := e.section(record)
	if s == nil {
		return nil, false
	}
	m, ok := s.APIData(ac, data)
	m["name"] = e.GetName()
	return m, ok
}

func recordsEntry() *RepeatableEntryDef {
	e := RepeatableEntry("Records").Columns(2)
	e.Label("DNS records to add")
	return e
}
