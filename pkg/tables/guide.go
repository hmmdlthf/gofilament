package tables

import (
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
)

// GuidePrefix turns on walkthrough marks (data-guide, read by GoLaravel's
// guide overlay) with prefix, e.g. "list.tickets": the search input
// (<prefix>.search), the "create" header action (<prefix>.create), other
// header actions (<prefix>.header.<name>), each filter's control
// (<prefix>.filter.<name>) and the first row's actions (<prefix>.row.<name>).
// Row actions that change data straight from the link (delete, restore,
// force-delete, or any with a confirmation) are marked as commits.
func (t *Table[T]) GuidePrefix(prefix string) *Table[T] {
	t.guidePrefix = prefix
	return t
}

// guideKey is <prefix>.<rest>, or "" when marks are off or guide.js would
// refuse the key.
func (t *Table[T]) guideKey(rest string) string {
	if t.guidePrefix == "" {
		return ""
	}
	key := t.guidePrefix + "." + rest
	if !forms.ValidGuideKey(key) {
		return ""
	}
	return key
}

func (t *Table[T]) guideAttr(rest string) string {
	if key := t.guideKey(rest); key != "" {
		return ` data-guide="` + key + `"`
	}
	return ""
}

func (t *Table[T]) headerGuideAttr(name string) string {
	if name == "create" {
		return t.guideAttr("create")
	}
	return t.guideAttr("header." + name)
}

// markFilter marks a filter's control. A filter with several controls under
// one name (a list of checkboxes) stays unmarked: guide.js has no kind for it.
func (t *Table[T]) markFilter(name, out string) string {
	if strings.Count(out, `name="filter_`+name+`"`) > 1 {
		return out
	}
	if key := t.guideKey("filter." + name); key != "" {
		return forms.MarkField(out, "filter_"+name, key, false) // filter controls are named filter_<name>
	}
	return out
}

// markRowAction marks a row action's link unless a row was marked already.
func (t *Table[T]) markRowAction(a *TableAction[T], out string, markedRow bool) string {
	key := t.guideKey("row." + a.name)
	if markedRow || key == "" || !strings.HasPrefix(out, "<a ") {
		return out
	}
	attrs := ` data-guide="` + key + `"`
	if a.changesData() {
		attrs += " data-guide-commit"
	}
	return "<a" + attrs + out[2:]
}

// changesData reports whether following the action's link changes data
// without a page of its own in between: delete, restore, force-delete, or a
// link that asks for a confirmation first. A runnable action opens the
// panel's confirm page, which is not itself a change.
func (a *TableAction[T]) changesData() bool {
	if a.runner != nil && a.urlFunc == nil {
		return false
	}
	switch a.name {
	case "delete", "restore", "force-delete":
		return true
	}
	return a.requiresConfirmation
}
