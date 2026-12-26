package streamskinesis_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kinesis"
	"github.com/aws/aws-sdk-go-v2/service/kinesis/types"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
	streamskinesis "github.com/go-mice/mice-framework/streams/kinesis"
)

type testRootConfig struct {
	App     config.AppConfig `mapstructure:"app"`
	Streams struct {
		Kinesis streamskinesis.Config `mapstructure:"kinesis"`
	} `mapstructure:"streams"`
}

type fakeKinesisAPI struct {
	mu      sync.Mutex
	records []types.Record
	puts    int
}

func (f *fakeKinesisAPI) PutRecord(_ context.Context, in *kinesis.PutRecordInput, _ ...func(*kinesis.Options)) (*kinesis.PutRecordOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	now := time.Now().UTC()
	f.records = append(f.records, types.Record{
		Data:                        in.Data,
		PartitionKey:                in.PartitionKey,
		SequenceNumber:              aws.String("100"),
		ApproximateArrivalTimestamp: &now,
	})
	return &kinesis.PutRecordOutput{ShardId: aws.String("shard-0")}, nil
}

func (f *fakeKinesisAPI) DescribeStreamSummary(_ context.Context, _ *kinesis.DescribeStreamSummaryInput, _ ...func(*kinesis.Options)) (*kinesis.DescribeStreamSummaryOutput, error) {
	return &kinesis.DescribeStreamSummaryOutput{}, nil
}

func (f *fakeKinesisAPI) ListShards(_ context.Context, _ *kinesis.ListShardsInput, _ ...func(*kinesis.Options)) (*kinesis.ListShardsOutput, error) {
	return &kinesis.ListShardsOutput{
		Shards: []types.Shard{{ShardId: aws.String("shard-0")}},
	}, nil
}

func (f *fakeKinesisAPI) GetShardIterator(_ context.Context, _ *kinesis.GetShardIteratorInput, _ ...func(*kinesis.Options)) (*kinesis.GetShardIteratorOutput, error) {
	return &kinesis.GetShardIteratorOutput{ShardIterator: aws.String("iter-1")}, nil
}

func (f *fakeKinesisAPI) GetRecords(_ context.Context, _ *kinesis.GetRecordsInput, _ ...func(*kinesis.Options)) (*kinesis.GetRecordsOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]types.Record, len(f.records))
	copy(out, f.records)
	f.records = nil
	return &kinesis.GetRecordsOutput{
		Records:           out,
		NextShardIterator: aws.String("iter-2"),
	}, nil
}

type captureConsumer struct {
	ch chan streamcontracts.StreamRecord
}

func (c *captureConsumer) Topic() string { return "events-stream" }
func (c *captureConsumer) Consume(_ context.Context, rec streamcontracts.StreamRecord) error {
	c.ch <- rec
	return nil
}

func TestKinesisPublishConsumeHealthAndShutdown(t *testing.T) {
	cfgDir := t.TempDir()
	yaml := `
app:
  name: kinesis-test
  banner:
    enabled: false
  log:
    level: info
    format: json
streams:
  kinesis:
    region: us-east-1
    stream_name: events-stream
    endpoint: http://localhost:4566
    poll_interval: 20ms
    shutdown_timeout: 2s
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	fake := &fakeKinesisAPI{}
	received := make(chan streamcontracts.StreamRecord, 1)

	var pub streamcontracts.StreamPublisher
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		streamskinesis.Module(),
		core.Decorate(func(streamskinesis.API) streamskinesis.API { return fake }),
		core.AsStreamConsumer(func() *captureConsumer { return &captureConsumer{ch: received} }),
		core.Populate(&pub, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		if err := app.Stop(stopCtx); err != nil {
			t.Errorf("app.Stop failed: %v", err)
		}
	}()

	if err := pub.Publish(ctx, streamcontracts.StreamRecord{
		Topic: "events-stream",
		Key:   []byte("order-1"),
		Value: []byte(`{"id":"order-1"}`),
	}); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}

	select {
	case rec := <-received:
		if string(rec.Key) != "order-1" || string(rec.Value) != `{"id":"order-1"}` {
			t.Fatalf("unexpected record: %+v", rec)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for kinesis consumer to receive record")
	}

	for _, chk := range checks {
		if chk.Name() == "kinesis" {
			if err := chk.Check(ctx); err != nil {
				t.Fatalf("kinesis health check failed: %v", err)
			}
		}
	}
}
