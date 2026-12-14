package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"sevenlink.im/internal/httpserver"
	"sevenlink.im/internal/notify"
	"sevenlink.im/internal/platform"
	"sevenlink.im/internal/platformauth"
	"sevenlink.im/internal/providers"
	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/rtc"
	runtimesettings "sevenlink.im/internal/settings"
	"sevenlink.im/internal/storage"
	"sevenlink.im/internal/support"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := command(ctx, os.Args[1:], logger); err != nil {
		logger.Error("command failed", "error", err)
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string, logger *slog.Logger) error {
	if len(args) == 0 {
		settings, err := platform.LoadSettings()
		if err != nil {
			return fmt.Errorf("load platform settings: %w", err)
		}
		return run(ctx, settings.HTTPAddr, logger)
	}
	if len(args) == 1 && args[0] == "migrate" {
		migrationCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return storage.Migrate(migrationCtx, migrateDSN())
	}
	if len(args) == 3 && args[0] == "provision" {
		db, err := storage.Open(os.Getenv("IM_MYSQL_DSN"))
		if err != nil {
			return err
		}
		defer db.Close()
		provisionCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := storage.CheckSchema(provisionCtx, db); err != nil {
			return err
		}
		base, err := platform.Open(provisionCtx, db)
		if err != nil {
			return err
		}
		defer base.Close()
		service := support.New(db)
		service.SetIDSource(base.IDs)
		session, err := service.Provision(provisionCtx, args[1], args[2])
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(session)
	}
	if len(args) == 4 && args[0] == "bootstrap-admin" {
		db, err := storage.Open(os.Getenv("IM_MYSQL_DSN"))
		if err != nil {
			return err
		}
		defer db.Close()
		setupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := storage.CheckSchema(setupCtx, db); err != nil {
			return err
		}
		base, err := platform.Open(setupCtx, db)
		if err != nil {
			return err
		}
		defer base.Close()
		service := support.New(db)
		service.SetIDSource(base.IDs)
		return service.BootstrapAdmin(setupCtx, args[1], args[2], args[3], os.Getenv("IM_BOOTSTRAP_PASSWORD"))
	}
	if len(args) > 0 && args[0] == "openapi" {
		return exportOpenAPI(args[1:])
	}
	return fmt.Errorf("usage: 7link-im [migrate | provision <tenant-slug> <name> | bootstrap-admin <tenant-slug> <name> <login> | openapi --out <file> [--format json|yaml]]")
}

