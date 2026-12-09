class ManagedUser {
  const ManagedUser({
    required this.userId,
    required this.email,
    required this.displayName,
    required this.status,
  });

  final String userId;
  final String email;
  final String displayName;
  final String status;

  bool get isEnabled => status == 'active';

  factory ManagedUser.fromJson(Map<String, dynamic> json) {
    return ManagedUser(
      userId: json['userId'] as String? ?? '',
      email: json['email'] as String? ?? '',
      displayName: json['displayName'] as String? ?? '',
      status: json['status'] as String? ?? 'disabled',
    );
  }
}
