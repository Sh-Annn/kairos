package scheduler

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	db "github.com/Sh-Annn/kairos/db/sqlc"
	"github.com/Sh-Annn/kairos/internal/domain"
	"github.com/Sh-Annn/kairos/internal/executor"
)

type Scheduler struct {
	queries  db.Querier
	executor executor.Executor
	interval time.Duration
	wg       sync.WaitGroup
}

func NewScheduler(database db.Querier, executor executor.Executor, interval time.Duration) *Scheduler {
	return &Scheduler{
		queries:  database,
		executor: executor,
		interval: interval,
		wg:       sync.WaitGroup{},
	}
}

// Main Loop
func (s *Scheduler) Run(ctx context.Context, sigChan chan os.Signal) error {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	CreateNewTask(ctx, s.queries)

	var err error
	for {
		select {
		case <-ctx.Done():
			log.Println("close from s.Run")
			s.wg.Wait()
			return nil
		case <-ticker.C:
			err = s.Check(ctx)
			if err != nil {
				return err
			}
		}
	}
}

// List Tasks from database, and run them
func (s *Scheduler) Check(ctx context.Context) error {
	queryTasks, err := s.queries.ListDueTasks(ctx, 10)
	if err != nil {
		log.Println(fmt.Errorf("failed to query tasks, %w", err))
	}

	if len(queryTasks) <= 0 {
		log.Println("no tasks needs run for now, continue check...")
		return nil
	}

	// Who manage the number of retry? Praboly the function execTask,
	// all function call returns them error, then execTask actually
	// clean up.
	log.Println("*************************************************")
	for _, task := range queryTasks {
		taskRunsParams := db.CreateTaskRunParams{
			TaskID:  task.ID,
			Attempt: task.RetryCount + 1,
			RunMessage: sql.NullString{
				Valid: false,
			},
			BeginTime: time.Now(),
		}
		_, _ = s.queries.CreateTaskRun(ctx, taskRunsParams)

		err := s.execTask(ctx, &task, taskRunsParams)
		if err != nil {
			log.Println(err)
		}

	}
	log.Println("*************************************************")
	return nil
}

type Result struct {
	body []byte
	err  error
}

// execute each task
func (s *Scheduler) execTask(ctx context.Context, task *db.Task, taskRunsParams db.CreateTaskRunParams) error {
	log.Printf("task_id: %d, next_run_at: %v\n", task.ID, task.NextRunAt)

	// Call HTTP
	execCtx, execCannel := context.WithTimeout(ctx, time.Duration(task.TimeoutSeconds)*time.Second)
	defer execCannel()

	resultChan := make(chan Result, 1)
	go func() {
		body, execErr := s.executor.Exec(execCtx, task.HandlerConfig)
		resultChan <- Result{
			body: body,
			err:  execErr,
		}
	}()

	//body, execErr := s.executor.Exec(execCtx, task.HandlerConfig)

	select {
	case <-ctx.Done():
		log.Println("===> execTask: canceled")
		taskRunsParams.RunStatus = sql.NullString{
			String: "canceled",
			Valid:  true,
		}
		taskRunsParams.RunMessage = sql.NullString{
			String: "canceled",
			Valid:  true,
		}
		taskRunsParams.EndTime = time.Now()
		_, _ = s.queries.CreateTaskRun(context.Background(), taskRunsParams)
		return fmt.Errorf("user canceled")
	case <-time.After(time.Duration(task.TimeoutSeconds) * time.Second):
		log.Println("===> execTask: timeout")
		taskRunsParams.RunStatus = sql.NullString{
			String: "failed",
			Valid:  true,
		}
		taskRunsParams.RunMessage = sql.NullString{
			String: "timeout",
			Valid:  true,
		}
		taskRunsParams.EndTime = time.Now()
		_, _ = s.queries.CreateTaskRun(context.Background(), taskRunsParams)
		return fmt.Errorf("timeout")
	case result := <-resultChan:
		if result.err != nil {
			taskRunsParams.RunStatus = sql.NullString{
				String: "",
				Valid:  false,
			}
			taskRunsParams.RunMessage = sql.NullString{
				String: result.err.Error(),
				Valid:  true,
			}
			taskRunsParams.EndTime = time.Now()

			_, _ = s.queries.CreateTaskRun(context.Background(), taskRunsParams)
			return s.HandleFailure(ctx, task, result.err)
		}

		log.Println(string(result.body))
		taskRunsParams.EndTime = time.Now()
		_, _ = s.queries.CreateTaskRun(context.Background(), taskRunsParams)
		return s.HandleSuccess(ctx, task)
	}
}

func CreateNewTask(ctx context.Context, queries db.Querier) {
	// ctx is for CreateTask
	ctx, Cannel := context.WithTimeout(context.Background(), time.Duration(5*time.Second))
	defer Cannel()

	handlerConfig := domain.HandlerConfig{
		URL:    "https://httpbin.org/get",
		Method: "GET",
	}
	data, err := json.Marshal(handlerConfig)
	if err != nil {
		panic(err)
	}
	task, err := queries.CreateTask(ctx, db.CreateTaskParams{
		TaskType:      "http",
		HandlerConfig: json.RawMessage(data),

		ScheduleType: "once",
		IntervalSeconds: sql.NullInt32{
			Int32: domain.RandomInt(30, 60),
			Valid: true,
		},
		Timezone:       "Asia/Shanghai",
		MaxRetry:       domain.RandomInt(1, 3),
		RetryBackoff:   domain.RandomInt(2, 5),
		TimeoutSeconds: domain.RandomInt(10, 30),
		NextRunAt:      time.Now().Add(time.Duration(10 * time.Second)),
	})
	if err != nil {
		log.Println(fmt.Errorf("failed to create task: %w", err))
		return
	}
	log.Printf("task: %+v\n", task)
}

func (s *Scheduler) CreateTaskRun(ctx context.Context, params db.CreateTaskRunParams) error {
	_, err := s.queries.CreateTaskRun(ctx, params)
	if err != nil {
		return err
	}
	return nil
}
