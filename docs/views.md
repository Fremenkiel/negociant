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
3. If the `HX-Target` header is `main`, render the full page. htmx selects `#main` from it. `ui.Location` sends requests of this type.
4. In all other cases, render the fragment that the element targets. The `HX-Target` header gives the target id.

`ui.IsFragment` applies these rules.

Every partial swap also has `hx-select` with the id of its target. htmx then takes only that element from the response. Because of this, a full page response also works for a partial swap, and the fragment is an optimization. The one exception is the email and phone row endpoints, which must return only the row.

htmx attributes are inherited by child elements. For this reason, a polling element never wraps a link or a button. It is a hidden sibling element. If a child element must not use an inherited `hx-select`, give it its own `hx-select`.

Every URL that htmx pushes to the history (`hx-push-url`) must also work as a full page. A user can reload it or open it in a new tab. The base layout sets `historyRestoreAsHxRequest` to `false`, so a history restore always asks for the full page.

## Navigation

The navigation has four fixed destinations: Home (`/`), Inbox, Library and Settings. On a phone they are in a bottom bar, and New visit is a round button above it. From 768 px wide, a sidebar replaces the bottom bar. The sidebar has the logo, a New visit button, Home, Inbox, the Library section, and Settings at the bottom.

The data types are not navigation items. They come from `.Nav.Collections`, which the sidebar lists under Library and the Library page shows as cards. To add a data type:

1. Add an item to `.Nav.Collections` and to `.Collections` on the Library page.
2. If the type needs its own icon, add a case to `icon-collection` in `components/icons.html`.
3. If a visit can bring the type, add a file field to the capture form and a step to the visit pipeline in `job/worker.go`.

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

A job (one visit in the queue):

| Field | Type | Values |
|---|---|---|
| `.ID` | string | |
| `.FileName` | string | |
| `.FileType` | string | `image`, `pdf`, `sheet` (selects the icon) |
| `.Kind` | string | The job kind. It is always `visit` |
| `.Status` | string | `queued`, `processing`, `review`, `completed`, `failed` |
| `.CreatedAt` | string | Preformatted: `11:42` today, `2 Mar, 11:42` this year, `18 Dec 2025` before |
| `.Error` | string | Empty unless the job failed |

The usage panel reads `.Usage.Model`, `.Usage.RequestsToday`, and `.Usage.EstimatedCost` (a preformatted string, for example `$0.006`).

## Pages

### Overview: `GET /` → `overview.html`

| Fragment | Target | Data |
|---|---|---|
| `stats` | `#stats` | `.Stats.ToReview`, `.Stats.Contacts`, `.Stats.Products`, `.Stats.JobsToday` |

The page also reads `.Jobs` (the recent jobs, without polling) and `.Usage`.

### Inbox: `GET /inbox?status=&before=` → `inbox.html`

| Fragment | Target | Data |
|---|---|---|
| `queue` | `#queue` | `.Filter` (empty string or a status), `.Jobs`, `.NewestURL`, `.OlderURL` |
| `queue-item` | `#job-{id}` | One job |

The page also reads `.ReviewCount` and `.Usage`.

The inbox shows 50 jobs per page, newest first. The `before` value is the id of the last job on the previous page. The job ids are UUIDv7, so they sort by time. `.OlderURL` and `.NewestURL` are the pager links. Each one is empty when there is no such page.

A job in the `queued` or `processing` state has a hidden element that requests `GET /jobs/{id}/status` every 2 seconds. The response replaces the row. Return the `queue-item` fragment. To stop the polling, return a row with a final status, or return HTTP status 286. When the review count changes, append the `review-count-oob` fragment from `nav.html` to the response.

### Library: `GET /library` → `library.html`

The page reads `.Collections`: `.Key`, `.Label`, `.Href`, `.Count`, `.Description`, `.UpdatedAt`. You can pass the same list as `.Nav.Collections`. Set `.Nav.Active` to `library` and `.Nav.Collection` to an empty string.

### Capture: `GET /capture` → `capture.html`

The capture page has one form: a visit. A visit is everything from one tasting at a producer or a supplier. Every field is optional, but the visit needs at least one file.

| Fragment | Target | Data |
|---|---|---|
| `capture-panel` | `#capture` | `.Context`, `.Errors` |

The form sends `POST /jobs` as `multipart/form-data`:

| Form field | Content |
|---|---|
| `price_lists` | Zero or more PDF, XLSX, CSV or image files. Mistral OCR reads each PDF and each photo |
| `cards` | Zero or more photos of the business card of the rep. The first photo is the front, the second the back |
| `notes` | Zero or more tasting notes: photos, PDF or text. Mistral OCR reads each PDF |
| `bottles` | Zero or more bottle photos |
| `context` | Free text |

