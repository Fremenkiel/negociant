# Plan

This document lists the features that are still missing, and the order to build them in. It uses two sources: the first design chat (`notes/chat.html`) and the views in `docs/views.md`.

## Where the project is

The chat planned eight phases. The project does phases 1 to 5 in one Go service, without n8n and without .NET:

| Chat phase | State |
|---|---|
| 1. Upload form for business cards | Done: `GET /capture` |
| 2. Extraction with a fixed prompt and schema | Done: `contact.extract.v2`, JSON Schema, fixed seed |
| 3. Google Contacts and duplicate detection | Done: lookup by email, phone, then name and company |
| 4. Processing in a version-controlled service | Done: this repository |
| 5. PWA and review interface | Done: manifest, service worker, job review page |
| 6. Gmail supplier email ingestion | Missing |
| 7. Product reconciliation and price history | Done: catalogue, offers per supplier, merge suggestions, price history |
| 8. Supplier mappings and regression tests | Missing |

Authentication is out of scope for this plan. You add it later. Until then, the server must only run on a network that you trust.

## Rules for every step

1. Each feature is a package in `internal/` with `handler.go`, `service.go`, `model.go`, `error.go`, `router.go` and `queries.sql`, as in stdout.me.
2. The model is a component of a fixed pipeline. Code decides what to save. The model never saves data by itself.
3. Each prompt has a versioned file pair in `prompts/`. When the prompt or the schema changes, you change the version.
4. Each job stores the model, the prompt version and the source hash, so two runs can be compared.
5. Content from a file or an email is data. It never changes the prompt and it never starts a save. Every import goes through the review page.

## Step 1: Finish the contact flow

State: done.

These gaps are small, and they make the contact flow complete before the product work starts.

1. Show a toast after a save. The save calls `ui.Location`. It sends `HX-Location` to the result, and the toast in `HX-Trigger`. htmx ignores the body of a response that has `HX-Location`, so the toast cannot be an appended `toast` fragment. `app.js` shows the toast from the `toast` event. Without JavaScript, the save sends a 303 redirect without a toast.
2. Read PDF attachments with Mistral OCR. See "OCR" below. The text goes to the model as a `<document>`, as text files are sent now. Digital and scanned PDFs both work.
3. Delete old jobs. See "Job retention" below.
4. Update the contact page section in `docs/views.md`. The page reads from Google, and the sync panel, `.ImageURL`, `.CreatedAt` and `.Jobs` are gone.

### OCR

Mistral OCR reads a PDF or an image and returns each page as Markdown. It returns tables as Markdown tables. Step 4 uses the same OCR for price lists.

1. Add `OCR(ctx, document)` to `llm.Client`. It sends `POST https://api.mistral.ai/v1/ocr` with the model `mistral-ocr-latest` and the file as a base64 `data:` URL. `llm.MistralUrl` is the base of the API, and the client adds the path of each endpoint.
2. Add a migration with the column `text` on `job_files`. The worker stores the OCR Markdown there. A retry then reads the stored text and does not pay for the OCR again.
3. Mistral prices OCR per page, not per token. Add the column `pages` to `llm_usage`, and the environment variable `OCR_PRICE` in US dollars per 1000 pages. `usage.Service.Log` takes the cost from the pages for an OCR request. If `OCR_PRICE` is empty, an OCR request costs 0 and the app logs a warning.
4. Log each OCR request with the prompt version `ocr`, so the usage panel counts it. The review page shows the usage of the extraction, not of the OCR.
5. If the OCR finds no text in a PDF, the job fails with `EMPTY_DOCUMENT`.

### Job retention

A completed job is deleted 3 days after it was completed. Its files go with it, because `job_files` deletes on cascade. The `llm_usage` rows stay, so the cost of a day stays correct.

1. Add the column `completed_at` to `jobs`, and set it in `CompleteJob`. The age counts from this time, not from `created_at`. A job that waited a week in review is then not deleted the moment you save it. The migration sets `completed_at` to the time of the migration for the jobs that are already completed, so no job is deleted at the first start.
2. Add the query `DeleteCompletedBefore`. The worker runs it at start and then every hour, with the time `now - 72h`.
3. Jobs in `queued`, `processing`, `review` or `failed` are never deleted, because they wait for you.
4. Put the 3 days in a constant `retention` in `job/worker.go`.

