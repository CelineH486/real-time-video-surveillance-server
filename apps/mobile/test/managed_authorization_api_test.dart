import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:surveillance_app/src/models/managed_user_truck_authorization.dart';
import 'package:surveillance_app/src/services/api_client.dart';

void main() {
  test(
    'loads current User-Truck authorization pairs for the admin screen',
    () async {
      final client = MockClient((request) async {
        expect(request.method, 'GET');
        expect(request.url.path, '/api/admin/user-truck-authorizations');
        expect(request.headers['Authorization'], 'Bearer admin-token');
        return http.Response(
          jsonEncode([
            {
              'userId': 'user-a',
              'email': 'a@example.test',
              'truckId': 'truck-1',
              'displayId': 1,
            },
          ]),
          200,
        );
      });
      final apiClient = ApiClient(baseUrl: 'https://api.example.test')
        ..apiToken = 'admin-token';

      final List<ManagedUserTruckAuthorization> rows = await http.runWithClient(
        apiClient.listUserTruckAuthorizations,
        () => client,
      );

      expect(rows, hasLength(1));
      expect(rows.single.userId, 'user-a');
      expect(rows.single.email, 'a@example.test');
      expect(rows.single.truckId, 'truck-1');
      expect(rows.single.displayId, 1);
    },
  );
}
