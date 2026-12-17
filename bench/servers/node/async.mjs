import http from "node:http"

const port = Number(process.env.PORT)
const upstream = process.env.UPSTREAM_URL

http.createServer(async (request, response) => {
  const upstreamResponse = await fetch(upstream)
  const user = await upstreamResponse.json()
  response.writeHead(200, { "Content-Type": "application/json" })
  response.end(JSON.stringify(user))
}).listen(port, "127.0.0.1")
