import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:surveillance_app/src/services/api_client.dart';
import 'package:surveillance_app/src/widgets/camera_snapshot.dart';

class _SnapshotApi extends ApiClient {
  int calls = 0;
  @override
  Future<CameraSnapshot> getCameraSnapshot(
    String truckId,
    String cameraId,
  ) async {
    calls++;
    return CameraSnapshot(
      bytes: base64Decode(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgYGAAAAAEAAH2FzhVAAAAAElFTkSuQmCC',
      ),
      capturedAt: DateTime(2026, 12, 26, 10, 20, 30),
    );
  }
}

void main() {
  testWidgets('snapshot refreshes once a minute and stops after removal', (
    tester,
  ) async {
    final api = _SnapshotApi();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: CameraSnapshotView(
            apiClient: api,
            truckId: 'truck',
            cameraId: 'cam',
          ),
        ),
      ),
    );
    await tester.pump();
    expect(api.calls, 1);
    expect(find.textContaining('10:20:30'), findsOneWidget);
    await tester.pump(const Duration(seconds: 59));
    expect(api.calls, 1);
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(api.calls, 2);
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(minutes: 2));
    expect(api.calls, 2);
  });
}
