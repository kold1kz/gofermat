package worker

import (
	"context"
	"sync"
	"time"

	"github.com/kold1kz/gofermat/internal/accrual"
	"github.com/kold1kz/gofermat/internal/repository"
	"go.uber.org/zap"
)

type AccrualWorker struct {
	logger          *zap.SugaredLogger
	orderRepository *repository.OrderRepositorySQL
	accrualClient   *accrual.Client

	pollInterval  time.Duration
	batchSize     int
	maxConcurrent int
	processingTTL time.Duration

	mu         sync.Mutex
	pauseUntil time.Time
}

func NewAccrualWorker(
	logger *zap.SugaredLogger,
	orderRepository *repository.OrderRepositorySQL,
	accrualClient *accrual.Client,
	pollInterval time.Duration,
	batchSize int,
	maxConcurrent int,
	processingTTL time.Duration,
) *AccrualWorker {
	if maxConcurrent <= 0 {
		maxConcurrent = 1
	}
	if batchSize <= 0 {
		batchSize = 1
	}
	if processingTTL <= 0 {
		processingTTL = 2 * time.Minute
	}

	return &AccrualWorker{
		logger:          logger,
		orderRepository: orderRepository,
		accrualClient:   accrualClient,
		pollInterval:    pollInterval,
		batchSize:       batchSize,
		maxConcurrent:   maxConcurrent,
		processingTTL:   processingTTL,
	}
}

func (worker *AccrualWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(worker.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			worker.logger.Infow("accrual_worker_stopped")
			return
		case <-ticker.C:
			worker.tick(ctx)
		}
	}
}

func (worker *AccrualWorker) tick(ctx context.Context) {

	if worker.isPaused() {
		return
	}

	orders, err := worker.orderRepository.ClaimOrders(ctx, worker.batchSize, worker.processingTTL)
	if err != nil {
		worker.logger.Errorw("claim_orders_failed", "error", err)
		return
	}
	if len(orders) == 0 {
		return
	}

	sem := make(chan struct{}, worker.maxConcurrent)
	var waitGroup sync.WaitGroup

	for _, order := range orders {
		select {
		case <-ctx.Done():
			return
		default:
		}

		waitGroup.Add(1)
		sem <- struct{}{}

		currentOrder := order
		go func() {
			defer waitGroup.Done()
			defer func() { <-sem }()

			worker.processOne(ctx, currentOrder.Number)
		}()
	}

	waitGroup.Wait()
}

func (worker *AccrualWorker) processOne(ctx context.Context, orderNumber string) {
	info, err := worker.accrualClient.GetOrderInfo(ctx, orderNumber)
	if err != nil {
		if tooMany, ok := err.(accrual.TooManyRequestsError); ok {
			worker.setPause(tooMany.RetryAfter)
			worker.logger.Warnw("accrual_rate_limited", "retry_after", tooMany.RetryAfter)
			return
		}

		worker.logger.Errorw("accrual_request_failed", "order", orderNumber, "error", err)
		return
	}
	
	if info == nil {
		return
	}

	newStatus := mapExternalStatus(info.Status)

	if err := worker.orderRepository.ApplyAccrualResultTx(ctx, orderNumber, newStatus, info.Accrual); err != nil {
		worker.logger.Errorw("apply_result_failed", "order", orderNumber, "error", err)
		return
	}
}

func (worker *AccrualWorker) isPaused() bool {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	if worker.pauseUntil.IsZero() {
		return false
	}

	if time.Now().Before(worker.pauseUntil) {
		return true
	}

	worker.pauseUntil = time.Time{}
	return false
}

func (worker *AccrualWorker) setPause(retryAfter time.Duration) {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	until := time.Now().Add(retryAfter)
	if until.After(worker.pauseUntil) {
		worker.pauseUntil = until
	}
}

func mapExternalStatus(external string) string {
	switch external {
	case "INVALID":
		return "INVALID"
	case "PROCESSED":
		return "PROCESSED"
	case "REGISTERED", "PROCESSING":
		return "PROCESSING"
	default:
		return "PROCESSING"
	}
}
