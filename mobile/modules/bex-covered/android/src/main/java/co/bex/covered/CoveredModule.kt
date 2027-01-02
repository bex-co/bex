package co.bex.covered

import android.content.Context
import android.view.View
import com.facebook.react.views.view.ReactViewGroup
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

class CoveredModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("BexCovered")
    View(CoveredView::class) {
      Prop("covered") { view: CoveredView, covered: Boolean -> view.setCovered(covered) }
    }
  }
}

/**
 * React Native's `View`, with a way to keep the focus of a hardware keyboard out.
 * Android moves it through every enabled button, drawn or not, and React Native
 * 0.86 has no property against that.
 */
class CoveredView(context: Context) : ReactViewGroup(context) {
  private var covered = false
  /** What Enter would have pressed when the cover came. */
  private var hadFocus: View? = null

  fun setCovered(covered: Boolean) {
    if (covered == this.covered) return
    this.covered = covered
    if (covered) {
      descendantFocusability = FOCUS_BLOCK_DESCENDANTS
      // It would keep the focus, and Enter would press it. A text field gives the
      // focus up in `TextInput`, which closes the keyboard with it.
      hadFocus = findFocus()?.takeUnless { it.onCheckIsTextEditor() }
      hadFocus?.clearFocus()
    } else {
      descendantFocusability = FOCUS_BEFORE_DESCENDANTS
      giveFocusBack()
      hadFocus = null
    }
  }

  /**
   * React Native has just removed the cover, and the focus went with it. Left at
   * that, Android gives it to the next button that is enabled and scrolls there.
   */
  private fun giveFocusBack() {
    if (isInTouchMode || rootView.findFocus() != null) return
    val before = hadFocus?.takeIf { it.isAttachedToWindow }
    if (before?.requestFocus() != true) requestFocus()
  }
}
