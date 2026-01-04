// Package worker содержит фоновую обработку заказов: опрос внешней системы начислений
// и обновление статусов/начислений в базе данных.
package worker

import (
	"context"
	"sync"
	"time"

	"github.com/kold1kz/gofermat/internal/accrual"
	"github.com/kold1kz/gofermat/internal/repository"
	"go.uber.org/zap"
)

// AccrualWorker — фоновый воркер, который периодически:
//
//  1. выбирает пачку заказов (NEW/просроченный PROCESSING) из БД,
//  2. запрашивает по ним статус/начисления во внешнем сервисе начислений,
//  3. сохраняет результат в БД транзакционно.
//
// Воркер ограничивает параллелизм обработки заказов (maxConcurrent) и умеет
// "ставить себя на паузу" при ответе 429 Too Many Requests от внешнего сервиса.
type AccrualWorker struct {
	logger          *zap.SugaredLogger
	orderRepository *repository.OrderRepositorySQL
	accrualClient   *accrual.Client

	// Интервал опроса очереди заказов.
	pollInterval time.Duration
	// Сколько заказов брать из БД за один тик.
	batchSize int
	// Максимум одновременно обрабатываемых заказов.
	maxConcurrent int
	// Сколько времени заказ может висеть в PROCESSING без обновления
	// (после чего он снова становится "кандидатом" на обработку).
	processingTTL time.Duration

	// Пауза при rate-limit (429). Защищено мьютексом, т.к. может выставляться
	// из разных goroutine в processOne.
	mu         sync.Mutex
	pauseUntil time.Time
}

// NewAccrualWorker создаёт новый воркер для обработки начислений.
//
// Параметры:
//   - logger: логгер для структурированных сообщений;
//   - orderRepository: репозиторий заказов (используется для выборки/обновления);
//   - accrualClient: HTTP-клиент внешнего сервиса начислений;
//   - pollInterval: интервал опроса БД;
//   - batchSize: размер пачки заказов за тик;
//   - maxConcurrent: лимит параллелизма;
//   - processingTTL: TTL для "зависших" PROCESSING.
//
// Если batchSize/maxConcurrent/processingTTL заданы некорректно (<=0),
// используются безопасные значения по умолчанию.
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

// Run запускает основной цикл воркера.
//
// Воркер работает до отмены контекста ctx.
// Раз в pollInterval вызывает tick(ctx), где забирает и обрабатывает заказы.
// При отмене ctx корректно завершает работу и пишет соответствующий лог.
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

// tick — один шаг обработки:
//   - проверяет, не стоит ли воркер на паузе из-за 429,
//   - пытается "захватить" пачку заказов (ClaimOrders),
//   - запускает обработку заказов параллельно с ограничением maxConcurrent.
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

	// Семафор для ограничения параллелизма.
	sem := make(chan struct{}, worker.maxConcurrent)
	var waitGroup sync.WaitGroup

	for _, order := range orders {
		// Если приложение завершает работу — выходим.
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

// processOne обрабатывает один заказ:
//   - делает запрос во внешний сервис начислений,
//   - при 429 ставит воркер на паузу,
//   - при успешном ответе применяет результат в БД транзакционно.
func (worker *AccrualWorker) processOne(ctx context.Context, orderNumber string) {
	info, err := worker.accrualClient.GetOrderInfo(ctx, orderNumber)
	if err != nil {
		// Rate limit: останавливаем обработку на Retry-After.
		if tooMany, ok := err.(accrual.TooManyRequestsError); ok {
			worker.setPause(tooMany.RetryAfter)
			worker.logger.Warnw("accrual_rate_limited", "retry_after", tooMany.RetryAfter)
			return
		}

		worker.logger.Errorw("accrual_request_failed", "order", orderNumber, "error", err)
		return
	}

	// 204 No Content — заказ не зарегистрирован во внешней системе.
	if info == nil {
		return
	}

	newStatus := mapExternalStatus(info.Status)

	if err := worker.orderRepository.ApplyAccrualResultTx(ctx, orderNumber, newStatus, info.Accrual); err != nil {
		worker.logger.Errorw("apply_result_failed", "order", orderNumber, "error", err)
		return
	}
}

// isPaused возвращает true, если воркер находится на паузе (из-за 429).
// Если пауза уже истекла — сбрасывает pauseUntil и возвращает false.
func (worker *AccrualWorker) isPaused() bool {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	if worker.pauseUntil.IsZero() {
		return false
	}

	if time.Now().Before(worker.pauseUntil) {
		return true
	}

	// Пауза истекла — сбрасываем.
	worker.pauseUntil = time.Time{}
	return false
}

// setPause выставляет паузу на retryAfter.
// Если пауза уже стоит и она "дольше" — не сокращаем её.
func (worker *AccrualWorker) setPause(retryAfter time.Duration) {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	until := time.Now().Add(retryAfter)
	if until.After(worker.pauseUntil) {
		worker.pauseUntil = until
	}
}

// mapExternalStatus преобразует статусы внешнего сервиса начислений
// в статусы, используемые в нашей системе.
//
// Внешние статусы:
//   - REGISTERED, PROCESSING -> PROCESSING
//   - INVALID -> INVALID
//   - PROCESSED -> PROCESSED
//
// Неизвестные статусы по умолчанию считаем как PROCESSING.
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
