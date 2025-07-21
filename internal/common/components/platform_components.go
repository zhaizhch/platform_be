package components

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"

	amqp "github.com/rabbitmq/amqp091-go"
	goRedis "github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PlatformComponents defines methods set
type PlatformComponents interface {
	GetDB() *gorm.DB
	GetRedis() *goRedis.Client
	GetConfig() *internalConfig.Configuration
	GetRabbitMQ() *amqp.Connection
	PublishMessageWithRetry(exchange, routingKey string, message []byte, maxRetries int) error
	ConsumeWithRetry(queueName string, handler func([]byte) error, maxRetries int) error
}

// PlatformComponents defines the components of PLATFORM
type platformComponentsImpl struct {
	Config   *internalConfig.Configuration
	DB       *gorm.DB
	Redis    *goRedis.Client
	RabbitMQ *amqp.Connection // 新增 RabbitMQ 连接字段
	amqpChan *amqp.Channel    // 新增 Channel 字段
}

// Options defines component's options
type Options struct {
	ConfigPath               string
	EnablePlatformComponents bool
	EnableDB                 bool
	EnableRedis              bool
	EnableRabbitMQ           bool
}

// NewPlatformComponents returns PlatformComponents
func NewPlatformComponents(config *internalConfig.Configuration, opts *Options) (PlatformComponents, error) {
	ac := &platformComponentsImpl{
		Config: config,
	}
	if config == nil {
		return ac, fmt.Errorf("config is nil")
	}

	if opts.EnableRedis {
		redis, err := InitRedis(&config.Redis.Master)
		if err != nil {
			return nil, fmt.Errorf("init go-redis connection failed: %v", err)
		}
		ac.Redis = redis
	}

	if opts.EnableDB {
		db, err := InitDB(&config.Databases.Master)
		if err != nil {
			return nil, fmt.Errorf("init db connection failed: %v", err)
		}
		ac.DB = db
	}

	// 初始化 RabbitMQ
	if opts.EnableRabbitMQ { // 需要先在 Options 结构体添加此字段
		conn, err := InitRabbitMQ(&config.RabbitMQ)
		if err != nil {
			return nil, fmt.Errorf("init rabbitmq connection failed: %v", err)
		}
		ac.RabbitMQ = conn

		// 创建 channel
		ch, err := conn.Channel()
		if err != nil {
			return nil, fmt.Errorf("failed to open rabbitmq channel: %v", err)
		}
		ac.amqpChan = ch
	}

	return ac, nil
}

// InitDB init database
func InitDB(config *internalConfig.DBConfig) (*gorm.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable TimeZone=Asia/Shanghai",
		config.Host, config.Port, config.User, config.Password, config.DBName,
	)
	gormConfig := &gorm.Config{}
	if config.LogSQL {
		gormConfig.Logger = logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			logger.Config{
				SlowThreshold:             time.Second,
				LogLevel:                  logger.Info,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		)
	}
	db, err := gorm.Open(postgres.Open(dsn), gormConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to open mysql connection: %w", err)
	}
	if config.Debug {
		db = db.Debug()
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("gorm get sqlDB from gorm.DB failed: %w", err)
	}
	cfg := config
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	return db, nil
}

func initRedisWithSentinel(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	password := config.Password
	sentinelPassword := config.SentinelPassword
	rdb := goRedis.NewFailoverClient(&goRedis.FailoverOptions{
		DialTimeout:      config.IdleTimeout,
		MaxIdleConns:     config.MaxIdle,
		SentinelAddrs:    config.SentinelAddrs,
		MasterName:       config.MasterName,
		SentinelPassword: sentinelPassword,
		Password:         password,
		DB:               config.DB,
	})
	_, err = rdb.Ping(context.Background()).Result()
	if err != nil {
		return nil, err
	}
	return rdb, nil
}

func initRedisCommon(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	password := config.Password
	rdb := goRedis.NewClient(&goRedis.Options{
		DialTimeout:    config.IdleTimeout,
		MaxIdleConns:   config.MaxIdle,
		MaxActiveConns: config.MaxActive,
		Addr:           fmt.Sprintf("%v:%v", config.ServerHost, config.ServerPort),
		Password:       password,
	})
	_, err = rdb.Ping(context.Background()).Result()
	if err != nil {
		return nil, err
	}
	return rdb, nil
}

// InitRedis go-redis, a more popular library
func InitRedis(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	if len(config.SentinelAddrs) > 0 {
		return initRedisWithSentinel(config)
	}
	return initRedisCommon(config)
}

