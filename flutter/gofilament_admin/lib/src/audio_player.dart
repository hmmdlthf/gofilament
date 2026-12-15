import 'dart:async';

import 'package:audioplayers/audioplayers.dart' as ap;
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import 'api.dart';
import 'export.dart' show saveFile;
import 'i18n.dart';
import 'links.dart' show openLink;

/// A recording being played (see [AudioBackend]).
abstract class AudioPlayback {
  /// Fires when the recording has played to its end.
  Stream<void> get onComplete;
  Future<void> pause();
  Future<void> resume();
  Future<void> dispose();
}

/// Starts playing [bytes] of type [mime]; throws when the platform can't.
/// [AudioPlayerTile.backend] uses [playWithAudioplayers]; tests swap it so no
/// platform channel is touched.
typedef AudioBackend = Future<AudioPlayback> Function(
    Uint8List bytes, String mime);

/// Plays from memory with `audioplayers` (`BytesSource`).
Future<AudioPlayback> playWithAudioplayers(Uint8List bytes, String mime) async {
  final player = ap.AudioPlayer();
  try {
    await player.play(ap.BytesSource(bytes, mimeType: mime));
  } catch (_) {
    unawaited(player.dispose());
    rethrow;
  }
  return _AudioplayersPlayback(player);
}

/// Starts streaming the recording at an http(s) [url] of type [mime] (may be
/// empty); throws when the platform can't. [AudioPlayerTile.urlBackend] uses
/// [playUrlWithAudioplayers]; tests swap it.
typedef AudioUrlBackend = Future<AudioPlayback> Function(
    String url, String mime);

/// Streams from a URL with `audioplayers` (`UrlSource`), sending no panel
/// credentials.
Future<AudioPlayback> playUrlWithAudioplayers(String url, String mime) async {
  final player = ap.AudioPlayer();
  try {
    await player.play(ap.UrlSource(url, mimeType: mime.isEmpty ? null : mime));
  } catch (_) {
    unawaited(player.dispose());
    rethrow;
  }
  return _AudioplayersPlayback(player);
}

class _AudioplayersPlayback implements AudioPlayback {
  _AudioplayersPlayback(this._player);

  final ap.AudioPlayer _player;

  @override
  Stream<void> get onComplete => _player.onPlayerComplete;
  @override
  Future<void> pause() => _player.pause();
  @override
  Future<void> resume() => _player.resume();
  @override
  Future<void> dispose() => _player.dispose();
}

enum _State { idle, loading, playing, paused, failed }

/// Plays one recording on demand: nothing is downloaded until play is
/// pressed. [url] is a panel path (fetched with the user's session) or a
/// `data:` URI; a recording the server links to (stored at an http(s) URL)
/// is streamed from there. When the recording can't be fetched or played the tile says
/// so and offers Download; it never throws.
class AudioPlayerTile extends StatefulWidget {
  const AudioPlayerTile({
    required this.url,
    this.mime = '',
    this.label = '',
    required this.api,
    super.key,
  });

  final String url;

  /// The type the server described; the fetched Content-Type wins.
  final String mime;
  final String label;
  final AdminApi api;

  /// What plays the fetched bytes.
  static AudioBackend backend = playWithAudioplayers;

  /// What streams a recording the server links to (stored at an http(s)
  /// URL).
  static AudioUrlBackend urlBackend = playUrlWithAudioplayers;

  @override
  State<AudioPlayerTile> createState() => _AudioPlayerTileState();
}

class _AudioPlayerTileState extends State<AudioPlayerTile> {
  _State _state = _State.idle;
  AudioBytes? _audio;
  AudioPlayback? _playback;
  StreamSubscription<void>? _done;

  @override
  void dispose() {
    _stop();
    super.dispose();
  }

  void _stop() {
    _done?.cancel();
    _done = null;
    final playback = _playback;
    _playback = null;
    if (playback != null) unawaited(_quietly(playback.dispose));
  }

