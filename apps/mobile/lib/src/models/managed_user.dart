class ManagedUser {
  const ManagedUser({
    required this.userId,
    required this.email,
    required this.displayName,
    required this.status,
    this.accountRole = 'general_user',
    this.parentUserId,
    this.parentDisplayName = '',
    this.parentEmail = '',
    this.isSubAccount = false,
    this.subAccountEnabled = false,
    this.subAccountCount = 0,
    this.subAccountLimit = 3,
  });

  final String userId;
  final String email;
  final String displayName;
  final String status;
  final String accountRole;
  final String? parentUserId;
  final String parentDisplayName;
  final String parentEmail;
  final bool isSubAccount;
  final bool subAccountEnabled;
  final int subAccountCount;
  final int subAccountLimit;

  bool get isEnabled => status == 'active';
  bool get isSuperUser => accountRole == 'super_user';
  String get primaryDisplayName =>
      displayName.trim().isNotEmpty ? displayName.trim() : email;

  String get roleLabel {
    if (isSuperUser) return '系統管理員';
    if (isSubAccount) return '子帳號';
    return '一般使用者';
  }

  factory ManagedUser.fromJson(Map<String, dynamic> json) {
    final parentId = json['parentUserId'] as String?;
    return ManagedUser(
      userId: json['userId'] as String? ?? '',
      email: json['email'] as String? ?? '',
      displayName: json['displayName'] as String? ?? '',
      status: json['status'] as String? ?? 'disabled',
      accountRole: json['accountRole'] as String? ?? 'general_user',
      parentUserId: parentId,
      parentDisplayName: json['parentDisplayName'] as String? ?? '',
      parentEmail: json['parentEmail'] as String? ?? '',
      isSubAccount:
          json['isSubAccount'] as bool? ??
          (parentId != null && parentId.isNotEmpty),
      subAccountEnabled: json['subAccountEnabled'] as bool? ?? false,
      subAccountCount: (json['subAccountCount'] as num?)?.toInt() ?? 0,
      subAccountLimit: (json['subAccountLimit'] as num?)?.toInt() ?? 3,
    );
  }
}
