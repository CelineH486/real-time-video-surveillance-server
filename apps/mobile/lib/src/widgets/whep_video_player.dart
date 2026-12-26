import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_webrtc/flutter_webrtc.dart';
import 'package:http/http.dart' as http;
import 'package:surveillance_app/src/utils/whep_authorization.dart';

class WhepVideoPlayer extends StatefulWidget {
  const WhepVideoPlayer({
    super.key,
    required this.url,
    required this.userId,
    required this.token,
    this.muted = true,
    this.fit = RTCVideoViewObjectFit.RTCVideoViewObjectFitCover,
    this.onAuthenticationExpired,
  });

  final String url;
  final String userId;
  final String token;
  final bool muted;
  final RTCVideoViewObjectFit fit;
  final VoidCallback? onAuthenticationExpired;

  @override
  State<WhepVideoPlayer> createState() => _WhepVideoPlayerState();
}

class _WhepVideoPlayerState extends State<WhepVideoPlayer> {
  static const _reconnectDelay = Duration(seconds: 2);

  final RTCVideoRenderer _renderer = RTCVideoRenderer();
  RTCPeerConnection? _peerConnection;
  Uri? _sessionUri;
  Timer? _reconnectTimer;
  bool _rendererInitialized = false;
  bool _restarting = false;
  bool _disposing = false;
  bool _ready = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    unawaited(_start());
  }

  @override
  void didUpdateWidget(covariant WhepVideoPlayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.url != widget.url || oldWidget.muted != widget.muted) {
      unawaited(_restart());
    }
  }

  Future<void> _start() async {
    try {
      if (!_rendererInitialized) {
        await _renderer.initialize();
        _rendererInitialized = true;
      }
      if (!mounted || _disposing) {
        await _renderer.dispose();
        _rendererInitialized = false;
        return;
      }
      _renderer.muted = widget.muted;

      final peerConnection = await createPeerConnection({
        'sdpSemantics': 'unified-plan',
      });
      if (!mounted || _disposing) {
        await peerConnection.close();
        return;
      }
      _peerConnection = peerConnection;
      await peerConnection.addTransceiver(
        kind: RTCRtpMediaType.RTCRtpMediaTypeVideo,
        init: RTCRtpTransceiverInit(direction: TransceiverDirection.RecvOnly),
      );
      peerConnection.onTrack = (event) {
        if (!mounted ||
            _disposing ||
            !identical(_peerConnection, peerConnection) ||
            event.streams.isEmpty) {
          return;
        }
        _renderer.srcObject = event.streams.first;
        if (mounted) {
          setState(() {
            _ready = true;
            _error = null;
          });
        }
      };
      peerConnection.onConnectionState = (state) {
        if (!mounted ||
            _disposing ||
            !identical(_peerConnection, peerConnection)) {
          return;
        }
        if (state == RTCPeerConnectionState.RTCPeerConnectionStateFailed ||
            state ==
                RTCPeerConnectionState.RTCPeerConnectionStateDisconnected ||
            state == RTCPeerConnectionState.RTCPeerConnectionStateClosed) {
          setState(() {
            _ready = false;
            _error = '串流連線已中斷，正在重新連線…';
          });
          _scheduleReconnect();
        }
      };

      final offer = await peerConnection.createOffer();
      await peerConnection.setLocalDescription(offer);
      await _waitForIceGathering(peerConnection);
      if (!mounted ||
          _disposing ||
          !identical(_peerConnection, peerConnection)) {
        return;
      }
      final localDescription = await peerConnection.getLocalDescription();
      final response = await http.post(
        Uri.parse(widget.url),
        headers: {
          'Authorization': buildWhepAuthorizationHeader(
            widget.userId,
            widget.token,
          ),
          'Content-Type': 'application/sdp',
        },
        body: localDescription?.sdp ?? offer.sdp,
      );
      if (response.statusCode < 200 || response.statusCode >= 300) {
        if (response.statusCode == 401 || response.statusCode == 403) {
          if (mounted && !_disposing) {
            widget.onAuthenticationExpired?.call();
          }
        }
        throw StateError('WHEP ${response.statusCode}');
      }

      final location = response.headers['location'];
      if (!mounted ||
          _disposing ||
          !identical(_peerConnection, peerConnection)) {
        if (location != null && location.isNotEmpty) {
          unawaited(_deleteSession(Uri.parse(widget.url).resolve(location)));
        }
        return;
      }
      if (location != null && location.isNotEmpty) {
        _sessionUri = Uri.parse(widget.url).resolve(location);
      }
      await peerConnection.setRemoteDescription(
        RTCSessionDescription(response.body, 'answer'),
      );
    } catch (error) {
      if (mounted && !_disposing) {
        setState(() {
          _ready = false;
          _error = '載入影像失敗：$error';
        });
        _scheduleReconnect();
      }
    }
  }

  void _scheduleReconnect() {
    if (_disposing || _restarting || _reconnectTimer?.isActive == true) return;
    _reconnectTimer = Timer(_reconnectDelay, () => unawaited(_restart()));
  }

  Future<void> _waitForIceGathering(RTCPeerConnection peerConnection) async {
    if (peerConnection.iceGatheringState ==
        RTCIceGatheringState.RTCIceGatheringStateComplete) {
      return;
    }

    final completer = Completer<void>();
    Timer? timeout;
    peerConnection.onIceGatheringState = (state) {
      if (state == RTCIceGatheringState.RTCIceGatheringStateComplete &&
          !completer.isCompleted) {
        timeout?.cancel();
        completer.complete();
      }
    };
    timeout = Timer(const Duration(milliseconds: 2500), () {
      if (!completer.isCompleted) completer.complete();
    });
    await completer.future;
  }

  Future<void> _restart() async {
    if (_disposing || _restarting) return;
    _restarting = true;
    _reconnectTimer?.cancel();
    try {
      await _stop(disposeRenderer: false);
      if (mounted && !_disposing) {
        setState(() {
          _ready = false;
          _error = null;
        });
        await _start();
      }
    } finally {
      _restarting = false;
      if (!_disposing && _error != null) _scheduleReconnect();
    }
  }

  Future<void> _deleteSession(Uri sessionUri) async {
    try {
      await http
          .delete(
            sessionUri,
            headers: {
              'Authorization': buildWhepAuthorizationHeader(
                widget.userId,
                widget.token,
              ),
            },
          )
          .timeout(const Duration(seconds: 5));
    } catch (_) {
      // The server will expire abandoned WHEP sessions.
    }
  }

  Future<void> _stop({required bool disposeRenderer}) async {
    final sessionUri = _sessionUri;
    _sessionUri = null;
    final peerConnection = _peerConnection;
    _peerConnection = null;
    _renderer.srcObject = null;
    if (sessionUri != null) unawaited(_deleteSession(sessionUri));
    try {
      await peerConnection?.close();
    } finally {
      if (disposeRenderer) {
        await _renderer.dispose();
        _rendererInitialized = false;
      }
    }
  }

  @override
  void dispose() {
    _disposing = true;
    _reconnectTimer?.cancel();
    unawaited(_stop(disposeRenderer: true));
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: Colors.black,
      child: Stack(
        fit: StackFit.expand,
        children: [
          RTCVideoView(_renderer, objectFit: widget.fit),
          if (!_ready)
            Center(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  _error ?? '正在取得畫面…',
                  textAlign: TextAlign.center,
                  style: const TextStyle(color: Colors.white54),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
