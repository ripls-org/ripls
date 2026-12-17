import 'package:connectrpc/connect.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:ripls/core/errors/rpc_error_handler.dart';
import 'package:ripls/data/gen/ripls/api/user.pb.dart' show User;
import 'package:ripls/data/gen/ripls/api/user_service.pb.dart';
import 'package:ripls/data/repositories/user_repository.dart';
import 'package:ripls/presentation/viewmodels/add_email_view_model.dart';
import 'package:ripls/services/auth_state.dart';
import 'package:ripls/services/providers.dart';
import 'package:shared_preferences/shared_preferences.dart';

class _FakeUserRepository extends Fake implements UserRepository {
  String email = '';
  Exception? addError;
  Exception? getError;

  @override
  Future<GetUserResponse> get(String userId) async {
    if (getError != null) throw getError!;
    return GetUserResponse(userId: userId, email: email);
  }

  @override
  Future<String> addEmailAddress({
    required String userId,
    required String emailProofToken,
  }) async {
    if (addError != null) throw addError!;
    return email = 'pat@example.com';
  }
}

class _FakeAuth extends AuthStateNotifier {
  int refreshes = 0;
  bool refreshThrows = false;

  @override
  AuthStateData build() =>
      AuthStateData(isLoading: false, user: User(id: 'u-1', name: 'Pat'));

  @override
  Future<bool> refreshAccessToken() async {
    refreshes++;
    if (refreshThrows) throw StateError('offline');
    return true;
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late _FakeUserRepository users;
  late _FakeAuth auth;
  late ProviderContainer container;

  ProviderContainer newContainer() => ProviderContainer(overrides: [
        userRepositoryProvider.overrideWithValue(users),
        authStateProvider.overrideWith(() => auth = _FakeAuth()),
      ]);

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    users = _FakeUserRepository();
    container = newContainer();
    addTearDown(container.dispose);
    container.listen(addEmailProvider, (_, _) {});
  });

  Future<AddEmailOutcome> add() =>
      container.read(addEmailProvider.notifier).add('proof');

  group('AddEmailNotifier', () {
    test('returns the stored address and refreshes the access token', () async {
      final outcome = await add();
      expect((outcome as AddEmailSuccess).email, 'pat@example.com');
      expect(container.read(addEmailProvider), same(outcome));
      expect(auth.refreshes, 1);
    });

    test('a failed token refresh does not undo the success', () async {
      container.read(authStateProvider);
      auth.refreshThrows = true;
      expect(await add(), isA<AddEmailSuccess>());
    });

    for (final (code, matcher) in [
      (Code.alreadyExists, isA<AddEmailTaken>()),
      (Code.failedPrecondition, isA<AddEmailAlreadySet>()),
      (Code.invalidArgument, isA<AddEmailProofRejected>()),
      (Code.unavailable, isA<AddEmailError>()),
    ]) {
      test('maps ${code.name}', () async {
        users.addError = ServiceException('refused', code: code);
        expect(await add(), matcher);
      });
    }
  });

  group('addEmailPromptProvider', () {
    Future<bool> shown([ProviderContainer? c]) =>
        (c ?? container).read(addEmailPromptProvider.future);

    test('shows for an account with no email', () async {
      expect(await shown(), isTrue);
    });

    test('hides for an account with an email', () async {
      users.email = 'pat@example.com';
      expect(await shown(), isFalse);
    });

    test('hides when the profile cannot be read', () async {
      users.getError = ServiceException('down', code: Code.unavailable);
      expect(await shown(), isFalse);
    });

    test('hides once an email is added', () async {
      expect(await shown(), isTrue);
      await add();
      expect(await shown(), isFalse);
    });

    test('stays hidden after it is dismissed', () async {
      expect(await shown(), isTrue);
      await container.read(addEmailPromptProvider.notifier).dismiss();
      expect(await shown(), isFalse);

      final nextLaunch = newContainer();
      addTearDown(nextLaunch.dispose);
      expect(await shown(nextLaunch), isFalse);
    });
  });
}