Each file field is a dropzone with a numbered list of its files. With JavaScript, a new pick adds to the files of the last pick, and each file has a remove button. Without JavaScript, the field works as a plain `multiple` file input, so a new pick replaces the files.

All the files of one visit become one job. Send the response header `HX-Redirect: /jobs/{id}`. Without JavaScript, send a 303 redirect to the same URL. If validation fails, send status 422 with the `capture-panel` fragment and the `.Errors` map. The keys of `.Errors` are the field names and `form`. `ui/static/scripts/app.js` lets htmx swap 422 responses.

### Job review: `GET /jobs/{id}` → `job.html`

The page shows one visit in one of three states, by `.Job.Status`:

| Status | What the page shows |
|---|---|
| `queued`, `processing` | A waiting panel. A hidden element requests `GET /jobs/{id}` every 2 seconds and swaps in `#job`. When the status changes, the new `#job` has no poller, so the polling stops |
| `review`, `failed` | The review form: the supplier, each price list and each tasted wine |
| `completed` | The same form, read only, and the links `.Job.CatalogueURL` and `.Job.ContactURL` |

The worker deletes a completed job 3 days after its completion. After that, `GET /jobs/{id}` returns 404. A job in any other status is never deleted.

| Fragment | Target | Data |
|---|---|---|
| `job` | `#job` | The whole job. The poll selects it from the full page |
| `job-form` | `#job-form` | `.Job`, `.Errors`, `.CSRFToken` |
| `contact-fields` | | The supplier fields. Called by `job-form` when `.Job.HasSupplier` is true |
| `price-list` | | One item of `.Job.PriceLists` |
| `tasting-entry` | | One item of `.Job.Tastings` |
| `duplicate-panel` | | `.Job.Duplicate` |
| `field-options` | | A string: the selected catalogue field |
| `email-row` | `#email-rows` | A string. Return it from `GET /jobs/rows/email` with an empty string |
| `phone-row` | `#phone-rows` | A string. Return it from `GET /jobs/rows/phone` with an empty string |

`.Job` has the job fields above, and these fields:

| Field | Content |
|---|---|
| `.CardURLs` | The photos of the business card, served by `GET /jobs/{id}/files/{file}` |
| `.Context` | The text that the user wrote at capture |
| `.Files` | Every uploaded file: `.Name`, `.Size` (preformatted), `.Role` |
| `.ContactURL`, `.CatalogueURL` | For a completed visit: the supplier and the catalogue. Empty when the visit saved no such result |
| `.Meta` | `.Model`, `.PromptVersion`, `.SchemaVersion`, `.SourceHash`, `.Tokens`, `.Cost`, `.Duration` of the last model request |
| `.HasSupplier` | True when the visit has a card, a price list or a supplier name |
| `.Contact` | The supplier: `.FirstName`, `.LastName`, `.Company`, `.JobTitle`, `.Emails` ([]string), `.PhoneNumbers` ([]string), `.Website`, `.Address`, `.Notes` |
| `.Duplicate` | The supplier in the address book, or nil. Else `.ID`, `.Name`, `.Company`, `.Email`, `.Reason` |
| `.Note` | The last review note for the model, or empty |
| `.PriceLists` | One item per price list. See below |
| `.TastedOn` | The date of the tasting, `YYYY-MM-DD`. It is the day of the upload until the user changes it |
| `.Tastings` | One entry per tasted wine. See below |

One visit has one supplier. The rep from the card keeps the fields that the card has. The text above the table of each price list fills the empty fields, for example the address of the company.

A price list has `.Prefix`, `.Name` (the file name), `.Prices`, `.Mapping`, `.Summary`, `.Products` and `.Errors`:

1. `.Prefix` starts the name of each form field of the list, for example `p0.`.
2. `.Prices` has `.Currency`, `.PriceBasis` (`bottle` or `case`), `.VatPercent`, `.TaxIncluded`.
3. `.Mapping` has one item per column in the file: `.Source` (the column name), `.Field` (the catalogue field), `.Sample` (a value from the first row).
4. `.Summary` has `.Rows`, `.New`, `.Changed`, `.Unchanged`, `.Probable`, `.Skipped`.
5. `.Products` is a preview of the first 50 rows: `.Producer`, `.Name`, `.Vintage`, `.Volume`, `.NetPrice`, `.OldPrice`, `.Currency`, `.Change` (`new`, `changed`, `unchanged` or `probable`), `.Match`, `.Score`.
6. `.Errors` has the errors of the list, without the prefix.

