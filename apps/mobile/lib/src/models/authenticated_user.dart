class AuthenticatedUser {
  const AuthenticatedUser({
    required this.userId,
    required this.email,
    required this.displayName,
    required this.accountRole,
    required this.mustChangePassword,
    this.parentUserId,
    this.isSubAccount = false,
    this.subAccountEnabled = false,
  });

  final String userId;
  final String email;
  final String displayName;
  final String accountRole;
  final bool mustChangePassword;
  final String? parentUserId;
  final bool isSubAccount;
  final bool subAccountEnabled;

  String get roleLabel {
    if (accountRole == 'super_user') return '系統管理員';
    if (isSubAccount || (parentUserId != null && parentUserId!.isNotEmpty)) {
      return '子帳號';
    }
    return '一般使用者';
  }

  AuthenticatedUser copyWith({
    String? userId,
    String? email,
    String? displayName,
    String? accountRole,
    bool? mustChangePassword,
    String? parentUserId,
    bool? isSubAccount,
    bool? subAccountEnabled,
  }) {
    return AuthenticatedUser(
      userId: userId ?? this.userId,
      email: email ?? this.email,
      displayName: displayName ?? this.displayName,
      accountRole: accountRole ?? this.accountRole,
      mustChangePassword: mustChangePassword ?? this.mustChangePassword,
      parentUserId: parentUserId ?? this.parentUserId,
      isSubAccount: isSubAccount ?? this.isSubAccount,
      subAccountEnabled: subAccountEnabled ?? this.subAccountEnabled,
    );
  }

  Map<String, dynamic> toJson() => {
    'userId': userId,
    'email': email,
    'displayName': displayName,
    'accountRole': accountRole,
    'mustChangePassword': mustChangePassword,
    'parentUserId': parentUserId,
    'isSubAccount': isSubAccount,
    'subAccountEnabled': subAccountEnabled,
  };

  factory AuthenticatedUser.fromJson(Map<String, dynamic> json) {
    final parentId = json['parentUserId'] as String?;
    return AuthenticatedUser(
      userId: json['userId'] as String? ?? json['UserID'] as String? ?? '',
      email: json['email'] as String? ?? json['Email'] as String? ?? '',
      displayName:
          json['displayName'] as String? ??
          json['DisplayName'] as String? ??
          '',
      accountRole: json['accountRole'] as String? ?? '',
      mustChangePassword: json['mustChangePassword'] as bool? ?? false,
      parentUserId: parentId,
      isSubAccount:
          json['isSubAccount'] as bool? ??
          (parentId != null && parentId.isNotEmpty),
      subAccountEnabled: json['subAccountEnabled'] as bool? ?? false,
    );
  }
}

class AuthSession {
  const AuthSession({required this.token, required this.user});

  final String token;
  final AuthenticatedUser user;

  factory AuthSession.fromJson(Map<String, dynamic> json) {
    final userJson = json['user'];
    return AuthSession(
      token: json['token'] as String? ?? '',
      user: AuthenticatedUser.fromJson(
        userJson is Map<String, dynamic> ? userJson : const {},
      ),
    );
  }
}
