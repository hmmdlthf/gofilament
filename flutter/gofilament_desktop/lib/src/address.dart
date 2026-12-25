/// The panel's address from what someone typed: `shop.example.com`,
/// `https://shop.example.com/app/orders`. Only the host counts; https unless
/// the host is this computer. Null when it is no address.
Uri? panelAddress(String typed, String panelPath) {
  var s = typed.trim();
  if (s.isEmpty || s.contains(RegExp(r'\s'))) return null;
  if (!s.contains('://')) s = '//$s';
  final u = Uri.tryParse(s);
  if (u == null || u.host.isEmpty || u.userInfo.isNotEmpty) return null;
  if (u.hasScheme && u.scheme != 'http' && u.scheme != 'https') return null;
  final host = u.host.toLowerCase();
  final here = host == 'localhost' ||
      host.endsWith('.localhost') ||
      host == '127.0.0.1';
  if (!here && !host.contains('.')) return null;
  return Uri(
    // a password must not travel in the open
    scheme: here ? (u.hasScheme ? u.scheme : 'http') : 'https',
    host: host,
    port: u.hasPort ? u.port : null,
    path: panelPath,
  );
}
