import '../utils/truck_display.dart';

class Truck {
  const Truck({
    required this.truckId,
    this.displayId = 0,
    this.customName = '',
    required this.plateNo,
    required this.status,
  });

  final String truckId;
  final int displayId;
  final String customName;
  final String plateNo;
  final String status;

  String get displayLabel =>
      formatTruckDisplayLabel(displayId, customName: customName);

  factory Truck.fromJson(Map<String, dynamic> json) {
    return Truck(
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
      customName: json['customName'] as String? ?? '',
      plateNo: json['plateNo'] as String? ?? '',
      status: json['status'] as String? ?? 'offline',
    );
  }
}
