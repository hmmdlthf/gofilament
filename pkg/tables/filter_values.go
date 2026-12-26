package tables

import (
	"net/url"
	"strings"
)

// FilterValues collects the filter_* query parameters of a list request:
// repeated values (checkbox filters) are joined with ",", and the
// filter_<name>_from / filter_<name>_to inputs of range filters become
// "<from>,<to>" under <name>, with ",filled" or ",empty" after it when
// filter_<name>_is says so (the _from / _to keys are kept too, so a
// filter that is really named "valid_from" still gets its value).
func FilterValues(q url.Values) map[string]string {
	out := map[string]string{}
	ranges := map[string][3]string{}
	for k, vs := range q {
		if !strings.HasPrefix(k, "filter_") || len(vs) == 0 {
			continue
		}
		name := strings.TrimPrefix(k, "filter_")
		switch {
		case strings.HasSuffix(name, "_from"):
			r := ranges[strings.TrimSuffix(name, "_from")]
			r[0] = strings.TrimSpace(vs[0])
			ranges[strings.TrimSuffix(name, "_from")] = r
		case strings.HasSuffix(name, "_to"):
			r := ranges[strings.TrimSuffix(name, "_to")]
			r[1] = strings.TrimSpace(vs[0])
			ranges[strings.TrimSuffix(name, "_to")] = r
		case strings.HasSuffix(name, "_is") && (vs[0] == RangeFilled || vs[0] == RangeEmpty):
			r := ranges[strings.TrimSuffix(name, "_is")]
			r[2] = vs[0]
			ranges[strings.TrimSuffix(name, "_is")] = r
		}
		var vals []string
		for _, v := range vs {
			if v = strings.TrimSpace(v); v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) > 0 {
			out[name] = strings.Join(vals, ",")
		}
	}
	for name, r := range ranges {
		if r[0] != "" || r[1] != "" || r[2] != "" {
			if _, set := out[name]; !set {
				out[name] = r[0] + "," + r[1]
				if r[2] != "" {
					out[name] += "," + r[2]
				}
			}
		}
	}
	return out
}
