import '../utils/truck_display.dart';

class Truck {
  const Truck({
    required this.truckId,
    this.displayId = 0,
    required this.plateNo,
    required this.status,
  });

  final String truckId;
  final int displayId;
  final String plateNo;
  final String status;

  String get displayLabel => formatTruckDisplayLabel(displayId);

  factory Truck.fromJson(Map<String, dynamic> json) {
    return Truck(
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
      plateNo: json['plateNo'] as String? ?? '',
      status: json['status'] as String? ?? 'offline',
    );
  }
}
