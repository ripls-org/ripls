import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:ripls/core/extensions/l10n_extensions.dart';
import 'package:ripls/core/theme/app_colors.dart';
import 'package:ripls/presentation/screens/profile/add_email_screen.dart';
import 'package:ripls/presentation/viewmodels/add_email_view_model.dart';
import 'package:ripls/presentation/widgets/accessibility/icon_action.dart';

/// AddEmailPrompt asks a person who signed up by phone for an email (#113).
/// Without one, and without the app installed, nothing can reach them. It
/// renders nothing for everyone else, and stays away once dismissed.
class AddEmailPrompt extends ConsumerWidget {
  const AddEmailPrompt({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final show = ref.watch(addEmailPromptProvider).value ?? false;
    if (!show) return const SizedBox.shrink();

    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
      child: Semantics(
        identifier: 'add-email-prompt',
        explicitChildNodes: true,
        container: true,
        child: Container(
          padding: const EdgeInsets.fromLTRB(16, 12, 4, 4),
          decoration: BoxDecoration(
            color: AppColors.surface(context),
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: AppColors.border(context)),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              ExcludeSemantics(
                child: Icon(Icons.mail_outline,
                    color: AppColors.textSecondary(context)),
              ),
              const SizedBox(width: 12),
              Expanded(
                // Stacked, so large text wraps instead of running off a
                // narrow screen.
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      context.l10n.homeAddEmailPrompt,
                      style: TextStyle(color: AppColors.textPrimary(context)),
                    ),
                    TextButton(
                      style: TextButton.styleFrom(padding: EdgeInsets.zero),
                      onPressed: () => unawaited(AddEmailScreen.open(context)),
                      child: Text(context.l10n.homeAddEmailAction),
                    ),
                  ],
                ),
              ),
              IconAction(
                icon: Icons.close,
                iconSize: 18,
                semanticsLabel: context.l10n.homeAddEmailDismiss,
                onPressed: () => unawaited(
                  ref.read(addEmailPromptProvider.notifier).dismiss(),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
