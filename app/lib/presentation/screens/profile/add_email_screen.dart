import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:ripls/core/extensions/l10n_extensions.dart';
import 'package:ripls/core/theme/app_colors.dart';
import 'package:ripls/core/utils/navigation_helpers.dart';
import 'package:ripls/core/utils/toast_helper.dart';
import 'package:ripls/presentation/screens/auth/email_auth_screen.dart';
import 'package:ripls/presentation/widgets/accessibility/semantic_announcer.dart';
import 'package:ripls/presentation/widgets/adaptive/content_column.dart';
import 'package:ripls/presentation/widgets/keyboard_dismiss_wrapper.dart';

/// Adds an email address to the signed-in account (#113): the email-code flow
/// in attach mode. Pops with the address once it is saved.
class AddEmailScreen extends StatelessWidget {
  const AddEmailScreen({super.key});

  /// Opens the screen. Completes with the added address, or null if the person
  /// backed out.
  static Future<String?> open(BuildContext context) {
    return NavigationHelpers.pushWithSlide<String>(
      context: context,
      screen: const AddEmailScreen(),
      routeName: 'add_email',
    );
  }

  void _onAttached(BuildContext context, String email) {
    final message = context.l10n.addEmailSuccess;
    ToastHelper.showSuccess(context, message);
    unawaited(SemanticAnnouncer.announce(context, message));
    Navigator.of(context).pop(email);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.addEmailTitle)),
      body: Semantics(
        identifier: 'add-email-screen',
        explicitChildNodes: true,
        container: true,
        child: KeyboardDismissWrapper(
          child: SafeArea(
            child: SingleChildScrollView(
              padding: const EdgeInsets.all(24),
              child: ContentColumn(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      context.l10n.addEmailSubtitle,
                      style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                            color: AppColors.textSecondary(context),
                          ),
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 24),
                    EmailAuthScreen.attach(
                      onAttached: (email) => _onAttached(context, email),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
