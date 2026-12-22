package config

import (
	"fmt"
	"time"

	"github.com/zencodecode/authorizer-service/pkg/envutil"
)

type MongoDB struct {
	URI     string
	Timeout time.Duration
}

func LoadMongoDBConfig() (MongoDB, error) {
	uri := envutil.Get("MONGODB_URI", "")
	timeout := envutil.GetDuration("MONGODB_TIMEOUT", 60*time.Second)

	mongo := MongoDB{
		URI:     uri,
		Timeout: timeout,
	}

	if err := mongo.Validate(); err != nil {
		return MongoDB{}, fmt.Errorf("invalid mongodb config: %w", err)
	}

	return mongo, nil
}

func (m *MongoDB) Validate() error {
	if m.URI == "" {
		return fmt.Errorf("uri connection is required")
	}

	if !isValidMongoDBURI(m.URI) {
		return fmt.Errorf("invalid MongoDB URI format: must start with 'mongodb://' or 'mongodb+srv://'")
	}

	if m.Timeout < 0 {
		return fmt.Errorf("invalid timeout: must be non-negative, got %v", m.Timeout)
	}

	return nil
}

func isValidMongoDBURI(uri string) bool {
	return len(uri) > 10 && (uri[:10] == "mongodb://" || (len(uri) > 14 && uri[:14] == "mongodb+srv://"))
}
