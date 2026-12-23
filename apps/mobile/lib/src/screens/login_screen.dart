import 'package:flutter/material.dart';

import '../services/api_client.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({
    super.key,
    required this.onLogin,
    this.initialEmail = '',
    this.apiClient,
    this.isAdminEntry = false,
  });

  final Future<void> Function(String email, String password) onLogin;
  final String initialEmail;
  final ApiClient? apiClient;
  final bool isAdminEntry;

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  static final _passwordPattern = RegExp(
    r'^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{8,72}$',
  );
  static final _emailPattern = RegExp(
    r'^[^@\s]+@[^@\s]+\.com$',
    caseSensitive: false,
  );
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _emailController;
  final _passwordController = TextEditingController();
  bool _loading = false;
  bool _obscurePassword = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _emailController = TextEditingController(text: widget.initialEmail);
  }

  @override
  void didUpdateWidget(covariant LoginScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.initialEmail != widget.initialEmail &&
        _emailController.text.isEmpty) {
      _emailController.text = widget.initialEmail;
    }
  }

  @override
  void dispose() {
    _emailController.dispose();
    _passwordController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_loading || !_formKey.currentState!.validate()) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      await widget.onLogin(
        _emailController.text.trim(),
        _passwordController.text,
      );
      _passwordController.clear();
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error.statusCode == 401 ? '電子郵件或密碼錯誤' : '登入失敗，請稍後再試';
      });
    } catch (_) {
      if (mounted) setState(() => _error = '無法連線至伺服器');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _forgotPassword() async {
    await showDialog<void>(
      context: context,
      builder: (context) => _ForgotPasswordDialog(
        apiClient: widget.apiClient ?? ApiClient(),
        initialEmail: _emailController.text.trim(),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Card(
                child: Padding(
                  padding: const EdgeInsets.all(28),
                  child: Form(
                    key: _formKey,
                    child: AutofillGroup(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Icon(
                            widget.isAdminEntry
                                ? Icons.admin_panel_settings_outlined
                                : Icons.videocam_outlined,
                            color: Theme.of(context).colorScheme.primary,
                            size: 48,
                          ),
                          const SizedBox(height: 12),
                          Center(
                            child: Chip(
                              label: Text(
                                widget.isAdminEntry ? '系統管理員入口' : '一般使用者／子帳號入口',
                              ),
                              backgroundColor: Theme.of(context)
                                  .colorScheme
                                  .primaryContainer,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Text(
                            widget.isAdminEntry ? '系統管理員登入' : '一般使用者登入',
                            style: Theme.of(context).textTheme.headlineSmall,
                            textAlign: TextAlign.center,
                          ),
                          const SizedBox(height: 24),
                          TextFormField(
                            controller: _emailController,
                            keyboardType: TextInputType.emailAddress,
                            autofillHints: const [AutofillHints.username],
                            decoration: const InputDecoration(
                              labelText: '電子郵件',
                              prefixIcon: Icon(Icons.email_outlined),
                            ),
                            validator: (value) =>
                                value == null ||
                                    !_emailPattern.hasMatch(value.trim())
                                ? '請輸入以 .com 結尾的電子郵件'
                                : null,
                          ),
                          const SizedBox(height: 16),
                          TextFormField(
                            controller: _passwordController,
                            obscureText: _obscurePassword,
                            autofillHints: const [AutofillHints.password],
                            decoration: InputDecoration(
                              labelText: '密碼',
                              prefixIcon: const Icon(Icons.lock_outline),
                              suffixIcon: IconButton(
                                onPressed: () => setState(
                                  () => _obscurePassword = !_obscurePassword,
                                ),
                                icon: Icon(
                                  _obscurePassword
                                      ? Icons.visibility
                                      : Icons.visibility_off,
                                ),
                              ),
                            ),
                            validator: (value) =>
                                !_passwordPattern.hasMatch(value ?? '')
                                ? '至少 8 碼，需包含英文大寫、小寫及數字'
                                : null,
                            onFieldSubmitted: (_) => _submit(),
                          ),
                          const SizedBox(height: 8),
                          const Text(
                            '密碼長度為 8–72 碼。',
                            style: TextStyle(
                              color: Colors.white54,
                              fontSize: 12,
                            ),
                          ),
                          if (_error != null) ...[
                            const SizedBox(height: 12),
                            Text(
                              _error!,
                              style: TextStyle(
                                color: Theme.of(context).colorScheme.error,
                              ),
                              textAlign: TextAlign.center,
                            ),
                          ],
                          const SizedBox(height: 20),
                          FilledButton(
                            onPressed: _loading ? null : _submit,
                            child: _loading
                                ? const SizedBox.square(
                                    dimension: 20,
                                    child: CircularProgressIndicator(
                                      strokeWidth: 2,
                                    ),
                                  )
                                : const Text('登入'),
                          ),
                          Align(
                            alignment: Alignment.centerRight,
                            child: TextButton(
                              onPressed: _loading ? null : _forgotPassword,
                              child: const Text('忘記密碼／設定密碼'),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ForgotPasswordDialog extends StatefulWidget {
  const _ForgotPasswordDialog({
    required this.apiClient,
    required this.initialEmail,
  });

  final ApiClient apiClient;
  final String initialEmail;

  @override
  State<_ForgotPasswordDialog> createState() => _ForgotPasswordDialogState();
}

class _ForgotPasswordDialogState extends State<_ForgotPasswordDialog> {
  static final _passwordPattern = RegExp(
    r'^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{8,72}$',
  );
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _email;
  final _otp = TextEditingController();
  final _password = TextEditingController();
  final _confirmation = TextEditingController();
  bool _requested = false;
  bool _busy = false;
  String? _message;

  @override
  void initState() {
    super.initState();
    _email = TextEditingController(text: widget.initialEmail);
  }

  @override
  void dispose() {
    _email.dispose();
    _otp.dispose();
    _password.dispose();
    _confirmation.dispose();
    super.dispose();
  }

  Future<void> _requestOtp() async {
    if (!RegExp(
      r'^[^@\s]+@[^@\s]+\.com$',
      caseSensitive: false,
    ).hasMatch(_email.text.trim())) {
      setState(() => _message = '請輸入有效 Email');
      return;
    }
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      await widget.apiClient.requestForgotPasswordOtp(_email.text.trim());
      if (mounted) {
        _otp.clear();
        _password.clear();
        _confirmation.clear();
        setState(() {
          _requested = true;
          _message = '若此 Email 有可重設的帳號，驗證碼已寄出。驗證碼 5 分鐘內有效。';
        });
      }
    } catch (error) {
      if (mounted) setState(() => _message = '無法取得驗證碼：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _resetPassword() async {
    if (!_requested || _busy || !_formKey.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      await widget.apiClient.resetForgottenPassword(
        email: _email.text.trim(),
        otp: _otp.text.trim(),
        newPassword: _password.text,
      );
      if (mounted) {
        final messenger = ScaffoldMessenger.of(context);
        Navigator.pop(context);
        messenger.showSnackBar(
          const SnackBar(content: Text('密碼已更新，請使用新密碼登入。')),
        );
      }
    } catch (error) {
      if (mounted) setState(() => _message = '重設密碼失敗：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('忘記密碼／設定密碼'),
      content: SizedBox(
        width: 420,
        child: Form(
          key: _formKey,
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextFormField(
                  controller: _email,
                  readOnly: false,
                  keyboardType: TextInputType.emailAddress,
                  decoration: const InputDecoration(labelText: '登入 Email'),
                  validator: (value) =>
                      value != null &&
                          RegExp(
                            r'^[^@\s]+@[^@\s]+\.com$',
                            caseSensitive: false,
                          ).hasMatch(value.trim())
                      ? null
                      : '請輸入有效 Email',
                ),
                if (_requested) ...[
                  const SizedBox(height: 12),
                  TextFormField(
                    controller: _otp,
                    keyboardType: TextInputType.number,
                    decoration: const InputDecoration(labelText: '6 位數驗證碼'),
                    validator: (value) =>
                        RegExp(r'^\d{6}$').hasMatch(value ?? '')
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
      ),
      actions: [
        TextButton(
          onPressed: _busy ? null : () => Navigator.pop(context),
          child: const Text('取消'),
        ),
        if (!_requested)
          TextButton(
            onPressed: _busy ? null : () => setState(() => _requested = true),
            child: const Text('已有驗證碼'),
          ),
        if (_requested)
          TextButton(
            onPressed: _busy ? null : _requestOtp,
            child: const Text('重新寄送'),
          ),
        FilledButton(
          onPressed: _busy ? null : (_requested ? _resetPassword : _requestOtp),
          child: Text(_busy ? '處理中…' : (_requested ? '重設密碼' : '寄送驗證碼')),
        ),
      ],
    );
  }
}
