import 'package:material_ui/material_ui.dart';
import 'package:ripls/core/config/environment.dart';
import 'package:ripls/core/extensions/l10n_extensions.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../widgets/accessibility/tappable.dart';

/// The notice beneath the **Send Code** button on the phone-entry step: a
/// verification text is coming, carrier rates may apply, and links to the Terms
/// of Service and Privacy Policy. The links open externally so the in-progress
/// phone-entry flow isn't lost.
///
/// The two link targets are build-time config (#2953). A deployment that
/// supplies neither renders the text without links.
///
/// Extracted from `PhoneAuthScreen` to keep that file under the dart-size limit.
class PhoneConsentDisclosure extends StatelessWidget {
  const PhoneConsentDisclosure({super.key, String? termsUrl, String? privacyUrl})
      : _termsUrl = termsUrl,
        _privacyUrl = privacyUrl;

  final String? _termsUrl;
  final String? _privacyUrl;

  /// Where the Terms link points. Falls back to this build's `TERMS_URL`
  /// dart-define; empty means no link.
  String get termsUrl => _termsUrl ?? Environment.termsUrl;

  /// Where the Privacy link points. Falls back to this build's `PRIVACY_URL`
  /// dart-define; empty means no link.
  String get privacyUrl => _privacyUrl ?? Environment.privacyUrl;

  @override
  Widget build(BuildContext context) {
    final mutedStyle = Theme.of(context).textTheme.bodySmall?.copyWith(
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        );
    final linkStyle = mutedStyle?.copyWith(
      decoration: TextDecoration.underline,
    );

    // Skip a link this build has no URL for rather than rendering one that
    // goes nowhere; the separator only earns its place between two links.
    final links = <Widget>[
      if (termsUrl.isNotEmpty)
        Tappable(
          semanticsLabel: context.l10n.settingsTerms,
          isLink: true,
          semanticsIdentifier: 'consent-terms-link',
          onTap: () => _open(termsUrl),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 2),
            child: Text(context.l10n.settingsTerms, style: linkStyle),
          ),
        ),
      if (privacyUrl.isNotEmpty)
        Tappable(
          semanticsLabel: context.l10n.settingsPrivacyPolicy,
          isLink: true,
          semanticsIdentifier: 'consent-privacy-link',
          onTap: () => _open(privacyUrl),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 2),
            child: Text(
              context.l10n.settingsPrivacyPolicy,
              style: linkStyle,
            ),
          ),
        ),
    ];

    return Column(
      children: [
        Text(
          context.l10n.phoneAuthConsent,
          style: mutedStyle,
          textAlign: TextAlign.center,
        ),
        if (links.isNotEmpty) ...[
          const SizedBox(height: 8),
          Wrap(
            alignment: WrapAlignment.center,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              links.first,
              if (links.length == 2) ...[
                Text('  •  ', style: mutedStyle),
                links.last,
              ],
            ],
          ),
        ],
      ],
    );
  }

  /// Opens a legal page externally / in a new browser tab so the in-progress
  /// phone-entry flow isn't lost.
  void _open(String url) {
    launchUrl(Uri.parse(url), mode: LaunchMode.externalApplication);
  }
}
