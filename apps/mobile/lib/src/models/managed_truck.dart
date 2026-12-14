import '../utils/truck_display.dart';

class ManagedTruck {
  const ManagedTruck({
    required this.truckId,
    this.displayId = 0,
    this.plateNo = '',
    required this.status,
    required this.isEnabled,
  });

  final String truckId;
  final int displayId;
  final String plateNo;
  final String status;
  final bool isEnabled;

  String get displayLabel => formatTruckDisplayLabel(displayId);

  factory ManagedTruck.fromJson(Map<String, dynamic> json) {
    return ManagedTruck(
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
      plateNo: json['plateNo'] as String? ?? '',
      status: json['status'] as String? ?? 'offline',
      isEnabled: json['isEnabled'] as bool? ?? false,
    );
  }
}
