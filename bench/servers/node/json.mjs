import http from "node:http"

const port = Number(process.env.PORT)

async function readBody(request) {
  const chunks = []
  for await (const chunk of request) chunks.push(chunk)
  return Buffer.concat(chunks).toString("utf8")
}

http.createServer(async (request, response) => {
  const input = JSON.parse(await readBody(request))
  const body = JSON.stringify({
    name: input.name,
    count: input.count + 1,
    active: input.active,
    tags: input.tags,
  })
  response.writeHead(200, { "Content-Type": "application/json" })
  response.end(body)
}).listen(port, "127.0.0.1")
