package co.bex.launcher

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import expo.modules.linking.ExpoLinkingModule

/** Recents starts a closed app with the intent of its last start: nobody opened that now. */
internal val Intent.fromRecents
  get() = flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0

/**
 * Takes the address out of the intent that `MainActivity` starts with, unless a
 * person has just opened it. Android builds that activity anew with the intent it
 * was first started with, after it ended the app and for a new font size. The
 * address would open again each time, also after a log out. expo-linking keeps the
 * last address for as long as the app runs, so it forgets that one too.
 *
 * One that brings an ended app back, such as the browser's answer to a sign-in,
 * still opens: Android hands it over in `onNewIntent`, after this.
 */
fun dropOldAddress(main: Activity, savedInstanceState: Bundle?) {
  ExpoLinkingModule.initialURL = null
  if (savedInstanceState != null || main.intent.fromRecents) main.intent.data = null
}
