import 'package:flutter_test/flutter_test.dart';
import 'package:surveillance_app/src/models/authenticated_user.dart';

void main() {
  test('讀取 Go 登入回應中的帳號角色與首次登入旗標', () {
    final session = AuthSession.fromJson({
      'token': 'opaque-token',
      'user': {
        'UserID': 'user-123',
        'Email': 'driver@example.com',
        'DisplayName': 'Driver',
        'accountRole': 'general_user',
        'mustChangePassword': true,
      },
    });

    expect(session.token, 'opaque-token');
    expect(session.user.userId, 'user-123');
    expect(session.user.email, 'driver@example.com');
    expect(session.user.accountRole, 'general_user');
    expect(session.user.mustChangePassword, isTrue);
  });
}
