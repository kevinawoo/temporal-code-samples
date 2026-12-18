// Command starter calls GetSystemInfo through Temporal Proxy with x-request-id.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"

	requestid "github.com/kevinawoo/temporal-code-samples/request-id/temporalproxy"
)

func main() {
	address := os.Getenv("TEMPORAL_ADDRESS")
	if address == "" {
		address = "localhost:7234"
	}
	namespace := os.Getenv("TEMPORAL_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}

	var dialOptions client.ConnectionOptions
	if os.Getenv("REQUEST_ID_SOURCE") != "proxy" {
		dialOptions.DialOptions = requestid.RequestIDDialOptions(func(method, id string) {
			log.Printf("%s %s=%s", method, requestid.RequestIDHeader, id)
		})
	}

	c, err := client.Dial(client.Options{
		HostPort:          address,
		Namespace:         namespace,
		ConnectionOptions: dialOptions,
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
