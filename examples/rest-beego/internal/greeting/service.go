package greeting

import appconfig "github.com/go-mice/mice-framework/examples/rest-beego/internal/config"

type Service struct {
	cfg *appconfig.Config
}

func NewService(cfg *appconfig.Config) *Service {
	return &Service{cfg: cfg}
}

func (s *Service) Greet(name string) string {
	return s.cfg.Greeting.Message + ", " + name
}
