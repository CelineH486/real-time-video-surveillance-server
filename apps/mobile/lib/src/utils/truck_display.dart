String formatTruckDisplayLabel(int? displayId) {
  if (displayId != null && displayId > 0) {
    return 'Truck-$displayId';
  }
  return 'Truck';
}
