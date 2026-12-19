import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../models/truck_location.dart';
import '../services/api_client.dart';
import '../utils/truck_display.dart';

enum _LocationSocketStatus { connecting, connected, reconnecting }

class TruckLocationScreen extends StatefulWidget {
  const TruckLocationScreen({
    super.key,
    required this.apiClient,
    required this.truckId,
    this.displayId,
    required this.onLogout,
  });

  final ApiClient apiClient;
  final String truckId;
  final int? displayId;
  final Future<void> Function() onLogout;

  @override
  State<TruckLocationScreen> createState() => _TruckLocationScreenState();
}

class _TruckLocationScreenState extends State<TruckLocationScreen>
    with SingleTickerProviderStateMixin {
  static const _staleAfter = Duration(seconds: 30);
  static const _taipeiOffset = Duration(hours: 8);

  final _mapController = MapController();
  late final AnimationController _movementController;
  WebSocketChannel? _channel;
  StreamSubscription<dynamic>? _socketSubscription;
  Timer? _reconnectTimer;
  Timer? _freshnessTimer;
  TruckLocation? _location;
  LatLng? _markerPosition;
  LatLng? _movementStart;
  LatLng? _movementTarget;
  bool _mapReady = false;
  bool _loading = true;
  bool _refreshingLocation = false;
  _LocationSocketStatus _socketStatus = _LocationSocketStatus.connecting;
  String? _error;
  int? _displayId;

  @override
  void initState() {
    super.initState();
    _displayId =
        widget.displayId ??
        widget.apiClient.cachedTruckDisplayId(widget.truckId);
    unawaited(_loadDisplayId());
    _movementController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1100),
    )..addListener(_animateMarker);
    _freshnessTimer = Timer.periodic(
      const Duration(seconds: 1),
      (_) => mounted ? setState(() {}) : null,
    );
    unawaited(_loadInitialLocation());
  }

  Future<void> _loadDisplayId() async {
    if (_displayId != null && _displayId! > 0) return;
    final resolved = await widget.apiClient.resolveTruckDisplayId(
      widget.truckId,
    );
    if (!mounted || resolved == null || resolved <= 0) return;
    setState(() => _displayId = resolved);
  }

  @override
  void dispose() {
    _freshnessTimer?.cancel();
    _reconnectTimer?.cancel();
    unawaited(_socketSubscription?.cancel());
    unawaited(_channel?.sink.close());
    _movementController.dispose();
    _mapController.dispose();
    super.dispose();
  }

  Future<void> _loadInitialLocation() async {
    try {
      final location = await widget.apiClient.getTruckLocation(widget.truckId);
      if (!mounted) return;
      if (location != null) _applyLocation(location, animate: false);
      setState(() {
        _loading = false;
        _error = null;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = '$error';
      });
    } finally {
      if (mounted) _connectSocket();
    }
  }

  Future<void> _refreshCurrentLocation() async {
    if (_refreshingLocation) return;
    _refreshingLocation = true;
    try {
      final location = await widget.apiClient
          .getTruckLocation(widget.truckId)
          .timeout(const Duration(seconds: 10));
      if (!mounted) return;
      if (location != null) _applyLocation(location);
    } catch (error) {
      if (!mounted || _location != null) return;
      setState(() => _error = '$error');
    } finally {
      _refreshingLocation = false;
    }
  }

  void _connectSocket() {
    _reconnectTimer?.cancel();
    unawaited(_socketSubscription?.cancel());
    unawaited(_channel?.sink.close());

    if (mounted) {
      setState(() => _socketStatus = _LocationSocketStatus.connecting);
    }

    try {
      final channel = widget.apiClient.openTruckLocationSocket(widget.truckId);
      _channel = channel;
      unawaited(
        channel.ready.then<void>(
          (_) {
            if (mounted && identical(_channel, channel)) {
              setState(() => _socketStatus = _LocationSocketStatus.connected);
            }
          },
          onError: (Object _) {
            if (identical(_channel, channel)) _scheduleReconnect();
          },
        ),
      );
      _socketSubscription = channel.stream.listen(
        (message) {
          final json = jsonDecode(message as String) as Map<String, dynamic>;
          if (_socketStatus != _LocationSocketStatus.connected) {
            setState(() => _socketStatus = _LocationSocketStatus.connected);
          }
          _applyLocation(TruckLocation.fromJson(json));
        },
        onError: (_) => _scheduleReconnect(),
        onDone: _scheduleReconnect,
        cancelOnError: true,
      );
    } catch (_) {
      _scheduleReconnect();
    }
  }

  void _scheduleReconnect() {
    if (!mounted || _reconnectTimer?.isActive == true) return;
    setState(() => _socketStatus = _LocationSocketStatus.reconnecting);
    _reconnectTimer = Timer(const Duration(seconds: 2), _connectSocket);
  }

  void _applyLocation(TruckLocation location, {bool animate = true}) {
    if (!mounted) return;
    final current = _location;
    if (current != null) {
      final comparison = location.recordedAt.compareTo(current.recordedAt);
      if (comparison < 0 ||
          (comparison == 0 &&
              location.receivedAt.isBefore(current.receivedAt))) {
        return;
      }
    }
    final target = LatLng(location.latitude, location.longitude);
    _error = null;
    _location = location;

    if (_markerPosition == null || !animate) {
      _movementController.stop();
      _markerPosition = target;
      _movementTarget = target;
      setState(() {});
      _followMarker(target, initial: true);
      return;
    }

    if (_movementTarget == target) {
      setState(() {});
      return;
    }
    _movementStart = _markerPosition;
    _movementTarget = target;
    _movementController.forward(from: 0);
  }

  void _animateMarker() {
    final start = _movementStart;
    final target = _movementTarget;
    if (start == null || target == null || !mounted) return;
    final progress = _movementController.value;
    final current = LatLng(
      start.latitude + (target.latitude - start.latitude) * progress,
      start.longitude + (target.longitude - start.longitude) * progress,
    );
    setState(() => _markerPosition = current);
    _followMarker(current);
  }

  void _followMarker(LatLng position, {bool initial = false}) {
    if (!_mapReady) return;
    final zoom = initial ? 16.0 : _mapController.camera.zoom;
    _mapController.move(position, zoom);
  }

  bool get _stale {
    final location = _location;
    if (location == null) return true;
    return DateTime.now().toUtc().difference(location.receivedAt.toUtc()) >
        _staleAfter;
  }

  void _goBack() {
    final navigator = Navigator.of(context);
    if (navigator.canPop()) {
      navigator.pop();
      return;
    }
    navigator.pushReplacementNamed('/');
  }

  @override
  Widget build(BuildContext context) {
    final compactActions =
        MediaQuery.sizeOf(context).width < 520 ||
        MediaQuery.textScalerOf(context).scale(14) > 17;
    void openLocationHistory() => Navigator.of(context).pushNamed(
      '/trucks/${widget.truckId}/location-history',
      arguments: _displayId,
    );
    final displayLabel = formatTruckDisplayLabel(_displayId);
    return Scaffold(
      appBar: AppBar(
        toolbarHeight: 82,
        leading: IconButton(
          onPressed: _goBack,
          icon: const Icon(Icons.arrow_back),
          tooltip: '返回車機列表',
        ),
        title: _PageTitle(displayLabel: displayLabel),
        actions: [
          if (compactActions) ...[
            IconButton(
              onPressed: _openCameras,
              icon: const Icon(Icons.video_library_outlined),
              tooltip: '查看錄影',
            ),
            IconButton(
              onPressed: openLocationHistory,
              icon: const Icon(Icons.route),
              tooltip: '移動軌跡',
            ),
          ] else ...[
            Padding(
              padding: const EdgeInsets.only(right: 4),
              child: OutlinedButton.icon(
                onPressed: _openCameras,
                icon: const Icon(Icons.video_library_outlined, size: 18),
                label: const Text('查看錄影'),
              ),
            ),
            Padding(
              padding: const EdgeInsets.only(right: 4),
              child: OutlinedButton.icon(
                onPressed: openLocationHistory,
                icon: const Icon(Icons.route, size: 18),
                label: const Text('移動軌跡'),
              ),
            ),
          ],
          IconButton(
            onPressed: () => unawaited(_refreshCurrentLocation()),
            icon: const Icon(Icons.refresh),
            tooltip: '更新位置',
          ),
          const SizedBox(width: 8),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : Column(
              children: [
                _ConnectionBanner(status: _socketStatus, waitingForGps: _stale),
                Expanded(
                  child: LayoutBuilder(
                    builder: (context, constraints) {
                      final wide = constraints.maxWidth >= 900;
                      final map = _MapPanel(
                        controller: _mapController,
                        location: _location,
                        markerPosition: _markerPosition,
                        stale: _stale,
                        displayLabel: displayLabel,
                        onMapReady: () {
                          _mapReady = true;
                          final position = _markerPosition;
                          if (position != null) {
                            _followMarker(position, initial: true);
                          }
                        },
                        onMarkerTap: _openCameras,
                      );
                      final details = _LocationDetails(
                        location: _location,
                        stale: _stale,
                        error: _error,
                      );

                      return Padding(
                        padding: EdgeInsets.fromLTRB(
                          wide ? 36 : 16,
                          wide ? 22 : 16,
                          wide ? 36 : 16,
                          wide ? 32 : 16,
                        ),
                        child: wide
                            ? Row(
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                children: [
                                  Expanded(flex: 2, child: map),
                                  const SizedBox(width: 20),
                                  SizedBox(width: 360, child: details),
                                ],
                              )
                            : ListView(
                                children: [
                                  SizedBox(height: 440, child: map),
                                  const SizedBox(height: 16),
                                  details,
                                ],
                              ),
                      );
                    },
                  ),
                ),
              ],
            ),
    );
  }

  void _openCameras() {
    Navigator.of(
      context,
    ).pushNamed('/trucks/${widget.truckId}/cameras', arguments: _displayId);
  }
}

class _ConnectionBanner extends StatelessWidget {
  const _ConnectionBanner({required this.status, required this.waitingForGps});

  final _LocationSocketStatus status;
  final bool waitingForGps;

  @override
  Widget build(BuildContext context) {
    final (color, icon, label) = switch (status) {
      _LocationSocketStatus.connecting => (
        const Color(0xFF845000),
        Icons.sync,
        '定位服務連線中…',
      ),
      _LocationSocketStatus.reconnecting => (
        const Color(0xFFAD303F),
        Icons.sync_problem,
        '定位服務暫時中斷，2 秒後自動重新連線',
      ),
      _LocationSocketStatus.connected when waitingForGps => (
        const Color(0xFF845000),
        Icons.gps_not_fixed,
        '定位服務已連線，等待車機傳送新的 GPS 位置',
      ),
      _ => (const Color(0xFF0069A8), Icons.gps_fixed, '定位服務已自動連線，正在接收即時位置'),
    };

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 36, vertical: 11),
      decoration: const BoxDecoration(
        color: Color(0xFFEAF3FA),
        border: Border(bottom: BorderSide(color: Color(0xFFBED1E1))),
      ),
      child: Row(
        children: [
          Icon(icon, color: color, size: 18),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              label,
              style: TextStyle(color: color, fontWeight: FontWeight.w700),
            ),
          ),
          const Text(
            'WebSocket',
            style: TextStyle(
              color: Color(0xFF47647A),
              fontSize: 11,
              letterSpacing: 1.2,
            ),
          ),
        ],
      ),
    );
  }
}

