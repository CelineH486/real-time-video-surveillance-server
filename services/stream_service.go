package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const recordingPlaybackBuffer = 10 * time.Minute

type StreamTokenClaims struct {
	UserID           string
	TruckID          string
	CameraID         string
	Quality          string
	UserAuthVersion  int64
	TruckAuthVersion int64
	Expires          time.Time
}

type RecordingTokenClaims struct {
	UserID           string
	TruckID          string
	CameraID         string
	UserAuthVersion  int64
	TruckAuthVersion int64
	Start            time.Time
	Duration         float64
	Expires          time.Time
}

type RecordingServiceTokenClaims struct {
	TruckID  string
	CameraID string
	Expires  time.Time
}

type StreamService struct {
	publicBaseURL   string
	signingKey      string
	publishPassword string
}

func NewStreamService(publicBaseURL, signingKey, publishPassword string) *StreamService {
	return &StreamService{
		publicBaseURL:   strings.TrimRight(publicBaseURL, "/"),
		signingKey:      signingKey,
		publishPassword: publishPassword,
	}
}

func (s *StreamService) SignAccess(
	userID, truckID, cameraID, quality string,
	userAuthVersion, truckAuthVersion int64,
	expires time.Time,
) string {
	return s.signStreamAccess("stream", userID, truckID, cameraID, quality, userAuthVersion, truckAuthVersion, expires)
}

func (s *StreamService) SignSnapshotAccess(userID, truckID, cameraID string, userAuthVersion, truckAuthVersion int64, expires time.Time) string {
	return s.signStreamAccess("snapshot", userID, truckID, cameraID, "main", userAuthVersion, truckAuthVersion, expires)
}

func (s *StreamService) signStreamAccess(kind, userID, truckID, cameraID, quality string, userAuthVersion, truckAuthVersion int64, expires time.Time) string {
	payload := strings.Join([]string{
		kind,
		userID,
		truckID,
		cameraID,
		quality,
		strconv.FormatInt(userAuthVersion, 10),
		strconv.FormatInt(truckAuthVersion, 10),
		strconv.FormatInt(expires.Unix(), 10),
	}, "|")
	return s.signPayload(payload)
}

func (s *StreamService) SignRecordingAccess(
	userID, truckID, cameraID string,
	userAuthVersion, truckAuthVersion int64,
	start time.Time, duration float64, expires time.Time,
) string {
	payload := strings.Join([]string{
		"recording",
		userID,
		truckID,
		cameraID,
		strconv.FormatInt(userAuthVersion, 10),
		strconv.FormatInt(truckAuthVersion, 10),
		strconv.FormatInt(start.UnixNano(), 10),
		strconv.FormatInt(int64(math.Round(duration*float64(time.Second))), 10),
		strconv.FormatInt(expires.Unix(), 10),
	}, "|")
	return s.signPayload(payload)
}

func (s *StreamService) SignRecordingServiceAccess(truckID, cameraID string, expires time.Time) string {
	payload := strings.Join([]string{
		"recording-service",
		truckID,
		cameraID,
		strconv.FormatInt(expires.Unix(), 10),
	}, "|")
	return s.signPayload(payload)
}

func (s *StreamService) signPayload(payload string) string {
	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, []byte(s.signingKey))
	_, _ = mac.Write([]byte(encodedPayload))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encodedPayload + "." + signature
}

func (s *StreamService) ValidateAccess(token string, now time.Time) (StreamTokenClaims, error) {
	return s.validateStreamAccess(token, now, "stream")
}

func (s *StreamService) ValidateSnapshotAccess(token string, now time.Time) (StreamTokenClaims, error) {
	return s.validateStreamAccess(token, now, "snapshot")
}

func (s *StreamService) validateStreamAccess(token string, now time.Time, kind string) (StreamTokenClaims, error) {
	payload, err := s.validatePayload(token)
	if err != nil {
		return StreamTokenClaims{}, err
	}
	values := strings.Split(payload, "|")
	if len(values) != 8 || values[0] != kind {
		return StreamTokenClaims{}, fmt.Errorf("invalid token claims")
	}
	userAuthVersion, err := strconv.ParseInt(values[5], 10, 64)
	if err != nil || userAuthVersion < 1 {
		return StreamTokenClaims{}, fmt.Errorf("invalid user auth version")
	}
	truckAuthVersion, err := strconv.ParseInt(values[6], 10, 64)
	if err != nil || truckAuthVersion < 1 {
		return StreamTokenClaims{}, fmt.Errorf("invalid truck auth version")
	}
	expiresUnix, err := strconv.ParseInt(values[7], 10, 64)
	if err != nil {
		return StreamTokenClaims{}, fmt.Errorf("invalid token expiry")
	}
	claims := StreamTokenClaims{
		UserID: values[1], TruckID: values[2], CameraID: values[3], Quality: values[4],
		UserAuthVersion: userAuthVersion, TruckAuthVersion: truckAuthVersion, Expires: time.Unix(expiresUnix, 0),
	}
	if claims.UserID == "" || claims.TruckID == "" || claims.CameraID == "" || (claims.Quality != "main" && claims.Quality != "sub") {
		return StreamTokenClaims{}, fmt.Errorf("invalid token identity or stream quality")
	}
	if !claims.Expires.After(now) {
		return StreamTokenClaims{}, fmt.Errorf("token expired")
	}
	return claims, nil
}

