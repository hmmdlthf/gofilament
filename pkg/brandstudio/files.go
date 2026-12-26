package brandstudio

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/artwork"
	"github.com/hmmdlthf/golaravel/pkg/auth/signed"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
)

// purpose keeps the links apart from others signed with the same key.
const purpose = "brandstudio-files"

// file is something to download.
type file struct {
	id, label, about string
	mime, ext        string
	make             func(d Design, b brandkit.Business) ([]byte, error)
}

func pages(d Design, b brandkit.Business) ([]*artwork.Page, error) {
	if d.Group == GroupSeal {
		p, err := d.Seal.Draw(b)
		return []*artwork.Page{p}, err
	}
	if d.Group == GroupMarketing {
		if d.Advert.Upload != "" {
			p := uploadPage(d)
			return []*artwork.Page{p}, p.Err()
		}
		p, err := d.Advert.Draw(b, d.item)
		return []*artwork.Page{p}, err
	}
	return d.Paper.Draw(b)
}

func first(save func(p *artwork.Page) ([]byte, error)) func(Design, brandkit.Business) ([]byte, error) {
	return func(d Design, b brandkit.Business) ([]byte, error) {
		p, err := pages(d, b)
		if err != nil {
			return nil, err
		}
		return save(p[0])
	}
}

func pdf(bleed float64) func(Design, brandkit.Business) ([]byte, error) {
	return func(d Design, b brandkit.Business) ([]byte, error) {
		p, err := pages(d, b)
		if err != nil {
			return nil, err
		}
		return artwork.PDF(artwork.PDFOptions{Title: d.Name, Bleed: bleed}, p...)
	}
}

func picture(dpi float64) func(Design, brandkit.Business) ([]byte, error) {
	return first(func(p *artwork.Page) ([]byte, error) { return p.PNG(dpi) })
}

var printFile = file{"print", "For a print shop", "PDF with 3 mm extra around the edge to cut off", "application/pdf", "pdf", pdf(brandkit.Bleed)}

