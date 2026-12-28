FROM golang:1.26.6-alpine AS build
RUN apk add --no-cache git
WORKDIR /src
# Pin the version currently used by the cloud deployment; never patch latest.
RUN git clone --depth 1 --branch v1.19.3 https://github.com/bluenviron/mediamtx.git . \
    && test "$(git rev-parse HEAD)" = "5ccc80ad7b1609330a4c397c51a7e701f963d74f"
COPY taiwan-recording.patch /tmp/taiwan-recording.patch
RUN tr -d '\r' < /tmp/taiwan-recording.patch > /tmp/taiwan-recording-lf.patch \
    && git apply --check /tmp/taiwan-recording-lf.patch \
    && git apply /tmp/taiwan-recording-lf.patch
COPY drift-diagnostics.patch /tmp/drift-diagnostics.patch
RUN git apply --unidiff-zero --check /tmp/drift-diagnostics.patch \
    && git apply --unidiff-zero /tmp/drift-diagnostics.patch
COPY recording-arrival.patch /tmp/recording-arrival.patch
RUN git apply --unidiff-zero --check /tmp/recording-arrival.patch \
    && git apply --unidiff-zero /tmp/recording-arrival.patch
COPY recording_boundary.go.src ./internal/recorder/recording_boundary.go
COPY recording_boundary_test.go.src ./internal/recorder/recording_boundary_test.go
COPY recording_arrival.go.src ./internal/recorder/recording_arrival.go
COPY recording_arrival_test.go.src ./internal/recorder/recording_arrival_test.go
RUN go test ./internal/recorder ./internal/playback ./internal/stream
RUN go generate ./internal/core ./internal/servers/hls
RUN CGO_ENABLED=0 go build -trimpath -o /out/mediamtx .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates ffmpeg flock
COPY --from=build /out/mediamtx /mediamtx
COPY start.sh segment-status.sh segment-enqueue.sh segment-queue-worker.sh /
RUN chmod +x /start.sh /segment-status.sh /segment-enqueue.sh /segment-queue-worker.sh
ENTRYPOINT ["/start.sh"]
