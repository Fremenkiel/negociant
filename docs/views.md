# Views

This document describes the UI templates in `ui/html`. For each view, it gives the suggested route, the template names, and the data that the template reads. The router, the handlers, and the view models are not part of the UI. You write them.

## Folder layout

```
ui/
  efs.go               embeds html/ and static/ (same as stdout.me)
  html/
    layouts/           "base" (the HTML document), "nav" (top bar, sidebar) and "tabbar"
    components/        shared parts: icons, status pill, usage panel, error, toast
    pages/             one file per page: "content" + the fragments of that page
  static/              CSS, JavaScript, icons, manifest, service worker
```

A page file defines `content` and the fragments that htmx swaps on that page. The fragments stay in the same file as the page, so you read one file to understand one view. This follows the htmx essays on template fragments and on locality of behaviour.

## Rendering

Every page file defines a template called `content`. Go templates have one namespace per template set, so two page files cannot be in the same set. Clone the shared templates once per page file at startup:

```go
func NewRenderer() *Renderer {
	shared := template.Must(template.New("").ParseFS(ui.Files,
		"html/layouts/*.html", "html/components/*.html"))

	pages, _ := fs.Glob(ui.Files, "html/pages/*.html")
	sets := map[string]*template.Template{}
	for _, p := range pages {
		name := strings.TrimSuffix(path.Base(p), ".html")
		sets[name] = template.Must(template.Must(shared.Clone()).ParseFS(ui.Files, p))
	}
	return &Renderer{pages: sets}
}

// Page renders the full document. Fragment renders one block of the same page file.
func (r *Renderer) Page(w io.Writer, page string, data any) error {
	return r.pages[page].ExecuteTemplate(w, "base", data)
}
func (r *Renderer) Fragment(w io.Writer, page, block string, data any) error {
	return r.pages[page].ExecuteTemplate(w, block, data)
}
```

## Full page or fragment

The `<body>` has `hx-boost="true"`, so links and forms load through htmx. A boosted request needs the full page. Use this rule in each handler:

1. If the `HX-Request` header is not set, render the full page.
2. If the `HX-Boosted` header is set, render the full page.
3. In all other cases, render the fragment that the element targets. The `HX-Target` header gives the target id.

Every partial swap also has `hx-select` with the id of its target. htmx then takes only that element from the response. Because of this, a full page response also works for a partial swap, and the fragment is an optimization. The one exception is the email and phone row endpoints, which must return only the row.

htmx attributes are inherited by child elements. For this reason, a polling element never wraps a link or a button. It is a hidden sibling element. If a child element must not use an inherited `hx-select`, give it its own `hx-select`.

Every URL that htmx pushes to the history (`hx-push-url`) must also work as a full page. A user can reload it or open it in a new tab. The base layout sets `historyRestoreAsHxRequest` to `false`, so a history restore always asks for the full page.

## Navigation

The navigation has four fixed destinations: Home (`/`), Inbox, Library and Settings. On a phone they are in a bottom bar, and Capture is a round button above it. From 768 px wide, a sidebar replaces the bottom bar. The sidebar has the logo, a Capture button, Home, Inbox, the Library section, and Settings at the bottom.

The data types are not navigation items. They come from `.Nav.Collections`, which the sidebar lists under Library and the Library page shows as cards. To add a data type:

1. Add an item to `.Nav.Collections` and to `.Collections` on the Library page.
2. Add a kind to `.Kinds` on the Capture page.
3. If the type needs its own icon, add a case to `icon-collection` in `components/icons.html`.
4. If the type needs its own capture form, add a template and a case in `capture-panel`. Without one, the generic form is used.

This layout follows the Shopify and Stripe dashboards (fixed core items, object types grouped in one section) and Nielsen Norman Group research (keep up to four main destinations visible on a phone).

## Data that every page reads

| Field | Type | Use |
|---|---|---|
| `.Page.Title` | string | The `<title>` prefix |
| `.Nav.Active` | string | The active destination: `overview`, `inbox`, `library`, `capture`, `settings`. A collection page uses `library` |
| `.Nav.Collection` | string | On a collection page, the key of that collection (for example `contacts`). Else empty |
| `.Nav.Collections` | list | Every data type: `.Key`, `.Label`, `.Href`, `.Count`. The sidebar lists them under Library |
| `.Nav.ReviewCount` | int | The badge on Inbox, in the sidebar and in the bottom bar |
| `.CSRFToken` | string | Sent in the `X-CSRF-Token` header by htmx, and as the `csrf_token` form field without JavaScript |
| `.Flash` | struct, optional | A toast on a full page load: `.Kind` (`success`, `error`, `info`), `.Message` |
| `.Errors` | `map[string]string` | Validation messages by field name. Use a map, not a struct, and never leave it as a nil interface |

## Shared data shapes

A job (one uploaded file in the queue):

| Field | Type | Values |
|---|---|---|
| `.ID` | string | |
| `.FileName` | string | |
| `.FileType` | string | `image`, `pdf`, `sheet` (selects the icon) |
| `.Kind` | string | The capture kind, for example `contact` or `product` |
| `.Status` | string | `queued`, `processing`, `review`, `completed`, `failed` |
| `.CreatedAt` | string | Preformatted, for example `11:42` |
| `.Error` | string | Empty unless the job failed |

