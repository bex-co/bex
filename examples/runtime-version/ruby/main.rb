# Answers the Ruby release it runs on, so a request proves what the build log names.
# TCPServer because Ruby ships no HTTP server since 3.0, and a gem would need a Gemfile,
# whose `ruby` line is a signal of its own.
require "socket"

server = TCPServer.new("0.0.0.0", Integer(ENV.fetch("PORT", "3000")))
loop do
  client = server.accept
  begin
    while (line = client.gets) && line != "\r\n"; end
    body = "ruby #{RUBY_VERSION}\n"
    client.write "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: #{body.bytesize}\r\nConnection: close\r\n\r\n#{body}"
  rescue SystemCallError
    nil
  ensure
    client.close
  end
end
