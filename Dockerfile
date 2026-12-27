FROM ghcr.io/cirruslabs/flutter:stable AS flutter-build
WORKDIR /src/apps/mobile
COPY apps/mobile/pubspec.yaml apps/mobile/pubspec.lock ./
RUN flutter pub get
COPY apps/mobile/ ./
RUN flutter build web --release --base-href / --no-web-resources-cdn --no-wasm-dry-run

FROM golang:1.26.6-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=flutter-build /src/apps/mobile/build/web/ ./web/
RUN mkdir -p /assets/bin /assets/scripts && \
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /assets/bin/vehicle-agent ./deploy/vehicle/vehicle-agent && \
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /assets/bin/gps-agent ./deploy/vehicle/gps-agent && \
    cp deploy/vehicle/camera-agent/camera-agent deploy/vehicle/camera-agent/camera-agent-lib.sh deploy/vehicle/configure-wifi.sh deploy/vehicle/configure-cellular.sh /assets/scripts/
RUN CGO_ENABLED=0 go build -trimpath -o /out/server .

FROM alpine:3.22
RUN apk add --no-cache ffmpeg && addgroup -S app && adduser -S app -G app
USER app
COPY --from=build /out/server /server
COPY --from=build /assets/ /opt/vehicle-agent/
ENV VEHICLE_AGENT_ASSETS_DIR=/opt/vehicle-agent
EXPOSE 8080/tcp 5000/udp
ENTRYPOINT ["/server"]