A `probable` row is a new wine that is probably a wine of the catalogue. `.Match` names that wine. The import keeps it as a new wine and adds a merge suggestion.

The catalogue fields are `ignore`, `supplier_sku`, `lwin`, `gtin`, `producer`, `product_name`, `vintage`, `volume`, `net_price`, and `case_quantity`. To change the list, edit `field-options` in `job.html` and `product.Fields`.

A tasting entry has `.Prefix`, `.Heading`, `.BottleURLs`, `.Producer`, `.Name`, `.Vintage`, `.VolumeMl`, `.Match`, `.UseMatch`, `.Sections`, `.Thoughts`, `.Score`, `.Skip`, and `.Errors`:

1. `.Prefix` starts the name of each form field of the entry, for example `t0.`.
2. `.Heading` is the name at the top of the note, as written.
3. `.BottleURLs` are the bottle photos, served by `GET /jobs/{id}/files/{file}`.
4. `.Match` is the wine that code found, or nil. It has `.Label`, `.Score` and `.Listed`. `.Listed` is true when the wine is on a price list of the same visit, and not in the catalogue yet. `.UseMatch` is true when the match is chosen.
5. `.Sections` are the WSET sections: `.Title` and `.Fields`. A field has `.Name`, `.Label`, `.Value` and `.Options`. A field with options is a select, a field without options is free text.
6. `.Errors` has the errors of the entry, without the prefix.

The WSET fields come from `tasting.Fields`. To change a field, change `tasting.Fields` and the prompt pair in `internal/tasting/prompts`. A test makes sure that the two name the same values.

The actions are plain forms, so they work without JavaScript:

| Action | Request | Fields |
|---|---|---|
| Save the visit | `POST /jobs/{id}` | The supplier fields. `emails` and `phone_numbers` repeat. `merge_into` is empty (create a new contact) or the id of the existing contact. Per price list `p<n>.currency`, `p<n>.price_basis`, `p<n>.vat_percent`, and one `p<n>.map.<column name>` field per column. `tasted_on`, and per entry the `t<n>.` fields: `skip`, `producer`, `name`, `vintage`, `volume_ml`, `use_match` (`true` to use the match), one field per WSET key, `thoughts` and `score` |
| Preview the mappings | `POST /jobs/{id}/preview` | The same fields as the save. Return the `job-form` fragment with the new rows. Saves nothing |
| Rework with the model | `POST /jobs/{id}/rework` | The same fields as the save, and `note`. Only the price lists go to the model again. If `note` is empty, return status 422 with the `job-form` fragment |
| Retry | `POST /jobs/{id}/retry` | `csrf_token` |
| Discard | `POST /jobs/{id}/discard` | `csrf_token`. htmx asks the user to confirm first |

The save does three steps in this order. The supplier goes to the address book. Each price list imports its offers with that supplier. Each kept tasting goes to its wine, so a tasted wine from the price list of the same visit gets the tasting.

If validation fails, send status 422 with the `job-form` fragment. If the save succeeds, call `ui.Location` with the result and a toast. The result is the catalogue with the wines of the supplier when the visit has a price list, else the catalogue when it has a tasting, else the contact page. `ui.Location` sends these headers:

1. `HX-Location` with the path, the target `#main`, the select `#main` and the swap `outerHTML`. htmx loads the result page into `#main`, so the layout stays.
2. `HX-Trigger` with the event `toast` and the toast as `{"kind": ..., "message": ...}`. `app.js` shows the toast with the markup of `toast-item`.

htmx ignores the body of a response that has `HX-Location`. For this reason, the toast cannot be a fragment in the body. Without JavaScript, the save sends a 303 redirect to the result, without a toast.

### Contacts: `GET /contacts?q=` → `contacts.html`

Set `.Nav.Active` to `library` and `.Nav.Collection` to `contacts`. The contact page uses the same values.

| Fragment | Target | Data |
|---|---|---|
| `contact-list` | `#contact-list` | `.Query`, `.Contacts` |
| `contact-row` | | One contact: `.ID`, `.Name`, `.Initials`, `.Company`, `.JobTitle`, `.Email` |

The page also reads `.Total`. The search field sends a request 300 ms after the user stops typing.

### Contact: `GET /contacts/{id}` → `contact.html`

The page reads the contact from Google Contacts on each request. The app stores no copy of the contact.