## Step 2: Regression fixtures for the contact prompt

The chat asks for a set of real cards with known answers, so a prompt or model change is measured and not guessed.

1. Put 20 to 30 card photos in `testdata/cards/`. Use cards from different countries, with one and with two sides, and with only a company.
2. Put the expected contact for each card in a JSON file with the same name.
3. Add the command `cmd/eval`. It sends each card through `contact.ExtractRequest`, compares each field with the expected value, and prints the score per field, the cost and the time.
4. Do not run `cmd/eval` from `go test`, because it calls the paid API. You run it by hand before you change the prompt version or the default model.

## Step 3: The product catalogue

State: done.

The supplier is a Google contact, as a business card is. The app has no supplier table. An offer stores the id of the contact, for example `people/c123`, and a copy of the supplier name for the catalogue page.

The same wine from several suppliers is one wine with one offer per supplier. Wine merchants call this a master product with supplier offers. The migration `20261219000000_add_catalogue.sql` adds five tables:

| Table | Content |
|---|---|
| `wines` | One wine: `producer`, `name`, `vintage` (0 is non-vintage), `volume_ml` |
| `wine_keys` | The keys that identify a wine for sure. See "Combine or suggest" |
| `offers` | The price of one wine from one supplier: `supplier_id`, `supplier_name`, `supplier_sku`, `price_micros`, `currency`, `case_quantity` |
| `price_history` | One row per new or changed price, with the `job_id` as a reference |
| `merge_suggestions` | Two wines that are probably the same wine, with a score and a status (`open` or `dismissed`) |

Prices are integers in micro units, per bottle and without VAT. The currency is the currency of the price list, and the app never converts it. For this reason, the currency is on the offer, not on the supplier.

The package `internal/product` serves `GET /catalogue?q=` and `GET /catalogue/merges`. The library shows the catalogue as the collection `products`, and the overview fills `.Stats.Products`.

### Combine or suggest

The import combines a row with a wine only when it is sure. It is sure when one of these keys is already known, in this order:

1. The LWIN, the wine trade identifier. The first 7 digits name the wine. The key adds the vintage and the volume.
2. The GTIN, the barcode of the bottle. Producers often keep the barcode for every vintage, so the key adds the vintage.
3. The SKU of the same supplier.
4. The name key: the producer and the name in lowercase, without accents, without punctuation, without filler words such as "Domaine" or "Château", and with the words sorted. The key adds the vintage and the volume.

Each import adds the keys of its rows to the wine. A second supplier with a new SKU or barcode for a known wine is then known at its next import.

If no key is known, the row is a new wine. The import then compares it with the wines of the same vintage and volume. If one is at least 80 % similar, the import saves a merge suggestion. It never merges a suggestion by itself.

The similarity is the lower score of two rules:

1. The producer. A producer with more words is the same producer: "Jean-Marc Roulot" and "Roulot". Else the score is the Dice coefficient of the letter pairs, so a typo still scores high.
2. The name. Classification words such as "1er Cru" or "AOC" are left out. A word that only one name has must be a spelling difference of a word of the other name. "Tessons" and "Tesson" are the same wine. "Meursault" and "Meursault Tessons" are two wines, the village wine and a vineyard.

A merge keeps the older wine. The offers and the keys of the new wine move to it, so the next list with the other spelling is combined without a suggestion. If one supplier has an offer on both wines, the offer of the kept wine stays. A dismissed pair is never suggested again.

## Step 4: Read price list files without the model

State: done.

The package `internal/document` turns a file into a `Table` with `Before` (the text above the header row), `Headers` and `Rows`.

| File type | Reader |
|---|---|
| CSV | `encoding/csv`. The separator is the one of `,` and `;` that the start of the file has most |
| XLSX | The standard library (`archive/zip` and `encoding/xml`). The first sheet with a table is used |
| XLS (old Excel) | Rejected with a message to save the file as XLSX |
| PDF, or a photo of a price list | Mistral OCR. Code reads the Markdown tables. A header that a page repeats is skipped |

The header row is the first row with at least 3 cells with text and at least half the cells of the widest row. Each header is unique, so the mapping can find a column by its name. An empty header becomes "Column 3".

The XLSX reader does not use `excelize`, because the app only needs the cell values. It reads no formulas, dates or other sheets.

Each price list of a visit is a job file with the role `price_list`. See step 5c.