func files(d Design) []file {
	switch {
	case d.Group == GroupMarketing:
		return advertFiles(d)
	case d.Group == GroupSeal:
		return []file{
			{"svg", "For the stamp maker", "SVG drawing in the real size, sharp at any size", "image/svg+xml", "svg", first((*artwork.Page).SVG)},
			{"pdf", "To print", "PDF in the real size", "application/pdf", "pdf", pdf(0)},
			{"png", "For documents", "Picture with a clear background, to place on a document", "image/png", "png", picture(600)},
		}
	case d.Paper.Kind == brandkit.Card:
		return []file{printFile,
			{"sheet", "To print yourself", "PDF with as many cards as fit on an A4, with marks to cut along", "application/pdf", "pdf", func(d Design, b brandkit.Business) ([]byte, error) {
				p, err := pages(d, b)
				if err != nil {
					return nil, err
				}
				return artwork.PDF(artwork.PDFOptions{Title: d.Name}, brandkit.CardSheet(p[0], p[1])...)
			}},
			{"png", "To send", "Picture of the front", "image/png", "png", picture(300)},
		}
	case d.Paper.Kind == brandkit.Letterhead:
		return []file{
			{"docx", "To write letters", "Word file with the letterhead behind the text", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx", first(brandkit.LetterheadDOCX)},
			{"pdf", "To print yourself", "PDF in A4", "application/pdf", "pdf", pdf(0)},
			printFile,
		}
	case d.Paper.Kind == brandkit.Envelope:
		return []file{printFile, {"pdf", "To print yourself", "PDF in the size of the envelope (DL)", "application/pdf", "pdf", pdf(0)}}
	}
	return nil // a signature is copied from the page
}

// link opens the page with the files of a design. user is who asked for it.
func (s *Studio) link(d Design, user string) string {
	return s.sign.URL(s.cfg.FilesURL, purpose, d.ID, s.cfg.LinkTTL, url.Values{"a": {d.Owner}, "g": {d.Group}, "u": {user}})
}

var filePage = template.Must(template.New("").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#f4f4f5;--card:#fff;--text:#18181b;--soft:#52525b;--line:#e4e4e7}
@media(prefers-color-scheme:dark){:root{--bg:#18181b;--card:#27272a;--text:#fafafa;--soft:#a1a1aa;--line:#3f3f46}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:16px/1.5 system-ui,sans-serif}
main{max-width:640px;margin:0 auto;padding:24px 16px 48px}h1{font-size:22px;margin:0 0 16px}
.show{background:#fff;color:#1f2937;border:1px solid var(--line);border-radius:12px;padding:24px;display:flex;flex-wrap:wrap;gap:16px;justify-content:center;overflow:auto}
.show img{max-width:100%;max-height:420px}.paper img{border:1px solid #e4e4e7}
a.file,button{display:block;width:100%;text-align:left;margin-top:12px;padding:14px 16px;background:var(--card);border:1px solid var(--line);border-radius:12px;color:var(--text);text-decoration:none;font:inherit;cursor:pointer}
a.file:hover,button:hover{border-color:var(--soft)}a.file:focus-visible,button:focus-visible{outline:2px solid #2563eb;outline-offset:2px}
small{display:block;color:var(--soft);font-size:14px}p{color:var(--soft)}
</style></head><body><main><h1>{{.Title}}</h1>
{{if .Message}}<p>{{.Message}}</p>{{end}}
{{if .Pictures}}<div class="show{{if .Paper}} paper{{end}}">{{range .Pictures}}<img src="{{.}}" alt="{{$.Title}}">{{end}}</div>{{end}}
{{if .Signature}}<div class="show" id="signature">{{.Signature}}</div>
<button id="copy" type="button">Copy the signature<small>Then paste it in the signature settings of your email program, such as Gmail or Outlook</small></button>
<script nonce="{{.Nonce}}">
document.getElementById('copy').onclick=function(){
  var r=document.createRange(),s=getSelection(),b=this;r.selectNodeContents(document.getElementById('signature'));
  s.removeAllRanges();s.addRange(r);
  b.firstChild.textContent=document.execCommand('copy')?'Copied':'Press Ctrl+C or ⌘C to copy';
};
</script>{{end}}
{{range .Files}}<a class="file" href="{{.URL}}">{{.Label}}<small>{{.About}}</small></a>{{end}}
</main></body></html>`))

type pageFile struct{ URL, Label, About string }

type pageData struct {
	Title, Message, Nonce string
	Paper                 bool
	Pictures              []template.URL
	Signature             template.HTML
	Files                 []pageFile
}

func dataURI(png []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// ServeHTTP serves the page with a design's files, and the files. Links to
// it are signed and name the account, so it needs no signed-in user.
func (s *Studio) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("X-Content-Type-Options", "nosniff")

	// f chooses among the files of the same design, so it isn't signed
	query := r.URL.Query()
	want := query.Get("f")
	query.Del("f")
	claims, err := s.sign.Verify(query.Encode(), purpose)
	if err != nil {
		msg := "This link is not valid."
		if errors.Is(err, signed.ErrExpired) {
			msg = "This link has expired. Go back to the design and choose Download again."
		}
		s.page(w, http.StatusForbidden, pageData{Title: "Download", Message: msg})
		return
	}
	d, b, err := s.open(r, claims)
	if err != nil {
		if errors.Is(err, ErrNoItem) {
			s.page(w, http.StatusNotFound, pageData{Title: d.Name, Message: ErrNoItem.Error() + "."})
			return
		}
		if !errors.Is(err, ErrNotFound) {
			slog.ErrorContext(r.Context(), "brand studio download", "design", claims.Subject, "error", err)
			s.page(w, http.StatusInternalServerError, pageData{Title: "Download", Message: "This didn't work. Please try again."})
			return
		}
		s.page(w, http.StatusNotFound, pageData{Title: "Download", Message: "This design no longer exists."})
		return
	}
	event := Event{Owner: d.Owner, Group: d.Group, DesignID: d.ID, Name: d.Name, Action: Downloaded, By: claims.Params.Get("u")}
	list := files(d)
	if want == "" {
		data, err := s.show(d, b, list, r.URL.RawQuery)
		if err != nil {
			s.page(w, http.StatusUnprocessableEntity, pageData{Title: d.Name, Message: words(err)})
			return
		}
		s.page(w, http.StatusOK, data)
		return
	}
	for _, f := range list {
		if f.id != want {
			continue
		}
		data, err := f.make(d, b)
		if err != nil {
			s.page(w, http.StatusUnprocessableEntity, pageData{Title: d.Name, Message: words(err)})
			return
		}
		// a file nobody knows about must not leave
		event.Detail = f.label + " (" + strings.ToUpper(f.ext) + ")"
		if err := s.cfg.Store.Record(r.Context(), event); err != nil {
			slog.ErrorContext(r.Context(), "brand studio history", "error", err)
			s.page(w, http.StatusInternalServerError, pageData{Title: d.Name, Message: "This didn't work. Please try again."})
			return
		}
		if err := s.shown(r.Context(), d); err != nil { // only the reminder about a new price is lost
			slog.ErrorContext(r.Context(), "brand studio price", "error", err)
		}
		name := fileName(d.Name) + "." + f.ext
		h.Set("Content-Type", f.mime)
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiName(name), url.PathEscape(name)))
		h.Set("Content-Length", fmt.Sprint(len(data)))
		_, _ = w.Write(data)
		return
	}
	s.page(w, http.StatusNotFound, pageData{Title: d.Name, Message: "There is no such file."})
}

func (s *Studio) open(r *http.Request, c *signed.Claims) (Design, brandkit.Business, error) {
	owner := c.Params.Get("a")
	d, err := s.cfg.Store.Find(r.Context(), owner, c.Params.Get("g"), c.Subject)
	if err != nil {
		return d, brandkit.Business{}, err
	}
	b, err := s.cfg.Business(r.Context(), owner)
	if err == nil {
		err = s.load(r.Context(), &d)
	}
	return d, b, err
}

func (s *Studio) show(d Design, b brandkit.Business, list []file, query string) (pageData, error) {
	data := pageData{Title: d.Name, Paper: d.Group != GroupSeal}
	if d.Group == GroupPaper && d.Paper.Kind == brandkit.Signature {
		sig, err := d.Paper.SignatureHTML(b)
		data.Signature = template.HTML(sig) // #nosec G203 -- brandkit escapes every value
		return data, err
	}
	drawn, err := pages(d, b)
	if err != nil {
		return data, err
	}
	for _, p := range drawn {
		png, err := p.PreviewPNG(900)
		if err != nil {
			return data, err
		}
		data.Pictures = append(data.Pictures, template.URL(dataURI(png))) // #nosec G203 -- a picture drawn here
	}
	for _, f := range list {
		data.Files = append(data.Files, pageFile{"?" + query + "&f=" + f.id, f.label, f.about})
	}
	return data, nil
}

func (s *Studio) page(w http.ResponseWriter, status int, data pageData) {
	data.Nonce = newID()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src data: https: http:; style-src 'unsafe-inline'; script-src 'nonce-"+data.Nonce+"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	var b bytes.Buffer
	if err := filePage.Execute(&b, data); err != nil {
		http.Error(w, "This didn't work. Please try again.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}

// words are what to tell the user about a drawing that failed.
func words(err error) string {
	var bad *brandkit.FieldError
	if errors.As(err, &bad) {
		return bad.Problem + "."
	}
	return "This could not be drawn. Open the design and save it again."
}

func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, s)
	return strings.Trim(s, " .-")
}

func asciiName(s string) string {
	return strings.Map(func(r rune) rune {
		if r > '~' {
			return '_'
		}
		return r
	}, s)
}
