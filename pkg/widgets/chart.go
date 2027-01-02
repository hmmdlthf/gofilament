package widgets

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
)

type ChartType string

const (
	ChartTypeLine      ChartType = "line"
	ChartTypeBar       ChartType = "bar"
	ChartTypePie       ChartType = "pie"
	ChartTypeDoughnut  ChartType = "doughnut"
	ChartTypePolarArea ChartType = "polarArea"
	ChartTypeRadar     ChartType = "radar"
)

// Value formats for chart axes and tooltips.
const (
	FormatNumber  = "number"
	FormatMoney   = "money"
	FormatPercent = "percent"
)

// ChartDataset represents an individual dataset line or bar series.
type ChartDataset struct {
	Label string `json:"label"`
	// Type draws this dataset as "bar" or "line" on a line or bar chart, so
	// one chart can mix bars (e.g. income, expenses) and a line (net).
	Type            string    `json:"type,omitempty"`
	Data            []float64 `json:"data"`
	BackgroundColor string    `json:"backgroundColor,omitempty"`
	BorderColor     string    `json:"borderColor,omitempty"`
	Fill            bool      `json:"fill,omitempty"`
	Tension         float64   `json:"tension,omitempty"`
}

// ChartData represents data passed into Chart.js or REST API.
type ChartData struct {
	Labels   []string       `json:"labels"`
	Datasets []ChartDataset `json:"datasets"`
}

// ChartWidget renders interactive Chart.js graphs with dynamic filter scopes and drilldowns.
type ChartWidget struct {
	BaseWidget
	heading          string
	description      string
	describe         func(ctx *filament.Context) string
	chartType        ChartType
	maxHeight        int
	dataFunc         func(ctx *filament.Context, filter string) ChartData
	filterPeriod     map[string]string
	defaultFilter    string
	drilldownPattern string
	enableDateRange  bool
	filterOrder      []string
	valueFormat      string
	currency         string
	currencyFor      func(ctx *filament.Context) string
}

// NewChartWidget initializes a new ChartWidget with a heading and chart type.
func NewChartWidget(heading string, chartType ChartType) *ChartWidget {
	w := &ChartWidget{
		heading:      heading,
		chartType:    chartType,
		maxHeight:    300,
		filterPeriod: make(map[string]string),
	}
	w.columnSpan = 2
	return w
}

func (w *ChartWidget) WidgetID(id string) *ChartWidget {
	w.id = id
	return w
}

func (w *ChartWidget) Heading(h string) *ChartWidget {
	w.heading = h
	return w
}

func (w *ChartWidget) Description(d string) *ChartWidget {
	w.description = d
	return w
}

// DescriptionUsing writes the line under the heading for each request, such as
// what is chosen above the dashboard. It takes the place of Description.
func (w *ChartWidget) DescriptionUsing(fn func(ctx *filament.Context) string) *ChartWidget {
	w.describe = fn
	return w
}

func (w *ChartWidget) descriptionFor(ctx *filament.Context) string {
	if w.describe != nil {
		return w.describe(ctx)
	}
	return w.description
}

func (w *ChartWidget) MaxHeight(h int) *ChartWidget {
	w.maxHeight = h
	return w
}

func (w *ChartWidget) Type(t ChartType) *ChartWidget {
	w.chartType = t
	return w
}

func (w *ChartWidget) Data(fn func(ctx *filament.Context) ChartData) *ChartWidget {
	w.dataFunc = func(ctx *filament.Context, filter string) ChartData {
		return fn(ctx)
	}
	return w
}

func (w *ChartWidget) FilterData(fn func(ctx *filament.Context, filter string) ChartData) *ChartWidget {
	w.dataFunc = fn
	return w
}

func (w *ChartWidget) Filters(periods map[string]string) *ChartWidget {
	w.filterPeriod = periods
	return w
}

func (w *ChartWidget) DefaultFilter(df string) *ChartWidget {
	w.defaultFilter = df
	return w
}

// FilterOrder sets the order of the period buttons (by key); without it they
// are sorted by key.
func (w *ChartWidget) FilterOrder(keys ...string) *ChartWidget {
	w.filterOrder = keys
	return w
}

// ValueFormat sets how values are shown on the axis and in tooltips:
// FormatNumber (default), FormatMoney or FormatPercent.
func (w *ChartWidget) ValueFormat(format string) *ChartWidget {
	w.valueFormat = format
	return w
}

