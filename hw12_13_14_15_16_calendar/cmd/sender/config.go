package main

import (
	"strings"

	"github.com/spf13/viper"
)

// При желании конфигурацию можно вынести в internal/config.
// Организация конфига в main принуждает нас сужать API компонентов, использовать
// при их конструировании только необходимые параметры, а также уменьшает вероятность циклической зависимости.
type Config struct {
	Logger  LoggerConf  `mapstructure:"logger"`
	Queue   QueueConf   `mapstructure:"queue"`
	Storage StorageConf `mapstructure:"storage"`
}

type LoggerConf struct {
	Level  string `mapstructure:"level"`
	Output string `mapstructure:"output"`
}

type StorageConf struct {
	Type string `mapstructure:"type"`
	DSN  string `mapstructure:"dsn"`
}

type QueueConf struct {
	URL        string `mapstructure:"url"`
	Exchange   string `mapstructure:"exchange"`
	Name       string `mapstructure:"name"`
	RoutingKey string `mapstructure:"routingKey"`
}

func NewConfig() Config {
	return Config{}
}

func (c *Config) ParseFile(configPath string) error {
	viper.SetConfigFile(configPath)

	// префикс, чтобы не пересекаться с чужими переменными
	viper.SetEnvPrefix("CALENDAR")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	// разрешить подхват env для ключей из конфига
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return err
	}

	err := viper.Unmarshal(&c)
	if err != nil {
		return err
	}

	return nil
}