// InitRabbitMQ 中添加心跳和超时配置
func InitRabbitMQ(config *internalConfig.RabbitMQ) (*amqp.Connection, error) {
	conn, err := amqp.DialConfig(config.Uri, amqp.Config{
		Heartbeat: 10 * time.Second, // 心跳间隔
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(30 * time.Second), // 连接超时
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	// 监听连接关闭事件
	go monitorConnection(conn, config.Uri)
	return conn, nil
}

// monitorConnection
func monitorConnection(conn *amqp.Connection, uri string) {
	closeChan := make(chan *amqp.Error)
	conn.NotifyClose(closeChan)

	err := <-closeChan
	log.Printf("RabbitMQ connection closed: %v", err)
	// 触发自动重连逻辑
	for {
		newConn, err := amqp.Dial(uri)
		if err == nil {
			log.Println("RabbitMQ connection reestablished")
			conn = newConn
			go monitorConnection(newConn, uri) // 重新开始监听新连接
			break
		}
		log.Printf("Failed to reconnect: %v, retrying in 5 seconds...", err)
		time.Sleep(5 * time.Second)
	}
}

func (s *platformComponentsImpl) GetDB() *gorm.DB {
	return s.DB
}

func (s *platformComponentsImpl) GetRedis() *goRedis.Client {
	return s.Redis
}

func (s *platformComponentsImpl) GetConfig() *internalConfig.Configuration {
	return s.Config
}

// GetRabbitMQ 获取 RabbitMQ 连接
func (s *platformComponentsImpl) GetRabbitMQ() *amqp.Connection {
	return s.RabbitMQ
}

// PublishMessageWithRetry 带重试的发布消息实现
func (s *platformComponentsImpl) PublishMessageWithRetry(exchange, routingKey string, message []byte, maxRetries int) error {
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i*i) * time.Second) // 指数退避
		}

		// 检查连接状态
		if s.RabbitMQ == nil || s.RabbitMQ.IsClosed() {
			if err := s.reconnect(); err != nil {
				lastErr = err
				continue
			}
		}

		err := s.PublishMessage(exchange, routingKey, message)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("after %d retries, last error: %w", maxRetries, lastErr)
}

// PublishMessage 发布消息到 RabbitMQ
func (s *platformComponentsImpl) PublishMessage(exchange, routingKey string, message []byte) error {
	if s.amqpChan == nil {
		return fmt.Errorf("rabbitmq channel is not initialized")
	}

	err := s.amqpChan.Publish(
		exchange,   // exchange
		routingKey, // routing key
		false,      // mandatory
		false,      // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         message,
		})
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// ConsumeWithRetry 从 RabbitMQ 消费消息
func (s *platformComponentsImpl) ConsumeWithRetry(queueName string, handler func([]byte) error, maxRetries int) error {
	if s.amqpChan == nil {
		return fmt.Errorf("rabbitmq channel is not initialized")
	}

	// 声明队列（如果不存在则创建）
	_, err := s.amqpChan.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// 消费消息
	msgs, err := s.amqpChan.Consume(
		queueName, // queue
		"",        // consumer
		false,     // auto-ack
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	// 启动 goroutine 处理消息
	go func() {
		for msg := range msgs {
			var retryCount int
			if msg.Headers != nil {
				if rc, ok := msg.Headers["x-retry-count"].(int32); ok {
					retryCount = int(rc)
				}
			}

			err := handler(msg.Body)
			if err != nil && retryCount < maxRetries {
				// 重试逻辑
				msg.Headers["x-retry-count"] = retryCount + 1
				s.amqpChan.Publish(
					"",
					queueName,
					false,
					false,
					amqp.Publishing{
						Body:    msg.Body,
						Headers: msg.Headers,
					})
				msg.Ack(false)
				continue
			}

			if err != nil {
				log.Printf("Message failed after %d retries: %v", retryCount, err)
			}
			msg.Ack(false)
		}
	}()

	return nil
}

// 重连逻辑
func (s *platformComponentsImpl) reconnect() error {
	if s.RabbitMQ != nil && !s.RabbitMQ.IsClosed() {
		s.RabbitMQ.Close()
	}

	conn, err := InitRabbitMQ(&s.Config.RabbitMQ)
	if err != nil {
		return fmt.Errorf("reconnect failed: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("recreate channel failed: %w", err)
	}

	s.RabbitMQ = conn
	s.amqpChan = ch
	return nil
}
