//go:build integration

package tests_test

import (
	"context"
	"fmt"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/rabbitmq"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/sender"
	storageEvent "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
	sqlstorage "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage/sql"
)

type noopLog struct{}

func (noopLog) Debug(string) {}
func (noopLog) Info(string)  {}
func (noopLog) Error(string) {}

var _ = Describe("sender", func() {
	var (
		ctx       context.Context
		cancel    context.CancelFunc
		storage   *sqlstorage.Storage
		consumer  *rabbitmq.Consumer
		publisher *rabbitmq.Publisher
		done      chan error
	)

	BeforeEach(func() {
		calendarDSN, exists := os.LookupEnv("TEST_CALENDAR_DSN")
		Expect(exists).To(BeTrue(), "TEST_CALENDAR_DSN is not set")

		rabbitDSN, exists := os.LookupEnv("TEST_RABBITMQ_DSN")
		Expect(exists).To(BeTrue(), "TEST_RABBITMQ_DSN is not set")

		ctx, cancel = context.WithCancel(context.Background())

		storage = sqlstorage.New(calendarDSN)
		Expect(storage.Connect(ctx)).To(Succeed())
		DeferCleanup(func() {
			closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer closeCancel()

			Expect(storage.Close(closeCtx)).To(Succeed())
		})

		suffix := fmt.Sprintf("%d", time.Now().UnixNano())
		exchange := "test.sender.events." + suffix
		queue := "test.sender.notifications." + suffix
		routingKey := "users.#"

		var err error
		consumer, err = rabbitmq.NewConsumer(noopLog{}, rabbitDSN, exchange, queue, routingKey)
		Expect(err).ToNot(HaveOccurred())
		DeferCleanup(func() {
			Expect(consumer.Close()).To(Succeed())
		})
		Expect(consumer.Connect()).To(Succeed())

		publisher, err = rabbitmq.NewPublisher(noopLog{}, rabbitDSN, exchange)
		Expect(err).ToNot(HaveOccurred())
		DeferCleanup(func() {
			Expect(publisher.Close()).To(Succeed())
		})
		Expect(publisher.Connect()).To(Succeed())

		s := sender.New(storage, consumer, noopLog{})
		done = make(chan error, 1)
		go func() {
			done <- s.Start(ctx)
		}()

		DeferCleanup(func() {
			cancel()
			Eventually(done, 5*time.Second, 50*time.Millisecond).Should(Receive(BeNil()))
		})
	})

	It("marks event as sended", func() {
		event := storageEvent.NewEvent()
		event.UserID = 2
		event.Title = "Встреча"
		// Событие в будущем, чтобы фоновый calendar-scheduler (NOTIFY=2s)
		// не опубликовал его раньше ручной публикации в тесте.
		event.OnDate = time.Now().UTC().Add(time.Hour).Truncate(time.Second)
		event.Duration = 30 * time.Second
		event.NotificateBefore = time.Minute

		Expect(storage.Add(ctx, *event)).To(Succeed())
		DeferCleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cleanupCancel()

			_ = storage.Delete(cleanupCtx, event.ID)
		})

		found, err := storage.GetByID(ctx, event.ID)
		Expect(err).ToNot(HaveOccurred())
		Expect(found.IsSended).To(BeFalse())

		Expect(publisher.Publish(ctx, fmt.Sprintf("users.%d", event.UserID), *event)).To(Succeed())

		Eventually(func() bool {
			found, err := storage.GetByID(ctx, event.ID)

			return err == nil && found.IsSended
		}, 5*time.Second, 50*time.Millisecond).Should(BeTrue())
	})
})