// Money shows values as amounts, with the currency code in tooltips when given.
func (w *ChartWidget) Money(currency ...string) *ChartWidget {
	w.valueFormat = FormatMoney
	if len(currency) > 0 {
		w.currency = currency[0]
	}
	return w
}

// CurrencyUsing shows values as amounts in a currency chosen for each request,
// for panels whose users have different ones. It takes the place of Money's.
func (w *ChartWidget) CurrencyUsing(fn func(ctx *filament.Context) string) *ChartWidget {
	w.valueFormat, w.currencyFor = FormatMoney, fn
	return w
}

func (w *ChartWidget) currencyOf(ctx *filament.Context) string {
	if w.currencyFor != nil {
		return w.currencyFor(ctx)
	}
	return w.currency
}

func (w *ChartWidget) Drilldown(pattern string) *ChartWidget {
	w.drilldownPattern = pattern
	return w
}

func (w *ChartWidget) DateRangePicker(enabled ...bool) *ChartWidget {
	w.enableDateRange = len(enabled) == 0 || enabled[0]
	return w
}

func (w *ChartWidget) Polling(interval string) *ChartWidget {
	w.PollingInterval(interval)
	return w
}

func (w *ChartWidget) GetHeading() string {
	return w.heading
}

func (w *ChartWidget) GetDescription() string {
	return w.description
}

func (w *ChartWidget) GetChartType() ChartType {
	return w.chartType
}

func (w *ChartWidget) GetChartTypeString() string {
	return string(w.chartType)
}

func (w *ChartWidget) GetFilters() map[string]string {
	return w.filterPeriod
}

func (w *ChartWidget) GetDefaultFilter() string {
	return w.defaultFilter
}

func (w *ChartWidget) GetDrilldownPattern() string {
	return w.drilldownPattern
}

func (w *ChartWidget) EvaluateData(ctx *filament.Context, filter string) ChartData {
	if filter == "" {
		if ctx != nil {
			filter = ctx.Query("filter")
			if filter == "" {
				filter = ctx.DefaultQuery("period", "")
			}
		}
		if filter == "" {
			filter = w.defaultFilter
		}
	}
	if w.dataFunc != nil {
		return w.dataFunc(ctx, filter)
	}
	return ChartData{
		Labels:   []string{},
		Datasets: []ChartDataset{},
	}
}

func (w *ChartWidget) EvaluateChartData(ctx *filament.Context, filter string) any {
	return w.EvaluateData(ctx, filter)
}

