//go:build local

// Command local serves the function on your machine: make start.
package main

import (
	"log"
	"os"

	"github.com/GoogleCloudPlatform/functions-framework-go/funcframework"
	_ "github.com/christianjbrown/cloud-run-function-historical-climate-data-go"
)

const (
	envPort     = "PORT"
	defaultPort = "8080"
)

func main() {
	port := os.Getenv(envPort)
	if port == "" {
		port = defaultPort
	}

	if err := funcframework.Start(port); err != nil {
		log.Fatal(err)
	}
}
