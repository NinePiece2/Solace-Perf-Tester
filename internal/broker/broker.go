package broker

import (
	"solace.dev/go/messaging"
	"solace.dev/go/messaging/pkg/solace"
	"solace.dev/go/messaging/pkg/solace/config"
)

type Config struct {
	Host           string
	VPN            string
	Username       string
	Password       string
	TrustStorePath string
}

func ConfigFromEnv(getenv func(string) string) Config {
	return Config{
		Host:           envOrDefault(getenv, "SOLACE_HOST", "tcp://localhost:55555"),
		VPN:            envOrDefault(getenv, "SOLACE_VPN", "default"),
		Username:       envOrDefault(getenv, "SOLACE_USERNAME", "default"),
		Password:       envOrDefault(getenv, "SOLACE_PASSWORD", "default"),
		TrustStorePath: getenv("SOLACE_TRUST_STORE"),
	}
}

func NewMessagingService(cfg Config) (solace.MessagingService, error) {
	serviceProperties := config.ServicePropertyMap{
		config.TransportLayerPropertyHost: cfg.Host,
		config.ServicePropertyVPNName:     cfg.VPN,
	}
	if cfg.TrustStorePath != "" {
		serviceProperties[config.TransportLayerSecurityPropertyTrustStorePath] = cfg.TrustStorePath
	}

	service, err := messaging.NewMessagingServiceBuilder().
		FromConfigurationProvider(serviceProperties).
		WithAuthenticationStrategy(config.BasicUserNamePasswordAuthentication(cfg.Username, cfg.Password)).
		Build()
	if err != nil {
		return nil, err
	}
	if err := service.Connect(); err != nil {
		return nil, err
	}
	return service, nil
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}
	return fallback
}
