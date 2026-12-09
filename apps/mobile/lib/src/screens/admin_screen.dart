import 'package:flutter/material.dart';

import '../models/managed_truck.dart';
import '../models/managed_user.dart';
import '../models/managed_user_truck_authorization.dart';
import '../services/api_client.dart';
import '../utils/truck_display.dart';

class AdminScreen extends StatelessWidget {
  const AdminScreen({
    super.key,
    required this.apiClient,
    required this.onLogout,
    required this.onOpenMonitor,
  });

  final ApiClient apiClient;
  final Future<void> Function() onLogout;
  final VoidCallback onOpenMonitor;

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 3,
      child: Scaffold(
        appBar: AppBar(
          title: const Text('Super User 管理後台'),
          actions: [
            TextButton.icon(
              onPressed: onOpenMonitor,
              icon: const Icon(Icons.videocam_outlined),
              label: const Text('監控畫面'),
            ),
            IconButton(
              onPressed: onLogout,
              tooltip: '登出',
              icon: const Icon(Icons.logout),
            ),
            const SizedBox(width: 8),
          ],
          bottom: const TabBar(
            tabs: [
              Tab(icon: Icon(Icons.people_outline), text: '一般 User'),
              Tab(icon: Icon(Icons.local_shipping_outlined), text: 'Truck'),
              Tab(icon: Icon(Icons.link), text: '觀看授權'),
            ],
          ),
        ),
        body: TabBarView(
          children: [
            _UsersTab(apiClient: apiClient),
            _TrucksTab(apiClient: apiClient),
            _AuthorizationTab(apiClient: apiClient),
          ],
        ),
      ),
    );
  }
}

class _UsersTab extends StatefulWidget {
  const _UsersTab({required this.apiClient});

  final ApiClient apiClient;

  @override
  State<_UsersTab> createState() => _UsersTabState();
}

