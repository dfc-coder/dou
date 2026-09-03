const port = Number(Deno.env.get("PORT"))

Deno.serve({ hostname: "127.0.0.1", port }, async (request) => {
  const input = await request.json()
  return Response.json({
    name: input.name,
    count: input.count + 1,
    active: input.active,
    tags: input.tags,
  })
})
