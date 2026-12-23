package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"real-time-video-surveillance-system/controllers"
	"real-time-video-surveillance-system/db"
	appRoutes "real-time-video-surveillance-system/routes"
	"real-time-video-surveillance-system/services"
)

//go:embed web/*
var webAssets embed.FS

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func splitCSV(value string) map[string]bool {
	result := map[string]bool{}
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			result[item] = true
		}
	}
	return result
}

func withCORS(next http.Handler, allowedOrigins string) http.Handler {
	origins := splitCSV(allowedOrigins)
	allowAny := origins["*"]

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (allowAny || origins[origin] || isLocalDevelopmentOrigin(origin)) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func isLocalDevelopmentOrigin(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	hostname := parsed.Hostname()
	return hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrations(); err != nil {
			log.Fatal(err)
		}
		return
	}

	database, err := db.Connect()
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := services.BootstrapSuperUsers(database, os.Getenv("BOOTSTRAP_SUPER_USERS")); err != nil {
		log.Fatalf("bootstrap super users: %v", err)
	}

	streamService := services.NewStreamService(
		env("STREAM_PUBLIC_BASE_URL", "http://localhost:8889"),
		env("STREAM_SIGNING_KEY", "development-only-change-me"),
		env("STREAM_PUBLISH_PASSWORD", "development-publish-password"),
	)
	authService := services.NewAuthService(database)
	recordingService := services.NewRecordingService(
		env("PLAYBACK_INTERNAL_BASE_URL", "http://localhost:9996"),
		env("API_PUBLIC_BASE_URL", "http://localhost:8080"),
		streamService,
	)
	statusService := services.NewStatusService(database)

	healthController := &controllers.HealthController{}
	truckController := controllers.NewTruckController(database)
	if purger, purgeErr := services.NewTruckRecordingPurgerFromEnv(context.Background()); purgeErr != nil {
		log.Printf("recording purger initialization warning: %v", purgeErr)
	} else {
		truckController.SetRecordingPurger(purger)
	}
	cameraController := controllers.NewCameraController(database, streamService)
	streamController := controllers.NewStreamController(database, streamService)
	recordingController := controllers.NewRecordingController(database, recordingService, streamService)
	mediaMTXController := controllers.NewMediaMTXController(database, streamService)
	allowLegacyPublish := !strings.EqualFold(env("ALLOW_LEGACY_PUBLISH_PASSWORD", "true"), "false")
	mediaMTXController.EnableDeviceCredentials(allowLegacyPublish)
	mediaURL := os.Getenv("MEDIA_SERVER_RTSP_URL")
	if mediaURL == "" {
		if stream, err := url.Parse(os.Getenv("STREAM_PUBLIC_BASE_URL")); err == nil && stream.Hostname() != "" {
			mediaURL = "rtsp://" + net.JoinHostPort(stream.Hostname(), "8554")
		}
	}
	installerService := services.NewInstallerPackageService(
		env("API_PUBLIC_BASE_URL", "http://localhost:8080"),
		mediaURL,
		os.Getenv("VEHICLE_AGENT_ASSETS_DIR"),
	)
	deviceController := controllers.NewDeviceController(database, installerService)
	sessionController := controllers.NewSessionController(database)
	locationController := controllers.NewLocationController(database)
	accountController := controllers.NewAccountController(database)
	trustedProxyResolver, err := services.NewClientIPResolver(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		log.Fatalf("invalid trusted proxy configuration: %v", err)
	}
	mailer, mailerError := services.NewSMTPMailerFromEnv()
	if mailerError != nil {
		log.Printf("OTP email delivery unavailable: %v", mailerError)
	}
	var otpMailer services.OTPMailer
	if mailerError == nil {
		otpMailer = mailer
	}
	otpService := services.NewOTPService(database, otpMailer, os.Getenv("OTP_SIGNING_KEY"))
	otpController := controllers.NewOTPController(database, otpService, trustedProxyResolver)
	accountController.SetPasswordSetupSender(func(r *http.Request, userID, email string) error {
		ip := trustedProxyResolver.ClientIP(r)
		return otpService.Issue(r.Context(), userID, email, services.OTPPurposeForgotPassword, ip)
	})

	webContent, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("load web assets: %v", err)
	}
	handler := appRoutes.New(appRoutes.Controllers{
		Health: healthController, Trucks: truckController, Cameras: cameraController,
		Streams: streamController, Recordings: recordingController, MediaMTX: mediaMTXController,
		Auth:      authService,
		Sessions:  sessionController,
		Locations: locationController,
		Accounts:  accountController,
		OTP:       otpController,
		Devices:   deviceController,
	}, webContent)
	handlerWithCORS := withCORS(handler, env("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173,http://localhost:8080"))

	offlineTimeout, err := time.ParseDuration(env("CAMERA_OFFLINE_TIMEOUT", "15s"))
	if err != nil {
		log.Fatalf("invalid CAMERA_OFFLINE_TIMEOUT: %v", err)
	}
	go statusService.ListenUDP(env("UDP_ADDRESS", ":5000"))
	go statusService.MonitorOffline(offlineTimeout)
	go statusService.MonitorMediaMTX(os.Getenv("MEDIAMTX_API_URL"))

	address := env("HTTP_ADDRESS", ":8080")
	log.Printf("HTTP server listening on %s", address)
	log.Fatal(http.ListenAndServe(address, handlerWithCORS))
}

func runMigrations() error {
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) == "" {
		return fmt.Errorf("DATABASE_URL must be set when running migrations")
	}

	database, err := db.Connect()
	if err != nil {
		return err
	}
	defer database.Close()

	if err := db.Migrate(context.Background(), database); err != nil {
		return err
	}
	log.Println("Database migrations are up to date")
	return nil
}
