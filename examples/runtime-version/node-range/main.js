// Answers the Node release it runs on, so a request proves what the build log names.
const http = require('http')

const port = parseInt(process.env.PORT || '3000', 10)

http
  .createServer((req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/plain' })
    res.end(`node ${process.versions.node}\n`)
  })
  .listen(port, () => console.log(`listening on ${port}`))
