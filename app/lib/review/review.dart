import 'package:flutter/foundation.dart';
import 'package:ol1n_liveops/ol1n_liveops.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// App id in StoreMetrics `apps.yaml` (also the deep link slug).
const kLiveOpsApp = 'pravdomer';

/// Numeric App Store id (`apple_id` in `apps.yaml`), for the store page on
/// iOS. Override with `--dart-define=APP_STORE_ID=…`.
const kAppStoreId = String.fromEnvironment(
  'APP_STORE_ID',
  defaultValue: '6835690010',
);

/// The success checkpoint: an analysis finished with a result.
const kAnalysisDone = 'analysis_done';

/// Keeps the package's few local values in SharedPreferences.
class PrefsLiveOpsStore implements LiveOpsStore {
  @override
  Future<String?> read(String k) async =>
      (await SharedPreferences.getInstance()).getString(k);

  @override
  Future<void> write(String k, String v) async =>
      (await SharedPreferences.getInstance()).setString(k, v);

  @override
  Future<void> remove(String k) async =>
      (await SharedPreferences.getInstance()).remove(k);
}

/// Review prompt only: no drops, no notifications, no measuring. The version
/// comes from the build (the release tag sets it), not from a constant.
Future<void> initReview() async {
  try {
    final info = await PackageInfo.fromPlatform();
    await Ol1nLiveOps.init(
      LiveOpsConfig(
        app: kLiveOpsApp,
        appVersion: info.version,
        appStoreId: kAppStoreId.isEmpty ? null : kAppStoreId,
        store: PrefsLiveOpsStore(),
      ),
    );
  } catch (_) {
    // No review prompt is better than a failed start.
  }
}

/// What the result screen reports; the package decides whether the native
/// dialog appears. Replaced by a fake in tests.
class ReviewHooks {
  const ReviewHooks();

  void analysisDone() {
    Ol1nLiveOps.coreAction(kAnalysisDone);
    Ol1nLiveOps.review.happyMoment(kAnalysisDone);
  }

  void analysisFailed(String code) =>
      Ol1nLiveOps.review.negativeSignal('analysis_$code');

  /// iOS needs the App Store id for the store page; without it the
  /// "Rate the app" row stays hidden instead of opening nothing.
  bool get canOpenStorePage =>
      defaultTargetPlatform != TargetPlatform.iOS || kAppStoreId.isNotEmpty;

  Future<void> openStorePage() => Ol1nLiveOps.review.openStorePage();
}
