import 'package:flutter/material.dart';

class AdminRouteGuard extends StatelessWidget {
  const AdminRouteGuard({
    super.key,
    required this.accountRole,
    required this.isWeb,
    required this.child,
  });

  final String accountRole;
  final bool isWeb;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (!isWeb) {
      return const _AccessDenied(message: '管理介面僅提供 Web');
    }
    if (accountRole != 'super_user') {
      return const _AccessDenied(message: '沒有管理權限');
    }
    return child;
  }
}

class _AccessDenied extends StatelessWidget {
  const _AccessDenied({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('無法開啟管理介面')),
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(message),
            const SizedBox(height: 16),
            FilledButton(
              onPressed: () => Navigator.of(context).pushReplacementNamed('/'),
              child: const Text('返回監控首頁'),
            ),
          ],
        ),
      ),
    );
  }
}
