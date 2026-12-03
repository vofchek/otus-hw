package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/logger"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/rabbitmq"
)

var configFile string

const codeError = 1

func init() {
	flag.StringVar(&configFile, "config", "./config.toml", "Path to configuration file")
}

type EventConsumer interface {
	Consume(ctx context.Context) error
	Connect() error
	Close() error
}

func main() {
	flag.Parse()

	config := NewConfig()
	err := config.ParseFile(configFile)
	if err != nil {
		log.Fatal("cant parse config, err: ", err)
	}

	logg, err := logger.New(config.Logger.Level, config.Logger.Output)
	if err != nil {
		log.Fatal("cant create logger, err: ", err)
	}

	code, err := run(config, logg)
	if code > 0 {
		logg.Error(err.Error())
		logg.Close()

		os.Exit(code)
	}

	logg.Close()
}

// функция запуска приложения, создана из-за того что надо закрывать файл лога.
// чтобы не дублировать logg.Close() в коде.
func run(config Config, logg *logger.Logger) (int, error) {
	// передаём адрес для сервера(лучше передавать конфиг в server.Start)
	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP,
	)
	defer cancel()

	eventConsumer, err := newEventConsumer(config, logg)
	if err != nil {
		return codeError, fmt.Errorf("cant create consumer, err: %w", err)
	}

	if err := eventConsumer.Connect(); err != nil {
		return codeError, fmt.Errorf("cant connect consumer, err: %w", err)
	}

	defer func() {
		if err := eventConsumer.Close(); err != nil {
			logg.Error("cant disconnect queue, err: " + err.Error())
		}
	}()

	if err := eventConsumer.Consume(ctx); err != nil {
		return codeError, fmt.Errorf("cant consume notifications, err: %w", err)
	}

	return 0, nil
}

func newEventConsumer(config Config, logg *logger.Logger) (EventConsumer, error) {
	return rabbitmq.NewConsumer(
		logg,
		config.Queue.URL,
		config.Queue.Exchange,
		config.Queue.Name,
		config.Queue.RoutingKey,
	)
}
