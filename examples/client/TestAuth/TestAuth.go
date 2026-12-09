package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

func main() {
	c, err := client.New(client.ClientOptions{
		BaseURL:    envOrDefault("AXM_BASE_URL", "https://api-business.apple.com"),
		TeamID:     requireEnv("AXM_TEAM_ID"),
		ClientID:   requireEnv("AXM_CLIENT_ID"),
		KeyID:      requireEnv("AXM_KEY_ID"),
		Scope:      envOrDefault("AXM_SCOPE", "business.api"),
		PrivateKey: requireEnv("AXM_PRIVATE_KEY"),
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	tokenType, expiry, err := c.TestAuth(context.Background())
	if err != nil {
		log.Fatalf("Authentication failed: %v", err)
	}

	fmt.Println("auth OK")
	fmt.Printf("Token Type: %s\n", tokenType)
	fmt.Printf("Expires At: %s\n", expiry.Format(time.RFC3339))
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("Required environment variable %s is not set", key)
	}
	return v
}

func envOrDefault(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
