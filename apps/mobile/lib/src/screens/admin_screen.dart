import 'package:flutter/material.dart';

import '../models/managed_camera_control.dart';
import '../models/managed_truck.dart';
import '../models/managed_user.dart';
import '../models/managed_user_truck_authorization.dart';
import '../services/api_client.dart';
import '../utils/download_helper.dart';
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
          title: const Text('系統管理員後台'),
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
              Tab(icon: Icon(Icons.people_outline), text: '使用者管理'),
              Tab(
                icon: Icon(Icons.local_shipping_outlined),
                text: 'Truck 與 Camera',
              ),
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
  final _searchController = TextEditingController();
  late Future<List<ManagedUser>> _users;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _users = widget.apiClient.listManagedUsers();
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  void _reload() {
    setState(() {
      _users = widget.apiClient.listManagedUsers(query: _searchController.text);
    });
  }

  Future<void> _createUser() async {
    final email = await _emailDialog(title: '建立一般 User');
    if (email == null) return;
    var sent = false;
    await _run(
      () async {
        sent = await widget.apiClient.createManagedUser(email);
      },
      successMessage: () => sent
          ? '帳號已建立，驗證碼已寄出。請使用者到登入頁選擇「忘記密碼／設定密碼」。'
          : '帳號已建立，但驗證碼寄送失敗。請檢查郵件設定，並由使用者在登入頁重新寄送。',
    );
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

  Future<void> _deleteUser(ManagedUser user) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(user.isSubAccount ? '刪除子帳號？' : '刪除一般使用者？'),
        content: Text(
          user.isSubAccount
              ? '刪除子帳號 ${user.primaryDisplayName}（${user.email}）後將釋放主帳號的子帳號名額，並立即撤銷其所有登入憑證。'
              : '刪除主帳號 ${user.primaryDisplayName}（${user.email}）會連帶刪除其旗下所有子帳號，並立即清除所有授權與登入憑證。此操作無法復原。',
        ),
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
    await _run(() => widget.apiClient.deleteManagedUser(user.userId));
  }

  Future<void> _toggleSubAccountCapability(ManagedUser user) async {
    await _run(
      () => widget.apiClient.setSubAccountCapability(
        user.userId,
        !user.subAccountEnabled,
      ),
    );
  }

  Future<void> _run(
    Future<void> Function() action, {
    String Function()? successMessage,
  }) async {
    setState(() => _busy = true);
    try {
      await action();
      _reload();
      if (mounted) _message(successMessage?.call() ?? '已完成');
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
    final mutedColor = Theme.of(context).colorScheme.onSurfaceVariant;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 8),
          child: Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _searchController,
                  decoration: InputDecoration(
                    hintText: '搜尋顯示名稱或登入 Email',
                    prefixIcon: const Icon(Icons.search),
                    suffixIcon: IconButton(
                      tooltip: '搜尋',
                      onPressed: _reload,
                      icon: const Icon(Icons.arrow_forward),
                    ),
                  ),
                  onSubmitted: (_) => _reload(),
                ),
              ),
              const SizedBox(width: 12),
              FilledButton.icon(
                onPressed: _busy ? null : _createUser,
                icon: const Icon(Icons.person_add_alt_1),
                label: const Text('建立一般使用者'),
              ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 4),
          child: Align(
            alignment: Alignment.centerLeft,
            child: Text(
              '系統管理員由環境變數初始化，不提供修改或刪除；子帳號由已啟用子帳號功能的主帳號自行建立，系統管理員僅可查看與刪除。',
              style: TextStyle(color: mutedColor),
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
                return const Center(child: Text('查無符合條件的使用者'));
              }
              return ListView.separated(
                padding: const EdgeInsets.all(20),
                itemCount: users.length,
                separatorBuilder: (_, _) => const SizedBox(height: 10),
                itemBuilder: (context, index) {
                  final user = users[index];
                  final parentInfo = user.isSubAccount
                      ? '所屬主帳號：${user.parentDisplayName.isNotEmpty ? user.parentDisplayName : user.parentEmail}'
                      : (!user.isSuperUser
                            ? '子帳號功能：${user.subAccountEnabled ? '已啟用' : '未啟用'}（${user.subAccountCount}/${user.subAccountLimit}）'
                            : '透過環境變數管理');
                  return Card(
                    child: ListTile(
                      isThreeLine: true,
                      leading: Icon(
                        user.isSuperUser
                            ? Icons.admin_panel_settings
                            : (user.isEnabled
                                  ? Icons.person
                                  : Icons.person_off),
                        color: user.isEnabled
                            ? Theme.of(context).colorScheme.primary
                            : mutedColor,
                      ),
                      title: Wrap(
                        spacing: 8,
                        runSpacing: 4,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          Text(
                            user.primaryDisplayName,
                            style: const TextStyle(fontWeight: FontWeight.w600),
                          ),
                          Chip(
                            visualDensity: VisualDensity.compact,
                            label: Text(user.roleLabel),
                          ),
                          if (!user.isSuperUser &&
                              !user.isSubAccount &&
                              user.subAccountEnabled)
                            const Chip(
                              visualDensity: VisualDensity.compact,
                              label: Text('主帳號'),
                            ),
                        ],
                      ),
                      subtitle: Text(
                        'Email：${user.email}\n'
                        '$parentInfo · 狀態：${user.isEnabled ? '啟用中' : '已停用'}',
                      ),
                      trailing: user.isSuperUser
                          ? const Chip(label: Text('唯讀'))
                          : Wrap(
                              spacing: 4,
                              children: [
                                if (!user.isSubAccount) ...[
                                  IconButton(
                                    tooltip: '修改登入 Email',
                                    onPressed: _busy
                                        ? null
                                        : () => _editEmail(user),
                                    icon: const Icon(Icons.edit_outlined),
                                  ),
                                  TextButton(
                                    onPressed: _busy
                                        ? null
                                        : () =>
                                              _toggleSubAccountCapability(user),
                                    child: Text(
                                      user.subAccountEnabled
                                          ? '關閉子帳號功能'
                                          : '啟用子帳號功能',
                                    ),
                                  ),
                                  TextButton(
                                    onPressed: _busy
                                        ? null
                                        : () => _toggleUser(user),
                                    child: Text(user.isEnabled ? '停用' : '重新啟用'),
                                  ),
                                ],
                                TextButton(
                                  onPressed: _busy
                                      ? null
                                      : () => _deleteUser(user),
                                  child: Text(
                                    '刪除',
                                    style: TextStyle(
                                      color: Theme.of(
                                        context,
                                      ).colorScheme.error,
                                    ),
                                  ),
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
    final nameController = TextEditingController();
    final customName = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('建立 Truck'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('系統會自動產生 Truck UUID 與 displayId，並建立 cam01 至 cam08。'),
            const SizedBox(height: 12),
            TextField(
              controller: nameController,
              decoration: const InputDecoration(
                labelText: '自訂名稱（選填，例如：台北一號巡邏車）',
              ),
              maxLength: 64,
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, nameController.text.trim()),
            child: const Text('建立'),
          ),
        ],
      ),
    );
    nameController.dispose();
    if (customName == null) return;
    await _run(
      () => widget.apiClient.createManagedTruck(customName: customName),
    );
  }

  Future<void> _editCustomName(ManagedTruck truck) async {
    final controller = TextEditingController(text: truck.customName);
    final updated = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('修改自訂名稱（Truck-${truck.displayId}）'),
        content: TextField(
          controller: controller,
          autofocus: true,
          maxLength: 64,
          decoration: const InputDecoration(labelText: '自訂名稱（留空則顯示 Truck 序號）'),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, controller.text.trim()),
            child: const Text('儲存'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (updated == null) return;
    await _run(
      () => widget.apiClient.updateTruckCustomName(truck.truckId, updated),
    );
  }

  Future<void> _deleteTruck(ManagedTruck truck) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(truck.isDeleting ? '重試刪除 Truck？' : '永久刪除 Truck？'),
        content: Text(
          '刪除 ${truck.displayLabel} 將立即封鎖所有觀看與車機憑證，並立即刪除伺服器端本地與雲端所有錄影檔（不適用 7 天保留期）。此操作無法復原。',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(truck.isDeleting ? '重試刪除' : '確認刪除'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    await _run(() => widget.apiClient.deleteManagedTruck(truck.truckId));
  }

  Future<void> _revokeCredential(ManagedTruck truck) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('撤銷車機正式憑證？'),
        content: Text('撤銷後 ${truck.displayLabel} 的車機將立即無法連線、上傳 GPS 或推流。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('確認撤銷'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    await _run(() => widget.apiClient.revokeDeviceCredential(truck.truckId));
  }

  Future<void> _generateInstaller(ManagedTruck truck) async {
    var revokeExisting = false;
    if (truck.deviceRegistered) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('重新產生車機安裝套件？'),
          content: Text(
            '${truck.displayLabel} 目前已有啟用中的車機正式憑證。重新產生套件將會撤銷舊憑證並簽發新的 24 小時一次性註冊憑證。',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('撤銷舊憑證並產生'),
            ),
          ],
        ),
      );
      if (confirmed != true) return;
      revokeExisting = true;
    }
    await _run(() async {
      final bytes = await widget.apiClient.downloadInstallerPackage(
        truck.truckId,
        revokeExistingCredential: revokeExisting,
      );
      final filename = 'truck-${truck.displayId}-installer.tar.gz';
      final saved = saveFileInBrowser(bytes, filename, 'application/gzip');
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              saved
                  ? '已下載 $filename（${bytes.length} bytes）'
                  : '已產生 $filename（${bytes.length} bytes）',
            ),
          ),
        );
      }
    });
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
                                label: Text(
                                  truck.isDeleting
                                      ? '刪除失敗（待重試）'
                                      : (truck.isEnabled ? '啟用中' : '已停用'),
                                ),
                              ),
                              Chip(
                                label: Text(
                                  truck.deviceRegistered
                                      ? (truck.deviceOnline
                                            ? '車機已註冊・在線'
                                            : '車機已註冊・離線')
                                      : '車機未註冊',
                                ),
                              ),
                              if (!truck.isDeleting) ...[
                                TextButton(
                                  onPressed: _busy
                                      ? null
                                      : () => _editCustomName(truck),
                                  child: const Text('編輯名稱'),
                                ),
                                TextButton(
                                  onPressed: _busy
                                      ? null
                                      : () => _toggleTruck(truck),
                                  child: Text(truck.isEnabled ? '停用' : '重新啟用'),
                                ),
                                TextButton(
                                  onPressed: _busy
                                      ? null
                                      : () => _generateInstaller(truck),
                                  child: const Text('產生安裝套件'),
                                ),
                                if (truck.deviceRegistered)
                                  TextButton(
                                    onPressed: _busy
                                        ? null
                                        : () => _revokeCredential(truck),
                                    child: const Text('撤銷憑證'),
                                  ),
                              ],
                              TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _deleteTruck(truck),
                                child: Text(
                                  truck.isDeleting ? '重試刪除' : '刪除',
                                  style: TextStyle(
                                    color: Theme.of(context).colorScheme.error,
                                  ),
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 4),
                          SelectableText(
                            'UUID: ${truck.truckId}',
                            style: TextStyle(
                              fontSize: 12,
                              color: Theme.of(
                                context,
                              ).colorScheme.onSurfaceVariant,
                            ),
                          ),
                          if (truck.deleteError.isNotEmpty)
                            Padding(
                              padding: const EdgeInsets.only(top: 4),
                              child: Text(
                                '刪除錯誤：${truck.deleteError}',
                                style: TextStyle(
                                  color: Theme.of(context).colorScheme.error,
                                ),
                              ),
                            ),
                          const SizedBox(height: 8),
                          _TruckCameraControlPanel(
                            apiClient: widget.apiClient,
                            truck: truck,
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

class _TruckCameraControlPanel extends StatefulWidget {
  const _TruckCameraControlPanel({
    required this.apiClient,
    required this.truck,
  });

  final ApiClient apiClient;
  final ManagedTruck truck;

  @override
  State<_TruckCameraControlPanel> createState() =>
      _TruckCameraControlPanelState();
}

class _TruckCameraControlPanelState extends State<_TruckCameraControlPanel> {
  Future<List<ManagedCameraControl>>? _cameras;
  bool _busy = false;

  void _load() {
    setState(() {
      _cameras = widget.apiClient.listManagedCamerasByTruck(
        widget.truck.truckId,
      );
    });
  }

  Future<void> _update(Future<void> Function() action) async {
    setState(() => _busy = true);
    try {
      await action();
      _load();
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text('Camera 控制失敗：$error')));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _syncLabel(String syncStatus) {
    switch (syncStatus) {
      case 'synced':
        return '已同步';
      case 'pending':
        return '命令同步中';
      case 'error':
        return '車機回報異常';
      default:
        return '車機離線・命令待同步';
    }
  }

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      tilePadding: EdgeInsets.zero,
      title: const Text('Camera 獨立控制與串流路徑（cam01–cam08）'),
      onExpansionChanged: (expanded) {
        if (expanded && _cameras == null) _load();
      },
      children: [
        if (_cameras != null)
          FutureBuilder<List<ManagedCameraControl>>(
            future: _cameras,
            builder: (context, snapshot) {
              if (snapshot.connectionState != ConnectionState.done) {
                return const Padding(
                  padding: EdgeInsets.all(12),
                  child: CircularProgressIndicator(),
                );
              }
              if (snapshot.hasError) {
                return Padding(
                  padding: const EdgeInsets.all(8),
                  child: Text('載入 Camera 失敗：${snapshot.error}'),
                );
              }
              final cameras = snapshot.data ?? const [];
              return Column(
                children: cameras
                    .map(
                      (cam) => ListTile(
                        dense: true,
                        title: Wrap(
                          spacing: 8,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Text(
                              '${cam.cameraId}（${cam.name}）',
                              style: const TextStyle(
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            Chip(
                              visualDensity: VisualDensity.compact,
                              label: Text(_syncLabel(cam.syncStatus)),
                            ),
                          ],
                        ),
                        subtitle: SelectableText(
                          '推流路徑：${cam.publishMainPath} / ${cam.publishSubPath}\n'
                          '觀看 URL：${cam.whepMainUrl}\n'
                          '預期推流：${cam.desiredStreamEnabled ? '啟用' : '停止'} · 車機回報：${cam.reportedStreamState}',
                        ),
                        trailing: Wrap(
                          spacing: 8,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Text('禁止所有一般帳號觀看'),
                                Switch(
                                  value: cam.isViewBlocked,
                                  onChanged: _busy
                                      ? null
                                      : (val) => _update(
                                          () => widget.apiClient
                                              .setCameraViewBlocked(
                                                widget.truck.truckId,
                                                cam.cameraId,
                                                val,
                                              ),
                                        ),
                                ),
                              ],
                            ),
                            Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Text('車機推流'),
                                Switch(
                                  value: cam.desiredStreamEnabled,
                                  onChanged: _busy
                                      ? null
                                      : (val) => _update(
                                          () => widget.apiClient
                                              .setCameraStreamControl(
                                                widget.truck.truckId,
                                                cam.cameraId,
                                                val,
                                              ),
                                        ),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ),
                    )
                    .toList(growable: false),
              );
            },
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
    final allUsers = await widget.apiClient.listManagedUsers();
    final users = allUsers
        .where((user) => !user.isSuperUser && !user.isSubAccount)
        .toList(growable: false);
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
        final usersById = {for (final user in users) user.userId: user};
        final trucksById = {for (final truck in trucks) truck.truckId: truck};
        final userTruckLabels = authorizations
            .where((authorization) => authorization.userId == selectedUserId)
            .map((authorization) {
              final truck = trucksById[authorization.truckId];
              final displayId = authorization.displayId > 0
                  ? authorization.displayId
                  : truck?.displayId;
              return formatTruckDisplayLabel(
                displayId,
                customName: truck?.customName ?? '',
              );
            })
            .toList(growable: false);
        final truckUserLabels = authorizations
            .where((authorization) => authorization.truckId == selectedTruckId)
            .map((authorization) {
              final user = usersById[authorization.userId];
              return user != null
                  ? user.primaryDisplayName
                  : authorization.email;
            })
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
                      child: Text(user.primaryDisplayName),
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
            if (isAuthorized)
              _CameraRestrictions(
                key: ValueKey((selectedUserId, selectedTruckId)),
                api: widget.apiClient,
                user: selectedUserId,
                truck: selectedTruckId,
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

class _CameraRestrictions extends StatefulWidget {
  const _CameraRestrictions({
    super.key,
    required this.api,
    required this.user,
    required this.truck,
  });
  final ApiClient api;
  final String user;
  final String truck;
  @override
  State<_CameraRestrictions> createState() => _CameraRestrictionsState();
}

class _CameraRestrictionsState extends State<_CameraRestrictions> {
  late Future<Map<String, bool>> permissions = load();
  bool busy = false;
  Future<Map<String, bool>> load() =>
      widget.api.cameraRestrictions(widget.user, widget.truck);

  Future<void> change(String camera, bool blocked) async {
    setState(() => busy = true);
    try {
      await widget.api.restrictCamera(
        widget.user,
        widget.truck,
        camera,
        blocked,
      );
    } catch (error) {
      if (mounted)
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text('更新失敗：$error')));
    } finally {
      if (mounted)
        setState(() {
          permissions = load();
          busy = false;
        });
    }
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<Map<String, bool>>(
    future: permissions,
    builder: (context, snapshot) {
      if (snapshot.hasError)
        return TextButton(
          onPressed: () => setState(() => permissions = load()),
          child: const Text('無法載入鏡頭限制，重新載入'),
        );
      if (snapshot.connectionState != ConnectionState.done)
        return const LinearProgressIndicator();
      return Column(
        children: [
          const ListTile(title: Text('禁止主帳號與旗下子帳號觀看')),
          for (final entry in snapshot.requireData.entries)
            SwitchListTile(
              title: Text(entry.key),
              value: entry.value,
              onChanged: busy ? null : (value) => change(entry.key, value),
            ),
        ],
      );
    },
  );
}
