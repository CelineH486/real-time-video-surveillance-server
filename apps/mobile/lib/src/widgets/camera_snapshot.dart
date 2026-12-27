import 'dart:async';
import 'package:flutter/material.dart';
import '../services/api_client.dart';

class CameraSnapshotView extends StatefulWidget {
  const CameraSnapshotView({
    super.key,
    required this.apiClient,
    required this.truckId,
    required this.cameraId,
  });
  final ApiClient apiClient;
  final String truckId;
  final String cameraId;

  @override
  State<CameraSnapshotView> createState() => _CameraSnapshotViewState();
}

class _CameraSnapshotViewState extends State<CameraSnapshotView> {
  CameraSnapshot? _snapshot;
  Timer? _timer;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    try {
      final snapshot = await widget.apiClient.getCameraSnapshot(
        widget.truckId,
        widget.cameraId,
      );
      if (!mounted) return;
      setState(() {
        _snapshot = snapshot;
        _failed = false;
      });
      _timer = Timer(const Duration(minutes: 1), () => unawaited(_load()));
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _snapshot = null;
        _failed = true;
      });
      _timer = Timer(const Duration(seconds: 10), () => unawaited(_load()));
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final snapshot = _snapshot;
    final at = snapshot?.capturedAt;
    return ColoredBox(
      color: Colors.black,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (snapshot != null)
            Image.memory(
              snapshot.bytes,
              fit: BoxFit.cover,
              gaplessPlayback: true,
            )
          else
            Center(
              child: Text(
                _failed ? '截圖暫時無法取得' : '正在取得截圖…',
                style: const TextStyle(color: Colors.white70),
              ),
            ),
          if (at != null)
            Positioned(
              left: 8,
              bottom: 8,
              child: DecoratedBox(
                decoration: const BoxDecoration(color: Colors.black87),
                child: Padding(
                  padding: const EdgeInsets.all(4),
                  child: Text(
                    '截圖 ${at.hour.toString().padLeft(2, '0')}:${at.minute.toString().padLeft(2, '0')}:${at.second.toString().padLeft(2, '0')}（本機時間）',
                    style: const TextStyle(color: Colors.white, fontSize: 12),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
