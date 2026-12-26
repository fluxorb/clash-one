package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mihomo-verge/internal/generator"
	"mihomo-verge/internal/mihomo"
	"mihomo-verge/internal/server"
	"mihomo-verge/internal/store"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	started := time.Now()
	dataDir := envOr("DATA_DIR", "/config")
	mihomoBin := envOr("MIHOMO_BIN", "mihomo")
	controllerAddr := envOr("MIHOMO_CONTROLLER", "127.0.0.1:9090")
	webAddr := envOr("WEB_ADDR", ":7893")
	if len(os.Args) > 1 && os.Args[1] == "reset-auth" {
		if err := server.ResetAccount(dataDir); err != nil {
			log.Fatal(err)
		}
		log.Print("已安排重置管理员，请重启容器并从日志获取新初始化码")
		return
	}
	webPassword := os.Getenv("WEB_PASSWORD")

	st, err := store.New(dataDir)
	if err != nil {
		log.Fatalf("初始化数据存储失败: %v", err)
	}

	mgr := mihomo.NewManager(mihomoBin, dataDir, controllerAddr)
	accounts, err := server.OpenAccounts(dataDir, os.Getenv("WEB_USERNAME"), webPassword)
	if err != nil {
		log.Fatal(err)
	}
	if err = mgr.LoadInstallKey(os.Getenv("CORE_DATA_DIR"), webPassword); err != nil {
		log.Fatalf("读取内核校验密钥失败: %v", err)
	}
	os.Unsetenv("WEB_PASSWORD")
	settings := st.GetSettings()
	mgr.SetSecret(settings.ControllerSecret)

	// Generate initial config.yaml before launching mihomo
	profiles, activeID := st.ListProfiles()
	var active *store.Profile
	for i := range profiles {
		if profiles[i].ID == activeID {
			active = &profiles[i]
			break
		}
	}
	yml, err := generator.GenerateConfig(active, settings, controllerAddr)
	if err != nil {
		log.Printf("[warn] 生成初始配置失败，回退待机配置: %v", err)
		yml, _ = generator.GenerateConfig(nil, settings, controllerAddr)
	}
	if err := mgr.WriteConfig(yml); err != nil {
		log.Printf("[warn] 写入初始 config.yaml 失败: %v", err)
	}

	// Start mihomo subprocess (non-fatal if binary absent in local dev)
	_ = mgr.Start()

	srv := server.New(st, mgr, accounts)

	// Background auto-update loop for remote subscriptions with autoUpdate enabled and updateInterval > 0 (minutes)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.ScheduleGeo(ctx)
	go srv.Collect(ctx)
	go srv.CheckUpdates(ctx, started)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				list, _ := st.ListProfiles()
				for _, p := range list {
					if p.Type != "remote" || p.FixedOnly || !p.AutoUpdate || p.UpdateInterval <= 0 {
						continue
					}
					if p.LastUpdated == nil || time.Since(*p.LastUpdated) >= time.Duration(p.UpdateInterval)*time.Minute {
						log.Printf("[auto-update] updating profile %s (%s)", p.Name, p.ID)
						if err := srv.RefreshRemoteProfile(ctx, p.ID); err != nil {
							log.Printf("[auto-update] failed for %s: %v", p.Name, err)
						}
					}
				}
			}
		}
	}()

	httpServer := &http.Server{
		Addr:    webAddr,
		Handler: srv.Handler(),
	}

	go func() {
		log.Printf("[clash-one] Web 管理面板已启动: http://0.0.0.0%s (数据目录: %s)", webAddr, dataDir)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Printf("[mihomo-verge] 正在优雅退出...")
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	mgr.Stop()
}
