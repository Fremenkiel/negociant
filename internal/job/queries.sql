-- name: GetJob :one
SELECT * FROM jobs WHERE id = @id;

-- One page of the inbox, newest first. The ids are UUIDv7, so they sort by time.
-- An empty status gives every status. An empty before gives the first page.
-- name: GetJobsPage :many
SELECT * FROM jobs
WHERE (CAST(@status AS TEXT) = '' OR status = @status)
  AND (CAST(@before AS TEXT) = '' OR id < @before)
ORDER BY id DESC
LIMIT @size;

-- name: GetRecentJobs :many
SELECT * FROM jobs ORDER BY created_at DESC LIMIT @size;

-- name: CountJobsByStatus :one
SELECT COUNT(*) FROM jobs WHERE status = @status;

-- name: CountJobsSince :one
SELECT COUNT(*) FROM jobs WHERE created_at >= @since;

-- The oldest job that waits for the worker.
-- A "processing" job was stopped by a restart, so it goes first.
-- name: GetNextJob :one
SELECT * FROM jobs
WHERE status IN ('processing', 'queued')
ORDER BY status = 'queued', created_at, rowid
LIMIT 1;

-- name: CreateJob :one
INSERT INTO jobs (
  id,
  kind,
  file_name,
  file_type,
  context,
  source_hash
) VALUES (
  @id,
  @kind,
  @file_name,
  @file_type,
  @context,
  @source_hash
) RETURNING *;

-- name: UpdateJobStatus :exec
UPDATE jobs SET status = @status, error = @error WHERE id = @id;

-- A rework keeps the file and its OCR text. The worker reads the result for the note.
-- name: QueueRework :exec
UPDATE jobs SET status = 'queued', error = '', result = @result, duplicate = '' WHERE id = @id;

-- name: UpdateJobResult :exec
UPDATE jobs SET status = 'review', error = '', result = @result, duplicate = @duplicate WHERE id = @id;

-- The completed_at time starts the 3 days until the job is deleted.
-- name: CompleteJob :exec
UPDATE jobs SET status = 'completed', error = '', result = @result, result_id = @result_id, completed_at = unixepoch() WHERE id = @id;

-- name: DeleteJob :exec
DELETE FROM jobs WHERE id = @id;

-- Only completed jobs. The other statuses wait for the user.
-- The files go with the job, because job_files deletes on cascade.
-- name: DeleteCompletedBefore :execrows
DELETE FROM jobs WHERE status = 'completed' AND completed_at < @before;

-- name: CreateJobFile :exec
INSERT INTO job_files (
  job_id,
  role,
  name,
  mime_type,
  data
) VALUES (
  @job_id,
  @role,
  @name,
  @mime_type,
  @data
);

-- name: GetJobFiles :many
SELECT * FROM job_files WHERE job_id = @job_id ORDER BY id;

-- The files without their data, for the pages that only list them.
-- name: GetJobFileInfos :many
SELECT id, role, name, mime_type, CAST(length(data) AS INTEGER) AS size
FROM job_files
WHERE job_id = @job_id
ORDER BY id;

-- name: UpdateJobFileText :exec
UPDATE job_files SET text = @text WHERE id = @id;

-- name: GetJobFileByRole :one
SELECT * FROM job_files WHERE job_id = @job_id AND role = @role ORDER BY id LIMIT 1;

-- One file of the job. The job id makes sure that a file of another job is never served.
-- name: GetJobFile :one
SELECT * FROM job_files WHERE job_id = @job_id AND id = @id;
