const port = Number(Bun.env.PORT)

Bun.serve({
  hostname: "127.0.0.1",
  port,
  async fetch(request) {
    const input = await request.json()
    return Response.json({
      name: input.name,
      count: input.count + 1,
      active: input.active,
      tags: input.tags,
    })
  },
})
