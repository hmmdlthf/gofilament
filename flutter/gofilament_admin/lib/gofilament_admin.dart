/// Schema-driven admin client for GoFilament panels.
///
/// ```dart
/// import 'package:flutter/material.dart';
/// import 'package:gofilament_admin/gofilament_admin.dart';
///
/// void main() => runApp(const GoFilamentAdmin());
/// ```
library;

/// For app pages that work without the server (Go: Panel.Offline).
export 'package:golaravel/golaravel.dart'
    show
        OfflineStore,
        OfflineAnswer,
        OfflineAnswers,
        MemoryOfflineStore,
        Mirror,
        Outbox,
        OutboxEntry,
        OutboxFailure,
        OutboxReport,
        connectionRestored;

export 'src/account.dart';
export 'src/ai_apps_screen.dart';
export 'src/settings.dart';
export 'src/api.dart';
export 'src/audio_player.dart';
export 'src/delegation.dart' show DelegationBanner;
export 'src/board.dart';
export 'src/browser_tabs.dart' show AdminTabScope, RefreshOnReturn;
export 'src/cells.dart';
export 'src/color_input.dart';
export 'src/components.dart';
export 'src/app.dart';
export 'src/controller.dart';
export 'src/dashboard.dart';
export 'src/dashboard_widgets.dart';
export 'src/export.dart' show TableExport, saveFile, adminSaveFile;
export 'src/files.dart';
export 'src/format.dart';
export 'src/generated_support.dart';
export 'src/links.dart';
export 'src/i18n.dart';
export 'src/icons.dart';
export 'src/infolist_entries.dart' show infolistEntry, infolistGrid;
export 'src/login.dart';
export 'src/notifications.dart';
export 'src/offline_banner.dart' show OfflineBanner;
export 'src/print_studio_page.dart';
export 'src/printing/link.dart';
export 'src/printing/printers_page.dart' show PrintersPage, traySpoolDownload;
export 'src/printing/printing.dart';
export 'src/printing/roll.dart';
export 'src/printing/trayspool.dart';
export 'src/record_view.dart';
export 'src/relations.dart';
export 'src/resource_form.dart';
export 'src/resource_list.dart';
export 'src/signature.dart' show InkController, InkPad;
export 'src/responsive.dart';
export 'src/roles_screen.dart';
export 'src/tenant_features_admin_screen.dart';
export 'src/tenant_settings_screen.dart';
export 'src/season.dart';
export 'src/season_notice.dart';
export 'src/session_store.dart';
export 'src/setup_checklist.dart';
export 'src/shell.dart';
export 'src/sign_in_options.dart';
export 'src/sorter_page.dart';
export 'src/storefront_layout.dart';
export 'src/theme.dart';
export 'src/topbar_meter.dart';
export 'src/workflow_map.dart';
