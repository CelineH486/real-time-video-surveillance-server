import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;
import 'package:web_socket_channel/web_socket_channel.dart';

import '../config/api_config.dart';
import '../models/authenticated_user.dart';
import '../models/camera.dart';
import '../models/managed_camera_control.dart';
import '../models/managed_truck.dart';
import '../models/managed_user.dart';
import '../models/managed_user_truck_authorization.dart';
import '../models/recording.dart';
import '../models/stream_session.dart';
import '../models/sub_account_permission.dart';
import '../models/truck.dart';
import '../models/truck_location.dart';

class CameraSnapshot {
  const CameraSnapshot({required this.bytes, required this.capturedAt});
  final Uint8List bytes;
  final DateTime? capturedAt;
}

class ApiClient {
  ApiClient({String? baseUrl, this._apiToken = '', this.onUnauthorized})
    : baseUri = Uri.parse(baseUrl ?? ApiConfig.defaultBaseUrl);

  final Uri baseUri;
  String _apiToken;
  final void Function()? onUnauthorized;
  final Map<String, int> _truckDisplayIds = {};

  int? cachedTruckDisplayId(String truckId) => _truckDisplayIds[truckId];

  Future<int?> resolveTruckDisplayId(String truckId) async {
    final cached = _truckDisplayIds[truckId];
    if (cached != null && cached > 0) return cached;
    try {
      final trucks = await getTrucks();
      for (final truck in trucks) {
        if (truck.displayId > 0) {
          _truckDisplayIds[truck.truckId] = truck.displayId;
        }
      }
      return _truckDisplayIds[truckId];
    } catch (_) {
      return null;
    }
  }

  set apiToken(String value) => _apiToken = value;
  String get currentApiToken => _apiToken;

