package co.bex.launcher

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import expo.modules.notifications.notifications.NotificationManager
import expo.modules.notifications.notifications.interfaces.NotificationListener
import expo.modules.notifications.service.NotificationsService

/**
 * What the app's icon opens. The browser's sign-in page lies over `MainActivity`
 * in the app's task, and Android closes everything above `MainActivity` when it
 * is started again. A person who left that page to read the code in an email
 * would lose it by coming back through the icon.
 *
 * With this activity behind the icon, Android brings the task to the front as it
 * was left. It starts this one only for a new task, or for a caller that does not
 * ask as a home screen does, such as the store's Open button.
 *
 * A tap on an alert starts the app the same way, with the alert as extras.
 * `MainActivity` never gets them: Android keeps the intent that an activity was
 * first started with, and uses it again each time it builds the activity anew,
 * after it ended the app or for a new font size. The alert would open again then,
 * also in place of one that was tapped later.
 */
class LauncherActivity : Activity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    // Recents starts a closed app with the intent of its last start, alert included.
    val fromRecents = intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0
    val extras = if (fromRecents) null else intent.extras
    if (isTaskRoot || extras != null) {
      val main = Intent(intent).setClassName(this, "$packageName.MainActivity")
      startActivity(main.replaceExtras(null as Bundle?))
    }
    // Only an alert that Firebase showed. expo-notifications has the others.
    if (extras?.containsKey(NotificationsService.GOOGLE_MESSAGE_ID_KEY) == true) {
      NotificationManager.addListener(EarlierAlert)
      NotificationManager.removeListener(EarlierAlert)
      NotificationManager.onNotificationResponseFromExtras(extras)
    }
    finish()
  }
}

/**
 * Takes the alert that still waits for the JavaScript, if there is one. While one
 * waits, expo-notifications drops each later one, and the last tap has to win.
 */
private object EarlierAlert : NotificationListener {
  override fun onNotificationResponseIntentReceived(extras: Bundle) = true
}
