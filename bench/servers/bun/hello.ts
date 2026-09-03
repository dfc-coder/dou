const port = Number(Bun.env.PORT)

Bun.serve({
  hostname: "127.0.0.1",
  port,
  fetch() {
    return new Response("hello", { status: 200 })
  },
})
