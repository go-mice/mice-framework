package greeting

type Config struct {
	Message string `mapstructure:"message" validate:"required"`
}

type Service struct {
	message string
}

func NewService(cfg Config) *Service {
	return &Service{message: cfg.Message}
}

func (s *Service) Greet(name string) string {
	return s.message + ", " + name
}