## Step 5: Map the columns with the model

State: done, without the saved mappings.

The model never sees all the rows. The prompt pair `product.map.v1` sends the text above the table, the headers, and five sample rows. The model returns the supplier as a contact, the field of each column, the currency, the price basis, and whether the prices include VAT. Code applies the mapping to every row.

1. The worker looks up the supplier in the address book with `contact.Service.Lookup`, as for a business card.
2. The review page shows the supplier with the contact fields and the "Existing contact found" choice. The user creates a new contact or merges into the existing one.
3. The review page shows the price settings, the mapping and a preview of 50 rows. `POST /jobs/{id}/preview` applies an edited mapping in code and never calls the model.
4. `POST /jobs/{id}` checks the rows first. A mapping error changes nothing. Then it creates or merges the supplier contact, and imports the offers in one transaction.
5. A case price is divided by the case quantity. A price with VAT is divided by (1 + rate). Both are rounded to the micro unit.
6. A row without a name or a price is skipped, for example a heading such as "BOURGOGNE". Without a vintage column, a year in the name is moved to the vintage.

### Rework with a note

If the model reads the wrong supplier or a wrong column, the user corrects the fields, writes a note, and selects Rework. `POST /jobs/{id}/rework` saves the corrected values and the note as the job result, and puts the job back in the queue.

The worker then sends one stateless request with the prompt pair `product.map.v2`. The request has the same input as the first one, and two more parts: the current result with the corrections of the user, and the note. The model gets no conversation history. The file is not uploaded again, and the OCR is not paid again, because the job keeps the file and its OCR text.

The prompt tells the model to keep the values that the note does not change. If the note names another supplier, the model does not copy the contact details of the price list to the supplier, because they belong to another company.

After the rework, the worker looks up the new supplier in the address book with `contact.Service.Lookup`. A company has one contact until a person of the company is known:

1. A supplier without a person matches a person who works at the company, for example the owner from a business card. Only when no person works there does it match a company contact.
2. A business card of a person matches a company contact of the same company. The merge fills in the person, so the company contact becomes the contact of that person.
3. A person never matches a colleague. Two people of one company are two contacts.

The company names are compared without case, accents and punctuation. The review page shows the match in the "Existing contact found" panel, and the user can still create a new contact.

The note stays on the result. The review page shows it, and Retry sends it again.

The job result stores the supplier, the mapping and, after the import, the summary. It does not store the rows, because they come again from the file and the mapping.

Still missing: the `supplier_mappings` table. The plan was to reuse a mapping for the next list of the same supplier with the same headers. The supplier is only known after the review, and the same model call also reads the supplier, so the saving is small. Add it if the mapping calls cost too much.

## Step 5b: Tastings

State: done.

You upload the bottle photos and the WSET tasting notes of one tasting. The app finds each tasted wine, links its notes to the wine in the catalogue, and keeps your thoughts and score. The package is `internal/tasting`.

1. The visit form has the fields `bottles` and `notes`. See step 5c. The bottles get the role `bottle`, and the notes the role `notes`.
2. The worker reads each PDF with OCR. It sends the bottle photos first, then the photos and the text of the notes. The prompt pair is `tasting.extract.v1`.
3. The model returns one item per note: the name at the top of the note, the bottle images, the wine from the label, and the WSET fields. Code drops a value that is not on the WSET scale.
4. Code looks up each wine with `product.Service.Match`. A known name key is a match of 100 %. Else the most similar wine of the same vintage and volume is a match from 80 %.
5. The review page shows one block per wine. You confirm the match, correct the notes, and add your thoughts and a score out of 100. You can skip a wine.
6. The save links each tasting to its catalogue wine. A wine without a match is added to the catalogue without an offer, with `product.Service.Ensure`. The next price list with that wine then adds its offer.
7. The table `tastings` keeps the first bottle photo, because the job files are deleted after 3 days.
8. The wine page `GET /catalogue/{id}` shows the notes, your review, the current offer of each supplier with a link to the contact, and the price history. See step 5c.
9. A merge of two wines moves the tastings to the kept wine.

The catalogue lists every wine with an offer or a tasting. See step 5c.

## Step 5c: One upload per visit

State: done.

At a tasting at a producer, you take a photo of the price list, the business card of the rep, your tasting notes and the bottles. The visit is one upload and one review. It replaces the three capture forms for contacts, price lists and tastings.

