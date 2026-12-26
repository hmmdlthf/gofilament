import 'dart:async';

import 'package:flutter/material.dart';
import 'package:golaravel/golaravel.dart' show AppNoticeAction, AppNoticeBar;

import 'api.dart';
import 'controller.dart';
import 'i18n.dart';
import 'season.dart';

/// "28 December": the last day of a look, `2026-12-28`.
String _day(BuildContext context, String day) {
  final date = DateTime.tryParse(day);
  if (date == null) return day;
  return MaterialLocalizations.of(context).formatShortMonthDay(date);
}

/// Runs a change of the look for the whole account; a failure is told.
Future<void> _turnOff(
  BuildContext context,
  AdminController admin,
  bool off,
) async {
  final messenger = ScaffoldMessenger.maybeOf(context);
  String? problem;
  try {
    await admin.season.turnOff(off);
  } on ApiException catch (e) {
    problem = e.message;
  } catch (_) {
    problem = tr(
      'Could not reach the server. Check your connection and try again.',
    );
  }
  if (problem != null) {
    messenger?.showSnackBar(SnackBar(content: Text(problem)));
  }
}

/// Tells the user, once on each device, that the panel got a seasonal look,
/// and lets them keep, hide or turn it off. It also asks the server for
/// looks that come or go while the panel is open. Nothing is reloaded, so no
/// typing is lost.
class SeasonNotice extends StatefulWidget {
  const SeasonNotice({super.key, required this.admin});

  final AdminController admin;

  @override
  State<SeasonNotice> createState() => _SeasonNoticeState();
}

class _SeasonNoticeState extends State<SeasonNotice>
    with WidgetsBindingObserver {
  Timer? _timer;
  bool _busy = false;

  SeasonController get season => widget.admin.season;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _timer = Timer.periodic(seasonPollInterval, (_) => season.refresh());
  }

  @override
  void dispose() {
    _timer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) season.refresh();
  }

  Future<void> _off() async {
    setState(() => _busy = true);
    await _turnOff(context, widget.admin, true);
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: season,
    builder: (context, _) {
      final news = season.news;
      if (news == null) return const SizedBox.shrink();
      return AppNoticeBar(
        key: const Key('season-notice'),
        icon: Icons.auto_awesome_outlined,
        title: tr('A seasonal look for you: {name}', {'name': tr(news.name)}),
        message: tr(
          'It goes on top of your own theme until {day}. Nothing you typed is lost.',
          {'day': _day(context, news.until)},
        ),
        others: [
          if (news.canTurnOff)
            AppNoticeAction(tr('Turn off for everyone'), _busy ? null : _off),
          AppNoticeAction(tr('Hide for me'), () => season.show(false)),
        ],
        action: AppNoticeAction(
          season.waits ? tr('Show it') : tr('Keep it'),
          () => season.show(true),
        ),
      );
    },
  );
}

/// The seasonal look in the account menu, to change one's mind later. Nothing
/// while there is no look, or none the user can change.
class SeasonCard extends StatelessWidget {
  const SeasonCard({super.key, required this.admin});

  final AdminController admin;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: admin.season,
    builder: (context, _) {
      final s = admin.season.given;
      if (s == null || (s.off && !s.canTurnOff)) {
        return const SizedBox.shrink();
      }
      return Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: Card(
          clipBehavior: Clip.antiAlias,
          child: Column(
            children: [
              ListTile(
                leading: const Icon(Icons.auto_awesome_outlined),
                title: Text(tr('Seasonal look: {name}', {'name': tr(s.name)})),
                subtitle: Text(
                  tr('Until {day}', {'day': _day(context, s.until)}),
                ),
              ),
              if (!s.off)
                SwitchListTile(
                  key: const Key('season-mine'),
                  title: Text(tr('Show it to me')),
                  value: !admin.season.hidden,
                  onChanged: admin.season.show,
                ),
              if (s.canTurnOff)
                SwitchListTile(
                  key: const Key('season-everyone'),
                  title: Text(tr('Let everyone here see it')),
                  value: !s.off,
                  onChanged: (on) => _turnOff(context, admin, !on),
                ),
            ],
          ),
        ),
      );
    },
  );
}