class _UsersTabState extends State<_UsersTab> {
  late Future<List<ManagedUser>> _users;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _users = widget.apiClient.listManagedUsers();
  }

  void _reload() {
    setState(() {
      _users = widget.apiClient.listManagedUsers();
    });
  }

  Future<void> _createUser() async {
    final email = await _emailDialog(title: '建立一般 User');
    if (email == null) return;
    await _run(() => widget.apiClient.createManagedUser(email));
  }

  Future<void> _editEmail(ManagedUser user) async {
    final email = await _emailDialog(
      title: '修改登入 Email',
      initialValue: user.email,
    );
    if (email == null) return;
    await _run(
      () => widget.apiClient.updateManagedUserEmail(user.userId, email),
    );
  }

  Future<String?> _emailDialog({
    required String title,
    String initialValue = '',
  }) async {
    final formKey = GlobalKey<FormState>();
    final controller = TextEditingController(text: initialValue);
    final value = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title),
        content: Form(
          key: formKey,
          child: TextFormField(
            controller: controller,
            autofocus: true,
            keyboardType: TextInputType.emailAddress,
            decoration: const InputDecoration(labelText: '登入 Email'),
            validator: (value) =>
                value != null &&
                    RegExp(
                      r'^[^@\s]+@[^@\s]+\.com$',
                      caseSensitive: false,
                    ).hasMatch(value.trim())
                ? null
                : '請輸入有效的 .com Email',
            onFieldSubmitted: (value) {
              if (formKey.currentState!.validate()) {
                Navigator.pop(context, value.trim());
              }
            },
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              final email = controller.text.trim();
              if (!formKey.currentState!.validate()) return;
              Navigator.pop(context, email);
            },
            child: const Text('確認'),
          ),
        ],
      ),
    );
    controller.dispose();
    return value;
  }

  Future<void> _toggleUser(ManagedUser user) async {
    final enabled = !user.isEnabled;
    if (!enabled) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('停用帳號？'),
          content: Text('停用 ${user.email} 後會撤銷其登入與觀看權限；既有 Truck 授權關係會保留。'),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('停用'),
            ),
          ],
        ),
      );
      if (confirmed != true) return;
    }
    await _run(
      () => widget.apiClient.setManagedUserEnabled(user.userId, enabled),
    );
  }

  Future<void> _run(Future<void> Function() action) async {
    setState(() => _busy = true);
    try {
      await action();
      _reload();
      if (mounted) _message('已完成');
    } catch (error) {
      if (mounted) _message('操作失敗：$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _message(String value) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(value)));
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 8),
          child: Row(
            children: [
              const Expanded(
                child: Text('帳號由 Super User 建立；一般 User 首次登入時設定自己的密碼。'),
              ),
              FilledButton.icon(
                onPressed: _busy ? null : _createUser,
                icon: const Icon(Icons.person_add_alt_1),
                label: const Text('建立 User'),
              ),
            ],
          ),
        ),
        const Padding(
          padding: EdgeInsets.symmetric(horizontal: 20, vertical: 4),
          child: Align(
            alignment: Alignment.centerLeft,
            child: Text(
              '管理者不會在此修改顯示名稱或重設密碼。建立後由 Super User 透過內部管道告知初始帳密；使用者首次登入時自行設定密碼。',
              style: TextStyle(color: Colors.white60),
            ),
          ),
        ),
        Expanded(
          child: FutureBuilder<List<ManagedUser>>(
            future: _users,
            builder: (context, snapshot) {
              if (snapshot.connectionState != ConnectionState.done) {
                return const Center(child: CircularProgressIndicator());
              }
              if (snapshot.hasError) {
                return _LoadError(error: snapshot.error!, onRetry: _reload);
              }
              final users = snapshot.data ?? const [];
              if (users.isEmpty) {
                return const Center(child: Text('目前沒有一般 User'));
              }
              return ListView.separated(
                padding: const EdgeInsets.all(20),
                itemCount: users.length,
                separatorBuilder: (_, _) => const SizedBox(height: 10),
                itemBuilder: (context, index) {
                  final user = users[index];
                  return Card(
                    child: ListTile(
                      isThreeLine: true,
                      leading: Icon(
                        user.isEnabled ? Icons.person : Icons.person_off,
                        color: user.isEnabled
                            ? Colors.greenAccent
                            : Colors.white54,
                      ),
                      title: Text(user.email),
                      subtitle: Text(
                        'User ID: ${user.userId}\n'
                        '顯示名稱：${user.displayName.isEmpty ? '尚未設定' : user.displayName} · '
                        '狀態：${user.isEnabled ? '啟用中' : '已停用'}',
                      ),
                      trailing: Wrap(
                        spacing: 4,
                        children: [
                          IconButton(
                            tooltip: '修改登入 Email',
                            onPressed: _busy ? null : () => _editEmail(user),
                            icon: const Icon(Icons.edit_outlined),
                          ),
                          TextButton(
                            onPressed: _busy ? null : () => _toggleUser(user),
                            child: Text(user.isEnabled ? '停用' : '重新啟用'),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              );
            },
          ),
        ),
      ],
    );
  }
}

class _TrucksTab extends StatefulWidget {
  const _TrucksTab({required this.apiClient});

  final ApiClient apiClient;

  @override
  State<_TrucksTab> createState() => _TrucksTabState();
}

class _TrucksTabState extends State<_TrucksTab> {
  late Future<List<ManagedTruck>> _trucks;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _trucks = widget.apiClient.listManagedTrucks();
  }

  void _reload() {
    setState(() {
      _trucks = widget.apiClient.listManagedTrucks();
    });
  }

  Future<void> _createTruck() async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('建立 Truck'),
        content: const Text(
          '系統會自動產生 Truck ID，並建立 cam01 至 cam08。建立後 Truck ID 不可修改。',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('建立'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    await _run(widget.apiClient.createManagedTruck);
  }

  Future<void> _toggleTruck(ManagedTruck truck) async {
    final enabled = !truck.isEnabled;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(enabled ? '重新啟用 Truck？' : '停用 Truck？'),
        content: Text(
          enabled
              ? '重新啟用後，車端可依原有重連方式重新連線。'
              : '停用會封鎖平台端服務連線，但不會遠端停止車端 FFmpeg 或 GPS 程序。',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(enabled ? '重新啟用' : '停用'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    await _run(
      () => widget.apiClient.setManagedTruckEnabled(truck.truckId, enabled),
    );
  }

  Future<void> _run(Future<void> Function() action) async {
    setState(() => _busy = true);
    try {
      await action();
      _reload();
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(const SnackBar(content: Text('已完成')));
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
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 8),
          child: Row(
            children: [
              const Expanded(child: Text('設備連線狀態由系統更新；管理啟用狀態只控制平台端存取。')),
              FilledButton.icon(
                onPressed: _busy ? null : _createTruck,
                icon: const Icon(Icons.add),
                label: const Text('建立 Truck'),
              ),
            ],
          ),
        ),
        Expanded(
          child: FutureBuilder<List<ManagedTruck>>(
            future: _trucks,
            builder: (context, snapshot) {
              if (snapshot.connectionState != ConnectionState.done) {
                return const Center(child: CircularProgressIndicator());
              }
              if (snapshot.hasError) {
                return _LoadError(error: snapshot.error!, onRetry: _reload);
              }
              final trucks = snapshot.data ?? const [];
              if (trucks.isEmpty) {
                return const Center(child: Text('目前沒有 Truck'));
              }
              return ListView.separated(
                padding: const EdgeInsets.all(20),
                itemCount: trucks.length,
                separatorBuilder: (_, _) => const SizedBox(height: 10),
                itemBuilder: (context, index) {
                  final truck = trucks[index];
                  return Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Wrap(
                            spacing: 8,
                            runSpacing: 4,
                            crossAxisAlignment: WrapCrossAlignment.center,
                            children: [
                              SelectableText(
                                truck.displayLabel,
                                style: Theme.of(context).textTheme.titleMedium,
                              ),
                              Chip(
                                label: Text(
                                  truck.status == 'online'
                                      ? 'Online'
                                      : 'Offline',
                                ),
                                avatar: Icon(
                                  truck.status == 'online'
                                      ? Icons.wifi
                                      : Icons.wifi_off,
                                  size: 18,
                                ),
                              ),
                              Chip(
                                label: Text(truck.isEnabled ? '啟用中' : '已停用'),
                              ),
                              TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _toggleTruck(truck),
                                child: Text(truck.isEnabled ? '停用' : '重新啟用'),
                              ),
                            ],
                          ),
                          const SizedBox(height: 8),
                          const Text('Camera（固定配置）'),
                          const SizedBox(height: 6),
                          Wrap(
                            spacing: 8,
                            runSpacing: 4,
                            children: List.generate(
                              8,
                              (cameraIndex) => Chip(
                                visualDensity: VisualDensity.compact,
                                label: Text(
                                  'cam${(cameraIndex + 1).toString().padLeft(2, '0')}',
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(height: 4),
                          const Text(
                            'Truck ID 不可修改。停用只封鎖平台端服務，不會停止車端程序。',
                            style: TextStyle(color: Colors.white60),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              );
            },
          ),
        ),
      ],
    );
  }
}

class _AuthorizationTab extends StatefulWidget {
  const _AuthorizationTab({required this.apiClient});

  final ApiClient apiClient;

  @override
  State<_AuthorizationTab> createState() => _AuthorizationTabState();
}

class _AuthorizationTabState extends State<_AuthorizationTab> {
  late Future<
    ({
      List<ManagedUser> users,
      List<ManagedTruck> trucks,
      List<ManagedUserTruckAuthorization> authorizations,
    })
  >
  _choices;
  String? _userId;
  String? _truckId;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _choices = _loadChoices();
  }

  Future<
    ({
      List<ManagedUser> users,
      List<ManagedTruck> trucks,
      List<ManagedUserTruckAuthorization> authorizations,
    })
  >
  _loadChoices() async {
    final users = await widget.apiClient.listManagedUsers();
    final trucks = await widget.apiClient.listManagedTrucks();
    final authorizations = await widget.apiClient.listUserTruckAuthorizations();
    return (users: users, trucks: trucks, authorizations: authorizations);
  }

  void _reload() {
    setState(() {
      _choices = _loadChoices();
    });
  }

  Future<void> _changeAuthorization(bool allowed) async {
    final userId = _userId;
    final truckId = _truckId;
    if (userId == null || truckId == null) return;
    if (!allowed) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('解除 User–Truck 授權？'),
          content: const Text('解除後，該 User 將無法觀看這台 Truck；車機服務及其他 User 的授權不受影響。'),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('解除授權'),
            ),
          ],
        ),
      );
      if (confirmed != true) return;
    }
    setState(() => _busy = true);
    try {
      await widget.apiClient.setUserTruckAuthorization(
        userId: userId,
        truckId: truckId,
        allowed: allowed,
      );
      if (mounted) {
        setState(() {
          _choices = _loadChoices();
        });
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(allowed ? '已新增授權' : '已解除授權')));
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
    return FutureBuilder<
      ({
        List<ManagedUser> users,
        List<ManagedTruck> trucks,
        List<ManagedUserTruckAuthorization> authorizations,
      })
    >(
      future: _choices,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(child: CircularProgressIndicator());
        }
        if (snapshot.hasError) {
          return _LoadError(error: snapshot.error!, onRetry: _reload);
        }
        final users = snapshot.requireData.users;
        final trucks = snapshot.requireData.trucks;
        final authorizations = snapshot.requireData.authorizations;
        if (users.isEmpty || trucks.isEmpty) {
          return const Center(child: Text('請先建立一般 User 與 Truck。'));
        }
        if (!users.any((user) => user.userId == _userId)) {
          _userId = users.first.userId;
        }
        if (!trucks.any((truck) => truck.truckId == _truckId)) {
          _truckId = trucks.first.truckId;
        }
        final selectedUserId = _userId!;
        final selectedTruckId = _truckId!;
        final truckDisplayIds = {
          for (final truck in trucks) truck.truckId: truck.displayId,
        };
        final userTruckLabels = authorizations
            .where((authorization) => authorization.userId == selectedUserId)
            .map((authorization) {
              final displayId = authorization.displayId > 0
                  ? authorization.displayId
                  : truckDisplayIds[authorization.truckId];
              return formatTruckDisplayLabel(displayId);
            })
            .toList(growable: false);
        final truckUserLabels = authorizations
            .where((authorization) => authorization.truckId == selectedTruckId)
            .map(
              (authorization) =>
                  '${authorization.email} · ${authorization.userId}',
            )
            .toList(growable: false);
        final isAuthorized = authorizations.any(
          (authorization) =>
              authorization.userId == selectedUserId &&
              authorization.truckId == selectedTruckId,
        );
        return ListView(
          padding: const EdgeInsets.all(24),
          children: [
            Text(
              '管理 User 與 Truck 的多對多觀看授權',
              style: Theme.of(context).textTheme.titleLarge,
            ),
            const SizedBox(height: 16),
            DropdownButtonFormField<String>(
              initialValue: _userId,
              decoration: const InputDecoration(labelText: '一般 User'),
              items: users
                  .map(
                    (user) => DropdownMenuItem(
                      value: user.userId,
                      child: Text('${user.email} · ${user.userId}'),
                    ),
                  )
                  .toList(growable: false),
              onChanged: (value) => setState(() => _userId = value),
            ),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: _truckId,
              decoration: const InputDecoration(labelText: 'Truck'),
              items: trucks
                  .map(
                    (truck) => DropdownMenuItem(
                      value: truck.truckId,
                      child: Text(truck.displayLabel),
                    ),
                  )
                  .toList(growable: false),
              onChanged: (value) => setState(() => _truckId = value),
            ),
            const SizedBox(height: 16),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text('目前授權的 Truck'),
                    const SizedBox(height: 8),
                    if (userTruckLabels.isEmpty)
                      const Text('此 User 目前沒有 Truck 授權')
                    else
                      Wrap(
                        spacing: 8,
                        runSpacing: 4,
                        children: userTruckLabels
                            .map((label) => Chip(label: Text(label)))
                            .toList(growable: false),
                      ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 12),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text('目前獲得授權的 User'),
                    const SizedBox(height: 8),
                    if (truckUserLabels.isEmpty)
                      const Text('此 Truck 目前沒有 User 授權')
                    else
                      Wrap(
                        spacing: 8,
                        runSpacing: 4,
                        children: truckUserLabels
                            .map((label) => Chip(label: Text(label)))
                            .toList(growable: false),
                      ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 20),
            Wrap(
              spacing: 12,
              runSpacing: 8,
              children: [
                FilledButton.icon(
                  onPressed: _busy || isAuthorized
                      ? null
                      : () => _changeAuthorization(true),
                  icon: const Icon(Icons.add_link),
                  label: const Text('新增授權'),
                ),
                OutlinedButton.icon(
                  onPressed: _busy || !isAuthorized
                      ? null
                      : () => _changeAuthorization(false),
                  icon: const Icon(Icons.link_off),
                  label: const Text('解除授權'),
                ),
              ],
            ),
          ],
        );
      },
    );
  }
}

class _LoadError extends StatelessWidget {
  const _LoadError({required this.error, required this.onRetry});

  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('讀取失敗：$error', textAlign: TextAlign.center),
          const SizedBox(height: 12),
          OutlinedButton.icon(
            onPressed: onRetry,
            icon: const Icon(Icons.refresh),
            label: const Text('重新載入'),
          ),
        ],
      ),
    );
  }
}
