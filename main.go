package main

import (
	"fmt"
	"os"

	"github.com/galimru/apkdl-mcp/auth"
	"github.com/galimru/apkdl-mcp/client"
	"github.com/galimru/apkdl-mcp/internal/config"
	"github.com/galimru/apkdl-mcp/tools"
	"github.com/mark3labs/mcp-go/server"
)

// Populated by -ldflags during build; see Makefile.
var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	authClient := auth.New(cfg.DefaultArch, cfg.DispenserURL)
	apiClient := client.New(authClient)

	s := server.NewMCPServer(
		"apkdl-mcp",
		version,
		server.WithToolCapabilities(false),
	)

	tools.RegisterAppTools(s, apiClient)
	tools.RegisterDownloadTools(s, apiClient, cfg)

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
