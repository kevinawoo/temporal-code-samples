// Command directcloud calls Temporal Cloud directly from the Go SDK with an
// x-request-id on each gRPC attempt.
package main

import (
	"context"
	"crypto/tls"
	"log"
	"os"
	"time"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"

	"github.com/kevinawoo/temporal-code-samples/request-id/requestid"
)

func main() {
	address := requiredEnv("TEMPORAL_ADDRESS")
	namespace := requiredEnv("TEMPORAL_NAMESPACE")
	apiKey := requiredEnv("TEMPORAL_API_KEY")

	c, err := client.Dial(client.Options{
		HostPort:    address,
		Namespace:   namespace,
		Credentials: client.NewAPIKeyStaticCredentials(apiKey),
		ConnectionOptions: client.ConnectionOptions{
			TLS: &tls.Config{MinVersion: tls.VersionTLS12},
			DialOptions: requestid.RequestIDDialOptions(func(method, id string) {
				log.Printf("%s %s=%s", method, requestid.RequestIDHeader, id)
			}),
		},
	})
	if err != nil {
		log.Fatalf("dial %s: %v", address, err)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.WorkflowService().GetSystemInfo(ctx, &workflowservice.GetSystemInfoRequest{}); err != nil {
		log.Fatalf("GetSystemInfo: %v", err)
	}
	log.Print("GetSystemInfo succeeded")
}

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s is required", name)
	}
	return value
}
