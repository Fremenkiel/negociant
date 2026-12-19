-- name: GetWineIDByKey :one
SELECT wine_id FROM wine_keys WHERE key = @key;

-- A key that already belongs to a wine keeps that wine.
-- name: AddWineKey :exec
INSERT INTO wine_keys (key, wine_id) VALUES (@key, @wine_id) ON CONFLICT (key) DO NOTHING;

-- name: CreateWine :one
INSERT INTO wines (
  producer,
  name,
  vintage,
  volume_ml
) VALUES (
  @producer,
  @name,
  @vintage,
  @volume_ml
) RETURNING *;

-- name: GetWine :one
SELECT * FROM wines WHERE id = @id;

-- The wines that can be a duplicate of a new wine. A different vintage or volume is a different wine.
-- name: GetWinesByVintageAndVolume :many
SELECT * FROM wines WHERE vintage = @vintage AND volume_ml = @volume_ml ORDER BY id;

-- The wines of the catalogue: every wine with an offer or a tasting.
-- name: CountWines :one
SELECT COUNT(*) FROM wines w
WHERE EXISTS (SELECT 1 FROM offers o WHERE o.wine_id = w.id)
   OR EXISTS (SELECT 1 FROM tastings t WHERE t.wine_id = w.id);

-- name: GetOffer :one
SELECT * FROM offers WHERE supplier_id = @supplier_id AND wine_id = @wine_id;

-- name: CreateOffer :one
INSERT INTO offers (
  wine_id,
  supplier_id,
  supplier_name,
  supplier_sku,
  price_micros,
  currency,
  case_quantity
) VALUES (
  @wine_id,
  @supplier_id,
  @supplier_name,
  @supplier_sku,
  @price_micros,
  @currency,
  @case_quantity
) RETURNING *;

-- name: UpdateOffer :exec
UPDATE offers SET
  supplier_name = @supplier_name,
  supplier_sku = @supplier_sku,
  price_micros = @price_micros,
  currency = @currency,
  case_quantity = @case_quantity,
  updated_at = unixepoch()
WHERE id = @id;

-- name: AddPrice :exec
INSERT INTO price_history (offer_id, price_micros, job_id) VALUES (@offer_id, @price_micros, @job_id);

-- One row per offer of the wines that match the search, cheapest first.
-- A tasted wine without an offer has one row with an empty supplier.
-- The score is the score of the newest tasting, or 0 without a tasting.
-- An empty query gives the whole catalogue.
-- name: SearchWines :many
SELECT
  w.id AS wine_id,
  w.producer,
  w.name,
  w.vintage,
  w.volume_ml,
  CAST(COALESCE(o.supplier_id, '') AS TEXT) AS supplier_id,
  CAST(COALESCE(o.supplier_name, '') AS TEXT) AS supplier_name,
  CAST(COALESCE(o.price_micros, 0) AS INTEGER) AS price_micros,
  CAST(COALESCE(o.currency, '') AS TEXT) AS currency,
  CAST(COALESCE((
    SELECT t.score FROM tastings t WHERE t.wine_id = w.id ORDER BY t.tasted_on DESC, t.id DESC LIMIT 1
  ), 0) AS INTEGER) AS score
FROM wines w
LEFT JOIN offers o ON o.wine_id = w.id
WHERE (o.id IS NOT NULL OR EXISTS (SELECT 1 FROM tastings t WHERE t.wine_id = w.id))
  AND (CAST(@query AS TEXT) = ''
   OR w.producer LIKE '%' || @query || '%'
   OR w.name LIKE '%' || @query || '%'
   OR o.supplier_name LIKE '%' || @query || '%')
ORDER BY w.producer, w.name, w.vintage, w.volume_ml, w.id, o.price_micros
LIMIT @size;

-- The offers of the wine from every supplier, cheapest first.
-- name: GetOffersByWine :many
SELECT * FROM offers WHERE wine_id = @wine_id ORDER BY price_micros, supplier_name;

-- Every logged price of the wine, newest first.
-- name: GetPricesByWine :many
SELECT
  o.supplier_id,
  o.supplier_name,
  o.currency,
  p.price_micros,
  p.created_at
FROM price_history p
JOIN offers o ON o.id = p.offer_id
WHERE o.wine_id = @wine_id
ORDER BY p.created_at DESC, p.id DESC;

-- name: CreateSuggestion :exec
INSERT INTO merge_suggestions (wine_id, match_id, score) VALUES (@wine_id, @match_id, @score)
ON CONFLICT (wine_id, match_id) DO NOTHING;

-- name: GetSuggestion :one
SELECT * FROM merge_suggestions WHERE id = @id;

-- name: GetOpenSuggestions :many
SELECT * FROM merge_suggestions WHERE status = 'open' ORDER BY score DESC, id;

-- name: CountOpenSuggestions :one
SELECT COUNT(*) FROM merge_suggestions WHERE status = 'open';

-- name: DismissSuggestion :exec
UPDATE merge_suggestions SET status = 'dismissed' WHERE id = @id;

-- The names of the suppliers of a wine, for the merge page.
-- name: GetSupplierNames :many
SELECT supplier_name FROM offers WHERE wine_id = @wine_id ORDER BY supplier_name;

-- A supplier with an offer on both wines keeps the offer of the kept wine.
-- name: DeleteConflictingOffers :exec
DELETE FROM offers
WHERE offers.wine_id = @drop_id
  AND offers.supplier_id IN (SELECT kept.supplier_id FROM offers kept WHERE kept.wine_id = @keep_id);

-- name: MoveOffers :exec
UPDATE offers SET wine_id = @keep_id WHERE wine_id = @drop_id;

-- name: MoveWineKeys :exec
UPDATE wine_keys SET wine_id = @keep_id WHERE wine_id = @drop_id;

-- The suggestions of the wine go with it, because merge_suggestions deletes on cascade.
-- name: DeleteWine :exec
DELETE FROM wines WHERE id = @id;

-- A merge keeps the tastings of the merged wine.
-- name: MoveTastings :exec
UPDATE tastings SET wine_id = @keep_id WHERE wine_id = @drop_id;