  Future<AuthSession> login({
    required String email,
    required String password,
  }) async {
    final response = await http.post(
      _uri('/api/auth/login'),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'email': email, 'password': password}),
    );
    _ensureSuccess(response, notifyUnauthorized: false);
    final session = AuthSession.fromJson(
      jsonDecode(response.body) as Map<String, dynamic>,
    );
    if (session.token.isEmpty) {
      throw const ApiException(statusCode: 500, message: '登入回應缺少 token');
    }
    _apiToken = session.token;
    return session;
  }

  Future<void> logout() async {
    if (_apiToken.isEmpty) return;
    final response = await http.post(
      _uri('/api/auth/logout'),
      headers: _headers,
    );
    _apiToken = '';
    if (response.statusCode != 204 && response.statusCode != 401) {
      _ensureSuccess(response);
    }
  }

  Future<AuthSession> setFirstLoginPassword(String newPassword) async {
    final response = await http.post(
      _uri('/api/auth/password/first-login'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'newPassword': newPassword}),
    );
    _ensureSuccess(response);
    final session = AuthSession.fromJson(
      jsonDecode(response.body) as Map<String, dynamic>,
    );
    if (session.token.isEmpty) {
      throw const ApiException(
        statusCode: 500,
        message: 'Password setup did not return a token',
      );
    }
    _apiToken = session.token;
    return session;
  }

  Future<List<ManagedUser>> listManagedUsers({String query = ''}) async {
    final trimmed = query.trim();
    final base = _uri('/api/admin/users');
    final uri = trimmed.isEmpty
        ? base
        : base.replace(queryParameters: {'q': trimmed});
    final response = await http.get(uri, headers: _headers);
    _ensureSuccess(response);
    final rows = jsonDecode(response.body) as List<dynamic>;
    return rows
        .map((row) => ManagedUser.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
  }

  Future<void> deleteManagedUser(String userId) async {
    final response = await http.delete(
      _uri('/api/admin/users/${Uri.encodeComponent(userId)}'),
      headers: _headers,
    );
    _ensureSuccess(response);
  }

  Future<void> setSubAccountCapability(String userId, bool enabled) async {
    final response = await http.put(
      _uri(
        '/api/admin/users/${Uri.encodeComponent(userId)}/sub-account-capability',
      ),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    _ensureSuccess(response);
  }

  Future<List<ManagedUser>> listMySubAccounts() async {
    final response = await http.get(
      _uri('/api/users/me/sub-accounts'),
      headers: _headers,
    );
    _ensureSuccess(response);
    final body = jsonDecode(response.body) as Map<String, dynamic>;
    final rows = body['subAccounts'] as List<dynamic>? ?? const [];
    return rows
        .map((row) => ManagedUser.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
  }

  Future<bool> createMySubAccount(String email) async {
    final response = await http.post(
      _uri('/api/users/me/sub-accounts'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'email': email}),
    );
    _ensureSuccess(response);
    return (jsonDecode(response.body)
            as Map<String, dynamic>)['setupEmailSent'] ==
        true;
  }

  Future<void> setMySubAccountEnabled(String subId, bool enabled) async {
    final response = await http.put(
      _uri('/api/users/me/sub-accounts/${Uri.encodeComponent(subId)}/status'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    _ensureSuccess(response);
  }

  Future<void> deleteMySubAccount(String subId) async {
    final response = await http.delete(
      _uri('/api/users/me/sub-accounts/${Uri.encodeComponent(subId)}'),
      headers: _headers,
    );
    _ensureSuccess(response);
  }

  Future<List<SubAccountTruckPermissionGroup>> getMySubAccountPermissions(
    String subId,
  ) async {
    final response = await http.get(
      _uri(
        '/api/users/me/sub-accounts/${Uri.encodeComponent(subId)}/permissions',
      ),
      headers: _headers,
    );
    _ensureSuccess(response);
    final body = jsonDecode(response.body) as Map<String, dynamic>;
    final rows = body['trucks'] as List<dynamic>? ?? const [];
    return rows
        .map(
          (row) => SubAccountTruckPermissionGroup.fromJson(
            row as Map<String, dynamic>,
          ),
        )
        .toList(growable: false);
  }

  Future<void> updateMySubAccountPermissions(
    String subId,
    List<({String truckId, String cameraId})> permissions,
  ) async {
    final response = await http.put(
      _uri(
        '/api/users/me/sub-accounts/${Uri.encodeComponent(subId)}/permissions',
      ),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({
        'permissions': permissions
            .map((p) => {'truckId': p.truckId, 'cameraId': p.cameraId})
            .toList(growable: false),
      }),
    );
    _ensureSuccess(response);
  }

  Future<bool> createManagedUser(String email) async {
    final response = await http.post(
      _uri('/api/admin/users'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'email': email}),
    );
    _ensureSuccess(response);
    return (jsonDecode(response.body)
            as Map<String, dynamic>)['setupEmailSent'] ==
        true;
  }

  Future<void> updateManagedUserEmail(String userId, String email) async {
    final response = await http.put(
      _uri('/api/admin/users/${Uri.encodeComponent(userId)}/email'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'email': email}),
    );
    _ensureSuccess(response);
  }

  Future<void> setManagedUserEnabled(String userId, bool enabled) async {
    final response = await http.put(
      _uri('/api/admin/users/${Uri.encodeComponent(userId)}/status'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    _ensureSuccess(response);
  }

  Future<List<ManagedTruck>> listManagedTrucks() async {
    final response = await http.get(
      _uri('/api/admin/trucks'),
      headers: _headers,
    );
    _ensureSuccess(response);
    final rows = jsonDecode(response.body) as List<dynamic>;
    final trucks = rows
        .map((row) => ManagedTruck.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
    for (final truck in trucks) {
      if (truck.displayId > 0) {
        _truckDisplayIds[truck.truckId] = truck.displayId;
      }
    }
    return trucks;
  }

  Future<List<ManagedUserTruckAuthorization>>
  listUserTruckAuthorizations() async {
    final response = await http.get(
      _uri('/api/admin/user-truck-authorizations'),
      headers: _headers,
    );
    _ensureSuccess(response);
    final rows = jsonDecode(response.body) as List<dynamic>;
    final authorizations = rows
        .map(
          (row) => ManagedUserTruckAuthorization.fromJson(
            row as Map<String, dynamic>,
          ),
        )
        .toList(growable: false);
    for (final authorization in authorizations) {
      if (authorization.displayId > 0) {
        _truckDisplayIds[authorization.truckId] = authorization.displayId;
      }
    }
    return authorizations;
  }

  Future<void> createManagedTruck({String customName = ''}) async {
    final trimmed = customName.trim();
    final response = trimmed.isEmpty
        ? await http.post(_uri('/api/admin/trucks'), headers: _headers)
        : await http.post(
            _uri('/api/admin/trucks'),
            headers: {..._headers, 'Content-Type': 'application/json'},
            body: jsonEncode({'customName': trimmed}),
          );
    _ensureSuccess(response);
  }

  Future<void> updateTruckCustomName(String truckId, String customName) async {
    final response = await http.put(
      _uri('/api/admin/trucks/${Uri.encodeComponent(truckId)}/name'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'customName': customName.trim()}),
    );
    _ensureSuccess(response);
  }

  Future<void> deleteManagedTruck(String truckId) async {
    final response = await http.delete(
      _uri('/api/admin/trucks/${Uri.encodeComponent(truckId)}'),
      headers: _headers,
    );
    _ensureSuccess(response);
  }

  Future<List<ManagedCameraControl>> listManagedCamerasByTruck(
    String truckId,
  ) async {
    final response = await http.get(
      _uri('/api/admin/trucks/${Uri.encodeComponent(truckId)}/cameras'),
      headers: _headers,
    );
    _ensureSuccess(response);
    final body = jsonDecode(response.body) as Map<String, dynamic>;
    final rows = body['cameras'] as List<dynamic>? ?? const [];
    return rows
        .map(
          (row) => ManagedCameraControl.fromJson(row as Map<String, dynamic>),
        )
        .toList(growable: false);
  }

  Future<void> setCameraViewBlocked(
    String truckId,
    String cameraId,
    bool viewBlocked,
  ) async {
    final response = await http.put(
      _uri(
        '/api/admin/trucks/${Uri.encodeComponent(truckId)}/cameras/${Uri.encodeComponent(cameraId)}/view-access',
      ),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'viewBlocked': viewBlocked}),
    );
    _ensureSuccess(response);
  }

  String _cameraAccessPath(String user, String truck) =>
      '/api/admin/users/${Uri.encodeComponent(user)}/trucks/${Uri.encodeComponent(truck)}/camera-access';

  Future<Map<String, bool>> cameraRestrictions(
    String user,
    String truck,
  ) async {
    final result = await http.get(
      _uri(_cameraAccessPath(user, truck)),
      headers: _headers,
    );
    _ensureSuccess(result);
    return Map<String, bool>.from(jsonDecode(result.body) as Map);
  }

  Future<void> restrictCamera(
    String user,
    String truck,
    String camera,
    bool blocked,
  ) async {
    final result = await http.put(
      _uri('${_cameraAccessPath(user, truck)}/${Uri.encodeComponent(camera)}'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'blocked': blocked}),
    );
    _ensureSuccess(result);
  }

  Future<void> setCameraStreamControl(
    String truckId,
    String cameraId,
    bool streamEnabled,
  ) async {
    final response = await http.put(
      _uri(
        '/api/admin/trucks/${Uri.encodeComponent(truckId)}/cameras/${Uri.encodeComponent(cameraId)}/stream-control',
      ),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'streamEnabled': streamEnabled}),
    );
    _ensureSuccess(response);
  }

  Future<void> revokeDeviceCredential(String truckId) async {
    final response = await http.post(
      _uri(
        '/api/admin/trucks/${Uri.encodeComponent(truckId)}/device-credential/revoke',
      ),
      headers: _headers,
    );
    _ensureSuccess(response);
  }

  Future<Uint8List> downloadInstallerPackage(
    String truckId, {
    bool revokeExistingCredential = false,
  }) async {
    final response = await http.post(
      _uri(
        '/api/admin/trucks/${Uri.encodeComponent(truckId)}/installer-package',
      ),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'revokeExistingCredential': revokeExistingCredential}),
    );
    _ensureSuccess(response);
    return response.bodyBytes;
  }

  Future<void> setManagedTruckEnabled(String truckId, bool enabled) async {
    final response = await http.put(
      _uri('/api/admin/trucks/${Uri.encodeComponent(truckId)}/status'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    _ensureSuccess(response);
  }

  Future<void> setUserTruckAuthorization({
    required String userId,
    required String truckId,
    required bool allowed,
  }) async {
    final uri = _uri(
      '/api/admin/users/${Uri.encodeComponent(userId)}/trucks/${Uri.encodeComponent(truckId)}',
    );
    final response = allowed
        ? await http.put(uri, headers: _headers)
        : await http.delete(uri, headers: _headers);
    _ensureSuccess(response);
  }

  Future<void> updateDisplayName(String displayName) async {
    final response = await http.patch(
      _uri('/api/profile'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'displayName': displayName}),
    );
    _ensureSuccess(response);
  }

  Future<void> requestPasswordChangeOtp() async {
    final response = await http.post(
      _uri('/api/auth/password/change/otp'),
      headers: _headers,
    );
    _ensureSuccess(response);
  }

  Future<void> changePassword({
    required String otp,
    required String newPassword,
  }) async {
    final response = await http.post(
      _uri('/api/auth/password/change'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({'otp': otp, 'newPassword': newPassword}),
    );
    _ensureSuccess(response);
  }

  Future<void> requestForgotPasswordOtp(String email) async {
    final response = await http.post(
      _uri('/api/auth/password/forgot/otp'),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'email': email}),
    );
    _ensureSuccess(response, notifyUnauthorized: false);
  }

  Future<void> resetForgottenPassword({
    required String email,
    required String otp,
    required String newPassword,
  }) async {
    final response = await http.post(
      _uri('/api/auth/password/forgot'),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({
        'email': email,
        'otp': otp,
        'newPassword': newPassword,
      }),
    );
    _ensureSuccess(response, notifyUnauthorized: false);
  }

  Uri _uri(String path, [Map<String, String>? queryParameters]) {
    return baseUri.replace(path: path, queryParameters: queryParameters);
  }

  Map<String, String> get _headers {
    if (_apiToken.isEmpty) {
      return const {};
    }
    return {'Authorization': 'Bearer $_apiToken'};
  }

  Future<List<Truck>> getTrucks() async {
    final response = await http.get(_uri('/api/trucks'), headers: _headers);
    _ensureSuccess(response);

    final rows = jsonDecode(response.body) as List<dynamic>;
    final trucks = rows
        .map((row) => Truck.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
    for (final truck in trucks) {
      if (truck.displayId > 0) {
        _truckDisplayIds[truck.truckId] = truck.displayId;
      }
    }
    return trucks;
  }

  Future<List<Camera>> getCameras(String truckId) async {
    final response = await http.get(
      _uri('/api/trucks/$truckId/cameras'),
      headers: _headers,
    );
    _ensureSuccess(response);

    final rows = jsonDecode(response.body) as List<dynamic>;
    return rows
        .map((row) => Camera.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
  }

  Future<CameraSnapshot> getCameraSnapshot(
    String truckId,
    String cameraId,
  ) async {
    final response = await http
        .get(
          _uri(
            '/api/trucks/${Uri.encodeComponent(truckId)}/cameras/${Uri.encodeComponent(cameraId)}/snapshot',
          ),
          headers: _headers,
        )
        .timeout(const Duration(seconds: 20));
    _ensureSuccess(response);
    return CameraSnapshot(
      bytes: response.bodyBytes,
      capturedAt: DateTime.tryParse(
        response.headers['x-snapshot-time'] ?? '',
      )?.toLocal(),
    );
  }

  Future<TruckLocation?> getTruckLocation(String truckId) async {
    final response = await http.get(
      _uri('/api/trucks/$truckId/location'),
      headers: _headers,
    );
    if (response.statusCode == 404) return null;
    _ensureSuccess(response);
    return TruckLocation.fromJson(
      jsonDecode(response.body) as Map<String, dynamic>,
    );
  }

  Future<List<TruckLocation>> getTruckLocationHistory({
    required String truckId,
    required DateTime date,
  }) async {
    String two(int value) => value.toString().padLeft(2, '0');
    final dateValue = '${date.year}-${two(date.month)}-${two(date.day)}';
    final response = await http.get(
      _uri('/api/trucks/$truckId/locations/history', {'date': dateValue}),
      headers: _headers,
    );
    _ensureSuccess(response);
    final rows = jsonDecode(response.body) as List<dynamic>;
    return rows
        .map((row) => TruckLocation.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
  }

  WebSocketChannel openTruckLocationSocket(String truckId) {
    final socketUri = _uri(
      '/api/trucks/$truckId/locations/ws',
    ).replace(scheme: baseUri.scheme == 'https' ? 'wss' : 'ws');
    return WebSocketChannel.connect(
      socketUri,
      protocols: ['bearer', _apiToken],
    );
  }

  Future<StreamSession> createPlaySession({
    required String truckId,
    required String cameraId,
  }) async {
    final response = await http.post(
      _uri('/api/trucks/$truckId/cameras/$cameraId/play'),
      headers: _headers,
    );
    _ensureSuccess(response);

    return StreamSession.fromJson(
      jsonDecode(response.body) as Map<String, dynamic>,
    );
  }

  Future<List<Recording>> getRecordings({
    required String truckId,
    required String cameraId,
    DateTime? start,
    DateTime? end,
  }) async {
    final query = <String, String>{'cameraId': cameraId};
    if (start != null) query['start'] = start.toUtc().toIso8601String();
    if (end != null) query['end'] = end.toUtc().toIso8601String();
    final response = await http.get(
      _uri('/api/trucks/$truckId/recordings', query),
      headers: _headers,
    );
    _ensureSuccess(response);

    final rows = jsonDecode(response.body) as List<dynamic>;
    return rows
        .map((row) => Recording.fromJson(row as Map<String, dynamic>))
        .toList(growable: false);
  }

  Future<String> createRecordingPlaySession({
    required String truckId,
    required String cameraId,
    required Recording recording,
  }) async {
    final response = await http.post(
      _uri('/api/trucks/$truckId/cameras/$cameraId/recordings/play'),
      headers: {..._headers, 'Content-Type': 'application/json'},
      body: jsonEncode({
        'start': recording.start.toUtc().toIso8601String(),
        'durationSeconds': recording.durationSeconds,
      }),
    );
    _ensureSuccess(response);
    final body = jsonDecode(response.body) as Map<String, dynamic>;
    final url = body['url'] as String? ?? '';
    if (url.isEmpty) {
      throw const ApiException(statusCode: 500, message: '播放回應缺少 URL');
    }
    return url;
  }

  void _ensureSuccess(
    http.Response response, {
    bool notifyUnauthorized = true,
  }) {
    if (response.statusCode < 200 || response.statusCode >= 300) {
      if (response.statusCode == 401 && notifyUnauthorized) {
        onUnauthorized?.call();
      }
      throw ApiException(
        statusCode: response.statusCode,
        message: response.body.isEmpty ? response.reasonPhrase : response.body,
      );
    }
  }
}

class ApiException implements Exception {
  const ApiException({required this.statusCode, this.message});

  final int statusCode;
  final String? message;

  @override
  String toString() => 'API $statusCode ${message ?? ''}'.trim();
}
