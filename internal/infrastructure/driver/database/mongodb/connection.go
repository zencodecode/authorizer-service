package mongodb

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/zencodecode/authorizer-service/internal/config"
	"github.com/zencodecode/authorizer-service/internal/domain/service"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Connection struct {
	mongoClient  *mongo.Client
	config       *config.MongoDB
	logger       service.Logger
	shutdownOnce sync.Once
}

func NewConnection(cfg *config.MongoDB, log service.Logger) *Connection {
	return &Connection{
		config: cfg,
		logger: log,
	}
}

func (cn *Connection) GetClient() *mongo.Client {
	return cn.mongoClient
}

func (cn *Connection) retryConnect(
	ctx context.Context,
	connectFunc func(context.Context) error,
	dbType string,
) error {
	const (
		maxAttempts  = 3
		initialDelay = 1 * time.Second
		maxDelay     = 10 * time.Second
	)

	var lastErr error
	delay := initialDelay

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		cn.logger.Info(ctx, "Attempting database connection",
			"database", dbType,
			"attempt", attempt,
			"max_attempts", maxAttempts,
		)

		err := connectFunc(ctx)
		if err == nil {
			if attempt > 1 {
				cn.logger.Info(ctx, "Successfully connected after retries",
					"database", dbType,
					"attempts", attempt,
				)
			}
			return nil
		}

		lastErr = err
		cn.logger.Warn(ctx, "Connection attempt failed",
			"database", dbType,
			"attempt", attempt,
			"max_attempts", maxAttempts,
			"error", err.Error(),
		)

		// Don't sleep after the last attempt
		if attempt < maxAttempts {
			cn.logger.Info(ctx, "Retrying connection",
				"database", dbType,
				"delay", delay.String(),
			)

			select {
			case <-time.After(delay):
				// Continue to next attempt
			case <-ctx.Done():
				return fmt.Errorf("connection retry cancelled: %w", ctx.Err())
			}

			// Exponential backoff: double the delay for next attempt
			delay *= 2
			if delay > maxDelay {
				delay = maxDelay
			}
		}
	}

	return fmt.Errorf("failed to connect to %s after %d attempts: %w", dbType, maxAttempts, lastErr)
}

func (cn *Connection) Connect(ctx context.Context) error {
	cn.logger.Info(ctx, "Starting MongoDB connection",
		"uri", cn.config.URI,
	)

	connectFunc := func(ctx context.Context) error {
		// Create MongoDB client options
		clientOptions := options.Client().
			ApplyURI(cn.config.URI).
			SetMinPoolSize(5).
			SetMaxPoolSize(100).
			SetMaxConnIdleTime(5 * time.Minute).
			SetConnectTimeout(cn.config.Timeout)

		// Create MongoDB client
		client, err := mongo.Connect(clientOptions)
		if err != nil {
			return fmt.Errorf("failed to create MongoDB client: %w", err)
		}

		// Ping to verify connection
		pingCtx, cancel := context.WithTimeout(ctx, cn.config.Timeout)
		defer cancel()

		if err := client.Ping(pingCtx, nil); err != nil {
			// Close the client if ping fails
			_ = client.Disconnect(ctx)
			return fmt.Errorf("failed to ping MongoDB: %w", err)
		}

		cn.mongoClient = client
		return nil
	}

	// Use retry logic to establish connection
	if err := cn.retryConnect(ctx, connectFunc, "mongodb"); err != nil {
		cn.logger.Error(ctx, "Failed to connect to MongoDb",
			"error", err.Error(),
		)
		return err
	}

	cn.logger.Info(ctx, "Successfully connected to PostgreSQL",
		"uri", cn.config.URI,
		"pool_config", map[string]any{
			"min_pool_size":      5,
			"max_pool_size":      100,
			"max_conn_idle_time": "5m",
		},
	)

	return nil
}