The page reads `.Contact`. It has `.ID`, `.Name`, `.Initials`, `.Company`, `.JobTitle`, `.Emails` ([]string), `.PhoneNumbers` ([]string), `.Website`, `.Address`, `.Notes`, and `.GoogleURL`. `.GoogleURL` is the link to the contact in Google Contacts.

The page has no source image and no list of jobs, because a completed job is deleted 3 days after its completion. It has no Sync button, because Google is the only copy of the contact.

### Catalogue: `GET /catalogue?q=` → `catalogue.html`

The catalogue has every wine with an offer or a tasting. A price list and a tasting describe the same wine, so the app has one list and no separate tasting list. Set `.Nav.Active` to `library` and `.Nav.Collection` to `products`. The wine page and the merge page use the same values.

| Fragment | Target | Data |
|---|---|---|
| `product-table` | `#product-table` | `.Query`, `.Products` |

A product is one wine. It has `.ID`, `.URL` (the wine page), `.Producer`, `.Name` (the cuvée), `.Vintage`, `.Volume`, `.Score`, and `.Offers`. `.Score` is the score of the newest tasting, or empty. An offer is the price of one supplier: `.Supplier`, `.SupplierURL` (the contact page), `.NetPrice`, `.Currency`. The offers are sorted with the cheapest first. The page also reads `.Total` and `.MergeCount`, the number of open merge suggestions.

### Wine: `GET /catalogue/{id}` → `wine.html`

The page shows one wine: its offers, its price history and every tasting of it.

The page reads `.Wine` (one product as above), `.ImageURL`, `.Offers`, `.Prices`, and `.Tastings`. `.ImageURL` is the bottle photo of the newest tasting with a photo, or empty.

An offer is the current price of one supplier: `.Supplier`, `.SupplierURL` (the contact page), `.NetPrice`, `.Currency`, `.UpdatedAt`. The offers are sorted with the cheapest first. `.Prices` is the price history of the wine from every supplier, with the newest first: `.Supplier`, `.SupplierURL`, `.NetPrice`, `.Currency`, `.Date`.

A tasting has `.ID`, `.TastedOn`, `.Heading`, `.Thoughts`, `.Score`, `.ImageURL`, `.Sections` (only the noted WSET fields), and `.Errors`. The tastings are sorted with the newest first.

| Action | Request | Fields |
|---|---|---|
| Save a review | `POST /catalogue/tastings/{id}` | `wine_id`, `thoughts`, `score`. A score that is not empty must be from 1 to 100. Else return status 422 with the full page |
| Bottle photo | `GET /catalogue/tastings/{id}/image` | Returns 404 when the tasting has no photo |

### Merge suggestions: `GET /catalogue/merges` → `merges.html`

The page reads `.Suggestions`. A suggestion has `.ID`, `.Score`, `.Wine` (the new wine) and `.Match` (the wine that the merge keeps). Each wine has `.Producer`, `.Name`, `.Vintage`, `.Volume`, and `.Suppliers`.

| Action | Request |
|---|---|
| Merge | `POST /catalogue/merges/{id}` |
| Keep both wines | `POST /catalogue/merges/{id}/dismiss` |

Both actions call `ui.Location` back to `/catalogue/merges` with a toast.

### Settings: `GET /settings` → `settings.html`

The page reads `.Settings`, `.Usage`, and `.Errors`.

`.Settings` has `.Model`, `.PromptVersion`, `.SchemaVersion`, and `.Provider`. `.Models` is the list of Mistral models from `LLM_MODELS`. Each model has `.Name` and `.Price`, a preformatted string from `LLM_PRICES`. Google Contacts is the only address book for now, so `.Provider` is always `google`.

The form sends `POST /settings` with `model`. The server saves the model in the `settings` table, so the model stays after a restart. Return the full page. htmx selects `#main` from it. If the save succeeds, append the `toast` fragment. If the model is not in the list, send status 422 with `.Errors.model`.

## Clickable rows

A row of a list opens its page when you click anywhere in the row. A `<ul>` list puts the whole row in one link, for example `list__link` or `queue__link`. A table row can not be a link, so it gets the attribute `data-row-link`, and `app.js` clicks the first link of the row. That link must also work without JavaScript.

## Shared fragments

| Fragment | File | Data | Use |
|---|---|---|---|
| `review-count-oob` | `layouts/nav.html` | int | Append to a response to update both Inbox badges |
| `toast` | `components/toast.html` | `.Kind`, `.Message` | Append to a response to show a message. A response with `HX-Location` sends the toast in `HX-Trigger` instead. See "Job review" |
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
