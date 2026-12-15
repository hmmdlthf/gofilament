import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fake_panel.dart';

AdminApi _api(FakePanel panel) => panel.api()..token = 'token-1';

void main() {
  test('record parses infolist and row', () async {
    final panel = FakePanel();
    final answer = await _api(panel).record('tickets', '1');

    expect(answer.data['subject'], 'Cannot log in');
    expect(answer.infolist.map((e) => e['type']),
        ['text', 'badge', 'audio', 'timeline']);
    expect(answer.row['update'], isTrue);
    expect(answer.row['actions'], ['assign']);
    expect(
        (answer.row['links'] as Map)['customer'], '/admin/resources/users/9');
    expect(answer.relations, isEmpty);

    // a record without an infolist answers an empty list, not null
    final plain = await _api(panel).record('items', '1');
    expect(plain.infolist, isEmpty);
    expect(plain.row, isEmpty);

    // find keeps answering just the data
    expect(
        (await _api(panel).find('tickets', '1'))['subject'], 'Cannot log in');
  });

  test('list background sends poll header', () async {
    final panel = FakePanel();
    final api = _api(panel);

    await api.list('tickets');
    expect(panel.requests.last.headers.containsKey('X-Filament-Poll'), isFalse);

    await api.list('tickets', background: true);
    expect(panel.requests.last.headers['X-Filament-Poll'], '1');
  });

  test('list reads poll and badge', () async {
    final panel = FakePanel()
      ..ticketsPoll = '15s'
      ..ticketsBadge = '4';
    final page = await _api(panel).list('tickets');
    expect(page.poll, '15s');
    expect(page.badge, '4');
    expect(page.rowMeta['1']!['display'], {'status': 'Open'});
    expect(page.rowMeta['1']!['audio'], isA<Map>());

    final plain = await _api(panel).list('items');
    expect(plain.poll, '');
    expect(plain.badge, '');
  });

  test('fetchAudio returns bytes and throws on 404', () async {
    final panel = FakePanel();
    final api = _api(panel);

    final audio = await api
        .fetchAudio('/app/api/resources/tickets/1/audio/voice?index=0');
    expect(audio.bytes, Uint8List.fromList([1, 2, 3, 4]));
    expect(audio.mime, 'audio/ogg');
    expect(panel.requests.last.headers['Authorization'], 'Bearer token-1');
    // resolved against the server origin, no second /api prefix
    expect(panel.requests.last.url.path,
        '/app/api/resources/tickets/1/audio/voice');

    await expectLater(
        api.fetchAudio('/app/api/resources/tickets/99/audio/voice?index=0'),
        throwsA(isA<ApiException>().having((e) => e.status, 'status', 404)));
  });

  test('fetchAudio follows a redirect once, without credentials', () async {
    final seen = <http.Request>[];
    final api = AdminApi(
        baseUrl: 'http://acme.test/app',
        store: MemorySessionStore(),
        client: MockClient((req) async {
          seen.add(req);
          if (req.url.path.contains('/audio/')) {
            return http.Response('', 302,
                headers: {'location': '/clips/a.ogg'});
          }
          return http.Response.bytes([9, 8], 200,
              headers: {'content-type': 'audio/ogg'});
        }))
      ..delegationToken = 'deleg-1'
      ..tenant = 'acme';
    // a relative Location resolves against the request; an absolute one is
    // used as is (here: the CDN host)
    final audio = await api.fetchAudio('/app/api/resources/t/1/audio/voice');
    expect(audio.bytes, Uint8List.fromList([9, 8]));
    expect(seen, hasLength(2));
    expect(seen.first.followRedirects, isFalse);
    expect(seen.first.headers['X-Delegation-Token'], 'deleg-1');
    expect(seen.last.url.toString(), 'http://acme.test/clips/a.ogg');
    for (final h in ['Authorization', 'X-Delegation-Token', 'X-Tenant-ID']) {
      expect(seen.last.headers.containsKey(h), isFalse, reason: h);
    }

    seen.clear();
    final other = AdminApi(
        baseUrl: 'http://acme.test/app',
        store: MemorySessionStore(),
        client: MockClient((req) async {
          seen.add(req);
          if (req.url.path.contains('/audio/')) {
            return http.Response('', 302,
                headers: {'location': 'https://cdn.example.com/b.ogg'});
          }
          return http.Response('gone', 401);
        }))
      ..token = 'token-1';
    await expectLater(other.fetchAudio('/app/api/resources/t/1/audio/voice'),
        throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
    expect(seen.last.url.host, 'cdn.example.com');
    expect(seen.last.headers.containsKey('Authorization'), isFalse);
    // the CDN's 401 is not the panel's: the session stays signed in
    expect(other.token, 'token-1');
  });
}
