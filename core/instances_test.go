package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
)

type instanceConfig struct {
	Value string `mapstructure:"value" validate:"required"`
}

type instanceRootConfig struct {
	App    config.AppConfig `mapstructure:"app"`
	First  instanceConfig   `mapstructure:"first"`
	Second instanceConfig   `mapstructure:"second"`
}

type instanceConsumer struct{ queue string }

func (c *instanceConsumer) Queue() string                                           { return c.queue }
func (c *instanceConsumer) Consume(context.Context, mqcontracts.QueueMessage) error { return nil }

type instancePublisher struct{ id string }

func (p *instancePublisher) Publish(context.Context, mqcontracts.QueueMessage) error { return nil }

func TestNamedInstancesAreIsolated(t *testing.T) {
	dir := t.TempDir()
	data := "first:\n  value: one\nsecond:\n  value: two\napp:\n  banner:\n    enabled: false\n"
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var checked bool
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.ProvideRootConfig[instanceRootConfig](),
		core.ProvideNamedConfig[instanceConfig]("one", "first"),
		core.ProvideNamedConfig[instanceConfig]("two", "second"),
		core.ProvideNamedAs[mqcontracts.QueuePublisher]("one", func() *instancePublisher { return &instancePublisher{id: "one"} }),
		core.ProvideNamedAs[mqcontracts.QueuePublisher]("two", func() *instancePublisher { return &instancePublisher{id: "two"} }),
		core.Provide(fx.Annotate(
			func(cfg *instanceConfig) *instanceConsumer { return &instanceConsumer{queue: cfg.Value} },
			fx.ParamTags(`name:"one"`),
			fx.As(new(mqcontracts.QueueConsumer)),
			fx.ResultTags(`group:"queue_consumers_one"`),
		)),
		core.AsQueueConsumerFor("two", func() *instanceConsumer { return &instanceConsumer{queue: "two"} }),
		core.Invoke(func(in struct {
			fx.In
			First            *instanceConfig             `name:"one"`
			Second           *instanceConfig             `name:"two"`
			FirstPublisher   mqcontracts.QueuePublisher  `name:"one"`
			SecondPublisher  mqcontracts.QueuePublisher  `name:"two"`
			FirstConsumers   []mqcontracts.QueueConsumer `group:"queue_consumers_one"`
			SecondConsumers  []mqcontracts.QueueConsumer `group:"queue_consumers_two"`
			DefaultConsumers core.QueueConsumers
		}) {
			if in.First.Value != "one" || in.Second.Value != "two" ||
				in.FirstPublisher.(*instancePublisher).id != "one" || in.SecondPublisher.(*instancePublisher).id != "two" ||
				len(in.FirstConsumers) != 1 || in.FirstConsumers[0].Queue() != "one" ||
				len(in.SecondConsumers) != 1 || in.SecondConsumers[0].Queue() != "two" || len(in.DefaultConsumers) != 0 {
				t.Errorf("instances were mixed: %+v", in)
			}
			checked = true
		}),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	if !checked {
		t.Fatal("instance assertion was not invoked")
	}
}

func TestInvalidInstanceNameFails(t *testing.T) {
	app := core.New(core.ProvideNamedConfig[instanceConfig]("bad,name", "first"))
	if app.Err() == nil {
		t.Fatal("expected invalid instance name error")
	}
}
