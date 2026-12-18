class ManagedCameraControl {
  const ManagedCameraControl({
    required this.truckId,
    required this.cameraId,
    required this.name,
    required this.status,
    required this.isViewBlocked,
    required this.desiredStreamEnabled,
    required this.reportedStreamState,
    this.reportedError = '',
    this.syncStatus = 'offline_pending',
    this.publishMainPath = '',
    this.publishSubPath = '',
    this.whepMainUrl = '',
    this.whepSubUrl = '',
  });

  final String truckId;
  final String cameraId;
  final String name;
  final String status;
  final bool isViewBlocked;
  final bool desiredStreamEnabled;
  final String reportedStreamState;
  final String reportedError;
  final String syncStatus;
  final String publishMainPath;
  final String publishSubPath;
  final String whepMainUrl;
  final String whepSubUrl;

  factory ManagedCameraControl.fromJson(Map<String, dynamic> json) {
    return ManagedCameraControl(
      truckId: json['truckId'] as String? ?? '',
      cameraId: json['cameraId'] as String? ?? '',
      name: json['name'] as String? ?? '',
      status: json['status'] as String? ?? 'offline',
      isViewBlocked: json['isViewBlocked'] as bool? ?? false,
      desiredStreamEnabled: json['desiredStreamEnabled'] as bool? ?? true,
      reportedStreamState: json['reportedStreamState'] as String? ?? 'unknown',
      reportedError: json['reportedError'] as String? ?? '',
      syncStatus: json['syncStatus'] as String? ?? 'offline_pending',
      publishMainPath: json['publishMainPath'] as String? ?? '',
      publishSubPath: json['publishSubPath'] as String? ?? '',
      whepMainUrl: json['whepMainUrl'] as String? ?? '',
      whepSubUrl: json['whepSubUrl'] as String? ?? '',
    );
  }
}
