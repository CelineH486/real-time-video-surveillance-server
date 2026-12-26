package routes

import (
	"io/fs"
	"net/http"
	"strings"

	"real-time-video-surveillance-system/controllers"
	"real-time-video-surveillance-system/services"
)

type Controllers struct {
	Health     *controllers.HealthController
	Trucks     *controllers.TruckController
	Cameras    *controllers.CameraController
	Streams    *controllers.StreamController
	Recordings *controllers.RecordingController
	MediaMTX   *controllers.MediaMTXController
	Auth       *services.AuthService
	Sessions   *controllers.SessionController
	Locations  *controllers.LocationController
	Accounts   *controllers.AccountController
	OTP        *controllers.OTPController
	Devices    *controllers.DeviceController
}

func New(controllers Controllers, webContent fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /web", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/web/", http.StatusTemporaryRedirect)
	})
	mux.Handle("GET /web/", http.StripPrefix("/web/", http.FileServer(http.FS(webContent))))
	serveApp := func(w http.ResponseWriter, r *http.Request) {
		serveAppIndex(w, webContent)
	}
	mux.HandleFunc("GET /login", serveApp)
	mux.HandleFunc("GET /admin", serveApp)
	mux.HandleFunc("GET /admin/", serveApp)
	mux.HandleFunc("GET /profile", serveApp)
	mux.HandleFunc("GET /trucks/{truckID}/location", serveApp)
	mux.HandleFunc("GET /trucks/{truckID}/location-history", serveApp)
	mux.HandleFunc("GET /trucks/{truckID}/cameras", serveApp)
	mux.HandleFunc("GET /trucks/{truckID}/cameras/{cameraID}", serveApp)
	webFileServer := http.FileServer(http.FS(webContent))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/internal" || strings.HasPrefix(r.URL.Path, "/internal/") {
			http.NotFound(w, r)
			return
		}
		webFileServer.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /health", controllers.Health.Get)
	mux.HandleFunc("POST /api/auth/login", controllers.Sessions.Login)
	mux.HandleFunc("POST /api/auth/logout", controllers.Sessions.Logout)
	mux.HandleFunc("POST /api/auth/password/first-login", controllers.Auth.PasswordSetupMiddleware(controllers.Accounts.SetFirstLoginPassword))
	mux.HandleFunc("POST /api/auth/password/change/otp", controllers.Auth.Middleware(controllers.OTP.RequestPasswordChangeOTP))
	mux.HandleFunc("POST /api/auth/password/change", controllers.Auth.Middleware(controllers.OTP.ChangePassword))
	mux.HandleFunc("POST /api/auth/password/forgot/otp", controllers.OTP.RequestForgotPasswordOTP)
	mux.HandleFunc("POST /api/auth/password/forgot", controllers.OTP.ResetForgottenPassword)
	mux.HandleFunc("PATCH /api/profile", controllers.Auth.Middleware(controllers.Accounts.UpdateDisplayName))
	mux.HandleFunc("GET /api/admin/users", controllers.Auth.SuperUserMiddleware(controllers.Accounts.ListUsers))
	mux.HandleFunc("POST /api/admin/users", controllers.Auth.SuperUserMiddleware(controllers.Accounts.CreateUser))
	mux.HandleFunc("PUT /api/admin/users/{userID}/email", controllers.Auth.SuperUserMiddleware(controllers.Accounts.UpdateEmail))
	mux.HandleFunc("PUT /api/admin/users/{userID}/status", controllers.Auth.SuperUserMiddleware(controllers.Accounts.SetUserEnabled))
	mux.HandleFunc("PUT /api/admin/users/{userID}/sub-account-capability", controllers.Auth.SuperUserMiddleware(controllers.Accounts.SetSubAccountCapability))
	mux.HandleFunc("DELETE /api/admin/users/{userID}", controllers.Auth.SuperUserMiddleware(controllers.Accounts.DeleteUser))
	mux.HandleFunc("GET /api/users/me/sub-accounts", controllers.Auth.Middleware(controllers.Accounts.ListSubAccounts))
	mux.HandleFunc("POST /api/users/me/sub-accounts", controllers.Auth.Middleware(controllers.Accounts.CreateSubAccount))
	mux.HandleFunc("PUT /api/users/me/sub-accounts/{subID}/status", controllers.Auth.Middleware(controllers.Accounts.SetSubAccountEnabled))
	mux.HandleFunc("DELETE /api/users/me/sub-accounts/{subID}", controllers.Auth.Middleware(controllers.Accounts.DeleteSubAccount))
	mux.HandleFunc("GET /api/users/me/sub-accounts/{subID}/permissions", controllers.Auth.Middleware(controllers.Accounts.GetSubAccountPermissions))
	mux.HandleFunc("PUT /api/users/me/sub-accounts/{subID}/permissions", controllers.Auth.Middleware(controllers.Accounts.UpdateSubAccountPermissions))
	mux.HandleFunc("GET /api/admin/trucks", controllers.Auth.SuperUserMiddleware(controllers.Trucks.ListManaged))
	mux.HandleFunc("GET /api/admin/user-truck-authorizations", controllers.Auth.SuperUserMiddleware(controllers.Trucks.ListUserTruckAuthorizations))
	mux.HandleFunc("POST /api/admin/trucks", controllers.Auth.SuperUserMiddleware(controllers.Trucks.Create))
	mux.HandleFunc("PUT /api/admin/trucks/{truckID}/name", controllers.Auth.SuperUserMiddleware(controllers.Trucks.UpdateName))
	mux.HandleFunc("PUT /api/admin/trucks/{truckID}/status", controllers.Auth.SuperUserMiddleware(controllers.Trucks.SetEnabled))
	mux.HandleFunc("DELETE /api/admin/trucks/{truckID}", controllers.Auth.SuperUserMiddleware(controllers.Trucks.Delete))
	mux.HandleFunc("GET /api/admin/trucks/{truckID}/cameras", controllers.Auth.SuperUserMiddleware(controllers.Cameras.ListManagedByTruck))
	mux.HandleFunc("GET /api/admin/users/{userID}/trucks/{truckID}/camera-access", controllers.Auth.SuperUserMiddleware(controllers.Cameras.UserCameraAccess))
	mux.HandleFunc("PUT /api/admin/users/{userID}/trucks/{truckID}/camera-access/{cameraID}", controllers.Auth.SuperUserMiddleware(controllers.Cameras.UserCameraAccess))
	mux.HandleFunc("PUT /api/admin/trucks/{truckID}/cameras/{cameraID}/view-access", controllers.Auth.SuperUserMiddleware(controllers.Cameras.SetViewAccess))
	mux.HandleFunc("PUT /api/admin/trucks/{truckID}/cameras/{cameraID}/stream-control", controllers.Auth.SuperUserMiddleware(controllers.Cameras.SetStreamControl))
	mux.HandleFunc("PUT /api/admin/users/{userID}/trucks/{truckID}", controllers.Auth.SuperUserMiddleware(func(w http.ResponseWriter, r *http.Request) {
		controllers.Trucks.SetUserAuthorization(w, r, true)
	}))
	mux.HandleFunc("DELETE /api/admin/users/{userID}/trucks/{truckID}", controllers.Auth.SuperUserMiddleware(func(w http.ResponseWriter, r *http.Request) {
		controllers.Trucks.SetUserAuthorization(w, r, false)
	}))
	if controllers.Devices != nil {
		mux.HandleFunc("POST /api/admin/trucks/{truckID}/installer-package", controllers.Auth.SuperUserMiddleware(controllers.Devices.DownloadInstallerPackage))
		mux.HandleFunc("POST /api/admin/trucks/{truckID}/device-credential/revoke", controllers.Auth.SuperUserMiddleware(controllers.Devices.RevokeCredential))
		mux.HandleFunc("POST /api/device/register", controllers.Devices.Register)
		mux.HandleFunc("GET /api/device/trucks/{truckID}/desired-state", controllers.Devices.GetDesiredState)
		mux.HandleFunc("POST /api/device/trucks/{truckID}/state", controllers.Devices.ReportState)
	}
	mux.HandleFunc("POST /internal/mediamtx/auth", controllers.MediaMTX.Auth)
	mux.HandleFunc("GET /api/cameras", controllers.Auth.Middleware(controllers.Cameras.List))
	mux.HandleFunc("GET /api/trucks", controllers.Auth.Middleware(controllers.Trucks.List))
	mux.HandleFunc("GET /api/trucks/{truckID}/cameras", controllers.Auth.Middleware(controllers.Cameras.ListByTruck))
	mux.HandleFunc("GET /api/trucks/{truckID}/cameras/{cameraID}/snapshot", controllers.Auth.Middleware(controllers.Cameras.Snapshot))
	mux.HandleFunc("GET /api/trucks/{truckID}/location", controllers.Auth.Middleware(controllers.Locations.Current))
	mux.HandleFunc("GET /api/trucks/{truckID}/locations/history", controllers.Auth.Middleware(controllers.Locations.History))
	mux.HandleFunc("GET /api/trucks/{truckID}/locations/ws", controllers.Auth.Middleware(controllers.Locations.Stream))
	mux.HandleFunc("POST /api/trucks/{truckID}/locations", controllers.Auth.DeviceOrUserMiddleware(controllers.Locations.Create))
	mux.HandleFunc("POST /api/trucks/{truckID}/cameras/{cameraID}/play", controllers.Auth.Middleware(controllers.Streams.Play))
	mux.HandleFunc("GET /api/trucks/{truckID}/recordings", controllers.Auth.Middleware(controllers.Recordings.List))
	mux.HandleFunc("POST /api/trucks/{truckID}/cameras/{cameraID}/recordings/play", controllers.Auth.Middleware(controllers.Recordings.Play))
	mux.HandleFunc("GET /api/trucks/{truckID}/cameras/{cameraID}/recordings/content", controllers.Recordings.Content)
	return mux
}

func serveAppIndex(w http.ResponseWriter, webContent fs.FS) {
	page, err := fs.ReadFile(webContent, "index.html")
	if err != nil {
		http.Error(w, "Web application unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}
