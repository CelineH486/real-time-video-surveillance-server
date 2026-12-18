String formatTruckDisplayLabel(int? displayId, {String customName = ''}) {
  final base = (displayId != null && displayId > 0)
      ? 'Truck-$displayId'
      : 'Truck';
  final trimmed = customName.trim();
  if (trimmed.isNotEmpty) {
    return '$trimmed（$base）';
  }
  return base;
}
