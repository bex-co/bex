package co.bex.launcher

import android.app.Activity
import android.content.Intent
import android.os.Bundle

/**
 * What the app's icon opens. The browser's sign-in page lies over `MainActivity`
 * in the app's task, and Android closes everything above `MainActivity` when it
 * is started again. A person who left that page to read the code in an email
 * would lose it by coming back through the icon.
 *
 * With this activity behind the icon, Android brings the task to the front as it
 * was left. It starts this one only for a new task, or for a caller that does not
 * ask as a home screen does, such as the store's Open button.
 */
class LauncherActivity : Activity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    // A tap on an alert starts the app the same way, with the alert as extras.
    if (isTaskRoot || intent.extras != null) {
      startActivity(Intent(intent).setClassName(this, "$packageName.MainActivity"))
    }
    finish()
  }
}
