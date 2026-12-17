import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:ripls/core/errors/user_error.dart';
import 'package:ripls/l10n/app_localizations.dart';
import 'package:ripls/l10n/localization_delegates.dart';
import 'package:ripls/presentation/screens/profile/add_email_screen.dart';
import 'package:ripls/presentation/viewmodels/add_email_view_model.dart';
import 'package:ripls/services/auth_service.dart';
import 'package:ripls/services/providers.dart';

/// Accepts any code, once, as the server does.
class _FakeAuthService extends Fake implements AuthService {
  int verifications = 0;

  @override
  Future<EmailCodeResult> requestEmailCode({
    required String email,
    bool requireExistingAccount = false,
  }) async =>
      EmailCodeResult(success: true);

  @override
  Future<EmailProofResult> verifyEmailCode({
    required String email,
    required String code,
  }) async {
    verifications++;
    return EmailProofResult(success: true, emailProofToken: 'proof');
  }
}

class _ScriptedAddEmail extends AddEmailNotifier {
  _ScriptedAddEmail(this.outcomes);

  final List<AddEmailOutcome> outcomes;

  @override
  Future<AddEmailOutcome> add(String emailProofToken) async =>
      outcomes.removeAt(0);
}

void main() {
  late _FakeAuthService authService;
  String? popped;

  Future<void> openAndVerify(
    WidgetTester tester,
    List<AddEmailOutcome> outcomes,
  ) async {
    authService = _FakeAuthService();
    popped = null;
    await tester.pumpWidget(ProviderScope(
      overrides: [
        authServiceProvider.overrideWithValue(authService),
        addEmailProvider.overrideWith(() => _ScriptedAddEmail(outcomes)),
      ],
      child: MaterialApp(
        localizationsDelegates: appLocalizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: Builder(
            builder: (context) => TextButton(
              onPressed: () async =>
                  popped = await AddEmailScreen.open(context),
              child: const Text('open'),
            ),
          ),
        ),
      ),
    ));
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'pat@example.com');
    await tester.pump();
    await tester.tap(find.text('Email me a code'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), '123456');
    await tester.pump();
    await tester.tap(find.text('Verify'));
    await tester.pumpAndSettle();
  }

  testWidgets('address, code, done: no name step, and it returns the address',
      (tester) async {
    await openAndVerify(tester, [const AddEmailSuccess('pat@example.com')]);
    expect(find.byType(AddEmailScreen), findsNothing);
    expect(popped, 'pat@example.com');
    expect(find.text('Email added'), findsOneWidget);
  });

  testWidgets('says so when the address is on another account', (tester) async {
    await openAndVerify(tester, [const AddEmailTaken()]);
    expect(find.textContaining('already on another account'), findsOneWidget);
    expect(find.text('Use a different email'), findsOneWidget);
  });

  testWidgets('trying again after a failure does not spend a second code',
      (tester) async {
    await openAndVerify(tester, [
      AddEmailError(UserError.generic(fallback: 'down')),
      const AddEmailSuccess('pat@example.com'),
    ]);
    expect(find.byType(AddEmailScreen), findsOneWidget);

    await tester.tap(find.text('Verify'));
    await tester.pumpAndSettle();
    expect(popped, 'pat@example.com');
    expect(authService.verifications, 1);
  });
}
