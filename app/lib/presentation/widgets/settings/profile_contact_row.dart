import 'package:material_ui/material_ui.dart';
import 'package:ripls/core/theme/app_colors.dart';
import 'package:ripls/presentation/widgets/accessibility/tappable.dart';

/// ProfileContactRow shows one way to reach or sign in to the account: the
/// phone number or email address with a check when there is one, otherwise an
/// invitation to add it.
class ProfileContactRow extends StatelessWidget {
  final IconData icon;

  /// Label when the account has a [value], e.g. "Phone number".
  final String label;

  /// Label when it has none, e.g. "Add phone number".
  final String addLabel;

  /// The number or address; null or empty when none is set.
  final String? value;

  /// Opens the flow to add or change it. Null when there is nothing to do.
  final VoidCallback? onTap;

  final String semanticsIdentifier;

  const ProfileContactRow({
    super.key,
    required this.icon,
    required this.label,
    required this.addLabel,
    required this.value,
    required this.onTap,
    required this.semanticsIdentifier,
  });

  @override
  Widget build(BuildContext context) {
    final current = value ?? '';
    final isSet = current.isNotEmpty;
    final title = isSet ? label : addLabel;
    return Tappable(
      semanticsLabel: isSet ? '$title, $current' : title,
      semanticsIdentifier: semanticsIdentifier,
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
        decoration: BoxDecoration(
          color: AppColors.surface(context),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: AppColors.border(context)),
        ),
        child: Row(
          children: [
            Icon(icon, color: AppColors.textSecondary(context)),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: TextStyle(color: AppColors.textPrimary(context)),
                  ),
                  if (isSet) ...[
                    const SizedBox(height: 2),
                    Text(
                      current,
                      style: TextStyle(
                        color: AppColors.textSecondary(context),
                        fontSize: 13,
                      ),
                    ),
                  ],
                ],
              ),
            ),
            if (isSet)
              Icon(Icons.check_circle,
                  color: AppColors.primary(context), size: 20)
            else
              Icon(Icons.chevron_right, color: AppColors.textTertiary(context)),
          ],
        ),
      ),
    );
  }
}
