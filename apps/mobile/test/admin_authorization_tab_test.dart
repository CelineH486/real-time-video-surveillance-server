import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:surveillance_app/src/screens/admin_screen.dart';
import 'package:surveillance_app/src/services/api_client.dart';

void main() {
  testWidgets('authorization tab shows both sides of existing assignments', (
    tester,
  ) async {
    final client = MockClient((request) async {
      switch (request.url.path) {
        case '/api/admin/users':
          return http.Response(
            jsonEncode([
              {
                'userId': 'user-a',
                'email': 'a@example.test',
                'displayName': 'A',
                'status': 'active',
              },
              {
                'userId': 'user-b',
                'email': 'b@example.test',
                'displayName': 'B',
                'status': 'active',
              },
            ]),
            200,
          );
        case '/api/admin/trucks':
          return http.Response(
            jsonEncode([
              {
                'truckId': 'truck-1',
                'displayId': 1,
                'plateNo': '',
                'status': 'online',
                'isEnabled': true,
              },
              {
                'truckId': 'truck-2',
                'displayId': 2,
                'plateNo': '',
                'status': 'offline',
                'isEnabled': true,
              },
            ]),
            200,
          );
        case '/api/admin/user-truck-authorizations':
          return http.Response(
            jsonEncode([
              {
                'userId': 'user-a',
                'email': 'a@example.test',
                'truckId': 'truck-1',
                'displayId': 1,
              },
              {
                'userId': 'user-a',
                'email': 'a@example.test',
                'truckId': 'truck-2',
                'displayId': 2,
              },
              {
                'userId': 'user-b',
                'email': 'b@example.test',
                'truckId': 'truck-1',
                'displayId': 1,
              },
            ]),
            200,
          );
        default:
          return http.Response('not found', 404);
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
      await tester.tap(find.text('觀看授權'));
      await tester.pumpAndSettle();

      expect(find.text('目前授權的 Truck'), findsOneWidget);
      expect(find.text('Truck-1'), findsWidgets);
      expect(find.text('Truck-2'), findsOneWidget);
      expect(find.text('Truck-truck-1'), findsNothing);
      expect(find.text('Truck-truck-2'), findsNothing);
      expect(find.text('目前獲得授權的 User'), findsOneWidget);
      expect(find.text('b@example.test · user-b'), findsOneWidget);
    }, () => client);
  });

  testWidgets('解除授權後清單更新且成功訊息正常顯示', (tester) async {
    var authorizations = <Map<String, dynamic>>[
      {
        'userId': 'user-a',
        'email': 'a@example.test',
        'truckId': 'truck-1',
        'displayId': 1,
      },
      {
        'userId': 'user-a',
        'email': 'a@example.test',
        'truckId': 'truck-2',
        'displayId': 2,
      },
      {
        'userId': 'user-b',
        'email': 'b@example.test',
        'truckId': 'truck-1',
        'displayId': 1,
      },
    ];
    final client = MockClient((request) async {
      switch (request.url.path) {
        case '/api/admin/users':
          return http.Response(
            jsonEncode([
              {
                'userId': 'user-a',
                'email': 'a@example.test',
                'displayName': 'A',
                'status': 'active',
              },
              {
                'userId': 'user-b',
                'email': 'b@example.test',
                'displayName': 'B',
                'status': 'active',
              },
            ]),
            200,
          );
        case '/api/admin/trucks':
          return http.Response(
            jsonEncode([
              {
                'truckId': 'truck-1',
                'displayId': 1,
                'plateNo': '',
                'status': 'online',
                'isEnabled': true,
              },
              {
                'truckId': 'truck-2',
                'displayId': 2,
                'plateNo': '',
                'status': 'offline',
                'isEnabled': true,
              },
            ]),
            200,
          );
        case '/api/admin/user-truck-authorizations':
          return http.Response(jsonEncode(authorizations), 200);
        case '/api/admin/users/user-a/trucks/truck-1':
          expect(request.method, 'DELETE');
          authorizations = authorizations
              .where(
                (row) =>
                    !(row['userId'] == 'user-a' && row['truckId'] == 'truck-1'),
              )
              .toList();
          return http.Response('', 204);
        default:
          return http.Response('not found', 404);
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
      await tester.tap(find.text('觀看授權'));
      await tester.pumpAndSettle();
      await tester.drag(find.byType(ListView).last, const Offset(0, -600));
      await tester.pumpAndSettle();
      await tester.tap(find.text('解除授權'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, '解除授權'));
      await tester.pumpAndSettle();

      expect(authorizations, hasLength(2));
      expect(
        authorizations.any(
          (row) => row['userId'] == 'user-b' && row['truckId'] == 'truck-1',
        ),
        isTrue,
      );
      expect(find.text('已解除授權'), findsOneWidget);
      expect(find.textContaining('操作失敗'), findsNothing);
      expect(tester.takeException(), isNull);
    }, () => client);
  });
}
