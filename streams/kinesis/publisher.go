package streamskinesis

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kinesis"

	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Publisher struct {
	client API
	cfg    *Config
}

func NewPublisher(client API, cfg *Config) *Publisher {
	return &Publisher{
		client: client,
		cfg:    cfg,
	}
}

func (p *Publisher) Publish(ctx context.Context, record streamcontracts.StreamRecord) error {
	streamName := record.Topic
	if streamName == "" {
		streamName = p.cfg.StreamName
	}
	if streamName == "" {
		return errors.New("streams/kinesis: stream name is required")
	}

	partitionKey := string(record.Key)
	if partitionKey == "" {
		partitionKey = "default"
	}

	_, err := p.client.PutRecord(ctx, &kinesis.PutRecordInput{
		StreamName:   aws.String(streamName),
		PartitionKey: aws.String(partitionKey),
		Data:         record.Value,
	})
	return err
}

var _ streamcontracts.StreamPublisher = (*Publisher)(nil)
