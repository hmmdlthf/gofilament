package filament_test

import (
	"context"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
	"github.com/hmmdlthf/golaravel/pkg/guide"
)

type saleRow struct{ ID, Customer string }

// detailsPanel is a panel whose screens hold data that must not reach the AI.
func detailsPanel() *filament.Panel {
	sales := filament.NewResource[saleRow]("sales").ModelName("Sale").PluralModelName("Sales").
		NavigationGroup("Money").
		Tabs(filament.Tab("Open").KeyName("open")).
		OnCreate(func(*filament.Context, map[string]any) error { return nil }).
		Table(func(t *tables.Table[saleRow]) *tables.Table[saleRow] {
			return t.Columns(
				tables.TextColumn[saleRow]("customer").Label("Customer"),
				tables.TextColumn[saleRow]("total").Label("Total"),
			).Actions(tables.Action[saleRow]("refund").Label("Refund"))
		}).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("customer").Label("Customer").Required().Default("SECRET-default"),
				forms.Select("kind").Label("Kind").Options(map[string]string{"r": "Retail"}),
				forms.Select("cashier").Label("Cashier").OptionsUsing(func(context.Context) []forms.Option {
					return []forms.Option{{Value: "1", Label: "SECRET-person"}}
				}),
			)
		})
	return filament.NewPanel("shop").Path("/shop").Resources(sales).Widgets(
		widgets.NewStatsOverviewWidget(func(*filament.Context) []widgets.Stat {
			return []widgets.Stat{*widgets.NewStat("Sales today", "SECRET-900").Description("SECRET-up")}
		}),
		widgets.NewChartWidget("Orders per day", widgets.ChartTypeLine),
		widgets.NewTableWidget("Top customers").Columns(widgets.TableWidgetColumn{Name: "name", Label: "Name"}),
	)
}

func TestGuideDetails(t *testing.T) {
	p := detailsPanel()
	ctx := filament.GuideTestContext(p)
	get := func(key string) string {
		t.Helper()
		for _, s := range filament.GuideScreens(p) {
			if s.Key == key {
				out := filament.GuideDetails(ctx, guide.Viewer{}, s)
				if strings.Contains(out, "SECRET") {
					t.Errorf("%s gives away data:\n%s", key, out)
				}
				return out
			}
		}
		t.Fatalf("no screen %q", key)
		return ""
	}
	for key, want := range map[string][]string{
		"shop.dashboard":           {"Widgets:", "- stats: Sales today", `- line chart "Orders per day"`, `- table "Top customers": Name`},
		"shop.resources.sales":     {"Menu: Money > Sales", "Columns: Customer, Total", "Tabs: Open", "Actions on a row: Refund", "New records: yes"},
		"shop.resources.sales.new": {"Form fields:", "- Customer (required)", "- Kind: Retail", "- Cashier"},
	} {
		got := get(key)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s lacks %q:\n%s", key, w, got)
			}
		}
	}

	// A screen the user may not open, and no signed-in user: nothing.
	other := guide.Screen{Key: "admin.dashboard", Path: "/admin/", Panel: "admin"}
	if got := filament.GuideDetails(ctx, guide.Viewer{}, other); got != "" {
		t.Errorf("another panel's screen = %q", got)
	}
	if got := filament.GuideDetails(context.Background(), guide.Viewer{}, filament.GuideScreens(p)[0]); got != "" {
		t.Errorf("without a panel context = %q", got)
	}
}
