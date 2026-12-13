import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:surveillance_app/src/widgets/admin_route_guard.dart';

void main() {
  testWidgets('一般 User 進入 /admin 時不會看到管理介面', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: AdminRouteGuard(
          accountRole: 'general_user',
          isWeb: true,
          child: Text('Admin dashboard'),
        ),
      ),
    );

    expect(find.text('Admin dashboard'), findsNothing);
    expect(find.text('沒有管理權限'), findsOneWidget);
  });

  testWidgets('Super User 在 Web 可看到管理介面', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: AdminRouteGuard(
          accountRole: 'super_user',
          isWeb: true,
          child: Text('Admin dashboard'),
        ),
      ),
    );

    expect(find.text('Admin dashboard'), findsOneWidget);
    expect(find.text('沒有管理權限'), findsNothing);
  });

  testWidgets('行動 App 不顯示管理介面', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: AdminRouteGuard(
          accountRole: 'super_user',
          isWeb: false,
          child: Text('Admin dashboard'),
        ),
      ),
    );

    expect(find.text('Admin dashboard'), findsNothing);
    expect(find.text('管理介面僅提供 Web'), findsOneWidget);
  });
}
