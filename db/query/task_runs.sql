-- name: CreateTaskRun :one

-- INSERT INTO task_runs (
--        task_id, run_type, run_status, run_message, begin_time, end_time
-- ) VALUES (
--        $1, $2, $3, $4, $5, $6
-- ) RETURNING *;
INSERT INTO task_runs (
       task_id, attempt, run_status, run_message, begin_time, end_time
) VALUES (
       $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: UpdateTaskRun :one
UPDATE task_runs
SET
    run_status = COALESCE(sqlc.narg(run_status), run_status),
    run_message = COALESCE(sqlc.narg(run_message), run_message),
    end_time = COALESCE(sqlc.narg(end_time), (now()))
WHERE
    id = sqlc.arg(id)
RETURNING *;
