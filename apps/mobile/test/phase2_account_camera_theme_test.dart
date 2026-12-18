import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:surveillance_app/src/models/managed_camera_control.dart';
import 'package:surveillance_app/src/models/managed_truck.dart';
import 'package:surveillance_app/src/models/managed_user.dart';
import 'package:surveillance_app/src/screens/admin_screen.dart';
import 'package:surveillance_app/src/screens/login_screen.dart';
import 'package:surveillance_app/src/services/api_client.dart';
import 'package:surveillance_app/src/theme/app_theme.dart';
import 'package:surveillance_app/src/utils/truck_display.dart';

void main() {
  test('AppTheme matches smartflow-cam.web.app palette', () {
    final theme = AppTheme.build();
    expect(theme.colorScheme.primary, const Color(0xFF135B96));
    expect(theme.scaffoldBackgroundColor, const Color(0xFFEDF2F6));
    expect(theme.colorScheme.surface, const Color(0xFFFFFFFF));
    expect(theme.colorScheme.onSurface, const Color(0xFF152F43));
  });

  test('formatTruckDisplayLabel combines customName and Truck-{displayId}', () {
    expect(formatTruckDisplayLabel(1), 'Truck-1');
    expect(
      formatTruckDisplayLabel(1, customName: '台北一號巡邏車'),
      '台北一號巡邏車（Truck-1）',
    );
  });

  test(
    'ManagedUser parses sub-account fields, Chinese role labels, and fallback displayName',
    () {
      final superUser = ManagedUser.fromJson({
        'userId': 'su-1',
        'email': 'admin@example.com',
        'displayName': '',
        'accountRole': 'super_user',
        'status': 'active',
      });
      expect(superUser.roleLabel, '系統管理員');
      expect(superUser.primaryDisplayName, 'admin@example.com');
      expect(superUser.isSuperUser, isTrue);

      final subUser = ManagedUser.fromJson({
        'userId': 'sub-1',
        'email': 'sub@example.com',
        'displayName': '副駕小明',
        'accountRole': 'general_user',
        'status': 'active',
        'isSubAccount': true,
        'parentUserId': 'main-1',
        'parentDisplayName': '主帳號大明',
      });
      expect(subUser.roleLabel, '子帳號');
      expect(subUser.primaryDisplayName, '副駕小明');
      expect(subUser.parentDisplayName, '主帳號大明');
    },
  );

  test('ManagedTruck and ManagedCameraControl parse Phase 2 fields', () {
    final truck = ManagedTruck.fromJson({
      'truckId': 'uuid-1',
      'displayId': 5,
      'customName': '高雄二號',
      'status': 'online',
      'isEnabled': true,
      'lifecycleState': 'active',
      'deviceRegistered': true,
      'deviceOnline': true,
    });
    expect(truck.displayLabel, '高雄二號（Truck-5）');
    expect(truck.deviceRegistered, isTrue);

    final cam = ManagedCameraControl.fromJson({
      'truckId': 'uuid-1',
      'cameraId': 'cam01',
      'name': 'Camera 1',
      'status': 'online',
      'isViewBlocked': true,
      'desiredStreamEnabled': false,
      'reportedStreamState': 'streaming',
      'syncStatus': 'offline_pending',
      'publishMainPath': 'uuid-1/cam01/main',
      'whepMainUrl': 'https://stream.example.com/uuid-1/cam01/main/whep',
    });
    expect(cam.isViewBlocked, isTrue);
    expect(cam.desiredStreamEnabled, isFalse);
    expect(cam.syncStatus, 'offline_pending');
  });

  testWidgets('LoginScreen distinguishes Super User and General User entry', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.build(),
        home: LoginScreen(isAdminEntry: true, onLogin: (_, _) async {}),
      ),
    );
    expect(find.text('系統管理員登入'), findsOneWidget);

    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.build(),
        home: LoginScreen(isAdminEntry: false, onLogin: (_, _) async {}),
      ),
    );
    expect(find.text('一般使用者登入'), findsOneWidget);
  });

  test(
    'ApiClient.listManagedUsers sends q as query parameter not encoded path',
    () async {
      Uri? requestedUri;
      final mockClient = MockClient((request) async {
        requestedUri = request.url;
        return http.Response('[]', 200);
      });
      await http.runWithClient(() async {
        final api = ApiClient(baseUrl: 'http://127.0.0.1:18090');
        await api.listManagedUsers(query: 'main-e2e');
      }, () => mockClient);
      expect(requestedUri?.path, '/api/admin/users');
      expect(requestedUri?.queryParameters['q'], 'main-e2e');
    },
  );

  test(
    'ApiClient.listManagedUsers sends q as query parameter not encoded path',
    () async {
      Uri? requestedUri;
      final mockClient = MockClient((request) async {
        requestedUri = request.url;
        return http.Response('[]', 200);
      });
      await http.runWithClient(() async {
        final api = ApiClient(baseUrl: 'http://127.0.0.1:18090');
        await api.listManagedUsers(query: 'main-e2e');
      }, () => mockClient);
      expect(requestedUri?.path, '/api/admin/users');
      expect(requestedUri?.queryParameters['q'], 'main-e2e');
    },
  );

  testWidgets('Authorization tab excludes super_user and sub-accounts', (
    tester,
  ) async {
    const jsonHeaders = {'content-type': 'application/json; charset=utf-8'};
    final mockClient = MockClient((request) async {
      switch (request.url.path) {
        case '/api/admin/users':
          return http.Response(
            jsonEncode([
              {
                'userId': 'su-1',
                'email': 'admin@example.com',
                'displayName': '系統管理員',
                'accountRole': 'super_user',
                'status': 'active',
              },
              {
                'userId': 'gen-1',
                'email': 'driver@example.com',
                'displayName': '一般駕駛',
                'accountRole': 'general_user',
                'status': 'active',
              },
              {
                'userId': 'sub-1',
                'email': 'sub@example.com',
                'displayName': '子帳號',
                'accountRole': 'general_user',
                'isSubAccount': true,
                'parentUserId': 'gen-1',
                'status': 'active',
              },
            ]),
            200,
            headers: jsonHeaders,
          );
        case '/api/admin/trucks':
          return http.Response(
            jsonEncode([
              {
                'truckId': 't-1',
                'displayId': 1,
                'customName': '卡車1',
                'status': 'offline',
                'isEnabled': true,
              },
            ]),
            200,
            headers: jsonHeaders,
          );
        default:
          return http.Response('[]', 200, headers: jsonHeaders);
      }
    });

    await http.runWithClient(() async {
      await tester.pumpWidget(
        MaterialApp(
          home: AdminScreen(
            apiClient: ApiClient(baseUrl: 'http://127.0.0.1:18080'),
            onLogout: () async {},
            onOpenMonitor: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('觀看授權'));
      await tester.pumpAndSettle();

      expect(find.text('一般駕駛'), findsWidgets);
      expect(find.textContaining('admin@example.com'), findsNothing);
      expect(find.textContaining('sub@example.com'), findsNothing);
    }, () => mockClient);
  });
}
