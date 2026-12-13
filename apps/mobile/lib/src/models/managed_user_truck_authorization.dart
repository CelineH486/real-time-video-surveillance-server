class ManagedUserTruckAuthorization {
  const ManagedUserTruckAuthorization({
    required this.userId,
    required this.email,
    required this.truckId,
    this.displayId = 0,
  });

  final String userId;
  final String email;
  final String truckId;
  final int displayId;

  factory ManagedUserTruckAuthorization.fromJson(Map<String, dynamic> json) {
    return ManagedUserTruckAuthorization(
      userId: json['userId'] as String? ?? '',
      email: json['email'] as String? ?? '',
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
    );
  }
}
