package filament

import (
	"encoding/base64"
	"errors"
	"strings"

	"github.com/golaravel/gofilament/pkg/infolists"
)

// errNoAudio answers every audio miss alike (unknown record, record the user
// may not open, unknown name, empty source), so a probe learns nothing.
var errNoAudio = errors.New("recording not found")

// AudioFor loads id with the user's own Find (rights included) and returns
// the source of the infolist entry or audio column called name. index picks
// the item of a repeatable entry and is ignored otherwise.
func (r *BaseResource[T]) AudioFor(ctx *Context, id, name string, index int) (src, mime string, err error) {
	withSelf(ctx)
	rec, err := r.InvokeFind(ctx, id)
	if err != nil {
		return "", "", errNoAudio
	}
	if r.infolistBuilder != nil {
		if a, ok := infolists.FindAudio(r.buildInfolist(rec), name); ok {
			src, mime = a.AudioSource(ctx.GoContext(), rec, index)
			if src == "" {
				return "", "", errNoAudio
			}
			return src, mime, nil
		}
	}
	if typed, ok := rec.(T); ok {
		if tbl := r.table(ctx); tbl != nil {
			if sm, found := tbl.AudioColumns(typed)[name]; found && sm[0] != "" {
				return sm[0], sm[1], nil
			}
		}
	}
	return "", "", errNoAudio
}

// decodeDataURI decodes a base64 data: URI into its bytes and declared MIME
// type. Anything else, including bad base64, is not ok.
func decodeDataURI(uri string) (data []byte, mime string, ok bool) {
	head, payload, found := strings.Cut(strings.TrimPrefix(uri, "data:"), ",")
	if !found || !strings.HasSuffix(head, ";base64") {
		return nil, "", false
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, "", false
	}
	mime, _, _ = strings.Cut(strings.TrimSuffix(head, ";base64"), ";")
	return data, mime, true
}
