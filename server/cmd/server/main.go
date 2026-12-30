package main

import (
	"context"
	"flag"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"log/slog"
	"magnet-player/server/internal/api"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/library"
	"magnet-player/server/internal/store"
	"magnet-player/server/internal/task"
	"magnet-player/server/web"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		return passwordHash()
	}
	c, e := loadConfig()
	if e != nil {
		return e
	}
	db, e := store.Open(c.Storage.DBPath)
	if e != nil {
		return e
	}
	defer db.Close()
	bt, e := engine.New(c.BT, c.Storage.DownloadDir, filepath.Join(c.Storage.DataDir, "stream-cache"))
	if e != nil {
		return e
	}
	defer bt.Close()
	bus := events.New()
	tasks := task.New(context.Background(), bt, db, bus, c)
	defer tasks.Close()
	if e = tasks.Restore(context.Background()); e != nil {
		return e
	}
	videos, err := library.New(c.Storage)
	if err != nil {
		return err
	}
	handler := (&api.Server{Tasks: tasks, Auth: auth.New(c.Auth, db), Bus: bus, Config: c, Library: videos}).Router(web.Handler())
	return serve(c, handler)
}
func loadConfig() (config.Config, error) {
	flags := flag.NewFlagSet("magnet-player", flag.ContinueOnError)
	path := flags.String("config", "config.yaml", "configuration file")
	if e := flags.Parse(os.Args[1:]); e != nil {
		return config.Config{}, e
	}
	c, e := config.Load(*path)
	if e != nil {
		return c, e
	}
	level := slog.LevelInfo
	if e = level.UnmarshalText([]byte(c.Log.Level)); e != nil {
		return c, e
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
	if c.Auth.Enabled {
		if _, e = bcrypt.Cost([]byte(c.Auth.AdminPasswordHash)); e != nil {
			return c, fmt.Errorf("请先执行 magnet-player hash-password，将输出写入 auth.admin_password_hash 或 MP_AUTH_ADMIN_PASSWORD_HASH")
		}
	}
	for _, dir := range []string{c.Storage.DataDir, c.Storage.DownloadDir, filepath.Dir(c.Storage.DBPath)} {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return c, e
		}
	}
	return c, nil
}
func serve(c config.Config, handler http.Handler) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: c.Server.Listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 1 << 20, BaseContext: func(net.Listener) context.Context { return ctx }}
	listener, e := net.Listen("tcp", c.Server.Listen)
	if e != nil {
		return e
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(listener) }()
	slog.Info("magnet-player started", "listen", listener.Addr().String(), "version", "0.1.0", "bt_port", c.BT.ListenPort)
	select {
	case e = <-errs:
		if e != http.ErrServerClosed {
			return e
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e = srv.Shutdown(shutdown); e != nil {
		srv.Close()
		return e
	}
	return nil
}