// orderedFilters lists the period keys in FilterOrder, then any others by key.
func (w *ChartWidget) orderedFilters() []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range w.filterOrder {
		if _, ok := w.filterPeriod[k]; ok && !seen[k] {
			out, seen[k] = append(out, k), true
		}
	}
	var rest []string
	for k := range w.filterPeriod {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

func (w *ChartWidget) WidgetType() string {
	return "chart"
}

func (w *ChartWidget) ToWidgetDTO(ctx *filament.Context) map[string]any {
	return map[string]any{
		"type":           "chart",
		"heading":        w.GetHeading(),
		"description":    w.descriptionFor(ctx),
		"chart_type":     w.GetChartTypeString(),
		"filters":        w.GetFilters(),
		"filter_order":   w.orderedFilters(),
		"default_filter": w.GetDefaultFilter(),
		"value_format":   w.valueFormat,
		"currency":       w.currencyOf(ctx),
		"max_height":     w.maxHeight,
		"drilldown_url":  w.GetDrilldownPattern(),
		"polling":        w.GetPolling(),
		"data":           w.EvaluateChartData(ctx, ""),
	}
}

func (w *ChartWidget) Render(ctx *filament.Context) string {
	chartID := "chart_dashboard_main"
	if w.id != "" {
		chartID = fmt.Sprintf("chart_%s", w.id)
	}

	activeFilter := w.defaultFilter
	if ctx != nil && ctx.Query("filter") != "" {
		activeFilter = ctx.Query("filter")
	}

	initialData := w.EvaluateData(ctx, activeFilter)
	dataJSON, _ := json.Marshal(initialData)

	basePath := "/admin"
	if ctx != nil && ctx.Panel() != nil {
		basePath = ctx.Panel().GetPath()
	}
	dataEndpoint := fmt.Sprintf("%s/widgets/%s/data", basePath, w.ID())

	// Filter Controls HTML
	var filterControls strings.Builder
	if w.enableDateRange {
		filterControls.WriteString(fmt.Sprintf(`
<div style="display: inline-flex; align-items: center; gap: 0.375rem; font-size: 0.8125rem;">
  <input type="date" id="%s_from" class="form-control" style="padding: 0.25rem 0.5rem; font-size: 0.75rem;" onchange="window.FilamentCharts && window.FilamentCharts.dateRangeChange('%s')" />
  <span style="color: var(--gf-muted);">&ndash;</span>
  <input type="date" id="%s_until" class="form-control" style="padding: 0.25rem 0.5rem; font-size: 0.75rem;" onchange="window.FilamentCharts && window.FilamentCharts.dateRangeChange('%s')" />
</div>`, chartID, chartID, chartID, chartID))
	}

	if len(w.filterPeriod) > 0 {
		filterControls.WriteString(fmt.Sprintf(`<input type="hidden" id="%s_filter" value="%s"><div class="filament-segments" role="group" aria-label="Period">`, chartID, html.EscapeString(activeFilter)))
		for _, k := range w.orderedFilters() {
			filterControls.WriteString(fmt.Sprintf(`<button type="button" value="%s" aria-pressed="%t" onclick="window.FilamentCharts && window.FilamentCharts.pick('%s', this)">%s</button>`,
				html.EscapeString(k), k == activeFilter, chartID, html.EscapeString(w.filterPeriod[k])))
		}
		filterControls.WriteString(`</div>`)
	}

	descHTML := ""
	if description := w.descriptionFor(ctx); description != "" {
		descHTML = fmt.Sprintf(`<p class="filament-card-sub">%s</p>`, html.EscapeString(description))
	}

	return fmt.Sprintf(`
<div class="filament-card chart-widget" id="widget_%s">
  <div class="filament-card-head">
    <div>
      <h3 class="filament-card-title">%s</h3>
      %s
    </div>
    <div class="filament-card-tools">
      %s
    </div>
  </div>
  <div class="chart-canvas" style="height: %dpx;">
    <canvas id="%s" role="img" aria-label="%s (%s chart)"></canvas>
  </div>
  <script type="application/json" id="%s_data">%s</script>
  <script>
  (function() {
    var chartId = '%s';
    var canvasId = '%s';
    var chartType = '%s';
    var dataEndpoint = '%s';
    var drilldownPattern = '%s';
    var polling = '%s';

    window.FilamentCharts = window.FilamentCharts || {
      instances: {},
      // the choices above the dashboard (Panel.DashboardFilters)
      chosen: function() {
        var out = '';
        new URLSearchParams(location.search).forEach(function(value, name) {
          if (name.indexOf('filter_') === 0) out += '&' + encodeURIComponent(name) + '=' + encodeURIComponent(value);
        });
        return out;
      },
      // slices without a colour of their own take one each
      paint: function(type, sets) {
        var brand = getComputedStyle(document.documentElement).getPropertyValue('--primary-600').trim() || '#d97706';
        var palette = [brand, '#475569', '#7c3aed', '#f59e0b', '#0ea5e9', '#db2777', '#0d9488', '#65a30d', '#dc2626', '#4f46e5'];
        if (!/pie|doughnut|polar/.test(type)) return sets;
        sets.forEach(function(s) {
          if (!s.backgroundColor) s.backgroundColor = (s.data || []).map(function(_, i) { return palette[i %% palette.length]; });
          if (!s.borderColor) { s.borderWidth = 0; }
        });
        return sets;
      },
      pick: function(id, btn) {
        btn.parentNode.querySelectorAll('button').forEach(function(b) { b.setAttribute('aria-pressed', b === btn ? 'true' : 'false'); });
        var el = document.getElementById(id + '_filter');
        if (el) el.value = btn.value;
        this.update(id, btn.value);
      },
      update: function(id, filter) {
        var inst = this.instances[id];
        if (!inst || !inst.endpoint) return;
        fetch(inst.endpoint + '?filter=' + encodeURIComponent(filter) + window.FilamentCharts.chosen())
          .then(function(r) { return r.json(); })
          .then((d) => {
            inst.chart.data.labels = d.labels || [];
            inst.chart.data.datasets = this.paint(inst.chart.config.type, d.datasets || []);
            inst.chart.update();
          })
          .catch(function(err) { console.error('Failed to update chart:', err); });
      },
      dateRangeChange: function(id) {
        var fromEl = document.getElementById(id + '_from');
        var untilEl = document.getElementById(id + '_until');
        var from = fromEl ? fromEl.value : '';
        var until = untilEl ? untilEl.value : '';
        var inst = this.instances[id];
        if (!inst || !inst.endpoint) return;
        fetch(inst.endpoint + '?from=' + encodeURIComponent(from) + '&until=' + encodeURIComponent(until) + window.FilamentCharts.chosen())
          .then(function(r) { return r.json(); })
          .then((d) => {
            inst.chart.data.labels = d.labels || [];
            inst.chart.data.datasets = this.paint(inst.chart.config.type, d.datasets || []);
            inst.chart.update();
          });
      }
    };

    function setupChart() {
      var canvas = document.getElementById(canvasId);
      if (!canvas) return;
      var dataScript = document.getElementById(canvasId + '_data');
      var chartData = { labels: [], datasets: [] };
      if (dataScript) {
        try { chartData = JSON.parse(dataScript.textContent); } catch(e) {}
      }

      window.FilamentCharts.paint(chartType, chartData.datasets || []);

      var chartOptions = {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: (chartData.datasets || []).length > 1 || /pie|doughnut|polar/.test(chartType), position: 'bottom', labels: { usePointStyle: true, pointStyle: 'circle', boxWidth: 8, boxHeight: 8, padding: 16 } }
        }
      };
      if (chartType === 'line' || chartType === 'bar') {
        chartOptions.interaction = { mode: 'index', intersect: false };
        chartOptions.scales = { x: { grid: { display: false }, border: { display: false }, ticks: { maxRotation: 0, autoSkipPadding: 24 } }, y: { border: { display: false }, ticks: { maxTicksLimit: 6, callback: function(v) { return typeof v === 'number' ? new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(v) : v; } } } };
        chartOptions.elements = { point: { radius: 0, hitRadius: 12, hoverRadius: 4 }, bar: { borderRadius: 4 } };
      }

      if (drilldownPattern) {
        chartOptions.onClick = function(evt, elements) {
          if (elements && elements.length > 0) {
            var elem = elements[0];
            var inst = window.FilamentCharts.instances[chartId];
            var labels = (inst && inst.chart) ? inst.chart.data.labels : chartData.labels;
            var datasets = (inst && inst.chart) ? inst.chart.data.datasets : chartData.datasets;
            var label = labels[elem.index] || '';
            var ds = datasets[elem.datasetIndex] || {};
            var val = (ds.data && ds.data[elem.index] !== undefined) ? ds.data[elem.index] : '';
            var target = drilldownPattern
              .replace(/{label}/g, encodeURIComponent(label))
              .replace(/{dataset}/g, encodeURIComponent(ds.label || ''))
              .replace(/{value}/g, encodeURIComponent(val))
              .replace(/{index}/g, elem.index);
            window.location.href = target;
          }
        };
        chartOptions.onHover = function(evt, elements) {
          canvas.style.cursor = elements && elements.length > 0 ? 'pointer' : 'default';
        };
      }

      function create() {
        if (typeof Chart !== 'undefined') {
          if (Filament.chartTheme) Filament.chartTheme();
          var chartInstance = new Chart(canvas, {
            type: chartType,
            data: chartData,
            options: chartOptions
          });
          window.FilamentCharts.instances[chartId] = { chart: chartInstance, endpoint: dataEndpoint };
        }
      }

      if (typeof Chart === 'undefined') {
        var s = document.createElement('script');
        s.src = 'https://cdn.jsdelivr.net/npm/chart.js';
        s.onload = create;
        document.head.appendChild(s);
      } else {
        create();
      }

      if (polling) {
        var ms = 10000;
        var p = polling.toLowerCase();
        if (p.endsWith('s')) ms = parseInt(p) * 1000;
        else if (p.endsWith('m')) ms = parseInt(p) * 60000;
        if (ms > 0) {
          var timer = setInterval(function() {
            // the page was swapped away (boosted navigation): stop polling
            // or waits in a tab of the panel (Panel.BrowserTabs): not now
            if (!document.getElementById(canvasId)) { if (!(window.Filament && Filament.tabs && Filament.tabs.holds(canvas))) clearInterval(timer); return; }
            var sel = document.getElementById(chartId + '_filter');
            var filter = sel ? sel.value : '';
            window.FilamentCharts.update(chartId, filter);
          }, ms);
        }
      }
    }

    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', setupChart);
    } else {
      setupChart();
    }
  })();
  </script>
</div>`,
		chartID,
		html.EscapeString(w.heading),
		descHTML,
		filterControls.String(),
		w.maxHeight,
		chartID,
		html.EscapeString(w.heading),
		w.chartType,
		chartID,
		string(dataJSON),
		chartID,
		chartID,
		w.chartType,
		dataEndpoint,
		w.drilldownPattern,
		w.polling,
	)
}
