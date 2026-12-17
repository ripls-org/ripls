import 'package:connectrpc/connect.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:logging/logging.dart';
import 'package:ripls/core/errors/rpc_error_handler.dart';
import 'package:ripls/core/errors/user_error.dart';
import 'package:ripls/core/utils/safe_notifier.dart';
import 'package:ripls/data/repositories/home_prefs_repository.dart';
import 'package:ripls/services/providers.dart';

final _log = Logger('AddEmailViewModel');

/// Result of adding an email address to the signed-in account (#113). Widgets
/// switch on it to pick localized copy without reading RPC codes.
sealed class AddEmailOutcome {
  const AddEmailOutcome();
}

/// Nothing attempted yet.
final class AddEmailIdle extends AddEmailOutcome {
  const AddEmailIdle();
}

/// The RPC is in flight.
final class AddEmailInProgress extends AddEmailOutcome {
  const AddEmailInProgress();
}

/// The address is on the account. [email] is the form the server stored.
final class AddEmailSuccess extends AddEmailOutcome {
  final String email;
  const AddEmailSuccess(this.email);
}

/// The address belongs to another account.
final class AddEmailTaken extends AddEmailOutcome {
  const AddEmailTaken();
}

/// This account already has a different address.
final class AddEmailAlreadySet extends AddEmailOutcome {
  const AddEmailAlreadySet();
}

/// The proof expired or was refused; the person needs a new code.
final class AddEmailProofRejected extends AddEmailOutcome {
  const AddEmailProofRejected();
}

/// Anything else. The same proof can be tried again.
final class AddEmailError extends AddEmailOutcome {
  final UserError error;
  const AddEmailError(this.error);
}

/// Adds a proven email address to the signed-in account.
class AddEmailNotifier extends Notifier<AddEmailOutcome>
    with SafeNotifierMixin<AddEmailOutcome> {
  @override
  AddEmailOutcome build() => const AddEmailIdle();

  /// [emailProofToken] comes from verifying a mailed code.
  Future<AddEmailOutcome> add(String emailProofToken) async {
    if (state is AddEmailInProgress) return state;
    safeSetState(const AddEmailInProgress());

    final outcome = await _add(emailProofToken);
    safeUpdateState((_) => outcome);
    return outcome;
  }

  Future<AddEmailOutcome> _add(String emailProofToken) async {
    final repository = ref.read(userRepositoryProvider);
    final auth = ref.read(authStateProvider.notifier);
    final userId = ref.read(authStateProvider).user?.id ?? '';

    final String email;
    try {
      email = await repository.addEmailAddress(
        userId: userId,
        emailProofToken: emailProofToken,
      );
    } on ServiceException catch (e) {
      _log.info('AddEmailAddress refused: ${e.code}');
      return switch (e.code) {
        Code.alreadyExists => const AddEmailTaken(),
        Code.failedPrecondition => const AddEmailAlreadySet(),
        Code.invalidArgument => const AddEmailProofRejected(),
        _ => AddEmailError(RpcErrorHandler.classify(e)),
      };
    } catch (e, st) {
      _log.severe('AddEmailAddress failed unexpectedly', e, st);
      return AddEmailError(RpcErrorHandler.classify(e));
    }

    if (ref.mounted) ref.invalidate(addEmailPromptProvider);

    // The access token carries the email. The address is already saved, so a
    // failure here only delays that until the next refresh.
    try {
      await auth.refreshAccessToken();
    } catch (e) {
      _log.warning('token refresh after adding an email failed', e);
    }
    return AddEmailSuccess(email);
  }
}

final addEmailProvider =
    NotifierProvider.autoDispose<AddEmailNotifier, AddEmailOutcome>(
  AddEmailNotifier.new,
);

/// Whether Home should ask the signed-in person for an email: they have none,
/// and have not dismissed the prompt on this device. False while loading and
/// when the profile can't be read, since a prompt is never worth an error.
class AddEmailPromptNotifier extends AsyncNotifier<bool> {
  @override
  Future<bool> build() async {
    final userId = ref.watch(authStateProvider.select((s) => s.user?.id)) ?? '';
    if (userId.isEmpty) return false;

    final prefs = ref.read(homePrefsRepositoryProvider);
    final users = ref.read(userRepositoryProvider);
    try {
      if (await prefs.isEmailPromptDismissed(userId)) return false;
      return (await users.get(userId)).email.isEmpty;
    } catch (e) {
      _log.info('not showing the email prompt: $e');
      return false;
    }
  }

  Future<void> dismiss() async {
    final userId = ref.read(authStateProvider).user?.id ?? '';
    state = const AsyncData(false);
    if (userId.isEmpty) return;
    await ref.read(homePrefsRepositoryProvider).dismissEmailPrompt(userId);
  }
}

final addEmailPromptProvider =
    AsyncNotifierProvider<AddEmailPromptNotifier, bool>(
  AddEmailPromptNotifier.new,
);
