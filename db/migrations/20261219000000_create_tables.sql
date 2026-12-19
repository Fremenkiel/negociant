-- +goose Up
-- One capture that the worker processes, for example a visit.
-- A completed job is deleted 3 days after completed_at. 0 means not completed.
CREATE TABLE jobs (
    id              TEXT PRIMARY KEY,
    kind            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'queued',
    file_name       TEXT NOT NULL,
    file_type       TEXT NOT NULL,
    context         TEXT NOT NULL DEFAULT '',
    error           TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    source_hash     TEXT NOT NULL DEFAULT '',
    result          TEXT NOT NULL DEFAULT '',
    duplicate       TEXT NOT NULL DEFAULT '',
    result_id       TEXT NOT NULL DEFAULT '',
    completed_at    INTEGER NOT NULL DEFAULT 0
);

-- The inbox and the worker read the jobs by status, newest or oldest first.
CREATE INDEX jobs_status_created_at ON jobs (status, created_at);

-- The overview reads the newest jobs and counts the jobs of today.
CREATE INDEX jobs_created_at ON jobs (created_at);

-- The worker deletes the completed jobs by their age.
CREATE INDEX jobs_status_completed_at ON jobs (status, completed_at);

-- One file of a capture, for example the front of a business card or an attachment.
-- The text is the OCR Markdown of a PDF. A retry reads it here and does not pay for the OCR again.
CREATE TABLE job_files (
    id              INTEGER PRIMARY KEY,
    job_id          TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    role            TEXT NOT NULL,
    name            TEXT NOT NULL,
    mime_type       TEXT NOT NULL,
    data            BLOB NOT NULL,
    text            TEXT NOT NULL DEFAULT ''
);

CREATE INDEX job_files_job_id ON job_files (job_id);

-- One request to the model. The rows stay when a job is discarded,
-- so the cost of the day stays correct. Mistral prices OCR per page, not per token.
CREATE TABLE llm_usage (
    id                  INTEGER PRIMARY KEY,
    job_id              TEXT NOT NULL,
    model               TEXT NOT NULL,
    prompt_version      TEXT NOT NULL,
    prompt_tokens       INTEGER NOT NULL,
    completion_tokens   INTEGER NOT NULL,
    cost_micros         INTEGER NOT NULL,
    duration_ms         INTEGER NOT NULL,
    created_at          INTEGER NOT NULL DEFAULT (unixepoch()),
    pages               INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX llm_usage_created_at ON llm_usage (created_at);

-- The review page reads the model usage of one job.
CREATE INDEX llm_usage_job_id ON llm_usage (job_id);

-- One setting that the user changes on the settings page.
-- A setting without a row uses the default from the environment.
CREATE TABLE settings (
    key             TEXT PRIMARY KEY,
    value           TEXT NOT NULL,
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

-- One wine of the catalogue. The same wine from two suppliers is one row with two offers.
-- A vintage of 0 means non-vintage. The volume is in ml, so "75cl" and "0,75 l" are both 750.
CREATE TABLE wines (
    id              INTEGER PRIMARY KEY,
    producer        TEXT NOT NULL,
    name            TEXT NOT NULL,
    vintage         INTEGER NOT NULL DEFAULT 0,
    volume_ml       INTEGER NOT NULL,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

-- The probable duplicates of a wine have the same vintage and volume.
CREATE INDEX wines_vintage_volume ON wines (vintage, volume_ml);

-- One key that identifies a wine for sure, for example "lwin:1012361|2019|750".
-- A price list row with a known key is the same wine, so the offers are combined.
-- A merge moves the keys of the merged wine to the kept wine,
-- so the next price list with the old spelling finds the kept wine.
CREATE TABLE wine_keys (
    key             TEXT PRIMARY KEY,
    wine_id         INTEGER NOT NULL REFERENCES wines (id) ON DELETE CASCADE
);

CREATE INDEX wine_keys_wine_id ON wine_keys (wine_id);

-- The price of one wine from one supplier.
-- The supplier is a Google contact, for example "people/c123".
-- The name is a copy, so the catalogue does not ask Google for every row.
-- The price is without VAT, per bottle, in the currency of the price list.
CREATE TABLE offers (
    id              INTEGER PRIMARY KEY,
    wine_id         INTEGER NOT NULL REFERENCES wines (id) ON DELETE CASCADE,
    supplier_id     TEXT NOT NULL,
    supplier_name   TEXT NOT NULL,
    supplier_sku    TEXT NOT NULL DEFAULT '',
    price_micros    INTEGER NOT NULL,
    currency        TEXT NOT NULL,
    case_quantity   INTEGER NOT NULL DEFAULT 0,
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE (supplier_id, wine_id)
);

CREATE INDEX offers_wine_id ON offers (wine_id);

-- One new or changed price.
-- The job is deleted after 3 days, so job_id has no foreign key.
CREATE TABLE price_history (
    id              INTEGER PRIMARY KEY,
    offer_id        INTEGER NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    price_micros    INTEGER NOT NULL,
    job_id          TEXT NOT NULL,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX price_history_offer_id ON price_history (offer_id);

-- Two wines that are probably the same wine. The user merges them or dismisses the pair.
-- wine_id is the new wine, match_id the wine that was already in the catalogue.
-- A dismissed pair stays, so it is never suggested again.
CREATE TABLE merge_suggestions (
    id              INTEGER PRIMARY KEY,
    wine_id         INTEGER NOT NULL REFERENCES wines (id) ON DELETE CASCADE,
    match_id        INTEGER NOT NULL REFERENCES wines (id) ON DELETE CASCADE,
    score           INTEGER NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE (wine_id, match_id)
);

CREATE INDEX merge_suggestions_status ON merge_suggestions (status);

-- One tasting of one wine, in the WSET Systematic Approach to Tasting.
-- The notes are the WSET fields as JSON, for example {"acidity": "high"}. See tasting/model.go.
-- The thoughts and the score are the taster's own. A score of 0 means no score.
-- The image is the first bottle photo, because the job and its files are deleted after 3 days.
-- A merge of two wines moves the tastings to the kept wine.
CREATE TABLE tastings (
    id              INTEGER PRIMARY KEY,
    wine_id         INTEGER NOT NULL REFERENCES wines (id) ON DELETE CASCADE,
    tasted_on       TEXT NOT NULL,
    heading         TEXT NOT NULL DEFAULT '',
    notes           TEXT NOT NULL DEFAULT '{}',
    thoughts        TEXT NOT NULL DEFAULT '',
    score           INTEGER NOT NULL DEFAULT 0,
    image           BLOB NOT NULL DEFAULT x'',
    image_type      TEXT NOT NULL DEFAULT '',
    job_id          TEXT NOT NULL,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX tastings_wine_id ON tastings (wine_id);

-- +goose Down
DROP TABLE tastings;
DROP TABLE merge_suggestions;
DROP TABLE price_history;
DROP TABLE offers;
DROP TABLE wine_keys;
DROP TABLE wines;
DROP TABLE settings;
DROP TABLE llm_usage;
DROP TABLE job_files;
DROP TABLE jobs;