The usage panel reads `.Usage.Model`, `.Usage.RequestsToday`, and `.Usage.EstimatedCost` (a preformatted string, for example `$0.006`).

## Pages

### Overview: `GET /` → `overview.html`

| Fragment | Target | Data |
|---|---|---|
| `stats` | `#stats` | `.Stats.ToReview`, `.Stats.Contacts`, `.Stats.Products`, `.Stats.JobsToday` |

The page also reads `.Jobs` (the recent jobs, without polling) and `.Usage`.

### Inbox: `GET /inbox?status=` → `inbox.html`

| Fragment | Target | Data |
|---|---|---|
| `queue` | `#queue` | `.Filter` (empty string or a status), `.Jobs` |
| `queue-item` | `#job-{id}` | One job |

The page also reads `.ReviewCount` and `.Usage`.

A job in the `queued` or `processing` state has a hidden element that requests `GET /jobs/{id}/status` every 2 seconds. The response replaces the row. Return the `queue-item` fragment. To stop the polling, return a row with a final status, or return HTTP status 286. When the review count changes, append the `review-count-oob` fragment from `nav.html` to the response.

### Library: `GET /library` → `library.html`

The page reads `.Collections`: `.Key`, `.Label`, `.Href`, `.Count`, `.Description`, `.UpdatedAt`. You can pass the same list as `.Nav.Collections`. Set `.Nav.Active` to `library` and `.Nav.Collection` to an empty string.

### Capture: `GET /capture?kind=` → `capture.html`

| Fragment | Target | Data |
|---|---|---|
| `capture-panel` | `#capture` | `.Kinds`, `.Kind`, `.Form.Context`, `.Form.Supplier`, `.Suppliers` ([]string), `.Errors` |
| `capture-contact` | | Called by `capture-panel` for the kind `contact` |
| `capture-product` | | Called by `capture-panel` for the kind `product` |
| `capture-generic` | | Called by `capture-panel` for any other kind: `files` and `context` |

`.Kinds` is the list of kinds the user can capture: `.Key` and `.Label`. The page shows them as a row of chips. The row scrolls when there are many kinds.

All forms send `POST /jobs` as `multipart/form-data`:

| Form field | Contact form | Products form |
|---|---|---|
| `kind` | `contact` | `product` |
| `image` | One image (camera on a phone) | |
| `files` | | One or more PDF, XLSX, CSV or image files |
| `attachments` | Zero or more documents | |
| `context` | Free text | Free text |
| `supplier` | | Free text, with suggestions from `.Suppliers` |

If the upload succeeds, send the response header `HX-Location: /jobs/{id}`. Without JavaScript, send a 303 redirect to the same URL. If validation fails, send status 422 with the `capture-panel` fragment and the `.Errors` map. `ui/static/scripts/app.js` lets htmx swap 422 responses.

### Job review: `GET /jobs/{id}` → `job.html`

The page shows one of three states, by `.Job.Status`:

| Status | What the page shows |
|---|---|
| `queued`, `processing` | A waiting panel. A hidden element requests `GET /jobs/{id}` every 2 seconds and swaps in `#job`. When the status changes, the new `#job` has no poller, so the polling stops |
| `review`, `failed` | The review form. `.Job.Kind` selects the contact fields or the product fields |
| `completed` | The same form, read only, and a link to `.Job.ResultURL` |

| Fragment | Target | Data |
|---|---|---|
| `job` | `#job` | The whole job. The poll selects it from the full page |
| `job-form` | `#job-form` | `.Job`, `.Errors`, `.CSRFToken` |
| `contact-fields` | | Called by `job-form` for a contact job |
| `product-fields` | | Called by `job-form` for a product job |
| `duplicate-panel` | | `.Job.Duplicate` |
| `field-options` | | A string: the selected catalogue field |
| `email-row` | `#email-rows` | A string. Return it from `GET /jobs/rows/email` with an empty string |
| `phone-row` | `#phone-rows` | A string. Return it from `GET /jobs/rows/phone` with an empty string |

`.Job` has the job fields above, and these fields for every kind:

| Field | Content |
|---|---|
| `.ImageURL` | The source image. Empty shows a placeholder icon |
| `.Context` | The text that the user wrote at capture |
| `.Attachments` | `.Name`, `.Size` (preformatted) |
| `.ResultURL` | For a completed job: the contact page or the catalogue |
| `.Meta` | `.Model`, `.PromptVersion`, `.SchemaVersion`, `.SourceHash`, `.Tokens`, `.Cost`, `.Duration` |

A contact job also has these fields:

| Field | Content |
|---|---|
| `.Contact` | `.FirstName`, `.LastName`, `.Company`, `.JobTitle`, `.Emails` ([]string), `.PhoneNumbers` ([]string), `.Website`, `.Address`, `.Notes` |
| `.Duplicate` | Nil when there is no match. Else `.ID`, `.Name`, `.Company`, `.Email`, `.Reason` |

