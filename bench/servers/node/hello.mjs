import http from "node:http"

const port = Number(process.env.PORT)

http.createServer((request, response) => {
  response.statusCode = 200
  response.end("hello")
}).listen(port, "127.0.0.1")
