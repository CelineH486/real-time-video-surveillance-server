import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:surveillance_app/src/utils/whep_authorization.dart';

void main() {
  test('builds Basic Authorization from backend user ID and stream token', () {
    const userId = 'user-123';
    const token = 'signed.stream.token';
    final credentials = '$userId:$token';

    expect(
      buildWhepAuthorizationHeader(userId, token),
      'Basic ${base64Encode(utf8.encode(credentials))}',
    );
  });
}