class _MapPanel extends StatelessWidget {
  const _MapPanel({
    required this.controller,
    required this.location,
    required this.markerPosition,
    required this.stale,
    required this.displayLabel,
    required this.onMapReady,
    required this.onMarkerTap,
  });

  final MapController controller;
  final TruckLocation? location;
  final LatLng? markerPosition;
  final bool stale;
  final String displayLabel;
  final VoidCallback onMapReady;
  final VoidCallback onMarkerTap;

  @override
  Widget build(BuildContext context) {
    final position = markerPosition;
    return Card(
      clipBehavior: Clip.antiAlias,
      child: Stack(
        children: [
          FlutterMap(
            mapController: controller,
            options: MapOptions(
              initialCenter: position ?? const LatLng(23.7, 121),
              initialZoom: position == null ? 7 : 16,
              onMapReady: onMapReady,
            ),
            children: [
              TileLayer(
                urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                userAgentPackageName: 'com.example.surveillance_app',
              ),
              if (position != null)
                MarkerLayer(
                  markers: [
                    Marker(
                      point: position,
                      width: 116,
                      height: 84,
                      alignment: Alignment.bottomCenter,
                      child: GestureDetector(
                        onTap: onMarkerTap,
                        child: _VehicleMarker(
                          displayLabel: displayLabel,
                          stale: stale,
                        ),
                      ),
                    ),
                  ],
                ),
              RichAttributionWidget(
                attributions: [
                  TextSourceAttribution(
                    'OpenStreetMap contributors',
                    onTap: () => launchUrl(
                      Uri.parse('https://www.openstreetmap.org/copyright'),
                    ),
                  ),
                ],
              ),
            ],
          ),
          if (location == null)
            const Center(
              child: Card(
                child: Padding(
                  padding: EdgeInsets.symmetric(horizontal: 20, vertical: 14),
                  child: Text('等待 GPS 定位資料'),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _VehicleMarker extends StatelessWidget {
  const _VehicleMarker({required this.displayLabel, required this.stale});

  final String displayLabel;
  final bool stale;

  @override
  Widget build(BuildContext context) {
    final color = stale ? const Color(0xFFAD303F) : const Color(0xFF0069A8);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
          decoration: BoxDecoration(
            color: const Color(0xFFFFFFFF),
            borderRadius: BorderRadius.circular(6),
            border: Border.all(color: color.withValues(alpha: .65)),
          ),
          child: Text(
            displayLabel,
            style: TextStyle(
              color: color,
              fontSize: 11,
              fontWeight: FontWeight.w800,
              letterSpacing: 1,
            ),
          ),
        ),
        Icon(Icons.location_on, size: 52, color: color),
      ],
    );
  }
}

class _LocationDetails extends StatelessWidget {
  const _LocationDetails({
    required this.location,
    required this.stale,
    this.error,
  });

  final TruckLocation? location;
  final bool stale;
  final String? error;

  @override
  Widget build(BuildContext context) {
    final location = this.location;
    if (error != null && location == null) {
      return _MessageCard(icon: Icons.cloud_off, message: error!);
    }
    if (location == null) {
      return const _MessageCard(
        icon: Icons.location_searching,
        message: '尚未收到這台車的 GPS 定位資料',
      );
    }

    final color = stale
        ? const Color(0xFFAD303F)
        : location.stoppedSince != null
        ? const Color(0xFFA15B00)
        : const Color(0xFF0069A8);
    final state = stale
        ? 'GPS 連線中斷'
        : location.stoppedSince != null
        ? '停留中'
        : '行駛中';
    final subtitle = stale
        ? '最後收到定位：${_relativeTime(location.receivedAt)}'
        : location.stoppedSince != null
        ? '已停留 ${_duration(DateTime.now().toUtc().difference(location.stoppedSince!.toUtc()))}'
        : '目前速度 ${location.speedKmh.toStringAsFixed(1)} km/h';

    final content = Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const Text(
          'CURRENT STATUS',
          style: TextStyle(
            color: Color(0xFF0069A8),
            fontSize: 11,
            fontWeight: FontWeight.w800,
            letterSpacing: 1.6,
          ),
        ),
        const SizedBox(height: 18),
        Row(
          children: [
            Container(
              width: 16,
              height: 16,
              decoration: BoxDecoration(
                color: color,
                shape: BoxShape.circle,
                boxShadow: [BoxShadow(color: color, blurRadius: 12)],
              ),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(state, style: Theme.of(context).textTheme.titleLarge),
                  const SizedBox(height: 4),
                  Text(
                    subtitle,
                    style: const TextStyle(color: Color(0xFF47647A)),
                  ),
                ],
              ),
            ),
          ],
        ),
        const SizedBox(height: 20),
        _MetricGrid(location: location),
      ],
    );

    return SingleChildScrollView(
      child: Card(
        child: Padding(padding: const EdgeInsets.all(20), child: content),
      ),
    );
  }
}

class _MetricGrid extends StatelessWidget {
  const _MetricGrid({required this.location});

