package co.bex.launcher

import android.content.ComponentCallbacks
import android.content.Context
import android.content.res.Configuration
import android.os.Build
import android.view.View
import expo.modules.kotlin.functions.Queues
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * How much bolder the phone draws letters: 300 with bold text on, else 0. Android
 * tells its own text views, but not React Native, which measures each text in the
 * weight that the JavaScript names (`src/components/text`).
 */
class BoldTextModule : Module() {
  private val app: Context
    get() = requireNotNull(appContext.reactContext).applicationContext

  private val changes =
    object : ComponentCallbacks {
      override fun onConfigurationChanged(newConfig: Configuration) = sendEvent("onChange")

      @Suppress("OVERRIDE_DEPRECATION") override fun onLowMemory() = Unit
    }

  override fun definition() = ModuleDefinition {
    Name("BexBoldText")
    Events("onChange")
    OnCreate { app.registerComponentCallbacks(changes) }
    OnDestroy { app.unregisterComponentCallbacks(changes) }
    Function("addedWeight") { addedWeight(app.resources.configuration) }
    // As Android does with a view in a window. The app's own configuration: behind
    // Android's settings the activity still has the old one.
    AsyncFunction("redraw") { view: View ->
        view.dispatchConfigurationChanged(app.resources.configuration)
      }
      .runOnQueue(Queues.MAIN)
  }
}

private fun addedWeight(phone: Configuration): Int {
  // Android 11 and older have no bold text.
  if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return 0
  val added = phone.fontWeightAdjustment
  return if (added == Configuration.FONT_WEIGHT_ADJUSTMENT_UNDEFINED) 0 else added
}
