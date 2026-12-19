import '../utils/truck_display.dart';

class SubAccountCameraOption {
  const SubAccountCameraOption({
    required this.cameraId,
    required this.name,
    required this.isViewBlocked,
    required this.granted,
  });

  final String cameraId;
  final String name;
  final bool isViewBlocked;
  final bool granted;

  factory SubAccountCameraOption.fromJson(Map<String, dynamic> json) {
    return SubAccountCameraOption(
      cameraId: json['cameraId'] as String? ?? '',
      name: json['name'] as String? ?? '',
      isViewBlocked: json['isViewBlocked'] as bool? ?? false,
      granted: json['granted'] as bool? ?? false,
    );
  }
}

class SubAccountTruckPermissionGroup {
  const SubAccountTruckPermissionGroup({
    required this.truckId,
    required this.displayId,
    this.customName = '',
    required this.cameras,
  });

  final String truckId;
  final int displayId;
  final String customName;
  final List<SubAccountCameraOption> cameras;

  String get displayLabel =>
      formatTruckDisplayLabel(displayId, customName: customName);

  factory SubAccountTruckPermissionGroup.fromJson(Map<String, dynamic> json) {
    final rows = json['cameras'] as List<dynamic>? ?? const [];
    return SubAccountTruckPermissionGroup(
      truckId: json['truckId'] as String? ?? '',
      displayId: (json['displayId'] as num?)?.toInt() ?? 0,
      customName: json['customName'] as String? ?? '',
      cameras: rows
          .map(
            (row) =>
                SubAccountCameraOption.fromJson(row as Map<String, dynamic>),
          )
          .toList(growable: false),
    );
  }
}