A product job also has these fields:

| Field | Content |
|---|---|
| `.Supplier` | The supplier name |
| `.Mapping` | One item per column in the file: `.Source` (the column name), `.Field` (the catalogue field), `.Sample` (a value from the first row) |
| `.Summary` | `.Rows`, `.New`, `.Changed`, `.Unchanged` |
| `.Products` | A preview of the rows, not all of them: `.Producer`, `.Name`, `.Vintage`, `.Volume`, `.NetPrice`, `.OldPrice`, `.Currency`, `.Change` (`new`, `changed` or `unchanged`) |

The catalogue fields are `ignore`, `supplier_sku`, `producer`, `product_name`, `vintage`, `volume`, `net_price`, and `case_quantity`. To change the list, edit `field-options` in `job.html`.

The actions are plain forms, so they work without JavaScript:

| Action | Request | Fields |
|---|---|---|
| Save a contact | `POST /jobs/{id}` | The contact fields. `emails` and `phone_numbers` repeat. `merge_into` is empty (create a new contact) or the id of the existing contact |
| Import products | `POST /jobs/{id}` | `supplier`, and one `map.<column name>` field per column |
| Preview a mapping | `POST /jobs/{id}/preview` | The same fields as the import. Return the `job-form` fragment with the new rows |
| Retry | `POST /jobs/{id}/retry` | `csrf_token` |
| Discard | `POST /jobs/{id}/discard` | `csrf_token`. htmx asks the user to confirm first |

If validation fails, send status 422 with the `job-form` fragment. If the save succeeds, send `HX-Location` to the result or to the inbox, and append the `toast` fragment.

### Contacts: `GET /contacts?q=` → `contacts.html`

Set `.Nav.Active` to `library` and `.Nav.Collection` to `contacts`. The contact page uses the same values.

| Fragment | Target | Data |
|---|---|---|
| `contact-list` | `#contact-list` | `.Query`, `.Contacts` |
| `contact-row` | | One contact: `.ID`, `.Name`, `.Initials`, `.Company`, `.JobTitle`, `.Email` |

The page also reads `.Total`. The search field sends a request 300 ms after the user stops typing.

### Contact: `GET /contacts/{id}` → `contact.html`

The page reads `.Contact`. It has the contact fields above, and `.ID`, `.Name`, `.Initials`, `.ImageURL`, `.CreatedAt`, and `.Jobs`.

`.Contact.Sync` has `.Provider`, `.Status` (`synced`, `pending` or `failed`), and `.SyncedAt`.

The Sync button sends `POST /contacts/{id}/sync`. Return the full page. htmx selects `#sync-panel` from it.

### Catalogue: `GET /catalogue?q=` → `catalogue.html`

Set `.Nav.Active` to `library` and `.Nav.Collection` to `products`.

| Fragment | Target | Data |
|---|---|---|
| `product-table` | `#product-table` | `.Query`, `.Products` |

A product has `.ID`, `.Producer`, `.Name` (the cuvée), `.Vintage`, `.Volume`, `.NetPrice`, `.Currency`, `.Supplier`. The page also reads `.Total`.

### Settings: `GET /settings` → `settings.html`

The page reads `.Settings`, `.Usage`, and `.Errors`.

`.Settings` has `.Model`, `.Models` ([]string), `.PromptVersion`, and `.SchemaVersion`. It also has `.Provider` (`google` or `carddav`), `.GoogleAccount`, and `.CardDAVURL`.

The form sends `POST /settings` with `model`, `provider`, and `carddav_url`. Return the full page and append the `toast` fragment. htmx selects `#main` from it.

## Shared fragments

| Fragment | File | Data | Use |
|---|---|---|---|
| `review-count-oob` | `layouts/nav.html` | int | Append to a response to update both Inbox badges |
| `toast` | `components/toast.html` | `.Kind`, `.Message` | Append to a response to show a message |
| `error` | `components/error.html` | `.Code`, `.Message`, `.Help` | An error block |
| `field-error` | `components/error.html` | string | One validation message below a field |
| `status-pill` | `components/status.html` | string | A job status |
| `usage-panel` | `components/usage.html` | `.Usage` | The model and cost box |

## Static files

Serve `ui/static` from the site root. These two files must be at the root:

1. `/sw.js`: the service worker can only control pages inside its own folder.
2. `/manifest.webmanifest`: send it with the content type `application/manifest+json`.

The service worker fetches the CSS, the JavaScript, and the icons from the network first. It keeps a copy for offline use, and it shows `offline.html` when a page cannot load. It never caches HTML pages or POST requests. When you add or remove a file in `SHELL`, change `VERSION` in `sw.js`.

The fonts load from Google Fonts. To make the fonts work offline, download them to `ui/static/fonts` and replace the `<link>` in `base.html`.

## Security

1. Every template uses `html/template`, which escapes all output.
2. No template puts user data inside `<script>` or `style` attributes.
3. Make sure that every POST request has a valid `X-CSRF-Token` header or `csrf_token` form field.
4. Set the session cookie with `Secure`, `HttpOnly`, and `SameSite=Lax`.
