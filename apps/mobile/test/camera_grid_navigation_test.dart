import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:surveillance_app/src/models/camera.dart';
import 'package:surveillance_app/src/screens/camera_grid_screen.dart';
import 'package:surveillance_app/src/services/api_client.dart';
import 'package:surveillance_app/src/widgets/whep_video_player.dart';
import 'package:surveillance_app/src/widgets/camera_snapshot.dart';

class _CameraApi extends ApiClient {
  @override
  Future<CameraSnapshot> getCameraSnapshot(
    String truckId,
    String cameraId,
  ) async => throw StateError('snapshot unavailable');
  @override
  Future<List<Camera>> getCameras(String truckId) async => [
    Camera(
      userId: 'user',
      cameraId: 'cam01',
      truckId: truckId,
      name: 'Camera 1',
      status: 'online',
      subUrl: 'https://example.invalid/whep',
      subToken: 'test',
    ),
  ];
}

void main() {
  testWidgets('preview player is removed while camera page is open', (
    tester,
  ) async {
    const channel = MethodChannel('FlutterWebRTC.Method');
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'createVideoRenderer') return {'textureId': 1};
      if (call.method == 'createPeerConnection') {
        throw PlatformException(code: 'preview-test');
      }
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));

    await tester.pumpWidget(
      MaterialApp(
        home: CameraGridScreen(
          apiClient: _CameraApi(),
          truckId: 'truck001',
          displayId: 1,
          onLogout: () async {},
        ),
        onGenerateRoute: (_) => MaterialPageRoute<void>(
          builder: (_) => const Scaffold(
            body: Column(
              children: [
                Text('Camera detail'),
                Expanded(
                  child: WhepVideoPlayer(
                    url: 'https://example.invalid/main',
                    userId: 'user',
                    token: 'test',
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await tester.pump();
    expect(find.byType(CameraSnapshotView), findsOneWidget);

    await tester.tap(find.text('Camera 1'));
    await tester.pump();
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
    expect(find.text('Camera detail'), findsOneWidget);
    expect(find.byType(CameraSnapshotView, skipOffstage: false), findsNothing);
    expect(find.byType(WhepVideoPlayer, skipOffstage: false), findsOneWidget);
    expect(
      tester.widget<WhepVideoPlayer>(find.byType(WhepVideoPlayer)).url,
      'https://example.invalid/main',
    );

    tester.state<NavigatorState>(find.byType(Navigator)).pop();
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
    await tester.pump();
    expect(find.byType(CameraSnapshotView), findsOneWidget);
    expect(find.byType(WhepVideoPlayer, skipOffstage: false), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });
}