  final TruckLocation location;

  @override
  Widget build(BuildContext context) {
    final items = <(String, String)>[
      ('緯度', location.latitude.toStringAsFixed(6)),
      ('經度', location.longitude.toStringAsFixed(6)),
      ('速度', '${location.speedKmh.toStringAsFixed(1)} km/h'),
      (
        '方向',
        location.headingDegrees == null
            ? '—'
            : '${location.headingDegrees!.toStringAsFixed(0)}°',
      ),
      (
        'GPS 精度',
        location.accuracyM == null
            ? '—'
            : '±${location.accuracyM!.toStringAsFixed(1)} m',
      ),
      ('衛星數', location.satellites?.toString() ?? '—'),
      ('GPS 定位時間（台灣時間）', _taipeiTime(location.recordedAt)),
      (
        '伺服器收到時間（台灣時間）',
        '${_taipeiTime(location.receivedAt)}（${_relativeTime(location.receivedAt)}）',
      ),
    ];
    return Wrap(
      spacing: 1,
      runSpacing: 1,
      children: items
          .map(
            (item) => Container(
              width: item.$1.contains('時間') ? double.infinity : 145,
              constraints: const BoxConstraints(minHeight: 82),
              padding: const EdgeInsets.all(14),
              color: const Color(0xFFEAF3FA),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.$1,
                    style: const TextStyle(
                      color: Color(0xFF47647A),
                      fontSize: 12,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(item.$2, style: const TextStyle(fontSize: 16)),
                ],
              ),
            ),
          )
          .toList(),
    );
  }
}