func (s *StreamService) ValidateRecordingAccess(token string, now time.Time) (RecordingTokenClaims, error) {
	payload, err := s.validatePayload(token)
	if err != nil {
		return RecordingTokenClaims{}, err
	}
	values := strings.Split(payload, "|")
	if len(values) != 9 || values[0] != "recording" {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording token claims")
	}
	userAuthVersion, err := strconv.ParseInt(values[4], 10, 64)
	if err != nil || userAuthVersion < 1 {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording user auth version")
	}
	truckAuthVersion, err := strconv.ParseInt(values[5], 10, 64)
	if err != nil || truckAuthVersion < 1 {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording truck auth version")
	}
	startUnixNano, err := strconv.ParseInt(values[6], 10, 64)
	if err != nil {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording token start")
	}
	durationNanoseconds, err := strconv.ParseInt(values[7], 10, 64)
	if err != nil || durationNanoseconds < 0 {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording token duration")
	}
	expiresUnix, err := strconv.ParseInt(values[8], 10, 64)
	if err != nil {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording token expiry")
	}
	claims := RecordingTokenClaims{
		UserID: values[1], TruckID: values[2], CameraID: values[3],
		UserAuthVersion: userAuthVersion, TruckAuthVersion: truckAuthVersion,
		Start: time.Unix(0, startUnixNano), Duration: float64(durationNanoseconds) / float64(time.Second),
		Expires: time.Unix(expiresUnix, 0),
	}
	if claims.UserID == "" || claims.TruckID == "" || claims.CameraID == "" || claims.Duration <= 0 {
		return RecordingTokenClaims{}, fmt.Errorf("invalid recording token identity or range")
	}
	if !claims.Expires.After(now) {
		return RecordingTokenClaims{}, fmt.Errorf("recording token expired")
	}
	return claims, nil
}

func (s *StreamService) ValidateRecordingServiceAccess(token string, now time.Time) (RecordingServiceTokenClaims, error) {
	payload, err := s.validatePayload(token)
	if err != nil {
		return RecordingServiceTokenClaims{}, err
	}
	values := strings.Split(payload, "|")
	if len(values) != 4 || values[0] != "recording-service" || values[1] == "" || values[2] == "" {
		return RecordingServiceTokenClaims{}, fmt.Errorf("invalid recording service token claims")
	}
	expiresUnix, err := strconv.ParseInt(values[3], 10, 64)
	if err != nil {
		return RecordingServiceTokenClaims{}, fmt.Errorf("invalid recording service token expiry")
	}
	claims := RecordingServiceTokenClaims{
		TruckID: values[1], CameraID: values[2], Expires: time.Unix(expiresUnix, 0),
	}
	if !claims.Expires.After(now) {
		return RecordingServiceTokenClaims{}, fmt.Errorf("recording service token expired")
	}
	return claims, nil
}

func (s *StreamService) validatePayload(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid token format")
	}
	mac := hmac.New(sha256.New, []byte(s.signingKey))
	_, _ = mac.Write([]byte(parts[0]))
	actual, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(actual, mac.Sum(nil)) {
		return "", fmt.Errorf("invalid token signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("invalid token payload")
	}
	return string(payload), nil
}

func (c RecordingTokenClaims) Allows(truckID, cameraID string, start time.Time, duration float64) bool {
	if c.TruckID != truckID || c.CameraID != cameraID || c.Duration <= 0 || duration <= 0 {
		return false
	}
	requestDuration := time.Duration(math.Round(duration * float64(time.Second)))
	claimDuration := time.Duration(math.Round(c.Duration * float64(time.Second)))
	requestStart := start.UTC()
	claimStart := c.Start.UTC()
	return !requestStart.Before(claimStart) && !requestStart.Add(requestDuration).After(claimStart.Add(claimDuration))
}

func RecordingAccessExpiry(now time.Time, duration float64) time.Time {
	return now.Add(time.Duration(math.Ceil(duration))*time.Second + recordingPlaybackBuffer)
}

func (s *StreamService) CameraURL(truckID, cameraID, quality string) string {
	path := url.PathEscape(truckID) + "/" + url.PathEscape(cameraID) + "/" + quality
	return s.publicBaseURL + "/" + path + "/whep"
}

func (s *StreamService) PublishCredentialsValid(user, password, truckID string) bool {
	return user == truckID && hmac.Equal([]byte(password), []byte(s.publishPassword))
}

func StreamPathParts(path string) (truckID, cameraID, quality string, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 3 || (parts[2] != "main" && parts[2] != "sub") {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}
