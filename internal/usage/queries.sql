-- name: CreateUsage :exec
INSERT INTO llm_usage (
  job_id,
  model,
  prompt_version,
  prompt_tokens,
  completion_tokens,
  pages,
  cost_micros,
  duration_ms
) VALUES (
  @job_id,
  @model,
  @prompt_version,
  @prompt_tokens,
  @completion_tokens,
  @pages,
  @cost_micros,
  @duration_ms
);

-- The last model request of a job. The OCR requests are left out,
-- because the review page shows the model that made the result.
-- name: GetUsageByJob :one
SELECT * FROM llm_usage WHERE job_id = @job_id AND prompt_version != 'ocr' ORDER BY id DESC LIMIT 1;

-- name: GetUsageSince :one
SELECT
  COUNT(*) AS requests,
  CAST(COALESCE(SUM(prompt_tokens + completion_tokens), 0) AS INTEGER) AS tokens,
  CAST(COALESCE(SUM(cost_micros), 0) AS INTEGER) AS cost_micros
FROM llm_usage
WHERE created_at >= @since;
