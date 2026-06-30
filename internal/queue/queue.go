package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"

	"codemate-review/internal/model"
)

const (
	// DefaultTopic 默认 Kafka Topic
	DefaultTopic = "codemate-review-jobs"
	// DefaultGroupID 默认消费者组
	DefaultGroupID = "codemate-review-workers"
	// MaxProcessingTime 任务最大处理时间
	MaxProcessingTime = 10 * time.Minute
)

// Producer Kafka 消息生产者
type Producer struct {
	writer *kafka.Writer
}

// NewProducer 创建 Kafka Producer
// brokers 示例: []string{"127.0.0.1:9092"}
func NewProducer(brokers []string, topic string) *Producer {
	return &Producer{
		writer: &kafka.Writer{
			Addr:     kafka.TCP(brokers...),
			Topic:    topic,
			Balancer: &kafka.LeastBytes{},
			// 至少一次语义
			RequiredAcks: kafka.RequireOne,
			// 异步写入提升吞吐
			Async: true,
		},
	}
}

// Enqueue 将审查任务发送到 Kafka
func (p *Producer) Enqueue(ctx context.Context, job *model.ReviewJob) (string, error) {
	data, err := json.Marshal(job)
	if err != nil {
		return "", fmt.Errorf("marshal review job: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(fmt.Sprintf("%s/%d", job.RepoFullName, job.PRNumber)),
		Value: data,
		Headers: []kafka.Header{
			{Key: "repo", Value: []byte(job.RepoFullName)},
			{Key: "pr", Value: []byte(fmt.Sprintf("%d", job.PRNumber))},
			{Key: "sha", Value: []byte(job.HeadSha)},
		},
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return "", fmt.Errorf("kafka write message: %w", err)
	}

	return fmt.Sprintf("%s/%d@%s", job.RepoFullName, job.PRNumber, job.HeadSha[:8]), nil
}

// Close 关闭生产者
func (p *Producer) Close() error {
	return p.writer.Close()
}

// Consumer Kafka 消息消费者
type Consumer struct {
	reader  *kafka.Reader
	stopCh  chan struct{}
	brokers []string
	topic   string
	groupID string
	rdb     redis.UniversalClient // 可选，用于 cancel 键检测
}

// NewConsumer 创建 Kafka Consumer
func NewConsumer(brokers []string, topic, groupID string) *Consumer {
	return &Consumer{
		brokers: brokers,
		topic:   topic,
		groupID: groupID,
		stopCh:  make(chan struct{}),
	}
}

// WithRedis 附加 Redis 客户端，用于 cancel 键检测
func (c *Consumer) WithRedis(rdb redis.UniversalClient) *Consumer {
	c.rdb = rdb
	return c
}

// Start 启动消费者 goroutine，持续从 Kafka 读取任务
func (c *Consumer) Start(handler func(ctx context.Context, job *model.ReviewJob) error) {
	c.reader = kafka.NewReader(kafka.ReaderConfig{
		Brokers:     c.brokers,
		Topic:       c.topic,
		GroupID:     c.groupID,
		StartOffset: kafka.LastOffset,
		MinBytes:    1,
		MaxBytes:    10 * 1024 * 1024, // 10MB
		MaxWait:     3 * time.Second,
	})

	go func() {
		log.Printf("[queue] kafka consumer started: topic=%s group=%s brokers=%v", c.topic, c.groupID, c.brokers)
		for {
			select {
			case <-c.stopCh:
				log.Printf("[queue] kafka consumer stopping")
				return
			default:
				c.consume(handler)
			}
		}
	}()
}

// Stop 停止消费者
func (c *Consumer) Stop() {
	close(c.stopCh)
	if c.reader != nil {
		_ = c.reader.Close()
	}
}

func (c *Consumer) consume(handler func(ctx context.Context, job *model.ReviewJob) error) {
	ctx := context.Background()

	msg, err := c.reader.FetchMessage(ctx)
	if err != nil {
		// 超时或临时错误，继续循环
		return
	}

	var job model.ReviewJob
	if err := json.Unmarshal(msg.Value, &job); err != nil {
		log.Printf("[queue] unmarshal message failed: %v, committing", err)
		_ = c.reader.CommitMessages(ctx, msg)
		return
	}

	// 如果配置了 Redis，检查 cancel 键
	if c.rdb != nil {
		cancelled, err := IsCancelled(ctx, c.rdb, job.RepoFullName, job.PRNumber)
		if err != nil {
			log.Printf("[queue] check cancel key failed: %v", err)
		} else if cancelled {
			log.Printf("[queue] job %s/%d cancelled, skip and commit", job.RepoFullName, job.PRNumber)
			_ = c.reader.CommitMessages(ctx, msg)
			return
		}
	}

	// 执行 handler
	processCtx, cancel := context.WithTimeout(ctx, MaxProcessingTime)
	err = handler(processCtx, &job)
	cancel()

	if err != nil {
		log.Printf("[queue] process job %s/%d failed: %v", job.RepoFullName, job.PRNumber, err)
		// 不 commit，让消息超时后被重新消费
		return
	}

	// 处理成功 → commit offset
	_ = c.reader.CommitMessages(ctx, msg)
}
