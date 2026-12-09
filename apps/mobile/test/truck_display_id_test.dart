import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:surveillance_app/src/models/camera.dart';
import 'package:surveillance_app/src/models/managed_truck.dart';
import 'package:surveillance_app/src/models/recording.dart';
import 'package:surveillance_app/src/models/stream_session.dart';
import 'package:surveillance_app/src/models/truck.dart';
import 'package:surveillance_app/src/models/truck_location.dart';
import 'package:surveillance_app/src/screens/camera_grid_screen.dart';
import 'package:surveillance_app/src/screens/camera_live_screen.dart';
import 'package:surveillance_app/src/screens/truck_location_history_screen.dart';
import 'package:surveillance_app/src/screens/truck_location_screen.dart';
import 'package:surveillance_app/src/screens/truck_select_screen.dart';
import 'package:surveillance_app/src/services/api_client.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

class _FakeDisplayApi extends ApiClient {
  _FakeDisplayApi() : super(baseUrl: 'https://api.example.test');

  static const uuidOne = '11111111-1111-4111-8111-111111111111';
  static const uuidTwo = '22222222-2222-4222-8222-222222222222';

  final List<String> requestedTruckIds = [];

  @override
  Future<List<Truck>> getTrucks() async => const [
    Truck(truckId: uuidOne, displayId: 1, plateNo: 'OLD-111', status: 'online'),
    Truck(truckId: uuidTwo, displayId: 2, plateNo: '', status: 'offline'),
  ];

  @override
  Future<List<Camera>> getCameras(String truckId) async {
    requestedTruckIds.add('cameras:$truckId');
    return [
      Camera(
        userId: 'user001',
        cameraId: 'cam01',
        truckId: truckId,
        name: 'Camera 1',
        status: 'offline',
      ),
    ];
  }

  @override
  Future<StreamSession> createPlaySession({
    required String truckId,
    required String cameraId,
  }) async {
    requestedTruckIds.add('play:$truckId');
    return StreamSession(
      userId: 'user001',
      truckId: truckId,
      cameraId: cameraId,
      quality: 'main',
      protocol: 'whep',
      url: 'https://example.invalid/whep',
      accessToken: '',
      expiresAt: DateTime(2027),
    );
  }

  @override
  Future<List<Recording>> getRecordings({
    required String truckId,
    required String cameraId,
    DateTime? start,
    DateTime? end,
  }) async {
    requestedTruckIds.add('recordings:$truckId');
    return const [];
  }

  @override
  Future<TruckLocation?> getTruckLocation(String truckId) async {
    requestedTruckIds.add('location:$truckId');
    final now = DateTime.now().toUtc();
    return TruckLocation(
      truckId: truckId,
      latitude: 25.033,
      longitude: 121.5654,
      speedKmh: 35,
      fixQuality: 1,
      recordedAt: now,
      receivedAt: now,
    );
  }

  @override
  Future<List<TruckLocation>> getTruckLocationHistory({
    required String truckId,
    required DateTime date,
  }) async {
    requestedTruckIds.add('history:$truckId');
    return const [];
  }

  @override
  WebSocketChannel openTruckLocationSocket(String truckId) {
    throw StateError('disabled in widget test');
  }
}

