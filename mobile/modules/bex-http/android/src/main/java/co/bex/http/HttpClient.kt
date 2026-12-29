package co.bex.http

import java.util.concurrent.TimeUnit
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okio.BufferedSink

/**
 * How often an open HTTP/2 connection is asked whether it still lives. One that
 * has not answered by the next time is closed, and the next request opens a new
 * one. Twice this and a new connection fit in the 20 seconds that the app gives
 * a request (src/common/time-limit.ts), so a read is asked again in time.
 */
internal const val PING_SECONDS = 8L

/** What a phone's network needs, and OkHttp does not do by itself. */
internal fun OkHttpClient.Builder.forPhone(): OkHttpClient.Builder =
  addInterceptor(sendChangesOnce).pingInterval(PING_SECONDS, TimeUnit.SECONDS)

/**
 * When a connection breaks before the answer, OkHttp sends the request again on
 * every other one it has, a POST too, though the server may have carried it out.
 * It does not repeat a body that is good for one try, once that try has begun.
 */
private val sendChangesOnce = Interceptor { chain ->
  val request = chain.request()
  if (request.method == "GET" || request.method == "HEAD") {
    chain.proceed(request)
  } else {
    val once = SentOnce(request.body ?: ByteArray(0).toRequestBody())
    chain.proceed(request.newBuilder().method(request.method, once).build())
  }
}

private class SentOnce(private val body: RequestBody) : RequestBody() {
  override fun isOneShot() = true

  override fun contentType() = body.contentType()

  override fun contentLength() = body.contentLength()

  override fun writeTo(sink: BufferedSink) = body.writeTo(sink)
}
