import 'package:flutter/material.dart';

/// Unified color palette extracted from https://smartflow-cam.web.app/theme.css
class AppTheme {
  AppTheme._();

  static const Color bg = Color(0xFFEDF2F6);
  static const Color surface = Color(0xFFFFFFFF);
  static const Color ink = Color(0xFF152F43);
  static const Color muted = Color(0xFF4E6374);
  static const Color line = Color(0xFFC7D4DE);
  static const Color subtleLine = Color(0xFFE0E7ED);
  static const Color primaryBlue = Color(0xFF135B96);
  static const Color primaryHover = Color(0xFF094978);
  static const Color focusBlue = Color(0xFF187AC0);
  static const Color paleBlue = Color(0xFFE5EFF7);
  static const Color stageDark = Color(0xFF0B1B28);
  static const Color deckDark = Color(0xFF152E43);
  static const Color warning = Color(0xFF815517);
  static const Color alert = Color(0xFF983B35);

  static ThemeData build() {
    const colorScheme = ColorScheme.light(
      primary: primaryBlue,
      onPrimary: Colors.white,
      primaryContainer: paleBlue,
      onPrimaryContainer: ink,
      secondary: focusBlue,
      onSecondary: Colors.white,
      surface: surface,
      onSurface: ink,
      onSurfaceVariant: muted,
      outline: line,
      outlineVariant: subtleLine,
      error: alert,
      onError: Colors.white,
    );

    return ThemeData(
      brightness: Brightness.light,
      colorScheme: colorScheme,
      scaffoldBackgroundColor: bg,
      cardTheme: CardThemeData(
        color: surface,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(10),
          side: const BorderSide(color: line),
        ),
      ),
      appBarTheme: const AppBarTheme(
        backgroundColor: surface,
        foregroundColor: ink,
        surfaceTintColor: Colors.transparent,
        elevation: 0,
      ),
      tabBarTheme: const TabBarThemeData(
        labelColor: primaryBlue,
        unselectedLabelColor: muted,
        indicatorColor: primaryBlue,
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: surface,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(6),
          borderSide: const BorderSide(color: line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(6),
          borderSide: const BorderSide(color: line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(6),
          borderSide: const BorderSide(color: focusBlue, width: 2),
        ),
      ),
      useMaterial3: true,
    );
  }
}