void main() {
  test(
    'Truck and ManagedTruck parse displayId while keeping truckId and plateNo',
    () {
      final truck = Truck.fromJson({
        'truckId': _FakeDisplayApi.uuidOne,
        'displayId': 3,
        'plateNo': 'OLD-123',
        'status': 'online',
      });
      expect(truck.truckId, _FakeDisplayApi.uuidOne);
      expect(truck.displayId, 3);
      expect(truck.plateNo, 'OLD-123');
      expect(truck.displayLabel, 'Truck-3');

      final managed = ManagedTruck.fromJson({
        'truckId': _FakeDisplayApi.uuidTwo,
        'displayId': 4,
        'plateNo': '',
        'status': 'offline',
        'isEnabled': false,
      });
      expect(managed.truckId, _FakeDisplayApi.uuidTwo);
      expect(managed.displayId, 4);
      expect(managed.displayLabel, 'Truck-4');
    },
  );

  testWidgets(
    'TruckSelectScreen displays Truck-{displayId} and routes with UUID',
    (tester) async {
      String? pushedRoute;
      Object? pushedArgs;
      final client = MockClient((request) async {
        expect(request.url.path, '/api/trucks');
        return http.Response(
          jsonEncode([
            {
              'truckId': _FakeDisplayApi.uuidOne,
              'displayId': 1,
              'plateNo': 'OLD-111',
              'status': 'online',
            },
            {
              'truckId': _FakeDisplayApi.uuidTwo,
              'displayId': 2,
              'plateNo': '',
              'status': 'offline',
            },
          ]),
          200,
        );
      });

      await http.runWithClient(() async {
        await tester.pumpWidget(
          MaterialApp(
            onGenerateRoute: (settings) {
              if (settings.name != '/') {
                pushedRoute = settings.name;
                pushedArgs = settings.arguments;
                return MaterialPageRoute<void>(
                  builder: (_) => const Scaffold(body: Text('Location route')),
                );
              }
              return MaterialPageRoute<void>(
                builder: (_) => TruckSelectScreen(
                  apiClient: ApiClient(baseUrl: 'https://api.example.test'),
                  onLogout: () async {},
                ),
              );
            },
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Truck-1'), findsOneWidget);
        expect(find.text('Truck-2'), findsOneWidget);
        expect(find.textContaining(_FakeDisplayApi.uuidOne), findsNothing);
        expect(find.text('OLD-111'), findsNothing);

        await tester.tap(find.text('Truck-1'));
        await tester.pumpAndSettle();

        expect(pushedRoute, '/trucks/${_FakeDisplayApi.uuidOne}/location');
        expect(pushedArgs, 1);
      }, () => client);
    },
  );

  testWidgets(
    'CameraGridScreen displays Truck-{displayId} and queries with UUID',
    (tester) async {
      final api = _FakeDisplayApi();
      await tester.pumpWidget(
        MaterialApp(
          home: CameraGridScreen(
            apiClient: api,
            truckId: _FakeDisplayApi.uuidOne,
            onLogout: () async {},
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text('Truck-1'), findsOneWidget);
      expect(find.textContaining(_FakeDisplayApi.uuidOne), findsNothing);
      expect(
        api.requestedTruckIds,
        contains('cameras:${_FakeDisplayApi.uuidOne}'),
      );
    },
  );

  testWidgets(
    'CameraLiveScreen displays Truck-{displayId} in live and recording modes',
    (tester) async {
      const channel = MethodChannel('FlutterWebRTC.Method');
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(channel, (call) async {
        if (call.method == 'createVideoRenderer') return {'textureId': 1};
        if (call.method == 'createPeerConnection') {
          throw PlatformException(code: 'preview-only');
        }
        return null;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));

      final api = _FakeDisplayApi();
      await tester.pumpWidget(
        MaterialApp(
          home: CameraLiveScreen(
            apiClient: api,
            truckId: _FakeDisplayApi.uuidOne,
            cameraId: 'cam01',
            onLogout: () async {},
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text('Truck-1'), findsOneWidget);
      expect(find.textContaining(_FakeDisplayApi.uuidOne), findsNothing);

      await tester.tap(find.text('歷史錄影'));
      await tester.pump();
      await tester.pump();

      expect(find.text('Truck-1'), findsOneWidget);
      expect(find.text('選擇錄影時間'), findsOneWidget);
      expect(
        api.requestedTruckIds,
        contains('recordings:${_FakeDisplayApi.uuidOne}'),
      );
    },
  );

  testWidgets(
    'TruckLocationScreen and TruckLocationHistoryScreen display Truck-{displayId}',
    (tester) async {
      final api = _FakeDisplayApi();
      await tester.pumpWidget(
        MaterialApp(
          home: TruckLocationScreen(
            apiClient: api,
            truckId: _FakeDisplayApi.uuidOne,
            onLogout: () async {},
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text('Truck-1'), findsNWidgets(2));
      expect(find.textContaining(_FakeDisplayApi.uuidOne), findsNothing);
      expect(
        api.requestedTruckIds,
        contains('location:${_FakeDisplayApi.uuidOne}'),
      );

      await tester.pumpWidget(
        MaterialApp(
          home: TruckLocationHistoryScreen(
            apiClient: api,
            truckId: _FakeDisplayApi.uuidTwo,
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text('Truck-2・移動軌跡歷史'), findsOneWidget);
      expect(find.textContaining(_FakeDisplayApi.uuidTwo), findsNothing);
      expect(
        api.requestedTruckIds,
        contains('history:${_FakeDisplayApi.uuidTwo}'),
      );
    },
  );
}
