package co.bex.covered

import android.content.Context
import android.view.View
import android.view.accessibility.AccessibilityEvent
import com.facebook.react.views.view.ReactViewGroup
import expo.modules.kotlin.functions.Queues
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

class CoveredModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("BexCovered")
    View(CoveredView::class) {
      Prop("covered") { view: CoveredView, covered: Boolean -> view.setCovered(covered) }
    }
    // Whether the last input was a finger and not a key. After a key, Android gives
    // the focus that a view loses to the first button it finds.
    AsyncFunction("isInTouchMode") { view: View -> view.isInTouchMode }
      .runOnQueue(Queues.MAIN)
  }
}

/**
 * React Native's `View`, with a way to keep the focus of a hardware keyboard out.
 * Android moves it through every enabled button, drawn or not, and React Native
 * 0.86 has no property against that.
 *
 * The one around everything in its window also frees the keys from a text field
 * that is gone (`fieldGone`).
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

  /**
   * A field that goes away with its page leaves the keyboard app connected to
   * nothing, and that app then takes Tab and the next Back for itself. It is
   * connected anew when another view gets the focus, which after a touch no button
   * does. So this view takes the focus, for a moment.
   */
  private val fieldGone = object : OnAttachStateChangeListener {
    override fun onViewAttachedToWindow(field: View) = Unit

    override fun onViewDetachedFromWindow(field: View) {
      field.removeOnAttachStateChangeListener(this)
      // Later, as Android is still removing it.
      post {
        if (!isAttachedToWindow || rootView.findFocus() != null) return@post
        isFocusableInTouchMode = true
        requestFocus()
        isFocusable = false
      }
    }
  }

  override fun requestChildFocus(child: View, focused: View) {
    super.requestChildFocus(child, focused)
    if (!focused.onCheckIsTextEditor()) return
    if (generateSequence(parent) { it.parent }.any { it is CoveredView }) return
    focused.removeOnAttachStateChangeListener(fieldGone)
    focused.addOnAttachStateChangeListener(fieldGone)
  }

  /** For the moment in `fieldGone`, a screen reader would be told the whole page. */
  override fun sendAccessibilityEvent(type: Int) {
    if (type != AccessibilityEvent.TYPE_VIEW_FOCUSED) super.sendAccessibilityEvent(type)
  }
}
