import '../utils/truck_display.dart';

class ManagedTruck {
  const ManagedTruck({
    required this.truckId,
    this.displayId = 0,
    this.customName = '',
    this.plateNo = '',
    required this.status,
    required this.isEnabled,
    this.lifecycleState = 'active',
    this.deleteError = '',
    this.deviceRegistered = false,
    this.deviceOnline = false,
  });

  final String truckId;
  final int displayId;
  final String customName;
  final String plateNo;
  final String status;
  final bool isEnabled;
  final String lifecycleState;
  final String deleteError;
  final bool deviceRegistered;
  final bool deviceOnline;

  bool get isDeleting => lifecycleState == 'deleting';

  String get displayLabel =>
      formatTruckDisplayLabel(displayId, customName: customName);

  factory ManagedTruck.fromJson(Map<String, dynamic> json) {
    return ManagedTruck(
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
      customName: json['customName'] as String? ?? '',
      plateNo: json['plateNo'] as String? ?? '',
      status: json['status'] as String? ?? 'offline',
      isEnabled: json['isEnabled'] as bool? ?? false,
      lifecycleState: json['lifecycleState'] as String? ?? 'active',
      deleteError: json['deleteError'] as String? ?? '',
      deviceRegistered: json['deviceRegistered'] as bool? ?? false,
      deviceOnline: json['deviceOnline'] as bool? ?? false,
    );
  }
}
