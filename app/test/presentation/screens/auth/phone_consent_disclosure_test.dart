import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:ripls/presentation/screens/auth/phone_consent_disclosure.dart';

import '../../../helpers/l10n_helpers.dart';

const _notice =
    "We'll text you a code to verify your number. Msg & data rates may apply.";

/// Stand-ins for the TERMS_URL / PRIVACY_URL dart-defines. A `flutter test`
/// run supplies no defines, so the widget takes them as parameters rather than
/// reading `Environment` — otherwise the links would always be absent here and
/// the link tests below would be vacuous (#2953).
const _testTermsUrl = 'https://example.org/terms.html';
const _testPrivacyUrl = 'https://example.org/privacy-policy.html';

Future<void> _pump(
  WidgetTester tester, {
  String? termsUrl = _testTermsUrl,
  String? privacyUrl = _testPrivacyUrl,
}) async {
  await tester.pumpWidget(
    localizedApp(
      Scaffold(
        body: PhoneConsentDisclosure(
          termsUrl: termsUrl,
          privacyUrl: privacyUrl,
        ),
      ),
    ),
  );
}

void main() {
  group('PhoneConsentDisclosure', () {
    testWidgets('says a code is coming and promises no other texts', (
      tester,
    ) async {
      await _pump(tester);
      expect(find.text(_notice), findsOneWidget);
      expect(find.textContaining('updates'), findsNothing);
      expect(find.textContaining('STOP'), findsNothing);
    });

    testWidgets('shows the Terms and Privacy links', (tester) async {
      await _pump(tester);
      expect(find.text('Terms of Service'), findsOneWidget);
      expect(find.text('Privacy Policy'), findsOneWidget);
    });

    testWidgets('omits a link the deployment has no URL for', (tester) async {
      await _pump(tester, termsUrl: '');

      // A dead link is worse than none, but the notice itself is not
      // conditional — it still has to be on the screen.
      expect(find.text('Terms of Service'), findsNothing);
      expect(find.text('Privacy Policy'), findsOneWidget);
      expect(find.text(_notice), findsOneWidget);
      // The separator only earns its place between two links.
      expect(find.text('  •  '), findsNothing);
    });

    testWidgets('drops the whole link row when neither URL is set', (
      tester,
    ) async {
      await _pump(tester, termsUrl: '', privacyUrl: '');

      expect(find.text('Terms of Service'), findsNothing);
      expect(find.text('Privacy Policy'), findsNothing);
      expect(find.text(_notice), findsOneWidget);
    });
  });
}
