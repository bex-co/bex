package co.bex.http

import android.app.Application
import android.content.Context
import com.facebook.react.modules.network.OkHttpClientProvider
import expo.modules.core.interfaces.ApplicationLifecycleListener
import expo.modules.core.interfaces.Package

/** Has React Native and Expo's `fetch` build their HTTP clients with [forPhone]. */
class BexHttpPackage : Package {
  override fun createApplicationLifecycleListeners(context: Context) =
    listOf(
      object : ApplicationLifecycleListener {
        // Before React Native starts, so before the first request.
        override fun onCreate(application: Application) =
          OkHttpClientProvider.setOkHttpClientFactory {
            OkHttpClientProvider.createClientBuilder(application).forPhone().build()
          }
      }
    )
}
