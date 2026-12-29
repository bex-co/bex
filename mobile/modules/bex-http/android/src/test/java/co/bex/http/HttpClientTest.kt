package co.bex.http

import com.facebook.react.modules.network.OkHttpClientProvider
import java.io.IOException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CyclicBarrier
import java.util.concurrent.Executors
import java.util.concurrent.Future
import java.util.concurrent.TimeUnit.SECONDS
import kotlin.concurrent.thread
import kotlin.system.measureTimeMillis
import okhttp3.Dns
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import okhttp3.mockwebserver.SocketPolicy.DISCONNECT_AFTER_REQUEST
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private val HTTP_1 = listOf(Protocol.HTTP_1_1)
/** What production speaks, here without TLS. */
private val HTTP_2 = listOf(Protocol.H2_PRIOR_KNOWLEDGE)
private val LOCAL = InetAddress.getByName("127.0.0.1")

class HttpClientTest {
  private val threads = Executors.newCachedThreadPool()
  private val closing = mutableListOf<() -> Unit>({ threads.shutdownNow() })

  @After fun close() = closing.forEach { it() }

  private fun <T> meanwhile(step: () -> T): Future<T> = threads.submit(step)

  private fun client(protocols: List<Protocol>) =
    OkHttpClientProvider.createClientBuilder().protocols(protocols).forPhone().build()

  private fun server(protocols: List<Protocol>, answer: (String?) -> MockResponse) =
    MockWebServer().also {
      it.protocols = protocols
      it.dispatcher =
        object : Dispatcher() {
          override fun dispatch(request: RecordedRequest) = answer(request.path)
        }
      it.start(LOCAL, 0)
      closing += it::shutdown
    }

  /** The status of the answer, or null when none came. */
  private fun OkHttpClient.send(url: HttpUrl, method: String = "GET"): Int? {
    val body = if (method == "POST") "{}".toRequestBody() else null
    return try {
      newCall(Request.Builder().url(url).method(method, body).build()).execute().use { it.code }
    } catch (_: IOException) {
      null
    }
  }

  /** How often the server gets a request of a phone that has three connections open. */
  private fun timesSent(protocols: List<Protocol>, method: String, answer: MockResponse): Int {
    val together = CyclicBarrier(3)
    val server =
      server(protocols) { path ->
        if (path == "/first") MockResponse().also { together.await(10, SECONDS) } else answer
      }
    val client = client(protocols)
    List(3) { meanwhile { client.send(server.url("/first")) } }
      .forEach { assertEquals(200, it.get()) }
    client.send(server.url("/"), method)
    return server.requestCount - 3
  }

  @Test
  fun `a change is sent once, whatever becomes of its connection`() {
    val broken = MockResponse().setSocketPolicy(DISCONNECT_AFTER_REQUEST)
    val answers =
      listOf(
        broken,
        // OkHttp takes these for a request to try again.
        MockResponse().setResponseCode(408),
        MockResponse().setResponseCode(503).setHeader("Retry-After", 0),
      )
    for (protocols in listOf(HTTP_1, HTTP_2)) {
      for (method in listOf("POST", "DELETE")) {
        for (answer in answers) {
          val times = timesSent(protocols, method, answer)
          assertEquals("$method $protocols $answer", 1, times)
        }
      }
      // OkHttp still asks again for a read, or the above would prove nothing.
      assertTrue("$protocols", timesSent(protocols, "GET", broken) > 1)
    }
  }

  @Test
  fun `a change goes to the next address when the first one takes no connection`() {
    val server = server(HTTP_1) { MockResponse() }
    val addresses =
      object : Dns {
        override fun lookup(hostname: String) = listOf(InetAddress.getByName("::1"), LOCAL)
      }
    val client = client(HTTP_1).newBuilder().dns(addresses).build()
    assertEquals(200, client.send(server.url("/"), "POST"))
    assertEquals(1, server.requestCount)
  }

  @Test(timeout = 60_000)
  fun `a silent connection is given up in time, and a slow answer is waited for`() {
    val tooLong = PING_SECONDS * 2 + 2
    val slowServer = server(HTTP_2) { MockResponse().setHeadersDelay(tooLong, SECONDS) }
    val slow = meanwhile { client(HTTP_2).send(slowServer.url("/")) }

    val server = server(HTTP_2) { MockResponse() }
    val relay = Relay(server.port).also { closing += it::close }
    val url = server.url("/").newBuilder().port(relay.port).build()
    val client = client(HTTP_2)
    assertEquals(200, client.send(url))
    relay.silence()
    val waited = measureTimeMillis { assertEquals(null, client.send(url, "POST")) }
    assertTrue("$waited ms", waited < PING_SECONDS * 2_000 + 1_000)
    assertEquals(200, client.send(url))

    assertEquals(200, slow.get(tooLong, SECONDS))
  }
}

/** Passes on what comes to `port`, until its connections go silent. */
private class Relay(private val serverPort: Int) {
  private val listening = ServerSocket(0, 50, LOCAL)
  private val sockets = CopyOnWriteArrayList<Socket>()
  private val silent = CopyOnWriteArrayList<Socket>()
  val port = listening.localPort

  init {
    thread {
      whileOpen {
        val client = listening.accept()
        val server = Socket(LOCAL, serverPort)
        sockets += listOf(client, server)
        thread { whileOpen { pass(client, server) } }
        thread { whileOpen { pass(server, client) } }
      }
    }
  }

  /** The connections of now stay open and pass nothing on. New ones work. */
  fun silence() {
    silent += sockets
  }

  fun close() {
    listening.close()
    sockets.forEach(Socket::close)
  }

  private fun pass(from: Socket, to: Socket) {
    val bytes = ByteArray(8192)
    val count = from.getInputStream().read(bytes)
    if (count < 0) throw IOException("ended")
    if (from !in silent) to.getOutputStream().write(bytes, 0, count)
  }

  private fun whileOpen(step: () -> Unit) {
    try {
      while (true) step()
    } catch (_: IOException) {}
  }
}