  static Future<void> _quietly(Future<void> Function() f) async {
    try {
      await f();
    } catch (_) {}
  }

  void _set(_State s) {
    if (mounted) setState(() => _state = s);
  }

  /// The recording's bytes: decoded from a `data:` URI, otherwise fetched
  /// once and kept for replays and Download.
  Future<AudioBytes> _bytes() async {
    final cached = _audio;
    if (cached != null) return cached;
    final AudioBytes audio;
    if (widget.url.startsWith('data:')) {
      final data = UriData.parse(widget.url);
      audio = AudioBytes(data.contentAsBytes(), data.mimeType);
    } else {
      audio = await widget.api.fetchAudio(widget.url);
    }
    return _audio = audio;
  }

  String _mimeOf(AudioBytes audio) {
    final base = audio.mime.split(';').first.trim().toLowerCase();
    if (base.startsWith('audio/')) return audio.mime;
    return widget.mime.isNotEmpty ? widget.mime : audio.mime;
  }

  Future<void> _play() async {
    final paused = _playback;
    if (_state == _State.paused && paused != null) {
      try {
        await paused.resume();
        _set(_State.playing);
      } catch (_) {
        _stop();
        _set(_State.failed);
      }
      return;
    }
    _set(_State.loading);
    try {
      final audio = await _bytes();
      final link = audio.url;
      final playback = link != null
          ? await AudioPlayerTile.urlBackend(link, widget.mime)
          : await AudioPlayerTile.backend(audio.bytes, _mimeOf(audio));
      if (!mounted) {
        unawaited(_quietly(playback.dispose));
        return;
      }
      _playback = playback;
      _done = playback.onComplete.listen((_) {
        _stop();
        _set(_State.idle);
      }, onError: (_) {
        _stop();
        _set(_State.failed);
      });
      _set(_State.playing);
    } catch (_) {
      _stop();
      _set(_State.failed);
    }
  }

  Future<void> _pause() async {
    try {
      await _playback?.pause();
      _set(_State.paused);
    } catch (_) {
      _stop();
      _set(_State.failed);
    }
  }

  Future<void> _download() async {
    final messenger = ScaffoldMessenger.maybeOf(context);
    try {
      final audio = await _bytes();
      final link = audio.url;
      if (link != null) {
        // stored elsewhere: the browser or OS downloads it from there
        if (!await openLink(link)) throw StateError('not opened');
        return;
      }
      final type = _mimeOf(audio).split(';').first.trim();
      final ext = type.startsWith('audio/') ? type.substring(6) : 'bin';
      final name = widget.label.isEmpty ? 'recording' : widget.label;
      await saveFile('$name.$ext', audio.bytes, type);
    } catch (_) {
      messenger?.showSnackBar(
          SnackBar(content: Text(tr('Could not download the recording.'))));
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final url = widget.url;
    final Widget button = switch (_state) {
      _State.loading => const SizedBox(
          width: 40,
          height: 40,
          child: Padding(
            padding: EdgeInsets.all(10),
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      _State.playing => IconButton(
          key: Key('audio-pause-$url'),
          tooltip: tr('Pause'),
          icon: const Icon(Icons.pause_circle_outline),
          onPressed: _pause,
        ),
      _ => IconButton(
          key: Key('audio-play-$url'),
          tooltip: tr('Play'),
          icon: const Icon(Icons.play_circle_outline),
          onPressed: url.isEmpty ? null : _play,
        ),
    };
    return Row(mainAxisSize: MainAxisSize.min, children: [
      button,
      if (widget.label.isNotEmpty && _state != _State.failed)
        Flexible(
          child: Text(widget.label,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodyMedium),
        ),
      if (_state == _State.failed) ...[
        Flexible(
          child: Text(tr("Can't play this recording here"),
              style: theme.textTheme.bodyMedium
                  ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
        ),
        if (url.isNotEmpty)
          TextButton(
            key: Key('audio-download-$url'),
            onPressed: _download,
            child: Text(tr('Download')),
          ),
      ],
    ]);
  }
}