class _MessageCard extends StatelessWidget {
  const _MessageCard({required this.icon, required this.message});

  final IconData icon;
  final String message;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 42),
            const SizedBox(height: 12),
            Text(message, textAlign: TextAlign.center),
          ],
        ),
      ),
    );
  }
}

class _PageTitle extends StatelessWidget {
  const _PageTitle({required this.displayLabel});

  final String displayLabel;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          displayLabel,
          style: const TextStyle(
            color: Color(0xFF0069A8),
            fontSize: 10,
            letterSpacing: 1.8,
            fontWeight: FontWeight.w800,
          ),
        ),
        const Text('車輛定位'),
      ],
    );
  }
}

String _taipeiTime(DateTime value) {
  final taipei = value.toUtc().add(_TruckLocationScreenState._taipeiOffset);
  String two(int number) => number.toString().padLeft(2, '0');
  return '${taipei.year}/${two(taipei.month)}/${two(taipei.day)} '
      '${two(taipei.hour)}:${two(taipei.minute)}:${two(taipei.second)}';
}

String _relativeTime(DateTime value) {
  final difference = DateTime.now().toUtc().difference(value.toUtc());
  final seconds = difference.isNegative ? 0 : difference.inSeconds;
  if (seconds < 60) return '$seconds 秒前';
  if (seconds < 3600) return '${seconds ~/ 60} 分鐘前';
  if (seconds < 86400) return '${seconds ~/ 3600} 小時前';
  return '${seconds ~/ 86400} 天前';
}

String _duration(Duration value) {
  final seconds = value.isNegative ? 0 : value.inSeconds;
  if (seconds < 60) return '$seconds 秒';
  if (seconds < 3600) return '${seconds ~/ 60} 分鐘';
  return '${seconds ~/ 3600} 小時 ${(seconds % 3600) ~/ 60} 分鐘';
}
