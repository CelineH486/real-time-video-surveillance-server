import 'dart:convert';

String buildWhepAuthorizationHeader(String userId, String token) {
  final credentials = base64Encode(utf8.encode('$userId:$token'));
  return 'Basic $credentials';
}