func run(ctx context.Context, address string, logger *slog.Logger) error {
	if address == "" {
		address = "127.0.0.1:8080"
	}
	var chat *support.Service
	var websocket http.Handler
	var settings httpserver.ServerOptions
	if os.Getenv("IM_WEB") != "off" {
		settings.Web = embeddedWeb()
	}
	var database, outbox *sql.DB
	var connections func() int
	var realtimeBroker *realtime.Broker
	var tenantLabels atomic.Bool
	labels, err := tenantLabelsEnv()
	if err != nil {
		return err
	}
	tenantLabels.Store(labels)
	operator, err := operatorTenant()
	if err != nil {
		return err
	}
	probes := make(map[string]func(context.Context) error)
	objectEndpoint := os.Getenv("IM_S3_ENDPOINT")
	if objectEndpoint != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_S3_ENDPOINT")
	}
	pushConfig := os.Getenv("IM_PUSH_CONFIG")
	if pushConfig != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_PUSH_CONFIG")
	}
	mailConfig := os.Getenv("IM_MAIL_CONFIG")
	if mailConfig != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_MAIL_CONFIG")
	}
	rtcConfig := os.Getenv("IM_RTC_CONFIG")
	if rtcConfig != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_RTC_CONFIG")
	}
	agoraID, agoraCertificate := os.Getenv("IM_AGORA_APP_ID"), os.Getenv("IM_AGORA_APP_CERTIFICATE")
	if (agoraID == "") != (agoraCertificate == "") {
		return fmt.Errorf("IM_AGORA_APP_ID and IM_AGORA_APP_CERTIFICATE must be set together")
	}
	var platformKeys *platformauth.Verifier
	if jwks := os.Getenv("IM_PLATFORM_JWKS_URL"); jwks != "" {
		if os.Getenv("IM_MYSQL_DSN") == "" {
			return fmt.Errorf("IM_MYSQL_DSN is required with IM_PLATFORM_JWKS_URL")
		}
		if platformKeys, err = platformauth.NewVerifier(jwks); err != nil {
			return err
		}
		go func() {
			if err := platformKeys.Warm(context.Background()); err != nil {
				slog.Warn("platform keys not loaded yet; retrying on the first sign-in", "error", err)
			}
		}()
	}
	catalogURL := os.Getenv("IM_PLATFORM_CATALOG_URL")
	if catalogURL != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_PLATFORM_CATALOG_URL")
	}
	if catalogURL != "" && os.Getenv("IM_SETTINGS_KEY") == "" {
		return fmt.Errorf("IM_SETTINGS_KEY is required with IM_PLATFORM_CATALOG_URL")
	}
	redisURL := os.Getenv("IM_REDIS_URL")
	if redisURL != "" && os.Getenv("IM_MYSQL_DSN") == "" {
		return fmt.Errorf("IM_MYSQL_DSN is required with IM_REDIS_URL")
	}
	switch os.Getenv("IM_API_DOCS") {
	case "", "on":
	case "off":
		settings.DisableDocs = true
	default:
		return fmt.Errorf("IM_API_DOCS must be on or off")
	}
	if dsn := os.Getenv("IM_MYSQL_DSN"); dsn != "" {
		// Migrations run at start-up; replicas take turns under a MySQL lock.
		// With IM_MIGRATE_DSN they use that account, so the account in
		// IM_MYSQL_DSN that serves requests needs no right to change tables.
		if os.Getenv("IM_AUTO_MIGRATE") != "off" {
			migrationCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			err := storage.Migrate(migrationCtx, migrateDSN())
			cancel()
			if err != nil {
				return fmt.Errorf("migrate database: %w", err)
			}
		}
		db, err := storage.Open(dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = storage.CheckSchema(probeCtx, db)
		cancel()
		if err != nil {
			return err
		}
		database = db
		base, err := platform.Open(ctx, db)
		if err != nil {
			return fmt.Errorf("start platform modules: %w", err)
		}
		defer base.Close()
		settings.Ready = func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return err
			}
			return base.IDs.CheckHealth(ctx)
		}
		probes["mysql"] = db.PingContext
		chat = support.New(db)
		var envLimits realtime.Limits
		var messageCounts *realtime.MessageCounts
		if redisURL != "" {
			chat = support.NewWithRealtime(db)
			prefix := os.Getenv("IM_REDIS_PREFIX")
			if prefix == "" {
				prefix = "7link-im"
			}
			limits, err := realtimeOptions()
			if err != nil {
				return err
			}
			limits.ClientIP, limits.Seen = chat.ClientBucket, chat.MarkSeen
			broker, err := realtime.OpenWith(redisURL, prefix, chat.RealtimeIdentity, limits)
			if err != nil {
				return fmt.Errorf("connect realtime broker: %w", err)
			}
			chat.ConfigureRealtimeStatus(broker)
			realtimeBroker = broker
			envLimits = broker.Limits()
			counts, err := realtime.OpenMessageCounts(redisURL, prefix)
			if err != nil {
				return fmt.Errorf("connect message counters: %w", err)
			}
			defer counts.Close()
			messageCounts = counts
			dispatchCtx, cancelDispatch := context.WithCancel(ctx)
			dispatchDone := make(chan struct{})
			go func() {
				defer close(dispatchDone)
				broker.Dispatch(dispatchCtx, db, logger)
			}()
			defer func() {
				cancelDispatch()
				<-dispatchDone
				closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := broker.Close(closeCtx); err != nil {
					logger.Warn("close realtime broker", "error", err)
				}
			}()
			websocket = broker.Handler()
			outbox = db
			connections = broker.Connections
			probes["redis"] = broker.Probe
		}
		chat.SetIDSource(base.IDs)
		if mailConfig != "" {
			file, err := os.Open(mailConfig)
			if err != nil {
				return fmt.Errorf("open mail configuration: %w", err)
			}
			err = chat.ConfigureInboundEmail(file)
			file.Close()
			if err != nil {
				return fmt.Errorf("load mail configuration: %w", err)
			}
			mailCtx, stopMail := context.WithCancel(ctx)
			mailDone := make(chan struct{})
			go func() { defer close(mailDone); chat.DeliverEmail(mailCtx, logger) }()
			defer func() { stopMail(); <-mailDone }()
		}
		// IM_PUSH_CONFIG is the starting value of each provider; console
		// values replace items of it once the watcher below has read them.
		var pushItems notify.Items
		if pushConfig != "" {
			file, err := os.Open(pushConfig)
			if err != nil {
				return fmt.Errorf("open push configuration: %w", err)
			}
			pushItems, err = notify.DecodeConfig(file)
			file.Close()
			if err == nil {
				err = chat.Notifier().ApplyConfig(pushItems)
			}
			if err != nil {
				return fmt.Errorf("load push configuration: %w", err)
			}
		}
		consoleLock, err := providers.ParseLock(os.Getenv("IM_CONSOLE_LOCK"))
		if err != nil {
			return err
		}
		// The loop also runs without providers: the inbox, scheduled sends,
		// topic and broadcast fan-out and expiry need no configuration.
		pushCtx, stopPush := context.WithCancel(ctx)
		pushDone := make(chan struct{})
		go func() { defer close(pushDone); chat.DeliverPush(pushCtx, logger) }()
		defer func() { stopPush(); <-pushDone }()
		addresses, err := support.ParseTrustedProxies(os.Getenv("IM_TRUSTED_PROXY_CIDRS"))
		if err != nil {
			return err
		}
		chat.ConfigureClientAddresses(addresses)
		visitorIP := true
		switch os.Getenv("IM_VISITOR_IP") {
		case "", "on":
		case "off":
			visitorIP = false
		default:
			return fmt.Errorf("IM_VISITOR_IP must be on or off")
		}
		chat.ConfigureVisitorIP(visitorIP)
		geoConfig, geoInterval, err := geoIPConfig()
		if err != nil {
			return err
		}
		geo, err := startGeoIP(ctx, logger, geoConfig, geoInterval)
		if err != nil {
			return err
		}
		if geo != nil {
			defer geo.Stop()
			chat.ConfigureGeoIP(geo.locator())
		}
		if rtcConfig != "" {
			file, err := os.Open(rtcConfig)
			if err != nil {
				return fmt.Errorf("open RTC configuration: %w", err)
			}
			registry, err := rtc.DecodeConfig(file)
			file.Close()
			if err != nil {
				return fmt.Errorf("load RTC configuration: %w", err)
			}
			chat.ConfigureRTC(registry)
		} else if agoraID != "" {
			registry, err := rtc.AgoraForAll(agoraID, agoraCertificate)
			if err != nil {
				return fmt.Errorf("configure Agora: %w", err)
			}
			chat.ConfigureRTC(registry)
		}
		if platformKeys != nil {
			chat.ConfigurePlatform(platformKeys)
		}
		setupCtx, cancelSetup := context.WithTimeout(ctx, 5*time.Second)
		code, err := chat.PrepareSetup(setupCtx)
		cancelSetup()
		if err != nil {
			return fmt.Errorf("prepare first-administrator setup: %w", err)
		}
		if code != "" {
			logger.Warn("no administrator yet: open /console to create one; away from this server, enter the setup code",
				"setup_code", code)
		}
		if objectEndpoint != "" {
			objects, err := storage.OpenObjects(objectEndpoint, os.Getenv("IM_S3_BUCKET"), os.Getenv("IM_S3_REGION"),
				os.Getenv("IM_S3_ACCESS_KEY"), os.Getenv("IM_S3_SECRET_KEY"), os.Getenv("IM_S3_SESSION_TOKEN"))
			if err != nil {
				return fmt.Errorf("configure attachment storage: %w", err)
			}
			chat.ConfigureAttachments(objects)
			chat.ConfigureArchive(objects)
			probes["s3"] = objects.Probe
			cleanupCtx, stopCleanup := context.WithCancel(ctx)
			cleanupDone := make(chan struct{})
			go func() {
				defer close(cleanupDone)
				chat.CleanAttachments(cleanupCtx, logger)
			}()
			defer func() {
				stopCleanup()
				<-cleanupDone
			}()
			archiveCtx, stopArchive := context.WithCancel(ctx)
			var archiveJobs sync.WaitGroup
			archiveJobs.Add(1)
			go func() {
				defer archiveJobs.Done()
				chat.RunArchive(archiveCtx, logger)
			}()
			defer func() {
				stopArchive()
				archiveJobs.Wait()
			}()
		}
		slaCtx, stopSLA := context.WithCancel(ctx)
		slaDone := make(chan struct{})
		go func() {
			defer close(slaDone)
			chat.EscalateOverdue(slaCtx, logger)
		}()
		defer func() {
			stopSLA()
			<-slaDone
		}()

		store, err := runtimesettings.NewStore(db, os.Getenv("IM_SETTINGS_KEY"), base.IDs.Next)
		if err != nil {
			return err
		}
		if catalogURL != "" {
			if err := chat.ConfigureCatalog(catalogURL, store); err != nil {
				return err
			}
		}
		integrations := providers.New(db, store, base.IDs.Next, pushItems, consoleLock)
		consoleConfig := support.ConsoleConfig{OperatorTenant: operator, Settings: store, Probes: probes, Integrations: integrations}
		if messageCounts != nil {
			consoleConfig.Messages = messageCounts
			consoleConfig.Trends = messageCounts
		}
		if geo != nil {
			consoleConfig.GeoIP = geo.Status
		}
		chat.ConfigureConsole(consoleConfig)
		targets := runtimeTargets{broker: realtimeBroker, chat: chat, tenantLabels: &tenantLabels, logger: logger}
		if geo != nil {
			targets.geo = geo
		}
		queueDefaults, err := queueDefaultsEnv()
		if err != nil {
			return err
		}
		chat.ConfigureQueueDefaults(queueDefaults)
		archivePolicy, err := archivePolicyEnv()
		if err != nil {
			return err
		}
		chat.ConfigureArchivePolicy(archivePolicy)
		notifyRetention, notifyLimits, err := notifyRetentionEnv()
		if err != nil {
			return err
		}
		chat.ConfigureNotifyRetention(notifyRetention)
		chat.ConfigureNotifyLimits(notifyLimits)
		envBaseline := baseline{limits: envLimits, visitorIP: visitorIP, geo: geoConfig, geoInterval: geoInterval, tenantLabels: labels,
			queue: queueDefaults, archive: archivePolicy, notify: notifyRetention,
			notifyLimits: notifyLimits}
		watchCtx, stopWatch := context.WithCancel(ctx)
		watchDone := make(chan struct{})
		settingsLoaded := make(chan struct{})
		var markLoaded sync.Once
		go func() {
			defer close(watchDone)
			store.Watch(watchCtx, 5*time.Second, logger, func(values runtimesettings.Values) {
				targets.apply(envBaseline, values)
				markLoaded.Do(func() { close(settingsLoaded) })
				names := make([]string, 0, len(values))
				for name := range values {
					names = append(names, name)
				}
				slices.Sort(names)
				logger.Info("runtime settings applied", "console_values", names)
			}, integrations.Watcher(chat.Notifier(), logger))
		}()
		defer func() {
			stopWatch()
			<-watchDone
		}()

		// Retention runs with or without object storage, so personal data in
		// MySQL expires on schedule. It deletes, so it waits until the console
		// values are applied: a retention a person set must never be skipped.
		retentionCtx, stopRetention := context.WithCancel(ctx)
		retentionDone := make(chan struct{})
		go func() {
			defer close(retentionDone)
			select {
			case <-settingsLoaded:
			case <-retentionCtx.Done():
				return
			}
			chat.RunRetention(retentionCtx, logger)
		}()
		defer func() {
			stopRetention()
			<-retentionDone
		}()

		routingCtx, stopRouting := context.WithCancel(ctx)
		routingDone := make(chan struct{})
		go func() {
			defer close(routingDone)
			chat.AssignWaiting(routingCtx, logger)
		}()
		defer func() {
			stopRouting()
			<-routingDone
		}()

		queueCtx, stopQueue := context.WithCancel(ctx)
		queueDone := make(chan struct{})
		go func() {
			defer close(queueDone)
			chat.RunQueueJobs(queueCtx, logger)
		}()
		defer func() {
			stopQueue()
			<-queueDone
		}()

		trendCtx, stopTrends := context.WithCancel(ctx)
		trendDone := make(chan struct{})
		go func() {
			defer close(trendDone)
			chat.RunTrendSampler(trendCtx, logger)
		}()
		defer func() {
			stopTrends()
			<-trendDone
		}()
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()

	if monitorAddr := os.Getenv("IM_METRICS_ADDR"); monitorAddr != "" {
		monitorListener, err := net.Listen("tcp", monitorAddr)
		if err != nil {
			return fmt.Errorf("listen for metrics: %w", err)
		}
		defer monitorListener.Close()
		monitor := httpserver.NewMonitor(database, connections)
		if realtimeBroker != nil {
			monitor.WatchRealtime(realtimeBroker, tenantLabels.Load)
		}
		if chat != nil {
			monitor.WatchArchive(chat.ArchiveStats)
		}
		settings.Monitor = monitor
		monitorCtx, stop := context.WithCancel(ctx)
		samplingDone := make(chan struct{})
		go func() {
			defer close(samplingDone)
			monitor.Sample(monitorCtx, probes, outbox)
		}()
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", monitor.Handler())
		metricsServer := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 8 * time.Second}
		go func() {
			if err := metricsServer.Serve(monitorListener); err != nil && err != http.ErrServerClosed {
				logger.Error("metrics listener failed", "error", err)
			}
		}()
		defer func() {
			stop()
			_ = metricsServer.Close()
			<-samplingDone
		}()
		logger.Info("Metrics server listening", "metrics_address", monitorListener.Addr().String())
	}

	logger.Info("HTTP server listening", "address", listener.Addr().String())
	return httpserver.Serve(ctx, listener, chat, websocket, settings)
}

// migrateDSN is the account that changes the schema: IM_MIGRATE_DSN, or the
// serving account in IM_MYSQL_DSN when no separate account is configured.
func migrateDSN() string {
	if dsn := os.Getenv("IM_MIGRATE_DSN"); dsn != "" {
		return dsn
	}
	return os.Getenv("IM_MYSQL_DSN")
}