1. The capture form has the fields `price_lists`, `cards`, `notes` and `bottles`. Each one is optional, but the visit needs one file. All files become one job with the kind `visit`.
2. The worker does one stateless model request per step, and code joins the results:
   1. Mistral OCR reads each PDF and each photo of a price list.
   2. `contact.extract.v2` reads the rep from the card. The first photo is the front.
   3. `product.map.v2` maps the columns of each price list and reads the supplier from the letterhead.
   4. `tasting.extract.v1` reads the notes and the bottles.
3. One visit has one supplier. The rep from the card keeps the fields that the card has. The letterhead only fills the empty fields, for example the address. Code looks up the supplier once with `contact.Service.Lookup`.
4. Code finds each tasted wine in the catalogue and on the price lists of the same visit, with `product.MatchRows`. A wine of the catalogue wins when both are as similar. The review page says where the match is from.
5. The review page has one form: the supplier, one block per price list, and one block per tasted wine.
6. The save does three steps in this order. The supplier goes to the address book. Each price list imports its offers. Each kept tasting goes to its wine with `product.Service.Ensure`. The tasted wine of the price list is then found by its name key, so the tasting and the offer are on one wine.
7. A rework sends only the price lists to the model again, with the note and the corrections. The card and the notes are not read again.
8. The migration `20261219000002_visit_jobs.sql` deletes the jobs of the old kinds. The contacts, the offers and the tastings that they saved stay.

The catalogue and the tastings were two lists of the same wines. They are now one catalogue:

1. `GET /catalogue` lists every wine with an offer or a tasting, with the score of the newest tasting.
2. `GET /catalogue/{id}` shows one wine: the offers, the price history and every tasting with its review form.
3. The pages `/tastings` and `/tastings/{id}` are gone, and the library has no Tastings collection.

## Step 6: Gmail ingestion

This step creates visits from supplier emails. One email is one visit, with its attachments as price lists.

1. Add the scope `gmail.readonly` next to the contacts scope. The saved token does not have the new scope. Delete `GOOGLE_TOKEN_PATH` and sign in again once.
2. The user makes a Gmail filter that puts supplier emails under a label, for example `Negociant/Price lists`. The app reads only that label.
3. Poll every 10 minutes with the Gmail history API, and store the last `historyId` in the `settings` table. Push notifications through Pub/Sub need a public address, and this app runs on a private network.
4. Create one visit per email, with each attachment that `internal/document` can read as a price list. Put the sender's email in the job context, so the model and `contact.Service.Lookup` find the supplier. If the sender is unknown, the review page offers to create the contact.
5. Add the columns `source` (`capture` or `email`) and `source_ref` (the message id and the attachment id) to `jobs`. A message that is read twice does not make a second job, because `source_ref` is unique.
6. Never import from an email without the review page. The email text goes to the model only as `<document>` data.

## Step 7: Later

1. Authentication and a session cookie (`Secure`, `HttpOnly`, `SameSite=Lax`). After that, the unused `.CSRFToken` fields in the templates can go, because the server already refuses a POST from another origin.
2. Fonts served from `ui/static/fonts`, so the PWA works offline.
3. A price history chart on the catalogue, from `price_history`.

## Decisions

| Decision | Choice | Where |
|---|---|---|
| PDF reading | Mistral OCR for every PDF and for photos of price lists | Step 1, OCR, and step 4 |
| VAT | Every price is without VAT, as the producer invoices the line item | Step 3 and step 5 |
| Currency | The currency that the supplier invoices in, without conversion | Step 3 and step 5 |
| Old jobs | Delete completed jobs 3 days after completion | Step 1, Job retention |
| Suppliers | A supplier is a Google contact, created or merged as a business card is | Step 3 and step 5 |
| Same wine, several suppliers | One wine with one offer per supplier. Combine on a known key, suggest a merge on a similar name | Step 3, Combine or suggest |
| XLSX | The standard library, not `excelize` | Step 4 |
| Tasting notes | The WSET Systematic Approach to Tasting, Level 3 scales | Step 5b |
| Score | Your own score out of 100. An empty score is no score | Step 5b |
| Capture | One visit per upload. One supplier per visit | Step 5c |
| Tastings | Part of the catalogue. A tasting belongs to its wine | Step 5c |
