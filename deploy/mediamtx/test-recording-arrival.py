#!/usr/bin/env python3
"""Exercise a locally built MediaMTX with FFmpeg; no production resources used."""
import glob
import json
import os
import signal
import socket
import subprocess
import sys
import tempfile
import time


def main():
    if len(sys.argv) not in (2, 3) or (len(sys.argv) == 3 and sys.argv[2] not in ("drift", "bframes", "burst", "gap")):
        raise SystemExit("usage: test-recording-arrival.py /path/to/mediamtx [drift|bframes|burst|gap]")
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    with tempfile.TemporaryDirectory(prefix="recording-arrival-") as directory:
        config = os.path.join(directory, "mediamtx.yml")
        with open(config, "w", encoding="utf-8") as out:
            out.write(f"""logLevel: info
rtspAddress: 127.0.0.1:{port}
rtspTransports: [tcp]
rtmp: false
hls: false
webrtc: false
srt: false
pathDefaults:
  record: true
  recordPath: {directory}/%path/%Y-%m-%d_%H-%M-%S-%f
  recordFormat: fmp4
  recordPartDuration: 1s
  recordSegmentDuration: 30m
  recordDeleteAfter: 0s
paths:
  all_others:
""")
        with open(os.path.join(directory, "server.log"), "w+", encoding="utf-8") as log:
            server = subprocess.Popen([sys.argv[1], config], cwd=directory, stdout=log, stderr=subprocess.STDOUT)
            publisher = None
            try:
                time.sleep(1)
                if server.poll() is not None:
                    log.flush()
                    log.seek(0)
                    raise RuntimeError("MediaMTX did not start: " + log.read()[-1000:])
                for name, multiplier, bframes in (("drift", 0.9, 0), ("bframes", 1, 2), ("burst", 1, 0), ("gap", 1, 0)):
                    if len(sys.argv) == 3 and sys.argv[2] != name:
                        continue
                    url = f"rtsp://127.0.0.1:{port}/truck/{name}/main"
                    publisher = subprocess.Popen([
                        "ffmpeg", "-hide_banner", "-loglevel", "error", "-re", "-f", "lavfi",
                        "-i", "testsrc=size=320x240:rate=8", "-vf", f"settb=expr=1/90000,setpts=PTS*{multiplier}",
                        "-fps_mode", "passthrough", "-c:v", "libx264", "-preset", "ultrafast", "-bf", str(bframes),
                        "-g", "16", "-f", "rtsp", "-rtsp_transport", "tcp", url,
                    ], stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
                    if name in ("burst", "gap"):
                        time.sleep(7)
                        os.kill(publisher.pid, signal.SIGSTOP)
                        time.sleep(4 if name == "gap" else 1.5)
                        os.kill(publisher.pid, signal.SIGCONT)
                        time.sleep(7)
                    elif name == "drift":
                        # 10% source skew over 67s exceeds the old 5s reset threshold.
                        time.sleep(67)
                    else:
                        time.sleep(18)
                    if publisher.poll() is not None:
                        raise RuntimeError(f"{name} publisher stopped: {publisher.stderr.read().decode()[-500:]}")
                    publisher.send_signal(signal.SIGINT)
                    publisher.wait(timeout=5)
                    publisher = None
                    time.sleep(3)
                    files = glob.glob(f"{directory}/truck/{name}/main/*.mp4")
                    if (name != "gap" and len(files) != 1) or (name == "gap" and len(files) < 2):
                        raise RuntimeError(f"{name}: unexpected segment count {len(files)}")
                    for recording in files:
                        probe = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", recording], capture_output=True, text=True, check=True)
                        decoded = subprocess.run(["ffmpeg", "-v", "error", "-xerror", "-i", recording, "-f", "null", "-"], capture_output=True, text=True, check=True)
                        frames = subprocess.run(["ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "frame=best_effort_timestamp_time", "-of", "json", recording], capture_output=True, text=True, check=True)
                        timestamps = [float(frame["best_effort_timestamp_time"]) for frame in json.loads(frames.stdout)["frames"] if "best_effort_timestamp_time" in frame]
                        deltas = [b - a for a, b in zip(timestamps, timestamps[1:])]
                        invalid = [delta for delta in deltas if not 0 < delta < 0.3]
                        if len(timestamps) < 2 or invalid:
                            raise RuntimeError(f"{name}: non-monotonic or excessive frame gaps: {invalid[:10]}")
                        duration = float(probe.stdout.strip())
                        expected_min, expected_max = (63, 70) if name == "drift" else (12, 20)
                        if name != "gap" and not expected_min <= duration <= expected_max:
                            raise RuntimeError(f"{name}: unexpected duration {duration}")
                        print(f"{name}: duration={duration:.3f}s, decode={decoded.returncode}", flush=True)
                log.flush()
                log.seek(0)
                output = log.read()
                if "detected drift" in output or ((len(sys.argv) == 2 or sys.argv[2] == "gap") and "recording reception gap" not in output):
                    raise RuntimeError("unexpected recorder reset behavior")
                print("recording arrival integration tests passed")
            finally:
                if publisher and publisher.poll() is None:
                    publisher.terminate()
                    publisher.wait(timeout=5)
                if server.poll() is None:
                    server.terminate()
                    server.wait(timeout=5)


if __name__ == "__main__":
    main()
