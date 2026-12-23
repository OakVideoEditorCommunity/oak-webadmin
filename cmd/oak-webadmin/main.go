package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"oak-webadmin/internal/config"
	"oak-webadmin/internal/httpapi"
	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/postgres"
	"oak-webadmin/internal/service"
)

func openControl(ctx context.Context, cfg config.Config) (*service.Control, error) {
	pg := postgres.New(cfg)
	if err := pg.EnsureDatabase(ctx, cfg.ControlDatabase); err != nil {
		return nil, fmt.Errorf("创建控制库: %w", err)
	}
	if err := pg.SecureControlDatabase(ctx); err != nil {
		return nil, fmt.Errorf("保护控制库: %w", err)
	}
	dsn, err := pg.ControlDSN()
	if err != nil {
		return nil, err
	}
	store, err := meta.Open(ctx, dsn, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	control := service.New(store, pg)
	if err := control.SyncAccess(ctx); err != nil {
		store.Close()
		return nil, fmt.Errorf("同步数据库权限: %w", err)
	}
	return control, nil
}

func main() {
	var dataDir, host string
	var port int
	flag.StringVar(&dataDir, "data", "", "数据目录（默认 ./data 或 OAK_DATA_DIR）")
	flag.StringVar(&host, "host", "", "监听地址")
	flag.IntVar(&port, "port", 0, "监听端口")
	flag.Parse()
	if dataDir != "" {
		_ = os.Setenv("OAK_DATA_DIR", dataDir)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if host != "" {
		cfg.ListenHost = host
	}
	if port != 0 {
		cfg.ListenPort = port
	}
	setupToken, err := meta.LocalSetupToken(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	server := httpapi.New(cfg, setupToken)
	if cfg.Configured {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		control, err := openControl(ctx, cfg)
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		server.SetControl(control)
		initialized, err := control.Store.Initialized(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		if initialized {
			meta.ClearLocalSetupToken(cfg.DataDir)
		}
	}
	address := fmt.Sprintf("%s:%d", cfg.ListenHost, cfg.ListenPort)
	httpServer := &http.Server{
		Addr: address, Handler: server.Routes(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second,
	}
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
		<-signals
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()
	log.Printf("Oak 控制面: http://%s", address)
	log.Printf("初始化向导: http://%s/setup", address)
	log.Printf("一次性初始化口令: %s", setupToken)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
