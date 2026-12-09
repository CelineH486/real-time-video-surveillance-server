import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../models/authenticated_user.dart';

abstract interface class SessionStore {
  Future<String?> readToken();
  Future<void> writeToken(String token);
  Future<void> deleteToken();
  Future<String?> readEmail();
  Future<void> writeEmail(String email);
  Future<AuthenticatedUser?> readUser();
  Future<void> writeUser(AuthenticatedUser user);
  Future<void> deleteUser();
}

class SecureSessionStore implements SessionStore {
  const SecureSessionStore();

  static const _storage = FlutterSecureStorage();
  static const _tokenKey = 'surveillance_api_token';
  static const _emailKey = 'surveillance_login_email';
  static const _userKey = 'surveillance_authenticated_user';

  @override
  Future<String?> readToken() => _storage.read(key: _tokenKey);

  @override
  Future<void> writeToken(String token) =>
      _storage.write(key: _tokenKey, value: token);

  @override
  Future<void> deleteToken() => _storage.delete(key: _tokenKey);

  @override
  Future<String?> readEmail() => _storage.read(key: _emailKey);

  @override
  Future<void> writeEmail(String email) =>
      _storage.write(key: _emailKey, value: email);

  @override
  Future<AuthenticatedUser?> readUser() async {
    final value = await _storage.read(key: _userKey);
    if (value == null || value.isEmpty) return null;
    return AuthenticatedUser.fromJson(
      jsonDecode(value) as Map<String, dynamic>,
    );
  }

  @override
  Future<void> writeUser(AuthenticatedUser user) =>
      _storage.write(key: _userKey, value: jsonEncode(user.toJson()));

  @override
  Future<void> deleteUser() => _storage.delete(key: _userKey);
}
