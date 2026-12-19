-- name: CreateTasting :one
INSERT INTO tastings (
  wine_id,
  tasted_on,
  heading,
  notes,
  thoughts,
  score,
  image,
  image_type,
  job_id
) VALUES (
  @wine_id,
  @tasted_on,
  @heading,
  @notes,
  @thoughts,
  @score,
  @image,
  @image_type,
  @job_id
) RETURNING id;

-- The tastings of one wine, newest first, without the images.
-- name: GetTastingsByWine :many
SELECT
  id,
  wine_id,
  tasted_on,
  heading,
  notes,
  thoughts,
  score,
  CAST(length(image) > 0 AS INTEGER) AS has_image
FROM tastings
WHERE wine_id = @wine_id
ORDER BY tasted_on DESC, id DESC;

-- name: GetTastingImage :one
SELECT image, image_type FROM tastings WHERE id = @id;

-- The wine id tells the wine page which tasting to open again.
-- name: UpdateReview :one
UPDATE tastings SET thoughts = @thoughts, score = @score WHERE id = @id RETURNING wine_id;
