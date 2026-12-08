package platform

import (
	"os"

	"sevenlink.im/pkg/config"
	"sevenlink.im/pkg/timezone"
)

type Settings struct {
	HTTPAddr string `mapstructure:"http_addr"`
	Timezone string `mapstructure:"timezone"`
}

func LoadSettings() (Settings, error) {
	var settings Settings
	if file := os.Getenv("IM_CONFIG_FILE"); file != "" {
		if err := config.LoadStrict(file, &settings); err != nil {
			return Settings{}, err
		}
	}
	if value, found := os.LookupEnv("IM_HTTP_ADDR"); found {
		settings.HTTPAddr = value
	}
	if value, found := os.LookupEnv("IM_TIMEZONE"); found {
		settings.Timezone = value
	}
	return settings, timezone.SetTimezone(settings.Timezone)
}
