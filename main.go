package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/zieru/muse-virtual-office/internal/config"
	"github.com/zieru/muse-virtual-office/internal/db"
	"github.com/zieru/muse-virtual-office/internal/hub"
	"github.com/zieru/muse-virtual-office/internal/server"
	"github.com/zieru/muse-virtual-office/internal/updater"
)

//go:embed public/virtual-office.html
var embeddedOfficeHTML string

// Version can be overridden at build time via -ldflags="-X main.Version=v0.5.3"
var Version = "v0.5.3"

func main() {
	cfg := config.Load()

	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "-V", "--version", "app:version":
			fmt.Println(Version)
			return
		case "migrate", "serve", "self-update":
			cmd = args[0]
			args = args[1:]
		case "-h", "--help", "help":
			printUsage()
			return
		}
	}

	switch cmd {
	case "migrate":
		fs := flag.NewFlagSet("migrate", flag.ExitOnError)
		_ = fs.Bool("force", true, "Run migrations in production")
		_ = fs.Parse(args)

		store, err := db.Open(cfg.SQLitePath())
		if err != nil {
			log.Fatalf("gagal membuka SQLite: %v", err)
		}
		defer store.SQL.Close()
		if err := store.Migrate(); err != nil {
			log.Fatalf("migrasi gagal: %v", err)
		}
		fmt.Println("Migrasi SQLite selesai.")

	case "self-update":
		fmt.Printf("Versi saat ini: %s\n", Version)
		fmt.Printf("Memeriksa rilis terbaru di %s...\n", cfg.GitHubRepo)
		outcome, err := updater.PerformSelfUpdate(Version, cfg.GitHubRepo)
		if err != nil {
			log.Fatalf("self-update gagal: %v", err)
		}
		if !outcome.Updated {
			fmt.Printf("Sudah versi terbaru (%s).\n", outcome.From)
			return
		}
		fmt.Printf("Berhasil update %s -> %s (%s) dan menjalankan migrasi!\n", outcome.From, outcome.To, outcome.ReleaseURL)

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		host := fs.String("host", cfg.ServerHost, "Bind host")
		port := fs.String("port", cfg.ServerPort, "Bind port")
		_ = fs.Parse(args)

		store, err := db.Open(cfg.SQLitePath())
		if err != nil {
			log.Fatalf("gagal membuka SQLite: %v", err)
		}
		defer store.SQL.Close()
		if err := store.Migrate(); err != nil {
			log.Fatalf("migrasi otomatis gagal: %v", err)
		}

		h := hub.New()
		srv := server.New(Version, cfg, store, h, embeddedOfficeHTML)
		addr := fmt.Sprintf("%s:%s", *host, *port)
		log.Printf("AI Virtual Office (%s, Go) berjalan di http://%s", Version, addr)
		if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}
}

func printUsage() {
	fmt.Printf(`AI Virtual Office %s (Go Static Binary)

Usage:
  muse-virtual-office [serve] [--host 127.0.0.1] [--port 8080]
  muse-virtual-office migrate [--force]
  muse-virtual-office self-update
  muse-virtual-office app:version | --version
`, Version)
}
