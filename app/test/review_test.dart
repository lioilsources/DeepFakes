import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pravdomer/api/models.dart';
import 'package:pravdomer/review/review.dart';
import 'package:pravdomer/screens/result_screen.dart';
import 'package:pravdomer/screens/settings_screen.dart';

import 'result_screen_test.dart' show wrap;

class FakeReview extends ReviewHooks {
  final calls = <String>[];

  @override
  void analysisDone() => calls.add('done');

  @override
  void analysisFailed(String code) => calls.add('failed:$code');

  @override
  Future<void> openStorePage() async => calls.add('store');
}

void main() {
  testWidgets('a finished analysis is the review checkpoint, once', (
    tester,
  ) async {
    final review = FakeReview();
    final ctrl = StreamController<AnalysisEvent>();
    addTearDown(ctrl.close);
    await tester.pumpWidget(
      wrap(ResultScreen(connect: () => ctrl.stream, review: review)),
    );

    ctrl.add(const StatusEvent('analyzing'));
    await tester.pump();
    expect(review.calls, isEmpty);

    ctrl
      ..add(const DoneEvent())
      ..add(const DoneEvent());
    await tester.pump();
    expect(review.calls, ['done']);
  });

  testWidgets('an error is a negative signal, never a checkpoint', (
    tester,
  ) async {
    final review = FakeReview();
    final ctrl = StreamController<AnalysisEvent>();
    addTearDown(ctrl.close);
    await tester.pumpWidget(
      wrap(ResultScreen(connect: () => ctrl.stream, review: review)),
    );

    ctrl
      ..add(const ErrorEvent('llm_unavailable'))
      ..add(const DoneEvent());
    await tester.pump();
    expect(review.calls, ['failed:llm_unavailable']);
  });

  testWidgets('settings row opens the store page', (tester) async {
    final review = FakeReview();
    await tester.pumpWidget(wrap(SettingsScreen(review: review)));

    expect(find.text('Ohodnotit appku'), findsOneWidget);
    await tester.tap(find.byKey(const Key('rate-app')));
    expect(review.calls, ['store']);
  });

  testWidgets('the App Store id is set, so the row shows on iOS', (
    tester,
  ) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    await tester.pumpWidget(wrap(SettingsScreen(review: FakeReview())));
    expect(find.byKey(const Key('rate-app')), findsOneWidget);
    debugDefaultTargetPlatformOverride = null;
  });
}
