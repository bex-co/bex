package co.bex.launcher

import android.app.Activity
import android.content.Context
import android.os.Build
import android.os.Bundle
import android.view.View
import android.view.ViewGroup
import android.view.inspector.WindowInspector
import com.facebook.react.ReactApplication
import com.facebook.react.bridge.LifecycleEventListener
import com.facebook.react.views.modal.ReactModalHostView.DialogRootViewGroup
import expo.modules.core.interfaces.Package
import expo.modules.core.interfaces.ReactActivityLifecycleListener

/**
 * What React Native 0.86 leaves undone when the phone gets a new font size or
 * display size and `MainActivity` keeps its page through it (`app.plugin.js`).
 *
 * It looks after each layout of the page, as React Native does for the window's
 * width and height. By then the layout has the new sizes too: a text that the
 * JavaScript made before would be measured in the old one.
 */
class TextSizePackage : Package {
  override fun createReactActivityLifecycleListeners(activityContext: Context) =
    listOf(
      object : ReactActivityLifecycleListener {
        override fun onCreate(activity: Activity, savedInstanceState: Bundle?) {
          val react = (activity.application as ReactApplication).reactHost ?: return
          var density = activity.resources.displayMetrics.density
          activity.window.decorView.viewTreeObserver.addOnGlobalLayoutListener {
            // `useWindowDimensions` gets a new font size only when the app comes to
            // the front. This is what runs then, and it does nothing for an old one.
            val deviceInfo = react.currentReactContext?.getNativeModule("DeviceInfo")
            (deviceInfo as? LifecycleEventListener)?.onHostResume()

            val before = density
            density = activity.resources.displayMetrics.density
            if (density != before) fitModals()
          }
        }
      }
    )
}

/**
 * A modal's page gets its size in points when its window changes in pixels. A new
 * display size changes only what a point is: the page would end short of the
 * window's edge, or go on past it with the button that is there.
 */
private fun fitModals() {
  // Android 9 and older do not tell an app its windows.
  if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return
  for (window in WindowInspector.getGlobalWindowViews())
    window.modalPage()?.let { it.updateState(it.width, it.height) }
}

private fun View.modalPage(): DialogRootViewGroup? =
  when (this) {
    is DialogRootViewGroup -> this
    is ViewGroup -> (0 until childCount).firstNotNullOfOrNull { getChildAt(it).modalPage() }
    else -> null
  }
