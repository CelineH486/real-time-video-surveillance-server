import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:surveillance_app/src/screens/admin_screen.dart';
import 'package:surveillance_app/src/services/api_client.dart';

void main() {
  testWidgets('Truck 狀態更新後不會因清單重載而拋出 setState 錯誤', (tester) async {
    var truckEnabled = true;
    final client = MockClient((request) async {
      switch (request.url.path) {
        case '/api/admin/users':
          return http.Response('[]', 200);
        case '/api/admin/trucks':
          return http.Response(
            jsonEncode([
              {
                'truckId': 'test-truck',
                'displayId': 1,
                'plateNo': '',
                'status': 'offline',
                'isEnabled': truckEnabled,
              },
            ]),
            200,
          );
        case '/api/admin/trucks/test-truck/status':
          final body = jsonDecode(request.body) as Map<String, dynamic>;
          truckEnabled = body['enabled'] as bool;
          return http.Response('', 204);
        default:
          return http.Response('[]', 200);
      }
    });

    await http.runWithClient(() async {
      await tester.pumpWidget(
        MaterialApp(
          home: AdminScreen(
            apiClient: ApiClient(baseUrl: 'https://api.example.test'),
            onLogout: () async {},
            onOpenMonitor: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Truck 與 Camera'));
      await tester.pumpAndSettle();
      expect(find.text('Truck-1'), findsOneWidget);
      expect(find.text('UUID: test-truck'), findsOneWidget);
      expect(find.text('啟用中'), findsOneWidget);

      await tester.tap(find.text('停用'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, '停用'));
      await tester.pumpAndSettle();

      expect(truckEnabled, isFalse);
      expect(find.text('已停用'), findsOneWidget);
      expect(find.text('已完成'), findsOneWidget);
      expect(find.textContaining('操作失敗'), findsNothing);
      expect(tester.takeException(), isNull);
    }, () => client);
  });
}
