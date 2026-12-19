import 'package:flutter/material.dart';

import '../l10n/app_localizations.dart';
import '../review/review.dart';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key, this.review = const ReviewHooks()});

  final ReviewHooks review;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l.settingsTitle)),
      body: ListView(
        children: [
          // Always the store page, never the native dialog (ol1n_liveops).
          if (review.canOpenStorePage)
            ListTile(
              key: const Key('rate-app'),
              leading: const Icon(Icons.star_outline),
              title: Text(l.settingsRateApp),
              subtitle: Text(l.settingsRateAppHint),
              onTap: review.openStorePage,
            ),
        ],
      ),
    );
  }
}
