const port = Number(Bun.env.PORT)
const upstream = Bun.env.UPSTREAM_URL

Bun.serve({
  hostname: "127.0.0.1",
  port,
  async fetch() {
    const upstreamResponse = await fetch(upstream)
    const user = await upstreamResponse.json()
    return Response.json(user)
  },
})
