# Signing

Everything a panel needs for signatures. The rules, the proof and the page where a document is read, printed and signed are
golaravel's [`pkg/signing`](https://github.com/hmmdlthf/golaravel/blob/master/docs/signing.md).

## A signature in a form

```go
forms.Signature("signature").Label("Your signature").Required()
```

It works in the forms of resources and of actions. Read the drawing in the save or action handler:

```go
ink, err := forms.SignatureInk(in["signature"]) // a small PNG of only the ink, nil when nobody signed
```

The box is built into the Flutter admin. A component of your own named `signature` replaces it, and `InkPad` with an
`InkController` is the box alone, for screens of your own. The web panel shows a signature but doesn't take one.

For a countersignature in an action, `panelsigning.SignFields()` are the fields (name, position, drawing) and
`panelsigning.Signed(ctx, data)` is the signature they give.

## A document to read, print and sign

Mount a `signing.Site` and open it from a row or a record page:

```go
tables.Action[*Contract]("sign").Label("Read and sign").
	URL(func(c *Contract) string { return site.Link(baseURL, signing.Ref{ID: c.ID}, time.Hour) }).
	RefreshOnReturn()
```

## The form of a document

```go
import panelsigning "github.com/golaravel/gofilament/pkg/signing"

forms.TextInput("title").Required(),
forms.Textarea("body").Rows(24).Required(),
panelsigning.Editor{AI: provider, Marks: []string{"partner.name"}}.Field("ask"), // "Change with AI"
panelsigning.RuleField("signing"), // the signer chooses, only on the screen, only on paper
```

- **Change with AI** replaces only the passages that the user's wish is about. The user sees what changed, can undo it, and
  has to save. Give a provider that charges or limits its use, with a timeout of a few minutes.
- **Copy a prompt for your own AI** is always there, also without a provider.
- Leave the `ask` field out of what you save.
