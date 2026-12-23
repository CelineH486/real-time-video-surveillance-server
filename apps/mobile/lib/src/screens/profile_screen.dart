import 'package:flutter/material.dart';

import '../models/authenticated_user.dart';
import '../models/managed_user.dart';
import '../models/sub_account_permission.dart';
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
                      Row(
                        children: [
                          Text(
                            '帳號資訊',
                            style: Theme.of(context).textTheme.titleLarge,
                          ),
                          const SizedBox(width: 8),
                          Chip(
                            visualDensity: VisualDensity.compact,
                            label: Text(widget.user.roleLabel),
                          ),
                          if (!widget.user.isSubAccount &&
                              widget.user.subAccountEnabled) ...[
                            const SizedBox(width: 4),
                            const Chip(
                              visualDensity: VisualDensity.compact,
                              label: Text('主帳號'),
                            ),
                          ],
                        ],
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
                      if (!widget.user.isSubAccount &&
                          widget.user.subAccountEnabled) ...[
                        const Divider(height: 36),
                        _SubAccountsSection(apiClient: widget.apiClient),
                      ],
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

class _SubAccountsSection extends StatefulWidget {
  const _SubAccountsSection({required this.apiClient});

  final ApiClient apiClient;

  @override
  State<_SubAccountsSection> createState() => _SubAccountsSectionState();
}

class _SubAccountsSectionState extends State<_SubAccountsSection> {
  late Future<List<ManagedUser>> _subAccounts;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _subAccounts = widget.apiClient.listMySubAccounts();
  }

  void _reload() {
    setState(() {
      _subAccounts = widget.apiClient.listMySubAccounts();
    });
  }

  Future<void> _createSubAccount() async {
    final formKey = GlobalKey<FormState>();
    final controller = TextEditingController();
    final email = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('建立子帳號'),
        content: Form(
          key: formKey,
          child: TextFormField(
            controller: controller,
            autofocus: true,
            keyboardType: TextInputType.emailAddress,
            decoration: const InputDecoration(labelText: '子帳號登入 Email'),
            validator: (value) =>
                value != null &&
                    RegExp(
                      r'^[^@\s]+@[^@\s]+\.com$',
                      caseSensitive: false,
                    ).hasMatch(value.trim())
                ? null
                : '請輸入有效的 .com Email',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              if (!formKey.currentState!.validate()) return;
              Navigator.pop(context, controller.text.trim());
            },
            child: const Text('建立'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (email == null) return;
    var sent = false;
    await _run(
      () async {
        sent = await widget.apiClient.createMySubAccount(email);
      },
      successMessage: () => sent
          ? '子帳號已建立，驗證碼已寄出。請使用者到登入頁設定密碼。'
          : '子帳號已建立，但驗證碼寄送失敗。請檢查郵件設定，再由使用者重新寄送。',
    );
  }

  Future<void> _editPermissions(ManagedUser sub) async {
    final saved = await showDialog<bool>(
      context: context,
      builder: (context) => _SubAccountPermissionsDialog(
        apiClient: widget.apiClient,
        subAccount: sub,
      ),
    );
    if (saved == true && mounted) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(const SnackBar(content: Text('已更新子帳號車輛與鏡頭權限')));
    }
  }

  Future<void> _toggleSubAccount(ManagedUser sub) async {
    await _run(
      () => widget.apiClient.setMySubAccountEnabled(sub.userId, !sub.isEnabled),
    );
  }

  Future<void> _deleteSubAccount(ManagedUser sub) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('刪除子帳號？'),
        content: Text('刪除子帳號 ${sub.email} 後將立即撤銷其憑證並釋放名額。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('確認刪除'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    await _run(() => widget.apiClient.deleteMySubAccount(sub.userId));
  }

  Future<void> _run(
    Future<void> Function() action, {
    String Function()? successMessage,
  }) async {
    setState(() => _busy = true);
    try {
      await action();
      _reload();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(successMessage?.call() ?? '已完成')),
        );
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text('操作失敗：$error')));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<List<ManagedUser>>(
      future: _subAccounts,
      builder: (context, snapshot) {
        final subs = snapshot.data ?? const [];
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    '子帳號管理（${subs.length}/3）',
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
                FilledButton.icon(
                  onPressed: (_busy || subs.length >= 3)
                      ? null
                      : _createSubAccount,
                  icon: const Icon(Icons.person_add_alt_1),
                  label: const Text('新增子帳號'),
                ),
              ],
            ),
            const SizedBox(height: 8),
            if (snapshot.connectionState != ConnectionState.done)
              const Padding(
                padding: EdgeInsets.all(12),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (snapshot.hasError)
              Text('載入子帳號失敗：${snapshot.error}')
            else if (subs.isEmpty)
              const Text('目前尚未建立子帳號（停用中的子帳號仍計入上限 3 個，刪除才會釋放名額）。')
            else
              ...subs.map(
                (sub) => ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(sub.primaryDisplayName),
                  subtitle: Text(
                    '${sub.email} · ${sub.isEnabled ? '啟用中' : '已停用'}',
                  ),
                  trailing: Wrap(
                    spacing: 4,
                    children: [
                      TextButton(
                        onPressed: _busy ? null : () => _editPermissions(sub),
                        child: const Text('權限設定'),
                      ),
                      TextButton(
                        onPressed: _busy ? null : () => _toggleSubAccount(sub),
                        child: Text(sub.isEnabled ? '停用' : '啟用'),
                      ),
                      TextButton(
                        onPressed: _busy ? null : () => _deleteSubAccount(sub),
                        child: Text(
                          '刪除',
                          style: TextStyle(
                            color: Theme.of(context).colorScheme.error,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
          ],
        );
      },
    );
  }
}

class _SubAccountPermissionsDialog extends StatefulWidget {
  const _SubAccountPermissionsDialog({
    required this.apiClient,
    required this.subAccount,
  });

  final ApiClient apiClient;
  final ManagedUser subAccount;

  @override
  State<_SubAccountPermissionsDialog> createState() =>
      _SubAccountPermissionsDialogState();
}

class _SubAccountPermissionsDialogState
    extends State<_SubAccountPermissionsDialog> {
  List<SubAccountTruckPermissionGroup>? _groups;
  final Set<String> _selectedKeys = {};
  bool _loading = true;
  bool _saving = false;
  String? _error;

  String _key(String truckId, String cameraId) => '$truckId::$cameraId';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final groups = await widget.apiClient.getMySubAccountPermissions(
        widget.subAccount.userId,
      );
      _selectedKeys.clear();
      for (final group in groups) {
        for (final cam in group.cameras) {
          if (cam.granted) {
            _selectedKeys.add(_key(group.truckId, cam.cameraId));
          }
        }
      }
      if (mounted) {
        setState(() {
          _groups = groups;
          _loading = false;
        });
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = '$error';
          _loading = false;
        });
      }
    }
  }

  Future<void> _save() async {
    final groups = _groups;
    if (groups == null || _saving) return;
    setState(() => _saving = true);
    try {
      final permissions = <({String truckId, String cameraId})>[];
      for (final group in groups) {
        for (final cam in group.cameras) {
          if (_selectedKeys.contains(_key(group.truckId, cam.cameraId))) {
            permissions.add((truckId: group.truckId, cameraId: cam.cameraId));
          }
        }
      }
      await widget.apiClient.updateMySubAccountPermissions(
        widget.subAccount.userId,
        permissions,
      );
      if (mounted) Navigator.pop(context, true);
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = '儲存失敗：$error';
          _saving = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final groups = _groups ?? const [];
    return AlertDialog(
      title: Text('權限設定：${widget.subAccount.primaryDisplayName}'),
      content: SizedBox(
        width: 540,
        child: _loading
            ? const SizedBox(
                height: 120,
                child: Center(child: CircularProgressIndicator()),
              )
            : _error != null
            ? Text(_error!)
            : groups.isEmpty
            ? const Text('目前主帳號尚未獲得任何車輛授權，請先由系統管理員設定觀看授權。')
            : SingleChildScrollView(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const Text(
                      '勾選此子帳號可觀看的車輛與鏡頭（權限不得超出主帳號授權，且仍受系統管理員「禁止觀看」限制）。',
                    ),
                    const SizedBox(height: 12),
                    ...groups.map((group) {
                      final allSelected =
                          group.cameras.isNotEmpty &&
                          group.cameras.every(
                            (c) => _selectedKeys.contains(
                              _key(group.truckId, c.cameraId),
                            ),
                          );
                      final anySelected = group.cameras.any(
                        (c) => _selectedKeys.contains(
                          _key(group.truckId, c.cameraId),
                        ),
                      );
                      return Card(
                        margin: const EdgeInsets.only(bottom: 12),
                        child: Padding(
                          padding: const EdgeInsets.all(12),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              CheckboxListTile(
                                contentPadding: EdgeInsets.zero,
                                controlAffinity:
                                    ListTileControlAffinity.leading,
                                tristate: true,
                                value: allSelected
                                    ? true
                                    : (anySelected ? null : false),
                                title: Text(
                                  group.displayLabel,
                                  style: const TextStyle(
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                subtitle: const Text('勾選可全選／取消整台車的鏡頭'),
                                onChanged: _saving
                                    ? null
                                    : (_) {
                                        setState(() {
                                          if (allSelected) {
                                            for (final c in group.cameras) {
                                              _selectedKeys.remove(
                                                _key(group.truckId, c.cameraId),
                                              );
                                            }
                                          } else {
                                            for (final c in group.cameras) {
                                              _selectedKeys.add(
                                                _key(group.truckId, c.cameraId),
                                              );
                                            }
                                          }
                                        });
                                      },
                              ),
                              Wrap(
                                spacing: 8,
                                runSpacing: 6,
                                children: group.cameras
                                    .map((cam) {
                                      final k = _key(
                                        group.truckId,
                                        cam.cameraId,
                                      );
                                      final selected = _selectedKeys.contains(
                                        k,
                                      );
                                      return FilterChip(
                                        selected: selected,
                                        label: Text(
                                          cam.isViewBlocked
                                              ? '${cam.cameraId}（管理員禁止）'
                                              : cam.cameraId,
                                        ),
                                        onSelected: _saving
                                            ? null
                                            : (val) {
                                                setState(() {
                                                  if (val) {
                                                    _selectedKeys.add(k);
                                                  } else {
                                                    _selectedKeys.remove(k);
                                                  }
                                                });
                                              },
                                      );
                                    })
                                    .toList(growable: false),
                              ),
                            ],
                          ),
                        ),
                      );
                    }),
                  ],
                ),
              ),
      ),
      actions: [
        TextButton(
          onPressed: _saving ? null : () => Navigator.pop(context, false),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: (_loading || _saving || groups.isEmpty) ? null : _save,
          child: _saving ? const Text('儲存中...') : const Text('儲存權限'),
        ),
      ],
    );
  }
}
