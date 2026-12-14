package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"tuiapp/internal/config"
	"tuiapp/internal/connectivityui"
	"tuiapp/internal/domainui"
	"tuiapp/internal/ipintel"
	"tuiapp/internal/ipui"
	"tuiapp/internal/metadata"
	"tuiapp/internal/metadataui"
	"tuiapp/internal/nmapscan"
	"tuiapp/internal/nmapui"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tuiapp:", err)
		os.Exit(1)
	}
}

func run() error {
	path, err := config.DefaultPath()
	if err != nil {
		return fmt.Errorf("locate configuration: %w", err)
	}
	store := config.Store{Path: path}
	cfg, err := store.Load()
	if err != nil {
		return err
	}
	registry := rdap.NewClient()
	domains := domainui.New(registry)
	defer domains.Close()
	reportDir := os.Getenv("NEXUS_REPORT_DIR")
	if reportDir == "" {
		reportDir = "reports"
	}
	ips := ipui.New(ipintel.NewClient(registry, os.Getenv("NEXUS_ABUSEIPDB_KEY")), reportDir)
	defer ips.Close()
	scanRunner := nmapscan.New()
	defer scanRunner.Close()
	scanner := nmapui.New(scanRunner)
	defer scanner.Close()
	connectivity := connectivityui.New()
	defer connectivity.Close()
	metadataRunner := metadata.New()
	defer metadataRunner.Close()
	metadataScreen := metadataui.New(metadataRunner, reportDir)
	defer metadataScreen.Close()
	model, err := ui.New(cfg, store, path, domains, ips, scanner, connectivity, metadataScreen)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(model).Run()
	return err
}
