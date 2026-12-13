import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'models/authenticated_user.dart';
import 'screens/admin_screen.dart';
import 'screens/camera_grid_screen.dart';
import 'screens/camera_live_screen.dart';
import 'screens/first_login_screen.dart';
import 'screens/login_screen.dart';
import 'screens/profile_screen.dart';
import 'screens/truck_select_screen.dart';
import 'screens/truck_location_screen.dart';
import 'screens/truck_location_history_screen.dart';
import 'services/api_client.dart';
import 'services/session_store.dart';
import 'widgets/admin_route_guard.dart';

class SurveillanceApp extends StatefulWidget {
  const SurveillanceApp({
    super.key,
    this.sessionStore,
    this.apiClient,
    this.initialRoute,
  });

  final SessionStore? sessionStore;
  final ApiClient? apiClient;
  final String? initialRoute;

  @override
  State<SurveillanceApp> createState() => _SurveillanceAppState();
}

class _SurveillanceAppState extends State<SurveillanceApp> {
  static const _sessionStoreTimeout = Duration(seconds: 2);

  GlobalKey<NavigatorState> _navigatorKey = GlobalKey<NavigatorState>();
  late final SessionStore _sessionStore;
  late final ApiClient _apiClient;
  late final String _initialRoute;
  bool _initializing = true;
  bool _authenticated = false;
  String _lastEmail = '';
  AuthenticatedUser? _user;

  @override
  void initState() {
    super.initState();
    _sessionStore = widget.sessionStore ?? const SecureSessionStore();
    _apiClient = widget.apiClient ?? ApiClient(onUnauthorized: _expireSession);
    _initialRoute = _resolveInitialRoute();
    unawaited(_restoreSession());
  }

  String _resolveInitialRoute() {
    final configuredRoute = widget.initialRoute;
    if (configuredRoute != null) return configuredRoute;

    final platformRoute =
        WidgetsBinding.instance.platformDispatcher.defaultRouteName;
    if (platformRoute.isNotEmpty && platformRoute != '/') return platformRoute;

    // Keep the hash-route fallback for previously shared links while Web uses
    // path URLs for direct /admin entry and refresh.
    final fragment = Uri.base.fragment;
    if (fragment.startsWith('/')) return Uri.parse(fragment).path;
    if (Uri.base.path != '/' && Uri.base.path.isNotEmpty) return Uri.base.path;
    return '/';
  }

  Future<void> _restoreSession() async {
    List<Object?> values;
    try {
      values = await Future.wait<Object?>([
        _sessionStore.readToken(),
        _sessionStore.readEmail(),
        _sessionStore.readUser(),
      ]).timeout(_sessionStoreTimeout);
    } catch (error) {
      debugPrint('Restore session storage unavailable: $error');
      values = const [null, null, null];
    }
    final token = values[0] as String?;
    _lastEmail = values[1] as String? ?? '';
    _user = values[2] as AuthenticatedUser?;
    if (token != null && token.isNotEmpty) {
      _apiClient.apiToken = token;
      _authenticated = true;
    }
    if (mounted) {
      setState(() {
        _navigatorKey = GlobalKey<NavigatorState>();
        _initializing = false;
      });
    }
  }

  Future<void> _login(String email, String password) async {
    final session = await _apiClient.login(email: email, password: password);
    try {
      await Future.wait([
        _sessionStore.writeToken(session.token),
        _sessionStore.writeEmail(email),
        _sessionStore.writeUser(session.user),
      ]).timeout(_sessionStoreTimeout);
    } catch (error) {
      debugPrint('Persist session storage unavailable: $error');
    }
    if (mounted) {
      setState(() {
        _navigatorKey = GlobalKey<NavigatorState>();
        _lastEmail = email;
        _user = session.user;
        _authenticated = true;
      });
    }
  }

  Future<void> _completeFirstLogin() async {
    final user = _user;
    if (user == null) return;
    final updated = user.copyWith(mustChangePassword: false);
    try {
      await Future.wait([
        _sessionStore.writeToken(_apiClientToken),
        _sessionStore.writeUser(updated),
      ]).timeout(_sessionStoreTimeout);
    } catch (error) {
      debugPrint('Persist session storage unavailable: $error');
    }
    if (!mounted) return;
    setState(() {
      _user = updated;
      _navigatorKey = GlobalKey<NavigatorState>();
    });
  }

  String get _apiClientToken => _apiClient.currentApiToken;

  Future<void> _updateUser(AuthenticatedUser user) async {
    _user = user;
    try {
      await _sessionStore.writeUser(user).timeout(_sessionStoreTimeout);
    } catch (error) {
      debugPrint('Persist profile unavailable: $error');
    }
    if (mounted) setState(() {});
  }

  Future<void> _logout() async {
    try {
      await _apiClient.logout();
    } finally {
      await _clearSession();
    }
  }

  void _expireSession() {
    unawaited(_clearSession());
  }

