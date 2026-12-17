import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:ripls/l10n/app_localizations.dart';
import 'package:ripls/l10n/localization_delegates.dart';
import 'package:ripls/presentation/screens/profile/add_email_screen.dart';
import 'package:ripls/presentation/viewmodels/add_email_view_model.dart';
import 'package:ripls/presentation/widgets/home/add_email_prompt.dart';

class _FakePrompt extends AddEmailPromptNotifier {
  _FakePrompt(this.show);

  final bool show;

  @override
  Future<bool> build() async => show;

  @override
  Future<void> dismiss() async => state = const AsyncData(false);
}

void main() {
  const text = 'Add an email so we can reach you';

  Future<void> pump(WidgetTester tester, {required bool show}) async {
    await tester.pumpWidget(ProviderScope(
      overrides: [addEmailPromptProvider.overrideWith(() => _FakePrompt(show))],
      child: MaterialApp(
        localizationsDelegates: appLocalizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: const Scaffold(body: AddEmailPrompt()),
      ),
    ));
    await tester.pumpAndSettle();
  }

  testWidgets('renders nothing when there is nothing to ask', (tester) async {
    await pump(tester, show: false);
    expect(find.text(text), findsNothing);
  });

  testWidgets('opens the add-email screen', (tester) async {
    await pump(tester, show: true);
    await tester.tap(find.text('Add email'));
    await tester.pumpAndSettle();
    expect(find.byType(AddEmailScreen), findsOneWidget);
  });

  testWidgets('can be dismissed, by its accessible name', (tester) async {
    await pump(tester, show: true);
    expect(find.text(text), findsOneWidget);
    await tester.tap(find.byTooltip('Dismiss'));
    await tester.pumpAndSettle();
    expect(find.text(text), findsNothing);
  });

  testWidgets('fits a narrow screen at a large text size', (tester) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1.0;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await pump(tester, show: true);
    expect(tester.takeException(), isNull);
  });
}
