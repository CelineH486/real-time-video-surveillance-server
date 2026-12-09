import 'package:flutter/material.dart';

import '../models/authenticated_user.dart';
import '../services/api_client.dart';

class ProfileScreen extends StatefulWidget {
  const ProfileScreen({
    super.key,
    required this.apiClient,
    required this.user,
    required this.onUserUpdated,
    required this.onLogout,
  });

  final ApiClient apiClient;
  final AuthenticatedUser user;
  final Future<void> Function(AuthenticatedUser user) onUserUpdated;
  final Future<void> Function() onLogout;

  @override
  State<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends State<ProfileScreen> {
  late final TextEditingController _displayName;
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    _displayName = TextEditingController(text: widget.user.displayName);
  }

  @override
  void dispose() {
    _displayName.dispose();
    super.dispose();
  }

  Future<void> _saveDisplayName() async {
    final value = _displayName.text.trim();
    if (value.isEmpty || _saving) return;
    setState(() => _saving = true);
    try {
      await widget.apiClient.updateDisplayName(value);
      await widget.onUserUpdated(widget.user.copyWith(displayName: value));
      if (mounted) _message('顯示名稱已更新');
    } catch (error) {
      if (mounted) _message('更新失敗：$error');
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Future<void> _changePassword() async {
    final changed = await showDialog<bool>(
      context: context,
      builder: (context) => _ChangePasswordDialog(apiClient: widget.apiClient),
    );
    if (changed == true) await widget.onLogout();
  }

  void _message(String value) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(value)));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('個人資料'),
        leading: IconButton(
          onPressed: () => Navigator.of(context).maybePop(),
          icon: const Icon(Icons.arrow_back),
          tooltip: '返回',
        ),
      ),
      body: ListView(
        padding: const EdgeInsets.all(24),
        children: [
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 640),
              child: Card(
                child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(
                        '帳號資訊',
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                      const SizedBox(height: 20),
                      TextFormField(
                        initialValue: widget.user.email,
                        readOnly: true,
                        decoration: const InputDecoration(
                          labelText: '登入 Email',
                        ),
                      ),
                      const SizedBox(height: 16),
                      TextField(
                        controller: _displayName,
                        decoration: const InputDecoration(labelText: '顯示名稱'),
                        maxLength: 100,
                      ),
                      Align(
                        alignment: Alignment.centerRight,
                        child: FilledButton(
                          onPressed: _saving ? null : _saveDisplayName,
                          child: const Text('儲存顯示名稱'),
                        ),
                      ),
                      const Divider(height: 36),
                      ListTile(
                        contentPadding: EdgeInsets.zero,
                        title: const Text('密碼'),
                        subtitle: const Text('透過 Email 一次性驗證碼變更密碼'),
                        trailing: OutlinedButton(
                          onPressed: _changePassword,
                          child: const Text('變更密碼'),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ChangePasswordDialog extends StatefulWidget {
  const _ChangePasswordDialog({required this.apiClient});

  final ApiClient apiClient;

  @override
  State<_ChangePasswordDialog> createState() => _ChangePasswordDialogState();
}

class _ChangePasswordDialogState extends State<_ChangePasswordDialog> {
  static final _passwordPattern = RegExp(
    r'^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{8,72}$',
  );
  final _formKey = GlobalKey<FormState>();
  final _otp = TextEditingController();
  final _password = TextEditingController();
  final _confirmation = TextEditingController();
  bool _requested = false;
  bool _busy = false;
  String? _message;

  @override
  void dispose() {
    _otp.dispose();
    _password.dispose();
    _confirmation.dispose();
    super.dispose();
  }

  Future<void> _requestOtp() async {
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      await widget.apiClient.requestPasswordChangeOtp();
      if (mounted) {
        _otp.clear();
        _password.clear();
        _confirmation.clear();
        setState(() {
          _requested = true;
          _message = '若帳號可使用此功能，驗證碼已寄送至登入 Email。';
        });
      }
    } catch (error) {
      if (mounted) setState(() => _message = '無法寄送驗證碼：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submit() async {
    if (!_requested || _busy || !_formKey.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      await widget.apiClient.changePassword(
        otp: _otp.text.trim(),
        newPassword: _password.text,
      );
      if (mounted) Navigator.pop(context, true);
    } catch (error) {
      if (mounted) setState(() => _message = '變更密碼失敗：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('變更密碼'),
      content: SizedBox(
        width: 420,
        child: Form(
          key: _formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (!_requested)
                const Text('驗證碼有效 5 分鐘，僅能使用一次。')
              else ...[
                TextFormField(
                  controller: _otp,
                  keyboardType: TextInputType.number,
                  decoration: const InputDecoration(labelText: '6 位數驗證碼'),
                  validator: (value) => RegExp(r'^\d{6}$').hasMatch(value ?? '')
                      ? null
                      : '請輸入 6 位數驗證碼',
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _password,
                  obscureText: true,
                  decoration: const InputDecoration(labelText: '新密碼'),
                  validator: (value) => _passwordPattern.hasMatch(value ?? '')
                      ? null
                      : '需為 8–72 碼，包含英文大小寫及數字',
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _confirmation,
                  obscureText: true,
                  decoration: const InputDecoration(labelText: '再次輸入新密碼'),
                  validator: (value) =>
                      value == _password.text ? null : '兩次密碼不一致',
                ),
              ],
              if (_message != null) ...[
                const SizedBox(height: 12),
                Text(_message!),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _busy ? null : () => Navigator.pop(context, false),
          child: const Text('取消'),
        ),
        if (_requested)
          TextButton(
            onPressed: _busy ? null : _requestOtp,
            child: const Text('重新寄送'),
          ),
        if (!_requested)
          FilledButton(
            onPressed: _busy ? null : _requestOtp,
            child: Text(_busy ? '寄送中…' : '寄送驗證碼'),
          )
        else
          FilledButton(
            onPressed: _busy ? null : _submit,
            child: Text(_busy ? '處理中…' : '確認變更'),
          ),
      ],
    );
  }
}