  Future<void> _clearSession() async {
    _apiClient.apiToken = '';
    try {
      await _sessionStore.deleteToken().timeout(_sessionStoreTimeout);
      await _sessionStore.deleteUser().timeout(_sessionStoreTimeout);
    } catch (error) {
      debugPrint('Clear session storage unavailable: $error');
    }
    if (!mounted) return;
    setState(() {
      _navigatorKey = GlobalKey<NavigatorState>();
      _authenticated = false;
      _user = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      key: ValueKey(
        _initializing
            ? 'initializing'
            : (_authenticated ? 'authenticated' : 'login'),
      ),
      navigatorKey: _navigatorKey,
      title: '即時影像監控',
      debugShowCheckedModeBanner: false,
      localizationsDelegates: const [
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: const [Locale('zh', 'TW'), Locale('en')],
      theme: ThemeData(
        brightness: Brightness.dark,
        colorScheme: ColorScheme.fromSeed(
          seedColor: const Color(0xFF35E6A5),
          brightness: Brightness.dark,
          surface: const Color(0xFF111820),
        ),
        scaffoldBackgroundColor: const Color(0xFF090D12),
        cardTheme: const CardThemeData(
          color: Color(0xFF111820),
          margin: EdgeInsets.zero,
        ),
        appBarTheme: const AppBarTheme(
          backgroundColor: Color(0xFF090D12),
          foregroundColor: Colors.white,
          surfaceTintColor: Colors.transparent,
        ),
        inputDecorationTheme: const InputDecorationTheme(
          border: OutlineInputBorder(),
        ),
        useMaterial3: true,
      ),
      initialRoute: _initialRoute,
      onGenerateInitialRoutes: (routeName) => [
        _routeForSettings(RouteSettings(name: routeName)),
      ],
      onGenerateRoute: _routeForSettings,
    );
  }

  Route<dynamic> _routeForSettings(RouteSettings settings) {
    if (_authenticated) return _route(settings);

    return MaterialPageRoute<void>(
      settings: settings,
      builder: (_) => _initializing
          ? const Scaffold(body: Center(child: CircularProgressIndicator()))
          : LoginScreen(
              onLogin: _login,
              initialEmail: _lastEmail,
              apiClient: _apiClient,
            ),
    );
  }

  Route<dynamic> _route(RouteSettings settings) {
    final uri = Uri.parse(settings.name ?? '/');
    final segments = uri.pathSegments;
    final displayId = settings.arguments is int
        ? settings.arguments as int
        : null;
    final user = _user;
    Widget page = TruckSelectScreen(
      apiClient: _apiClient,
      onLogout: _logout,
      accountRole: user?.accountRole ?? '',
      onOpenProfile: user?.accountRole == 'general_user'
          ? () => _navigatorKey.currentState?.pushNamed('/profile')
          : null,
    );

    if (user?.mustChangePassword == true) {
      page = FirstLoginScreen(
        apiClient: _apiClient,
        onComplete: _completeFirstLogin,
      );
    } else if (segments.length == 1 && segments[0] == 'admin') {
      page = AdminRouteGuard(
        accountRole: user?.accountRole ?? '',
        isWeb: kIsWeb,
        child: AdminScreen(
          apiClient: _apiClient,
          onLogout: _logout,
          onOpenMonitor: () =>
              _navigatorKey.currentState?.pushReplacementNamed('/'),
        ),
      );
    } else if (segments.length == 1 && segments[0] == 'profile') {
      if (user?.accountRole == 'general_user') {
        page = ProfileScreen(
          apiClient: _apiClient,
          user: user!,
          onUserUpdated: _updateUser,
          onLogout: _logout,
        );
      } else {
        page = const Scaffold(body: Center(child: Text('沒有個人資料修改權限')));
      }
    } else if (segments.length == 3 &&
        segments[0] == 'trucks' &&
        segments[2] == 'location') {
      page = TruckLocationScreen(
        apiClient: _apiClient,
        truckId: segments[1],
        displayId: displayId,
        onLogout: _logout,
      );
    } else if (segments.length == 3 &&
        segments[0] == 'trucks' &&
        segments[2] == 'location-history') {
      page = TruckLocationHistoryScreen(
        apiClient: _apiClient,
        truckId: segments[1],
        displayId: displayId,
      );
    } else if (segments.length == 3 &&
        segments[0] == 'trucks' &&
        segments[2] == 'cameras') {
      page = CameraGridScreen(
        apiClient: _apiClient,
        truckId: segments[1],
        displayId: displayId,
        onLogout: _logout,
      );
    } else if (segments.length == 4 &&
        segments[0] == 'trucks' &&
        segments[2] == 'cameras') {
      page = CameraLiveScreen(
        apiClient: _apiClient,
        truckId: segments[1],
        displayId: displayId,
        cameraId: segments[3],
        onLogout: _logout,
      );
    }
    return MaterialPageRoute(settings: settings, builder: (_) => page);
  }
}
