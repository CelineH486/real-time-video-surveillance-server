class AuthenticatedUser {
  const AuthenticatedUser({
    required this.userId,
    required this.email,
    required this.displayName,
    required this.accountRole,
    required this.mustChangePassword,
  });

  final String userId;
  final String email;
  final String displayName;
  final String accountRole;
  final bool mustChangePassword;

  AuthenticatedUser copyWith({
    String? userId,
    String? email,
    String? displayName,
    String? accountRole,
    bool? mustChangePassword,
  }) {
    return AuthenticatedUser(
      userId: userId ?? this.userId,
      email: email ?? this.email,
      displayName: displayName ?? this.displayName,
      accountRole: accountRole ?? this.accountRole,
      mustChangePassword: mustChangePassword ?? this.mustChangePassword,
    );
  }

  Map<String, dynamic> toJson() => {
    'userId': userId,
    'email': email,
    'displayName': displayName,
    'accountRole': accountRole,
    'mustChangePassword': mustChangePassword,
  };

  factory AuthenticatedUser.fromJson(Map<String, dynamic> json) {
    return AuthenticatedUser(
      userId: json['userId'] as String? ?? json['UserID'] as String? ?? '',
      email: json['email'] as String? ?? json['Email'] as String? ?? '',
      displayName:
          json['displayName'] as String? ??
          json['DisplayName'] as String? ??
          '',
      accountRole: json['accountRole'] as String? ?? '',
      mustChangePassword: json['mustChangePassword'] as bool? ?? false,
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
